package main

// Song pages, which the activity links to: one song, played from the start under the visitor's
// control. Each link is signed and works for 24 hours.
//
//	/id/<track>?exp=&sig=                  the page (static; everything below is fetched by its script)
//	/id/<track>/song?exp=&sig=             the song's details
//	/id/<track>/audio?...[&mode=&offset=]  its audio, relayed from Navidrome
//	/id/<track>/art?...                    its cover art
//	/id/<track>/download?...               the original file, as a download
//	/id/<track>/cosmos.png?...             a picture for link previews (preview.go)
//	/id/<track>/video.mp4?...              a video for link previews (video.go)
//	/id/<track>/open/<site>?...            the song on YouTube or Spotify (open.go)

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	linkTTL      = 24 * time.Hour   // song page and listen along links work this long
	songCacheTTL = 10 * time.Minute // how long song details from Navidrome are reused
)

// songInfo is what Navidrome says about a song (getSong, and each getNowPlaying entry).
type songInfo struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Artist       string `json:"artist"`
	Album        string `json:"album"`
	CoverArt     string `json:"coverArt,omitempty"`
	Duration     int    `json:"duration"`
	Suffix       string `json:"suffix"`
	ContentType  string `json:"contentType"`
	BitRate      int    `json:"bitRate"`      // kbps
	SamplingRate int    `json:"samplingRate"` // Hz
	Size         int64  `json:"size"`         // bytes
	MBID         string `json:"musicBrainzId,omitempty"`
}

// songSignature signs a song page link. The "id:" prefix keeps it apart from listen along links.
func songSignature(secret, id, exp string) string {
	return signature(secret, "id:"+id+":"+exp)
}

// songQuery is the end of a song page link, after "/id/": the track ID and a query signed until exp.
func (s *Server) songQuery(id string, exp int64) string {
	e := strconv.FormatInt(exp, 10)
	return id + "?exp=" + e + "&sig=" + songSignature(s.cfg.Secret, id, e)
}

func (s *Server) handleSong(w http.ResponseWriter, r *http.Request, rest string) {
	id, action, _ := strings.Cut(rest, "/")
	if !trackIDRE.MatchString(id) {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	q := r.URL.Query()
	exp, sig := q.Get("exp"), []byte(q.Get("sig"))
	if !hmac.Equal(sig, []byte(songSignature(s.cfg.Secret, id, exp))) {
		text(w, http.StatusForbidden, "Invalid link")
		return
	}
	if until, err := strconv.ParseInt(exp, 10, 64); err != nil || s.now().Unix() > until {
		text(w, http.StatusGone, "This link has expired")
		return
	}

	switch action {
	case "":
		tags := ""
		if isBot(r) {
			tags = s.songTags(r, id, exp)
		} else if s.cfg.EmbedMode == "video" {
			s.videos.start(id) // the visitor may post the link next
		}
		servePage(w, songPage, tags)
		return
	case "cosmos.png":
		servePreview(w, id, false)
		return
	case "video.mp4":
		s.serveVideo(w, r, id)
		return
	case "audio":
		s.relay(w, r, "stream", streamParams(id, q), "")
		return
	case "song", "art", "download", "open/spotify", "open/youtube":
	default:
		text(w, http.StatusNotFound, "Not found")
		return
	}
	info, err := s.lookupSong(r.Context(), id)
	if err != nil {
		log.Printf("[%s] %v", id, err)
		text(w, http.StatusBadGateway, "Navidrome is not answering")
		return
	}
	switch action {
	case "song":
		info.CoverArt = "" // the page fetches the cover through /art
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(info)
	case "art":
		if info.CoverArt == "" {
			text(w, http.StatusNotFound, "No cover")
			return
		}
		s.relay(w, r, "getCoverArt", url.Values{"id": {info.CoverArt}, "size": {coverArtSize}}, "")
	case "download":
		s.relay(w, r, "stream", url.Values{"id": {id}, "format": {"raw"}}, filename(info))
	default:
		s.serveOpen(w, r, info, strings.TrimPrefix(action, "open/"))
	}
}

// streamParams asks Navidrome for the original file or, with mode=flac or mode=mp3, a transcode for
// browsers that cannot play the original. A transcode cannot be seeked, so it starts at offset seconds.
func streamParams(id string, q url.Values) url.Values {
	params := url.Values{"id": {id}, "format": {"raw"}}
	if mode := q.Get("mode"); mode == "flac" || mode == "mp3" {
		params.Set("format", mode)
		if mode == "mp3" {
			params.Set("maxBitRate", "320")
		}
		if offset, err := strconv.Atoi(q.Get("offset")); err == nil && offset > 0 {
			params.Set("timeOffset", strconv.Itoa(offset))
		}
	}
	return params
}

type songCache struct {
	mu    sync.Mutex
	songs map[string]cachedSong
}

type cachedSong struct {
	info songInfo
	at   time.Time
}

// lookupSong asks Navidrome about a song, reusing the answer for a while: a page fetches its
// details, cover and download separately.
func (s *Server) lookupSong(ctx context.Context, id string) (songInfo, error) {
	c := &s.songs
	c.mu.Lock()
	cached, ok := c.songs[id]
	c.mu.Unlock()
	if ok && s.now().Sub(cached.at) < songCacheTTL {
		return cached.info, nil
	}
	var res struct {
		Song songInfo `json:"song"`
	}
	if err := s.navidrome.call(ctx, "getSong", url.Values{"id": {id}}, &res); err != nil {
		return songInfo{}, err
	}
	now := s.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.songs == nil {
		c.songs = map[string]cachedSong{}
	}
	for k, v := range c.songs {
		if now.Sub(v.at) >= songCacheTTL {
			delete(c.songs, k)
		}
	}
	c.songs[id] = cachedSong{res.Song, now}
	return res.Song, nil
}
