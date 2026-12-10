package main

// The custom activity name's {spec} and {playlist} placeholders, which need more than the playback
// report gives: the file's details and the user's playlists, from the Subsonic API.

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

const (
	specCacheTTL      = 24 * 60 * 60 // a file's details do not change
	playlistsCacheTTL = 5 * 60       // how long the list of a user's playlists is trusted
	tracksCacheTTL    = 24 * 60 * 60 // a playlist's tracks, kept by when it last changed
	historyCacheTTL   = 30 * 60      // a listening session: a longer break starts afresh
	historyLength     = 5            // tracks remembered, the one playing included
)

// lookUpPlaceholders fills in {spec} and {playlist}, only asking Navidrome for what is used.
func lookUpPlaceholders(name, user, trackID string) string {
	if strings.Contains(name, "{spec}") {
		name = strings.ReplaceAll(name, "{spec}", trackSpec(user, trackID))
	}
	if strings.Contains(name, "{playlist}") {
		name = strings.ReplaceAll(name, "{playlist}", trackPlaylist(user, trackID))
	}
	return name
}

// subsonic calls the Subsonic API for user and decodes the answer's "subsonic-response" into out.
func subsonic(user, endpoint string, query url.Values, out any) error {
	query.Set("u", user)
	raw, err := host.SubsonicAPICall("/" + endpoint + "?" + query.Encode())
	if err != nil {
		return err
	}
	var res struct {
		Response json.RawMessage `json:"subsonic-response"`
	}
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		return err
	}
	var status struct {
		Status string `json:"status"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(res.Response, &status); err != nil {
		return err
	}
	if status.Status != "ok" {
		return fmt.Errorf("%s: %s", endpoint, status.Error.Message)
	}
	return json.Unmarshal(res.Response, out)
}

// cached returns what fetch gives for key, keeping it for ttl seconds. A failure is not kept.
func cached(key string, ttl int64, fetch func() (string, error)) string {
	if value, ok, err := host.CacheGetString(key); err == nil && ok {
		return value
	}
	value, err := fetch()
	if err != nil {
		pdk.Log(pdk.LogWarn, fmt.Sprintf("%s: %v", key, err))
		return ""
	}
	_ = host.CacheSetString(key, value, ttl)
	return value
}

// trackSpec describes the track's file, as "flac/96khz/1000kbps".
func trackSpec(user, trackID string) string {
	return cached("spec."+trackID, specCacheTTL, func() (string, error) {
		var res struct {
			Song struct {
				Suffix       string `json:"suffix"`
				BitRate      int    `json:"bitRate"`
				SamplingRate int    `json:"samplingRate"`
			} `json:"song"`
		}
		err := subsonic(user, "getSong", url.Values{"id": {trackID}}, &res)
		return formatSpec(res.Song.Suffix, res.Song.SamplingRate, res.Song.BitRate), err
	})
}

func formatSpec(suffix string, samplingRate, bitRate int) string {
	var parts []string
	if suffix != "" {
		parts = append(parts, strings.ToLower(suffix))
	}
	if samplingRate > 0 {
		parts = append(parts, strconv.FormatFloat(float64(samplingRate)/1000, 'f', -1, 64)+"khz")
	}
	if bitRate > 0 {
		parts = append(parts, strconv.Itoa(bitRate)+"kbps")
	}
	return strings.Join(parts, "/")
}

// Navidrome does not say which playlist a track is played from, so trackPlaylist works it out from
// what the user played just before it and their saved play queue, where the player keeps one: of the
// user's playlists with the track in, the one with the most of those in too. When nothing else they
// played is in any of them, it is blank, as the track is most likely played from somewhere else.

type playlist struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Changed string `json:"changed"`
}

type entries struct {
	Entry []struct {
		ID string `json:"id"`
	} `json:"entry"`
}

func (e entries) ids() []string {
	ids := make([]string, len(e.Entry))
	for i, entry := range e.Entry {
		ids[i] = entry.ID
	}
	return ids
}

// trackPlaylist names the playlist the user is most likely playing the track from, or "".
func trackPlaylist(user, trackID string) string {
	heard := remember(user, trackID)
	around := append(playQueue(user), heard[:len(heard)-1]...)
	best, bestScore := "", 0
	for _, p := range includedPlaylists(user) {
		if score := playlistScore(user, p, trackID, around); score > bestScore {
			best, bestScore = p.Name, score
		}
	}
	return best
}

// playlistScore counts the tracks around the one playing that are in p too, or 0 if it is not.
func playlistScore(user string, p playlist, trackID string, around []string) int {
	in := map[string]bool{}
	for _, id := range playlistTracks(user, p) {
		in[id] = true
	}
	if !in[trackID] {
		return 0
	}
	score := 0
	for _, id := range around {
		if id != trackID && in[id] {
			score++
		}
	}
	return score
}

// remember adds the track to what the user has played lately, and returns that, oldest first.
func remember(user, trackID string) []string {
	key := "playlist.history." + user
	var heard []string
	if raw, ok, err := host.CacheGetString(key); err == nil && ok {
		_ = json.Unmarshal([]byte(raw), &heard)
	}
	if len(heard) == 0 || heard[len(heard)-1] != trackID {
		heard = append(heard, trackID)
	}
	heard = heard[max(0, len(heard)-historyLength):]
	raw, _ := json.Marshal(heard)
	_ = host.CacheSetString(key, string(raw), historyCacheTTL)
	return heard
}

// playQueue lists the tracks in the user's saved play queue: none if their player keeps none.
func playQueue(user string) []string {
	var res struct {
		PlayQueue entries `json:"playQueue"`
	}
	if err := subsonic(user, "getPlayQueue", url.Values{}, &res); err != nil {
		return nil
	}
	return res.PlayQueue.ids()
}

// includedPlaylists lists the user's playlists, less those the configuration excludes by name, such
// as one with every song in.
func includedPlaylists(user string) []playlist {
	excluded := excludedPlaylists()
	var included []playlist
	for _, p := range playlists(user) {
		if !excluded[strings.ToLower(strings.TrimSpace(p.Name))] {
			included = append(included, p)
		}
	}
	return included
}

// excludedPlaylists reads the comma-separated names of the playlists to exclude, in lower case.
func excludedPlaylists() map[string]bool {
	raw, _ := pdk.GetConfig(excludedPlaylistsKey)
	excluded := map[string]bool{}
	for _, name := range strings.Split(raw, ",") {
		if name = strings.TrimSpace(name); name != "" {
			excluded[strings.ToLower(name)] = true
		}
	}
	return excluded
}

func playlists(user string) []playlist {
	raw := cached("playlist.list."+user, playlistsCacheTTL, func() (string, error) {
		var res struct {
			Playlists struct {
				Playlist []playlist `json:"playlist"`
			} `json:"playlists"`
		}
		err := subsonic(user, "getPlaylists", url.Values{}, &res)
		list, _ := json.Marshal(res.Playlists.Playlist)
		return string(list), err
	})
	var list []playlist
	_ = json.Unmarshal([]byte(raw), &list)
	return list
}

func playlistTracks(user string, p playlist) []string {
	raw := cached("playlist.tracks."+p.ID+"."+p.Changed, tracksCacheTTL, func() (string, error) {
		var res struct {
			Playlist entries `json:"playlist"`
		}
		err := subsonic(user, "getPlaylist", url.Values{"id": {p.ID}}, &res)
		ids, _ := json.Marshal(res.Playlist.ids())
		return string(ids), err
	})
	var ids []string
	_ = json.Unmarshal([]byte(raw), &ids)
	return ids
}
