// Discord Rich Presence Plugin - finding Last.fm plays in the Navidrome library
//
// A track played elsewhere links to the user's own copy when their library has it: the same song
// page, play button and artwork as a Navidrome play.
package main

import (
	"encoding/json"
	"net/url"

	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
)

const libraryMatchTTL = 6 * 60 * 60

type librarySong struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float32 `json:"duration"` // seconds
	MBID     string  `json:"musicBrainzId"`
}

func (s librarySong) trackInfo() scrobbler.TrackInfo {
	return scrobbler.TrackInfo{
		ID: s.ID, Title: s.Title, Artist: s.Artist, Album: s.Album, Duration: s.Duration,
	}
}

// findInLibrary returns the user's copy of the track, if their library has it.
func findInLibrary(user string, t lastfmTrack) (librarySong, bool) {
	key := "lastfm.match." + hashKey(user+"|"+t.key()+"|"+normalize(t.Album))
	raw := cached(key, libraryMatchTTL, func() (string, error) {
		songs, err := searchLibrary(user, t)
		song, found := bestMatch(songs, t)
		if !found {
			return "", err
		}
		encoded, _ := json.Marshal(song)
		return string(encoded), err
	})
	var song librarySong
	if raw == "" || json.Unmarshal([]byte(raw), &song) != nil {
		return librarySong{}, false
	}
	return song, true
}

func searchLibrary(user string, t lastfmTrack) ([]librarySong, error) {
	var res struct {
		SearchResult struct {
			Song []librarySong `json:"song"`
		} `json:"searchResult3"`
	}
	query := url.Values{
		"query":       {normalize(t.Artist) + " " + normalize(t.Title)},
		"songCount":   {"20"},
		"artistCount": {"0"},
		"albumCount":  {"0"},
	}
	err := subsonic(user, "search3", query, &res)
	return res.SearchResult.Song, err
}

// bestMatch picks the song that is the track: by MusicBrainz ID, or else by artist and title,
// preferring the same album.
func bestMatch(songs []librarySong, t lastfmTrack) (librarySong, bool) {
	best, bestScore := librarySong{}, 0
	for _, song := range songs {
		if score := matchScore(song, t); score > bestScore {
			best, bestScore = song, score
		}
	}
	return best, bestScore > 0
}

func matchScore(song librarySong, t lastfmTrack) int {
	switch {
	case t.MBID != "" && song.MBID == t.MBID:
		return 3
	case trackKey(song.Artist, song.Title) != t.key():
		return 0
	case normalize(song.Album) == normalize(t.Album):
		return 2
	default:
		return 1
	}
}
