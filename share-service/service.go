package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	shareTTL     = 24 * time.Hour // every share expires after 24 hours
	reuseMinLife = time.Hour      // an existing share is reused while it has at least this left
	retryAfter   = 10 * time.Second
	sigHexLen    = 32 // must match the plugin's sigHexLen
)

var trackIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// botRE matches link unfurlers; they must never trigger share creation.
var botRE = regexp.MustCompile(`(?i)discordbot|twitterbot|slackbot|telegrambot|whatsapp|facebookexternalhit|mastodon|bluesky|linkedinbot|embedly|iframely|redditbot|matrix|synapse`)

// signature returns the signature the plugin puts in links for a track ID.
func signature(secret, trackID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(trackID))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

type config struct {
	Secret     string
	PublicURL  string // Navidrome's public URL; share links are PublicURL + "/share/<id>"
	WarmWait   time.Duration
	APIKey     string // enables the HTTP API (api.go) when set
	ServiceURL string // this service's public URL, for links the API hands out; optional
}

// job is the share for one track. Fields other than done are guarded by Server.mu.
type job struct {
	id      string
	title   string // "Artist — Title", once known
	state   string // stateWorking, stateDone, stateFailed
	shareID string
	url     string
	expires time.Time
	err     string
	updated time.Time
	done    chan struct{} // closed when the job leaves stateWorking
}

const (
	stateWorking = "working"
	stateDone    = "done"
	stateFailed  = "failed"
)

// Server creates Navidrome shares on demand and redirects to them.
type Server struct {
	cfg       config
	navidrome *subsonicClient
	now       func() time.Time

	mu   sync.Mutex
	jobs map[string]*job

	listen listenState
}

func newServer(cfg config, nd *subsonicClient) *Server {
	return &Server{cfg: cfg, navidrome: nd, now: time.Now, jobs: map[string]*job{}}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.EscapedPath()
	switch {
	case p == "/healthz":
		text(w, http.StatusOK, "ok")
	case strings.HasPrefix(p, "/api/"):
		s.handleAPI(w, r)
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		text(w, http.StatusMethodNotAllowed, "Method not allowed")
	case strings.HasPrefix(p, "/id/"):
		s.handleTrack(w, r, strings.TrimPrefix(p, "/id/"))
	case strings.HasPrefix(p, "/fonts/"):
		serveFont(w, r, strings.TrimPrefix(p, "/fonts/"))
	case strings.HasPrefix(p, "/listen/"):
		s.handleListen(w, r, strings.TrimPrefix(p, "/listen/"))
	default:
		text(w, http.StatusNotFound, "Not found")
	}
}

func (s *Server) handleTrack(w http.ResponseWriter, r *http.Request, id string) {
	if !trackIDRE.MatchString(id) {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	sig := r.URL.Query().Get("sig")
	if !hmac.Equal([]byte(sig), []byte(signature(s.cfg.Secret, id))) {
		log.Printf("[%s] bad signature (ua=%q)", id, shortUA(r))
		text(w, http.StatusForbidden, "Invalid link")
		return
	}
	// Only a person opening the link creates a share, not HEAD requests or unfurlers.
	if r.Method == http.MethodHead || botRE.MatchString(r.UserAgent()) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		return
	}

	j := s.ensure(id)
	// Usually the share is ready within milliseconds: redirect without showing a page.
	select {
	case <-j.done:
	case <-time.After(s.cfg.WarmWait):
	}
	v := s.snapshot(j)
	if v.state == stateDone {
		w.Header().Set("Location", v.url)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, statusPage(v))
}

// ensure returns the job for a track, starting one unless a usable one exists: a running job, a
// share with enough life left, or a recent failure (retried after retryAfter).
func (s *Server) ensure(id string) *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, j := range s.jobs { // drop what can no longer be reused
		if j.state != stateWorking && now.Sub(j.updated) > retryAfter && (j.state == stateFailed || j.expires.Sub(now) < reuseMinLife) {
			delete(s.jobs, k)
		}
	}
	if j, ok := s.jobs[id]; ok {
		return j
	}
	j := &job{id: id, state: stateWorking, updated: now, done: make(chan struct{})}
	s.jobs[id] = j
	go s.run(j)
	return j
}

type view struct {
	title, state, url, err string
}

func (s *Server) snapshot(j *job) view {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view{j.title, j.state, j.url, j.err}
}

func (s *Server) finish(j *job, f func(*job)) {
	s.mu.Lock()
	f(j)
	j.updated = s.now()
	s.mu.Unlock()
}

// run looks the song up and creates its share.
func (s *Server) run(j *job) {
	defer close(j.done)
	ctx := context.Background()

	var song struct {
		Song struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
		} `json:"song"`
	}
	if err := s.navidrome.call(ctx, "getSong", url.Values{"id": {j.id}}, &song); err != nil {
		log.Printf("[%s] %v", j.id, err)
		s.finish(j, func(j *job) { j.state, j.err = stateFailed, "Could not find this song in Navidrome" })
		return
	}
	title := strings.TrimSpace(song.Song.Artist + " — " + song.Song.Title)
	s.finish(j, func(j *job) { j.title = title })

	expires := s.now().Add(shareTTL)
	var res struct {
		Shares struct {
			Share []struct {
				ID string `json:"id"`
			} `json:"share"`
		} `json:"shares"`
	}
	err := s.navidrome.call(ctx, "createShare", url.Values{
		"id":          {j.id},
		"description": {title},
		"expires":     {strconv.FormatInt(expires.UnixMilli(), 10)}, // Subsonic: ms since epoch
	}, &res)
	if err == nil && (len(res.Shares.Share) == 0 || res.Shares.Share[0].ID == "") {
		err = fmt.Errorf("createShare: no share returned")
	}
	if err != nil {
		log.Printf("[%s] %v", j.id, err)
		s.finish(j, func(j *job) {
			j.state, j.err = stateFailed, "Navidrome could not create the share (is sharing enabled?)"
		})
		return
	}
	shareID := res.Shares.Share[0].ID
	log.Printf("[%s] created share %s, expires %s", j.id, shareID, expires.UTC().Format(time.RFC3339))
	s.finish(j, func(j *job) {
		j.state, j.err, j.shareID, j.expires = stateDone, "", shareID, expires
		j.url = s.cfg.PublicURL + "/share/" + shareID
	})
}

func text(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintln(w, body)
}

func shortUA(r *http.Request) string {
	ua := []rune(r.UserAgent())
	if len(ua) > 40 {
		ua = ua[:40]
	}
	return string(ua)
}
