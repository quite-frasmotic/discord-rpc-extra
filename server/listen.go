// Listen along: a page that plays what a user is playing right now, at the same position.
//
//	/listen/<user>?exp=&sig=        the page (static; everything below is fetched by its script)
//	/listen/<user>/state?exp=&sig=  what the user is playing, from Navidrome's getNowPlaying
//	/listen/<user>/audio?...&id=    the audio of that song, relayed from Navidrome
//	/listen/<user>/art?...&id=      its cover art
//	/listen/<user>/download?...&id= the original file, as a download
//	/listen/<user>/cosmos.png?...&id= a picture for link previews (preview.go)
//	/listen/<user>/oembed.json?...  the preview's invitation, above the title (preview.go)
//	/listen/<user>/next?...         the plugin says what the user plays next (nextsong.go)
package main

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	nowPlayingTTL = 300 * time.Millisecond // listeners share one getNowPlaying answer for this long
	seenGrace     = 60 * time.Second       // audio and art stay available this long after a song change
	downloadTTL   = 24 * time.Hour         // songs stay downloadable this long after they were played
	coverArtSize  = "160"
)

// listenSignature signs a listen-along link. The "listen:" prefix cannot occur in a track ID,
// so share links and listen links can never stand in for each other.
func listenSignature(secret, user, exp string) string {
	return signature(secret, "listen:"+user+":"+exp)
}

type nowPlayingEntry struct {
	songInfo
	Username     string  `json:"username"`
	State        string  `json:"state"`
	PositionMs   int64   `json:"positionMs"`
	PlaybackRate float64 `json:"playbackRate"`
}

type seenSong struct {
	coverArt string
	filename string
	at       time.Time
}

type listenState struct {
	mu      sync.Mutex
	fetched time.Time
	entries []nowPlayingEntry
	seen    map[string]seenSong   // key: user + "\x00" + track ID
	queued  map[string]queuedSong // key: user (nextsong.go)
}

// refreshNowPlaying asks Navidrome what is playing, unless it was asked lately. l.mu is held.
func (s *Server) refreshNowPlaying(ctx context.Context, now time.Time) error {
	l := &s.listen
	if !l.fetched.IsZero() && now.Sub(l.fetched) < nowPlayingTTL {
		return nil
	}
	var res struct {
		NowPlaying struct {
			Entry []nowPlayingEntry `json:"entry"`
		} `json:"nowPlaying"`
	}
	// Not tied to one listener's request: the answer is shared.
	if err := s.navidrome.call(context.WithoutCancel(ctx), "getNowPlaying", nil, &res); err != nil {
		return err
	}
	l.fetched, l.entries = now, res.NowPlaying.Entry
	return nil
}

// playingUsers lists the users playing something, paused or not: who may have just shared a song.
func (s *Server) playingUsers(ctx context.Context) []string {
	l := &s.listen
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := s.refreshNowPlaying(ctx, s.now()); err != nil {
		log.Printf("[preview] now playing: %v", err)
		return nil
	}
	var users []string
	for _, e := range l.entries {
		if e.State != "stopped" && e.State != "expired" && !slices.Contains(users, e.Username) {
			users = append(users, e.Username)
		}
	}
	return users
}

// current returns what the user is playing (nil if nothing), with the position brought up to date.
func (s *Server) current(ctx context.Context, user string) (*nowPlayingEntry, error) {
	l := &s.listen
	l.mu.Lock()
	defer l.mu.Unlock()
	now := s.now()
	if err := s.refreshNowPlaying(ctx, now); err != nil {
		return nil, err
	}

	// Navidrome lists the most recently started first. A playing entry beats a paused one.
	var found *nowPlayingEntry
	for _, e := range l.entries {
		if e.Username != user || e.State == "stopped" || e.State == "expired" || !trackIDRE.MatchString(e.ID) {
			continue
		}
		if found == nil || (found.State == "paused" && e.State != "paused") {
			found = &e
		}
	}

	if l.seen == nil {
		l.seen = map[string]seenSong{}
	}
	for k, v := range l.seen {
		if now.Sub(v.at) > downloadTTL {
			delete(l.seen, k)
		}
	}
	if found == nil {
		return nil, nil
	}
	if found.PlaybackRate <= 0 {
		found.PlaybackRate = 1
	}
	if found.State != "paused" {
		found.PositionMs += int64(float64(now.Sub(l.fetched).Milliseconds()) * found.PlaybackRate)
	}
	l.seen[user+"\x00"+found.ID] = seenSong{found.CoverArt, filename(found.songInfo), now}
	return found, nil
}

// filename is the name a downloaded song is saved under.
func filename(e songInfo) string {
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(e.Artist+" - "+e.Title))
	if e.Suffix != "" {
		name += "." + e.Suffix
	}
	return name
}

// recent reports whether the user played the song within maxAge (or is playing it). Nothing else
// in the library can be fetched through a listen link.
func (s *Server) recent(ctx context.Context, user, id string, maxAge time.Duration) (seenSong, bool) {
	if _, err := s.current(ctx, user); err != nil {
		log.Printf("[listen %s] %v", user, err)
	}
	s.listen.mu.Lock()
	defer s.listen.mu.Unlock()
	v, ok := s.listen.seen[user+"\x00"+id]
	return v, ok && s.now().Sub(v.at) <= maxAge
}

