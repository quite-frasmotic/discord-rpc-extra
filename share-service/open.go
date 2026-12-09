package main

// "Open in...": the pages' links to a song on YouTube or Spotify.
//
//	/id/<track>/open/spotify?exp=&sig=   to the song on Spotify
//	/id/<track>/open/youtube?exp=&sig=   to the song on YouTube
//
// Spotify's track comes from ListenBrainz, by the song's MusicBrainz ID or else its tags, as the
// plugin finds it (spotify.go). YouTube's comes from song.link, which knows the Spotify track's
// counterparts. When either cannot be found, the link searches that site for the artist and title.
// Links are looked up when clicked, and remembered.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	listenBrainzURL = "https://labs.api.listenbrainz.org" // tests point these elsewhere
	songLinkURL     = "https://api.song.link/v1-alpha.1/links"
)

const (
	openFoundTTL  = 30 * 24 * time.Hour // as the plugin remembers Spotify tracks
	openMissedTTL = 4 * time.Hour       // a song not found is looked up again after this
	openTimeout   = 5 * time.Second     // for each lookup
)

var spotifyIDRE = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

// openLinks remembers where songs are on the sites, by song ID and site.
type openLinks struct {
	mu    sync.Mutex
	links map[string]openLink
}

type openLink struct {
	url     string // "" when the song was not found
	expires time.Time
}

func (o *openLinks) get(key string) (string, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	l, ok := o.links[key]
	if !ok || time.Now().After(l.expires) {
		return "", false
	}
	return l.url, true
}

func (o *openLinks) put(key, link string) {
	ttl := openFoundTTL
	if link == "" {
		ttl = openMissedTTL
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.links == nil {
		o.links = map[string]openLink{}
	}
	o.links[key] = openLink{link, time.Now().Add(ttl)}
}

// serveOpen sends the visitor to the song on site.
func (s *Server) serveOpen(w http.ResponseWriter, r *http.Request, info songInfo, site string) {
	var link string
	switch site {
	case "spotify":
		if id := s.spotifyID(r.Context(), info); id != "" {
			link = "https://open.spotify.com/track/" + id
		} else {
			link = "https://open.spotify.com/search/" + url.PathEscape(joinNonEmpty(" ", info.Artist, info.Title))
		}
	case "youtube":
		if link = s.youtubeLink(r.Context(), info); link == "" {
			link = "https://www.youtube.com/results?search_query=" + url.QueryEscape(joinNonEmpty(" ", info.Artist, info.Title))
		}
	default:
		text(w, http.StatusNotFound, "Not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, link, http.StatusFound)
}

// spotifyID finds the song's Spotify track ID, or "".
func (s *Server) spotifyID(ctx context.Context, info songInfo) string {
	key := info.ID + "/spotify"
	if id, ok := s.open.get(key); ok {
		return id
	}
	var id string
	var err error
	if info.MBID != "" {
		id, err = listenBrainzSpotify(ctx, "spotify-id-from-mbid", map[string]string{"recording_mbid": info.MBID})
	}
	if id == "" && err == nil {
		id, err = listenBrainzSpotify(ctx, "spotify-id-from-metadata",
			map[string]string{"artist_name": info.Artist, "track_name": info.Title, "release_name": info.Album})
	}
	if err != nil {
		log.Printf("[%s] spotify: %v", info.ID, err)
		return "" // not remembered, so it is tried again
	}
	s.open.put(key, id)
	return id
}

// listenBrainzSpotify asks one of ListenBrainz Labs' Spotify endpoints for a track ID.
func listenBrainzSpotify(ctx context.Context, endpoint string, query map[string]string) (string, error) {
	body, _ := json.Marshal([]map[string]string{query})
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", listenBrainzURL+"/"+endpoint+"/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var results []struct {
		IDs []string `json:"spotify_track_ids"`
	}
	if err := fetchJSON(req, &results); err != nil {
		return "", err
	}
	for _, r := range results {
		for _, id := range r.IDs {
			if spotifyIDRE.MatchString(id) {
				return id, nil
			}
		}
	}
	return "", nil
}

// youtubeLink finds the song on YouTube through its Spotify track, or "".
func (s *Server) youtubeLink(ctx context.Context, info songInfo) string {
	key := info.ID + "/youtube"
	if link, ok := s.open.get(key); ok {
		return link
	}
	id := s.spotifyID(ctx, info)
	if id == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET",
		songLinkURL+"?"+url.Values{"url": {"https://open.spotify.com/track/" + id}}.Encode(), nil)
	if err != nil {
		return ""
	}
	var res struct {
		Links map[string]struct {
			URL string `json:"url"`
		} `json:"linksByPlatform"`
	}
	if err := fetchJSON(req, &res); err != nil {
		log.Printf("[%s] youtube: %v", info.ID, err)
		return ""
	}
	link := res.Links["youtube"].URL
	if !strings.HasPrefix(link, "https://") {
		link = ""
	}
	s.open.put(key, link)
	return link
}

// fetchJSON sends req and decodes its JSON answer into out. A 404 leaves out as it is.
func fetchJSON(req *http.Request, out any) error {
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", req.URL.Host, res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
