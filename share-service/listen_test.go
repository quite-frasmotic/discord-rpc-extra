package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func listenLink(user, action string, exp int64, extra string) string {
	e := strconv.FormatInt(exp, 10)
	if action != "" {
		action = "/" + action
	}
	return "/listen/" + user + action + "?exp=" + e + "&sig=" + listenSignature(testSecret, user, e) + extra
}

// Same value as TestListenSignatureKnownAnswer in the plugin: both sides must agree.
func TestListenSignatureKnownAnswer(t *testing.T) {
	if got, want := listenSignature("secret", "alice", "1700000000"), "299d36940a6860d0b00f7aa49e7937e0"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestListenAlong(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f, time.Second)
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

	if w := do(listenLink("alice", "", exp, ""), ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Song page") {
		t.Fatalf("page: %d", w.Code)
	}

	w := do(listenLink("alice", "state", exp, ""), "")
	body := w.Body.String()
	for _, want := range []string{`"id":"playing1"`, `"paused":false`, `"songPage":"../id/playing1?sig=` + signature(testSecret, "playing1")} {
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

	// Only what this user is playing is reachable.
	for _, target := range []string{
		listenLink("alice", "audio", exp, "&id=other"),
		listenLink("alice", "audio", exp, "&id=bobsong"),
		"/listen/alice/state?exp=" + strconv.FormatInt(exp, 10) + "&sig=" + signature(testSecret, "alice"),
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
}