func (s *Server) handleListen(w http.ResponseWriter, r *http.Request, rest string) {
	escUser, action, _ := strings.Cut(rest, "/")
	user, err := url.PathUnescape(escUser)
	if err != nil || user == "" {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	if action == "next" {
		s.handleNextNotice(w, r, user) // signed differently
		return
	}
	q := r.URL.Query()
	exp := q.Get("exp")
	if !hmac.Equal([]byte(q.Get("sig")), []byte(listenSignature(s.cfg.Secret, user, exp))) {
		text(w, http.StatusForbidden, "Invalid link")
		return
	}
	if s.linkExpired(exp) {
		text(w, http.StatusGone, "This listen along link has expired")
		return
	}

	switch action {
	case "":
		tags := ""
		if isBot(r) {
			tags = s.listenTags(r, user, exp)
		}
		servePage(w, s.listenHTML, tags)
	case "oembed.json":
		serveOEmbedAuthor(w, s.inviteLine(r.Context(), user))
	case "cosmos.png":
		// Any song's: the picture shows nothing but its sky.
		id := q.Get("id")
		if id != "" && !trackIDRE.MatchString(id) {
			text(w, http.StatusNotFound, "Not found")
			return
		}
		s.servePreview(w, id, true)
	case "state":
		s.handleState(w, r, user)
	case "audio":
		s.handleAudio(w, r, user)
	case "art":
		s.handleArt(w, r, user)
	case "download":
		s.handleDownload(w, r, user)
	case "joined":
		s.handleNotice(w, r, user, false)
	case "react":
		s.handleNotice(w, r, user, true)
	default:
		text(w, http.StatusNotFound, "Not found")
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request, user string) {
	e, err := s.current(r.Context(), user)
	if err != nil {
		log.Printf("[listen %s] %v", user, err)
		text(w, http.StatusBadGateway, "Navidrome is not answering")
		return
	}
	var res struct {
		Song   *playingSong `json:"song"`
		Next   *listenSong  `json:"next"`   // what the user plays next, when the plugin says
		Notify bool         `json:"notify"` // joining and reacting tell the host (joined.go)
	}
	res.Notify = s.cfg.NotifyWebhook != ""
	if e != nil {
		res.Song = &playingSong{
			listenSong: s.listenSong(e.songInfo, user),
			Paused:     e.State != "playing",
			PositionMs: e.PositionMs, PlaybackRate: e.PlaybackRate,
		}
		if next := s.nextInfo(r.Context(), user, e.ID); next != nil {
			song := s.listenSong(*next, user)
			res.Next = &song
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(res)
}

// listenSong is what the listen page is told about a song.
type listenSong struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Artist       string `json:"artist"`
	Album        string `json:"album"`
	Duration     int    `json:"duration"`
	Suffix       string `json:"suffix"`
	ContentType  string `json:"contentType"`
	BitRate      int    `json:"bitRate"`
	SamplingRate int    `json:"samplingRate"`
	Size         int64  `json:"size"`
	SongPage     string `json:"songPage"` // relative to the listen page
}

type playingSong struct {
	listenSong
	Paused       bool    `json:"paused"`
	PositionMs   int64   `json:"positionMs"`
	PlaybackRate float64 `json:"playbackRate"`
}

func (s *Server) listenSong(e songInfo, user string) listenSong {
	return listenSong{
		ID: e.ID, Title: e.Title, Artist: e.Artist, Album: e.Album, Duration: e.Duration,
		Suffix: e.Suffix, ContentType: e.ContentType, BitRate: e.BitRate, SamplingRate: e.SamplingRate, Size: e.Size,
		SongPage: "../id/" + s.songQuery(e.ID, user, s.now().Add(linkTTL).Unix()),
	}
}

// handleAudio relays the original file (format=raw), including range requests so the browser can
// seek. A browser that cannot decode the original asks for a transcode with mode=flac or mode=mp3,
// which cannot be seeked, so it starts at offset seconds.
func (s *Server) handleAudio(w http.ResponseWriter, r *http.Request, user string) {
	q := r.URL.Query()
	id := q.Get("id")
	if _, ok := s.available(r.Context(), user, id, seenGrace); !ok {
		text(w, http.StatusForbidden, "Not playing")
		return
	}
	s.relay(w, r, "stream", streamParams(id, q), "")
}

// handleDownload sends the original file of a song the user played in the last 24 hours.
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request, user string) {
	song, ok := s.available(r.Context(), user, r.URL.Query().Get("id"), downloadTTL)
	if !ok {
		text(w, http.StatusForbidden, "No longer available")
		return
	}
	s.relay(w, r, "stream", url.Values{"id": {r.URL.Query().Get("id")}, "format": {"raw"}}, song.filename)
}

func (s *Server) handleArt(w http.ResponseWriter, r *http.Request, user string) {
	song, ok := s.available(r.Context(), user, r.URL.Query().Get("id"), seenGrace)
	if !ok || song.coverArt == "" {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	s.relay(w, r, "getCoverArt", url.Values{"id": {song.coverArt}, "size": {coverArtSize}}, "")
}

// relay copies a binary Navidrome response to the client. Unlike call, it has no timeout: it ends
// when the listener goes away. With a filename, the browser saves the response under that name.
func (s *Server) relay(w http.ResponseWriter, r *http.Request, method string, params url.Values, filename string) {
	res, err := s.navidrome.open(r.Context(), method, params, r.Header.Get("Range"))
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("[%s] %v", params.Get("id"), err)
		}
		text(w, http.StatusBadGateway, "Navidrome is not answering")
		return
	}
	defer res.Body.Close()
	// Subsonic reports errors as a 200 with a JSON body.
	ct := res.Header.Get("Content-Type")
	failed := res.StatusCode >= 300 && res.StatusCode != http.StatusRequestedRangeNotSatisfiable
	if failed || strings.HasPrefix(ct, "application/json") || strings.Contains(ct, "xml") && !strings.HasPrefix(ct, "image/") {
		log.Printf("[%s] %s: HTTP %d %s", params.Get("id"), method, res.StatusCode, ct)
		text(w, http.StatusBadGateway, "Navidrome could not send this")
		return
	}
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	if filename != "" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}
