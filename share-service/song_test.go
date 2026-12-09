package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Same value as TestSongLinkKnownAnswer in the plugin: both sides must agree.
func TestSongSignatureKnownAnswer(t *testing.T) {
	if got, want := songSignature("secret", "abc123", "", "s44we8"), "04fae6daeee83e18"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if got, want := songSignature("secret", "abc123", "kira", "s44we8"), "04fae6daeee888a6"; got != want {
		t.Fatalf("shared by: got %s, want %s", got, want)
	}
	// The sharer is found among the users given; any sharer's link works.
	sig := songSignature("secret", "abc123", "kira", "s44we8")
	if got := songSharer("secret", "abc123", "s44we8", sig, []string{"alice", "kira"}); got != "kira" {
		t.Errorf("sharer: %q", got)
	}
	if got := songSharer("secret", "abc123", "s44we8", sig, []string{"alice"}); got != "" {
		t.Errorf("sharer not playing: %q", got)
	}
	if !songLinkValid("secret", "abc123", "s44we8", sig) || !songLinkValid("secret", "abc123", "s44we8", songSignature("secret", "abc123", "", "s44we8")) {
		t.Error("shared links do not work")
	}
}

func TestSongPage(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f)
	exp := time.Now().Add(time.Hour).Unix()
	query := strings.SplitN(srv.songQuery("track1", "", exp), "?", 2)[1]
	at := func(action string) string { return "/id/track1" + action + "?" + query }

	w := get(srv, "GET", at(""), "Mozilla/5.0")
	if body := w.Body.String(); w.Code != 200 || !strings.Contains(body, "made by morgan with love") || !strings.Contains(body, "const BAR = 58;") {
		t.Fatalf("page: %d", w.Code)
	}
	if w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("the page may leak its signed URL as a referrer")
	}

	w = get(srv, "GET", at("/song"), "")
	var info map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil || info["title"] != "Test Song" || info["suffix"] != "flac" || info["size"] != 10.0 || info["duration"] != 180.0 {
		t.Fatalf("details: %d %s", w.Code, w.Body)
	}
	if _, ok := info["coverArt"]; ok {
		t.Error("details include the cover art ID")
	}

	w = get(srv, "GET", at("/audio"), "")
	if w.Code != 200 || f.streamed().Get("format") != "raw" || f.streamed().Get("id") != "track1" {
		t.Errorf("audio: %d %v", w.Code, f.streamed())
	}
	get(srv, "GET", at("/audio")+"&mode=mp3&offset=42", "")
	if got := f.streamed(); got.Get("format") != "mp3" || got.Get("maxBitRate") != "320" || got.Get("timeOffset") != "42" {
		t.Errorf("transcode: %v", got)
	}
	if w := get(srv, "GET", at("/art"), ""); w.Code != 200 || w.Body.String() != "png" || f.coverArt != "cover-track1" {
		t.Errorf("art: %d %q %q", w.Code, w.Body, f.coverArt)
	}
	w = get(srv, "GET", at("/download"), "")
	if w.Code != 200 || w.Header().Get("Content-Disposition") != `attachment; filename="Test Artist - Test Song.flac"` {
		t.Errorf("download: %d %q", w.Code, w.Header().Get("Content-Disposition"))
	}
	if n := f.getSongs.Load(); n != 1 {
		t.Errorf("getSong called %d times, want 1 (details are reused)", n)
	}
	if w := get(srv, "GET", at("/nope"), ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown action: %d", w.Code)
	}
}

func TestSongLinksAreChecked(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	exp := time.Now().Add(time.Hour).Unix()
	e := expiryParam(exp)
	for _, target := range []string{
		"/id/track1",
		"/id/track1?exp=" + e,
		"/id/track1?exp=" + e + "&sig=" + songSignature(testSecret, "track2", "", e),
		"/id/track1?exp=" + e + "&sig=" + songSignature("wrong", "track1", "", e),
		"/id/track1?exp=" + e + "&sig=" + listenSignature(testSecret, "track1", e),
		"/id/track1?exp=" + e + "&sig=" + songSignature(testSecret, "track1", "", e)[:songAccessHex], // cut short
		"/id/track1?sig=" + signature(testSecret, "track1"),                                          // old-style links, without an expiry
		"/id/track1?exp=1700000000&sig=db833b475ea0871991f8089f460bd994",                             // and before 16-character signatures
	} {
		if w := get(srv, "GET", target, ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", target, w.Code)
		}
	}
	if w := get(srv, "GET", "/id/bad%20id?exp="+e, ""); w.Code != http.StatusNotFound {
		t.Errorf("bad id: %d", w.Code)
	}
	if w := get(srv, "GET", "/id/"+srv.songQuery("track1", "", time.Now().Add(-time.Minute).Unix()), ""); w.Code != http.StatusGone {
		t.Errorf("expired: %d", w.Code)
	}
}

func TestSongDetailsWhenNavidromeFails(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{failAll: true})
	query := strings.SplitN(srv.songQuery("track1", "", time.Now().Add(time.Hour).Unix()), "?", 2)[1]
	if w := get(srv, "GET", "/id/track1/song?"+query, ""); w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "down") {
		t.Errorf("got %d %q", w.Code, w.Body)
	}
}
