package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpenIn(t *testing.T) {
	const spotifyID = "4uLU6hMCjMI75M1A2tKUQC"
	var lookups atomic.Int32
	// ListenBrainz knows "Test Artist" by its tags; song.link knows that track on YouTube.
	sites := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/spotify-id-from-metadata/json":
			lookups.Add(1)
			var q []map[string]string
			json.NewDecoder(r.Body).Decode(&q)
			if len(q) == 1 && q[0]["artist_name"] == "Test Artist" && q[0]["track_name"] == "Test Song" {
				w.Write([]byte(`[{"spotify_track_ids":["` + spotifyID + `"]}]`))
				return
			}
			w.Write([]byte(`[{"spotify_track_ids":[]}]`))
		case "/links":
			if r.URL.Query().Get("url") == "https://open.spotify.com/track/"+spotifyID {
				w.Write([]byte(`{"linksByPlatform":{"youtube":{"url":"https://www.youtube.com/watch?v=abc"}}}`))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer sites.Close()
	defer func(lb, sl string) { listenBrainzURL, songLinkURL = lb, sl }(listenBrainzURL, songLinkURL)
	listenBrainzURL, songLinkURL = sites.URL, sites.URL+"/links"

	srv, _ := setup(t, &fakeNavidrome{})
	exp := time.Now().Add(time.Hour).Unix()
	open := func(id, site string) (int, string) {
		id, query, _ := strings.Cut(srv.songQuery(id, "", exp), "?")
		w := get(srv, "GET", "/id/"+id+"/open/"+site+"?"+query, "")
		return w.Code, w.Header().Get("Location")
	}
	for _, c := range []struct{ id, site, want string }{
		{"track1", "spotify", "https://open.spotify.com/track/" + spotifyID},
		{"track1", "youtube", "https://www.youtube.com/watch?v=abc"},
		// Not found: a search for the artist and title.
		{"html1", "spotify", "https://open.spotify.com/search/Fish%20&%20%22Chips%22%20%3Cb%3ELive%3C%2Fb%3E"},
		{"html1", "youtube", "https://www.youtube.com/results?search_query=Fish+%26+%22Chips%22+%3Cb%3ELive%3C%2Fb%3E"},
	} {
		if code, link := open(c.id, c.site); code != http.StatusFound || link != c.want {
			t.Errorf("%s on %s: %d %s, want %s", c.id, c.site, code, link, c.want)
		}
	}
	// Found and missed songs are remembered.
	before := lookups.Load()
	open("track1", "youtube")
	open("html1", "spotify")
	if lookups.Load() != before {
		t.Error("songs are looked up again")
	}

	if code, _ := open("track1", "deezer"); code != http.StatusNotFound {
		t.Errorf("other site: %d", code)
	}
	if w := get(srv, "GET", "/id/track1/open/spotify?exp=1&sig=bad", ""); w.Code != http.StatusForbidden {
		t.Errorf("bad signature: %d", w.Code)
	}
}
