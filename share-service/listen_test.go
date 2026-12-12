package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func listenLink(user, action string, exp int64, extra string) string {
	e := expiryParam(exp)
	if action != "" {
		action = "/" + action
	}
	return "/listen/" + user + action + "?exp=" + e + "&sig=" + listenSignature(testSecret, user, e) + extra
}

// Same value as TestListenSignatureKnownAnswer in the plugin: both sides must agree.
func TestListenSignatureKnownAnswer(t *testing.T) {
	if got, want := listenSignature("secret", "alice", "s44we8"), "00e764f2138e621d"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestListenAlong(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f)
	exp := time.Now().Add(time.Hour).Unix()
	do := func(target, rng string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", target, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}

	if w := do(listenLink("alice", "", exp, ""), ""); w.Code != 200 || !strings.Contains(w.Body.String(), `<a id="site" target="_blank" rel="noopener">song page</a> / <a id="youtube"`) {
		t.Fatalf("page: %d", w.Code)
	}
	srv.listenHTML = newServer(config{SiteName: "<b>&co"}, nil).listenHTML
	if w := do(listenLink("alice", "", exp, ""), ""); !strings.Contains(w.Body.String(), ">&lt;b&gt;&amp;co</a>") {
		t.Error("SITE_NAME is not the link's name, escaped")
	}

	w := do(listenLink("alice", "state", exp, ""), "")
	body := w.Body.String()
	for _, want := range []string{`"id":"playing1"`, `"paused":false`, `"songPage":"../id/playing1?exp=`} {
		if !strings.Contains(body, want) {
			t.Errorf("state lacks %s: %s", want, body)
		}
	}
	if w := do(listenLink("carol", "state", exp, ""), ""); !strings.Contains(w.Body.String(), `"song":null`) {
		t.Errorf("idle user: %s", w.Body)
	}

	w = do(listenLink("alice", "audio", exp, "&id=playing1"), "bytes=2-5")
	if w.Code != http.StatusPartialContent || w.Body.String() != "2345" || w.Header().Get("Content-Range") != "bytes 2-5/10" {
		t.Fatalf("range: %d %q %q", w.Code, w.Body, w.Header().Get("Content-Range"))
	}
	if got := f.streamed(); got.Get("format") != "raw" || got.Get("maxBitRate") != "" {
		t.Errorf("original not requested: %v", got)
	}
	do(listenLink("alice", "audio", exp, "&id=playing1&mode=mp3&offset=42"), "")
	if got := f.streamed(); got.Get("format") != "mp3" || got.Get("maxBitRate") != "320" || got.Get("timeOffset") != "42" {
		t.Errorf("transcode: %v", got)
	}
	do(listenLink("alice", "audio", exp, "&id=playing1&mode=aac&offset=7"), "")
	if got := f.streamed(); got.Get("format") != "aac" || got.Get("maxBitRate") != "128" || got.Get("timeOffset") != "7" {
		t.Errorf("light transcode: %v", got)
	}
	do(listenLink("alice", "audio", exp, "&id=playing1&mode=wav"), "")
	if got := f.streamed(); got.Get("format") != "raw" {
		t.Errorf("unknown mode: %v", got)
	}

	// Only what this user is playing is reachable.
	for _, target := range []string{
		listenLink("alice", "audio", exp, "&id=other"),
		listenLink("alice", "audio", exp, "&id=bobsong"),
		"/listen/alice/state?exp=" + expiryParam(exp) + "&sig=" + signature(testSecret, "alice"),
		"/listen/bob/state?" + strings.SplitN(listenLink("alice", "", exp, ""), "?", 2)[1],
	} {
		if w := do(target, ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", target, w.Code)
		}
	}
	if w := do(listenLink("alice", "", time.Now().Add(-time.Minute).Unix(), ""), ""); w.Code != http.StatusGone {
		t.Errorf("expired: got %d", w.Code)
	}
	if w := do(listenLink("alice", "art", exp, "&id=playing1"), ""); w.Code != 200 || w.Body.String() != "png" {
		t.Errorf("art: %d %q", w.Code, w.Body)
	}
	if !strings.Contains(body, `"bitRate":900,"samplingRate":96000,"size":10`) {
		t.Errorf("state lacks quality: %s", body)
	}

	// Downloads: the original file under a readable name, for songs played in the last 24 hours.
	w = do(listenLink("alice", "download", exp, "&id=playing1"), "")
	if w.Code != 200 || w.Body.String() != "0123456789" || w.Header().Get("Content-Disposition") != `attachment; filename*=utf-8''%C3%84rtist%20-%20Song_One.flac` {
		t.Errorf("download: %d %q %q", w.Code, w.Body, w.Header().Get("Content-Disposition"))
	}
	if got := f.streamed(); got.Get("format") != "raw" {
		t.Errorf("download not original: %v", got)
	}
	if w := do(listenLink("alice", "download", exp, "&id=bobsong"), ""); w.Code != http.StatusForbidden {
		t.Errorf("other user's song: %d", w.Code)
	}
	later := time.Now().Add(2 * time.Hour)
	srv.now = func() time.Time { return later }
	srv.listen.entries[2].ID = "playing2" // alice moved on
	srv.listen.fetched = later
	exp = later.Add(time.Hour).Unix()
	if w := do(listenLink("alice", "download", exp, "&id=playing1"), ""); w.Code != 200 {
		t.Errorf("earlier song: %d", w.Code)
	}
	if w := do(listenLink("alice", "audio", exp, "&id=playing1"), ""); w.Code != http.StatusForbidden {
		t.Errorf("earlier song still streams: %d", w.Code)
	}
	later = later.Add(25 * time.Hour)
	srv.listen.fetched = later
	if w := do(listenLink("alice", "download", later.Add(time.Hour).Unix(), "&id=playing1"), ""); w.Code != http.StatusForbidden {
		t.Errorf("day-old song: %d", w.Code)
	}
}

func TestFonts(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	if w := get(srv, "GET", "/fonts/JetBrainsMono-ASCII.woff2", ""); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "wOF2") {
		t.Fatalf("visualiser font: %d", w.Code)
	}
	w := get(srv, "GET", "/fonts/Hactor-Regular.woff2", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "font/woff2" || !strings.HasPrefix(w.Body.String(), "wOF2") {
		t.Fatalf("font: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	for _, target := range []string{"/fonts/LICENSE-Hactor", "/fonts/../service.go", "/fonts/", "/fonts/nope.woff2"} {
		if w := get(srv, "GET", target, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", target, w.Code)
		}
	}
}
