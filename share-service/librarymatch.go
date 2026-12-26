package main

// Finding Last.fm plays in the Navidrome library: a track played elsewhere links to the user's own
// copy when the library has it, with the same song page, button and artwork as a Navidrome play.

import (
	"context"
	"encoding/json"
	"net/url"
)

type librarySong struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"` // seconds
	MBID     string  `json:"musicBrainzId"`
}

func (song librarySong) track() reportedTrack {
	return reportedTrack{
		ID: song.ID, Title: song.Title, Artist: song.Artist, Album: song.Album,
		Duration: song.Duration,
	}
}

// findInLibrary returns the library's copy of the track, if it has one.
func (s *Server) findInLibrary(ctx context.Context, t lastfmTrack) (librarySong, bool) {
	key := "library|" + t.key() + "|" + normalize(t.Album)
	raw, err := s.lastfm.lookups.get(key, func() (string, error) {
		songs, err := s.searchLibrary(ctx, t)
		song, found := bestMatch(songs, t)
		if err != nil || !found {
			return "", err
		}
		encoded, err := json.Marshal(song)
		return string(encoded), err
	})
	var song librarySong
	if err != nil || raw == "" || json.Unmarshal([]byte(raw), &song) != nil {
		return librarySong{}, false
	}
	return song, true
}

func (s *Server) searchLibrary(ctx context.Context, t lastfmTrack) ([]librarySong, error) {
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
	err := s.navidrome.call(ctx, "search3", query, &res)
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
