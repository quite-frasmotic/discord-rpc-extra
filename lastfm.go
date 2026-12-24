// Discord Rich Presence Plugin - Last.fm API
//
// Reads what a Last.fm user is playing, and the plays they scrobbled before it.
//
// References:
//   - https://www.last.fm/api/show/user.getRecentTracks
//   - https://www.last.fm/api/show/track.getInfo
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

const (
	lastfmAPI          = "https://ws.audioscrobbler.com/2.0/"
	lastfmTimeoutMs    = 5000
	lastfmDurationTTL  = 24 * 60 * 60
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
func recentTracks(apiKey, username string) ([]lastfmTrack, error) {
	var res struct {
		RecentTracks struct {
			Track lastfmRawTracks `json:"track"`
		} `json:"recenttracks"`
	}
	query := url.Values{"method": {"user.getrecenttracks"}, "user": {username}, "limit": {"2"}}
	if err := lastfmGet(apiKey, query, &res); err != nil {
		return nil, err
	}
	tracks := make([]lastfmTrack, len(res.RecentTracks.Track))
	for i, raw := range res.RecentTracks.Track {
		tracks[i] = raw.track()
	}
	return tracks, nil
}

// lastfmDuration returns how long Last.fm says the track is, in milliseconds, or 0.
func lastfmDuration(apiKey string, t lastfmTrack) int64 {
	raw := cached("lastfm.duration."+hashKey(t.key()), lastfmDurationTTL, func() (string, error) {
		var res struct {
			Track struct {
				Duration string `json:"duration"`
			} `json:"track"`
		}
		query := url.Values{"method": {"track.getInfo"}, "artist": {t.Artist}, "track": {t.Title}}
		err := lastfmGet(apiKey, query, &res)
		return res.Track.Duration, err
	})
	duration, _ := strconv.ParseInt(raw, 10, 64)
	return duration
}

func lastfmGet(apiKey string, query url.Values, out any) error {
	query.Set("api_key", apiKey)
	query.Set("format", "json")
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method:    "GET",
		URL:       lastfmAPI + "?" + query.Encode(),
		TimeoutMs: lastfmTimeoutMs,
	})
	if err != nil {
		return fmt.Errorf("last.fm %s: %w", query.Get("method"), err)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("last.fm %s: HTTP %d: %s", query.Get("method"), resp.StatusCode, resp.Body)
	}
	return json.Unmarshal(resp.Body, out)
}
