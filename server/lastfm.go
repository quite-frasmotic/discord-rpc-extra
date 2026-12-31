package main

// Last.fm's API: what a user is playing, the plays they scrobbled before it, and how long a track
// is.
//
// References:
//   - https://www.last.fm/api/show/user.getRecentTracks
//   - https://www.last.fm/api/show/track.getInfo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	lastfmAPIURL       = "https://ws.audioscrobbler.com/2.0/"
	lastfmTimeout      = 5 * time.Second
	lastfmLookupTTL    = 6 * time.Hour
	lastfmNoArtworkTag = "2a96cbd8b46e442fc41c2b86b821562f" // Last.fm's grey star placeholder
)

// lastfmTrack is a track a Last.fm user is playing, or played.
type lastfmTrack struct {
	Title      string
	Artist     string
	Album      string
	MBID       string // MusicBrainz recording ID, when Last.fm knows it
	URL        string
	Image      string
	NowPlaying bool
	PlayedAt   int64 // Unix milliseconds the scrobbled play started; 0 when playing now
}

// key identifies the track by artist and title, however they are written.
func (t lastfmTrack) key() string { return trackKey(t.Artist, t.Title) }

func trackKey(artist, title string) string { return normalize(artist) + "|" + normalize(title) }

// normalize lowers s and keeps only its letters and digits, single-spaced.
func normalize(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(words, " ")
}

type lastfmText struct {
	Text string `json:"#text"`
}

type lastfmRawTrack struct {
	Name   string       `json:"name"`
	MBID   string       `json:"mbid"`
	URL    string       `json:"url"`
	Artist lastfmText   `json:"artist"`
	Album  lastfmText   `json:"album"`
	Image  []lastfmText `json:"image"`
	Attr   struct {
		NowPlaying string `json:"nowplaying"`
	} `json:"@attr"`
	Date struct {
		UTS string `json:"uts"`
	} `json:"date"`
}

// lastfmRawTracks reads a list of tracks, which Last.fm sends as one object when there is one.
type lastfmRawTracks []lastfmRawTrack

func (tracks *lastfmRawTracks) UnmarshalJSON(raw []byte) error {
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		var one lastfmRawTrack
		err := json.Unmarshal(raw, &one)
		*tracks = lastfmRawTracks{one}
		return err
	}
	return json.Unmarshal(raw, (*[]lastfmRawTrack)(tracks))
}

func (raw lastfmRawTrack) track() lastfmTrack {
	playedAt, _ := strconv.ParseInt(raw.Date.UTS, 10, 64)
	return lastfmTrack{
		Title:      raw.Name,
		Artist:     raw.Artist.Text,
		Album:      raw.Album.Text,
		MBID:       raw.MBID,
		URL:        raw.URL,
		Image:      largestImage(raw.Image),
		NowPlaying: raw.Attr.NowPlaying == "true",
		PlayedAt:   playedAt * 1000,
	}
}

// largestImage returns the last (largest) artwork Last.fm lists, unless it is the placeholder.
func largestImage(images []lastfmText) string {
	if len(images) == 0 {
		return ""
	}
	image := images[len(images)-1].Text
	if strings.Contains(image, lastfmNoArtworkTag) {
		return ""
	}
	return image
}

// recentTracks returns what the Last.fm user is playing, if anything, then their latest plays.
func (s *Server) recentTracks(ctx context.Context, username string) ([]lastfmTrack, error) {
	var res struct {
		RecentTracks struct {
			Track lastfmRawTracks `json:"track"`
		} `json:"recenttracks"`
	}
	query := url.Values{"method": {"user.getrecenttracks"}, "user": {username}, "limit": {"2"}}
	if err := s.lastfmGet(ctx, query, &res); err != nil {
		return nil, err
	}
	tracks := make([]lastfmTrack, len(res.RecentTracks.Track))
	for i, raw := range res.RecentTracks.Track {
		tracks[i] = raw.track()
	}
	return tracks, nil
}

// lastfmDuration returns how long Last.fm says the track is, or 0 when it does not know.
func (s *Server) lastfmDuration(ctx context.Context, t lastfmTrack) time.Duration {
	ms, err := s.lastfm.lookups.get("duration|"+t.key(), func() (string, error) {
		var res struct {
			Track struct {
				Duration string `json:"duration"`
			} `json:"track"`
		}
		query := url.Values{"method": {"track.getInfo"}, "artist": {t.Artist}, "track": {t.Title}}
		err := s.lastfmGet(ctx, query, &res)
		return res.Track.Duration, err
	})
	duration, _ := strconv.ParseInt(ms, 10, 64)
	if err != nil {
		return 0
	}
	return time.Duration(duration) * time.Millisecond
}

func (s *Server) lastfmGet(ctx context.Context, query url.Values, out any) error {
	query.Set("api_key", s.cfg.LastFM.APIKey)
	query.Set("format", "json")
	ctx, cancel := context.WithTimeout(ctx, lastfmTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		s.lastfmAPIURL+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("last.fm %s: %w", query.Get("method"), err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		return fmt.Errorf("last.fm %s: HTTP %d: %s", query.Get("method"), res.StatusCode, body)
	}
	return json.Unmarshal(body, out)
}

// lookupCache keeps answers that do not change for a while, such as a track's length. A failed
// lookup is not kept.
type lookupCache struct {
	mu      sync.Mutex
	answers map[string]lookup
	now     func() time.Time
}

type lookup struct {
	value string
	at    time.Time
}

const lookupCacheSize = 2000

func (c *lookupCache) get(key string, fetch func() (string, error)) (string, error) {
	c.mu.Lock()
	cached, ok := c.answers[key]
	c.mu.Unlock()
	if ok && c.now().Sub(cached.at) < lastfmLookupTTL {
		return cached.value, nil
	}
	value, err := fetch()
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.answers == nil || len(c.answers) >= lookupCacheSize {
		c.answers = map[string]lookup{}
	}
	c.answers[key] = lookup{value: value, at: c.now()}
	return value, nil
}
