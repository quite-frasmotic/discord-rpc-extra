package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Same value as the plugin's test of nextSongURL: both sides must agree.
func TestNextSignatureKnownAnswer(t *testing.T) {
	if got, want := nextSignature("secret", "alice", "t2", "t3", "s44we8"), "1a4cb6fc76d77a5f"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func nextNotice(user, current, next string, exp int64) string {
	e := expiryParam(exp)
	q := url.Values{"current": {current}, "next": {next}, "exp": {e}, "sig": {nextSignature(testSecret, user, current, next, e)}}
	return "/listen/" + user + "/next?" + q.Encode()
}

func TestNextSong(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	exp := time.Now().Add(time.Minute).Unix()
	state := func() string { return get(srv, "GET", listenLink("alice", "state", exp+3600, ""), "").Body.String() }
	audio := func(id string) int {
		return get(srv, "GET", listenLink("alice", "audio", exp+3600, "&id="+id), "").Code
	}

	if audio("queued1") != http.StatusForbidden {
		t.Fatal("a song not queued streams")
	}
	for name, target := range map[string]string{
		"listen signature": listenLink("alice", "next", exp, "&current=playing1&next=queued1"),
		"other user":       strings.Replace(nextNotice("alice", "playing1", "queued1", exp), "/alice/", "/bob/", 1),
		"expired":          nextNotice("alice", "playing1", "queued1", time.Now().Add(-time.Minute).Unix()),
	} {
		if w := get(srv, "POST", target, ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", name, w.Code)
		}
	}
	if w := get(srv, "GET", nextNotice("alice", "playing1", "queued1", exp), ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}

	if w := get(srv, "POST", nextNotice("alice", "playing1", "queued1", exp), ""); w.Code != http.StatusNoContent {
		t.Fatalf("notice: %d %s", w.Code, w.Body)
	}
	if body := state(); !strings.Contains(body, `"next":{"id":"queued1","title":"Test Song"`) || !strings.Contains(body, `"songPage":"../id/queued1?exp=`) {
		t.Errorf("state lacks the next song: %s", body)
	}
	if code := audio("queued1"); code != 200 {
		t.Errorf("next song: %d", code)
	}
	if w := get(srv, "GET", listenLink("alice", "art", exp+3600, "&id=queued1"), ""); w.Code != 200 {
		t.Errorf("next song's art: %d", w.Code)
	}

	// Once the host plays something else, it no longer follows.
	srv.listen.mu.Lock()
	srv.listen.entries[2].ID = "playing2"
	srv.listen.mu.Unlock()
	if body := state(); !strings.Contains(body, `"next":null`) {
		t.Errorf("stale next song: %s", body)
	}
	if code := audio("queued1"); code != http.StatusForbidden {
		t.Errorf("stale next song streams: %d", code)
	}

	get(srv, "POST", nextNotice("alice", "playing2", "queued1", exp), "")
	get(srv, "POST", nextNotice("alice", "playing2", "", exp), "")
	if body := state(); !strings.Contains(body, `"next":null`) {
		t.Errorf("cleared next song: %s", body)
	}
}
