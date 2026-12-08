package main

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "secret"

// fakeNavidrome answers getSong and createShare, checking the token authentication.
type fakeNavidrome struct {
	t       *testing.T
	creates atomic.Int32
	mu      sync.Mutex
	expires []int64
	failAll bool
	delay   time.Duration
	stream  url.Values // parameters of the last stream request
}

func (f *fakeNavidrome) streamed() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stream
}

func (f *fakeNavidrome) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sum := md5.Sum([]byte("pw" + q.Get("s")))
	if q.Get("u") != "svc" || q.Get("t") != hex.EncodeToString(sum[:]) {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"message":"Wrong username or password"}}}`))
		return
	}
	time.Sleep(f.delay)
	switch {
	case f.failAll:
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"message":"sharing disabled"}}}`))
	case strings.HasSuffix(r.URL.Path, "/getNowPlaying"):
		w.Write([]byte(`{"subsonic-response":{"status":"ok","nowPlaying":{"entry":[` +
			`{"id":"bobsong","username":"bob","state":"playing"},` +
			`{"id":"paused1","username":"alice","state":"paused"},` +
			`{"id":"playing1","title":"Song/One","artist":"Ärtist","suffix":"flac","bitRate":900,"samplingRate":96000,"size":10,"username":"alice","state":"playing","positionMs":5000,"playbackRate":1,"coverArt":"c1"}]}}}`))
	case strings.HasSuffix(r.URL.Path, "/stream"):
		f.mu.Lock()
		f.stream = q
		f.mu.Unlock()
		w.Header().Set("Content-Type", "audio/flac")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("0123456789"))
	case strings.HasSuffix(r.URL.Path, "/getCoverArt"):
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("png"))
	case strings.HasSuffix(r.URL.Path, "/getSong"):
		w.Write([]byte(`{"subsonic-response":{"status":"ok","song":{"id":"` + q.Get("id") + `","title":"Test Song","artist":"Test Artist"}}}`))
	case strings.HasSuffix(r.URL.Path, "/createShare"):
		n := f.creates.Add(1)
		exp, _ := strconv.ParseInt(q.Get("expires"), 10, 64)
		f.mu.Lock()
		f.expires = append(f.expires, exp)
		f.mu.Unlock()
		if q.Get("description") != "Test Artist — Test Song" {
			f.t.Errorf("description = %q", q.Get("description"))
		}
		w.Write([]byte(`{"subsonic-response":{"status":"ok","shares":{"share":[{"id":"share` + strconv.Itoa(int(n)) + `"}]}}}`))
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T, f *fakeNavidrome, warm time.Duration) (*Server, *httptest.Server) {
	f.t = t
	nd := httptest.NewServer(f)
	t.Cleanup(nd.Close)
	srv := newServer(
		config{Secret: testSecret, PublicURL: "https://music.example.com", WarmWait: warm},
		&subsonicClient{BaseURL: nd.URL, User: "svc", Password: "pw"},
	)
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

func link(id string) string { return "/id/" + id + "?sig=" + signature(testSecret, id) }

// Same value as TestShareSignatureKnownAnswer in the plugin: both sides must agree.
func TestSignatureKnownAnswer(t *testing.T) {
	if got, want := signature("secret", "abc123"), "5ae5ac802a1a5c94fb683e1bfa121f9f"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestRedirectsToShareWithin24h(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, 2*time.Second)
	before := time.Now()
	w := get(srv, "GET", link("track1"), "Mozilla/5.0")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://music.example.com/share/share1" {
		t.Fatalf("got %d %q", w.Code, w.Header().Get("Location"))
	}
	exp := time.UnixMilli(f.expires[0])
	if d := exp.Sub(before); d < 24*time.Hour-time.Second || d > 24*time.Hour+5*time.Second {
		t.Fatalf("expiry is %v from now, want 24h", d)
	}
}

