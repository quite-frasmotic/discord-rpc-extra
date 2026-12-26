package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "secret"

// fakeNavidrome answers the Subsonic calls the service makes, checking the token authentication.
type fakeNavidrome struct {
	t        *testing.T
	mu       sync.Mutex
	failAll  bool
	stream   url.Values // parameters of the last stream request
	coverArt string     // id of the last getCoverArt request
	getSongs atomic.Int32
	userList atomic.Int32 // requests for Navidrome's own user list
	notAdmin bool         // the service account may not list users
	search   string       // songs search3 finds, as JSON
}

// serveNativeAPI answers Navidrome's own API (names.go), reporting whether the request was for it.
func (f *fakeNavidrome) serveNativeAPI(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/auth/login":
		var login struct{ Username, Password string }
		json.NewDecoder(r.Body).Decode(&login)
		if login.Username != "svc" || login.Password != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		w.Write([]byte(`{"token":"tok"}`))
	case "/api/user":
		f.userList.Add(1)
		if r.Header.Get("X-ND-Authorization") != "Bearer tok" || f.notAdmin {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		w.Write([]byte(`[{"userName":"alice","name":"Alice A"},{"userName":"bob","name":""}]`))
	default:
		return false
	}
	return true
}

func (f *fakeNavidrome) streamed() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stream
}

func (f *fakeNavidrome) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.serveNativeAPI(w, r) {
		return
	}
	q := r.URL.Query()
	sum := md5.Sum([]byte("pw" + q.Get("s")))
	if q.Get("u") != "svc" || q.Get("t") != hex.EncodeToString(sum[:]) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"message":"Wrong username or password"}}}`))
		return
	}
	switch {
	case f.failAll:
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"message":"Navidrome is down"}}}`))
	case strings.HasSuffix(r.URL.Path, "/search3"):
		w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"song":[` +
			f.search + `]}}}`))
	case strings.HasSuffix(r.URL.Path, "/ping"):
		w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	case strings.HasSuffix(r.URL.Path, "/getNowPlaying"):
		w.Write([]byte(`{"subsonic-response":{"status":"ok","nowPlaying":{"entry":[` +
			`{"id":"bobsong","username":"bob","state":"playing"},` +
			`{"id":"paused1","username":"alice","state":"paused"},` +
			`{"id":"playing1","title":"Song/One","artist":"Ärtist","suffix":"flac","bitRate":900,"samplingRate":96000,"size":10,"username":"alice","state":"playing","positionMs":5000,"playbackRate":1,"coverArt":"c1"}]}}}`))
	case strings.HasSuffix(r.URL.Path, "/getSong"):
		f.getSongs.Add(1)
		title, artist := "Test Song", "Test Artist"
		if q.Get("id") == "html1" { // tags that need escaping in HTML
			title, artist = "<b>Live</b>", `Fish & \"Chips\"`
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok","song":{"id":"` + q.Get("id") + `","title":"` + title + `","artist":"` + artist + `",` +
			`"album":"Test Album","coverArt":"cover-` + q.Get("id") + `","duration":180,"suffix":"flac","contentType":"audio/flac",` +
			`"bitRate":900,"samplingRate":96000,"size":10}}}`))
	case strings.HasSuffix(r.URL.Path, "/stream"):
		f.mu.Lock()
		f.stream = q
		f.mu.Unlock()
		w.Header().Set("Content-Type", "audio/flac")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("0123456789"))
	case strings.HasSuffix(r.URL.Path, "/getCoverArt"):
		f.mu.Lock()
		f.coverArt = q.Get("id")
		f.mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("png"))
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T, f *fakeNavidrome) (*Server, *httptest.Server) {
	f.t = t
	nd := httptest.NewServer(f)
	t.Cleanup(nd.Close)
	srv := newServer(config{Secret: testSecret}, &subsonicClient{BaseURL: nd.URL, User: "svc", Password: "pw"})
	return srv, nd
}

func get(srv *Server, method, target, ua string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w
}

// Same value as TestShareSignatureKnownAnswer in the plugin: both sides must agree.
func TestSignatureKnownAnswer(t *testing.T) {
	if got, want := signature("secret", "abc123"), "5ae5ac802a1a5c94"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestUnknownPathsAndMethods(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	if w := get(srv, "GET", "/nope", ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown path: %d", w.Code)
	}
	if w := get(srv, "POST", "/id/abc", ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	if w := get(srv, "GET", "/healthz", ""); w.Code != 200 {
		t.Errorf("healthz: %d", w.Code)
	}
}