func TestBadOrMissingSignature(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, time.Second)
	for _, target := range []string{
		"/id/track1",
		"/id/track1?sig=",
		"/id/track1?sig=" + signature(testSecret, "other"),
		"/id/track1?sig=" + signature("wrong", "track1"),
	} {
		if w := get(srv, "GET", target, "Mozilla/5.0"); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", target, w.Code)
		}
	}
	if w := get(srv, "GET", "/id/bad%20id?sig=x", ""); w.Code != http.StatusNotFound {
		t.Errorf("bad id: got %d, want 404", w.Code)
	}
	if f.creates.Load() != 0 {
		t.Fatal("a share was created without a valid signature")
	}
}

func TestHeadAndBotsCreateNothing(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, time.Second)
	if w := get(srv, "HEAD", link("track1"), "Mozilla/5.0"); w.Code != http.StatusOK {
		t.Fatalf("HEAD: got %d", w.Code)
	}
	if w := get(srv, "GET", link("track1"), "Mozilla/5.0 (compatible; Discordbot/2.0)"); w.Code != http.StatusOK {
		t.Fatalf("bot: got %d", w.Code)
	}
	if f.creates.Load() != 0 {
		t.Fatal("share created for HEAD or bot")
	}
}

func TestReusesShare(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, 2*time.Second)
	for i := 0; i < 3; i++ {
		if w := get(srv, "GET", link("track1"), "Mozilla/5.0"); w.Header().Get("Location") != "https://music.example.com/share/share1" {
			t.Fatalf("click %d: %d %q", i, w.Code, w.Header().Get("Location"))
		}
	}
	if f.creates.Load() != 1 {
		t.Fatalf("creates = %d, want 1", f.creates.Load())
	}
	get(srv, "GET", link("track2"), "Mozilla/5.0")
	if f.creates.Load() != 2 {
		t.Fatalf("creates = %d, want 2 (different track)", f.creates.Load())
	}

	// With under an hour left, a click makes a fresh share.
	now := time.Now().Add(23*time.Hour + 30*time.Minute)
	srv.now = func() time.Time { return now }
	if w := get(srv, "GET", link("track1"), "Mozilla/5.0"); w.Header().Get("Location") != "https://music.example.com/share/share3" {
		t.Fatalf("expected a new share, got %d %q", w.Code, w.Header().Get("Location"))
	}
}

func TestStatusPageWhileSlowThenRedirect(t *testing.T) {
	f := &fakeNavidrome{delay: 150 * time.Millisecond}
	srv, _ := setup(t, f, 20*time.Millisecond)
	w := get(srv, "GET", link("track1"), "Mozilla/5.0")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `http-equiv="refresh"`) || !strings.Contains(w.Body.String(), "Creating a share") {
		t.Fatalf("expected status page, got %d\n%s", w.Code, w.Body)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		w = get(srv, "GET", link("track1"), "Mozilla/5.0")
		if w.Code == http.StatusFound {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://music.example.com/share/share1" {
		t.Fatalf("no redirect: %d %q", w.Code, w.Header().Get("Location"))
	}
	if f.creates.Load() != 1 {
		t.Fatalf("creates = %d, want 1", f.creates.Load())
	}
}

func TestFailureShowsErrorWithoutRefresh(t *testing.T) {
	f := &fakeNavidrome{failAll: true}
	srv, _ := setup(t, f, 2*time.Second)
	w := get(srv, "GET", link("track1"), "Mozilla/5.0")
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Failed:") || strings.Contains(body, "refresh") {
		t.Fatalf("got %d\n%s", w.Code, body)
	}
	if strings.Contains(body, "sharing disabled") {
		t.Fatal("internal Navidrome error leaked to the page")
	}
}

func TestWrongCredentialsFail(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, 2*time.Second)
	srv.navidrome.Password = "nope"
	if w := get(srv, "GET", link("track1"), "Mozilla/5.0"); !strings.Contains(w.Body.String(), "Failed:") {
		t.Fatalf("expected failure page, got %d\n%s", w.Code, w.Body)
	}
}

func TestConcurrentClicksCreateOneShare(t *testing.T) {
	f := &fakeNavidrome{delay: 50 * time.Millisecond}
	srv, _ := setup(t, f, 2*time.Second)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); get(srv, "GET", link("track1"), "Mozilla/5.0") }()
	}
	wg.Wait()
	if f.creates.Load() != 1 {
		t.Fatalf("creates = %d, want 1", f.creates.Load())
	}
}
