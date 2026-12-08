package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// apiCaller returns a function that sends an API request to srv and decodes the JSON answer.
func apiCaller(t *testing.T, srv *Server) func(method, target, body, contentType string, header map[string]string) (int, map[string]any) {
	return func(method, target, body, contentType string, header map[string]string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range header {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		var res map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("%s %s: not JSON: %s", method, target, w.Body)
		}
		return w.Code, res
	}
}

func TestSongLinkAPI(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f)
	srv.cfg.APIKey = "key"
	srv.cfg.ServiceURL = "https://share.example.com"
	call := apiCaller(t, srv)
	bearer := map[string]string{"Authorization": "Bearer key"}

	if code, _ := call("GET", "/api/song?user=alice", "", "", nil); code != http.StatusUnauthorized {
		t.Errorf("without the key: got %d, want 401", code)
	}

	// alice is playing playing1: the link opens its song page.
	code, res := call("GET", "/api/song?user=alice", "", "", bearer)
	link, _ := res["url"].(string)
	if code != 200 || res["ok"] != true || !strings.HasPrefix(link, "https://share.example.com/id/playing1?exp=") {
		t.Fatalf("song link: %d %v", code, res)
	}
	if want := "🎵 Ärtist — Song/One: " + link; res["message"] != want {
		t.Errorf("message = %q, want %q", res["message"], want)
	}
	if playing, _ := res["playing"].(map[string]any); playing["title"] != "Song/One" || playing["artist"] != "Ärtist" {
		t.Errorf("playing = %v", res["playing"])
	}
	if expires, err := time.Parse(time.RFC3339, res["expires"].(string)); err != nil || time.Until(expires) < 23*time.Hour {
		t.Errorf("expires = %v", res["expires"])
	}
	u, _ := url.Parse(link)
	if w := get(srv, "GET", u.RequestURI(), "Mozilla/5.0"); w.Code != 200 || !strings.Contains(w.Body.String(), "<title>Song</title>") {
		t.Errorf("the link does not open the song page: %d", w.Code)
	}

	// The user can come in the body too; nobody playing has no song to link to.
	if code, res := call("POST", "/api/song", `{"user": "carol"}`, "application/json", bearer); code != http.StatusNotFound || res["ok"] != false || res["message"] != "carol is not playing anything" {
		t.Errorf("nobody playing: %d %v", code, res)
	}
	if code, _ := call("POST", "/api/song", "", "text/plain", bearer); code != http.StatusBadRequest {
		t.Errorf("no user: got %d", code)
	}

	f.failAll = true
	srv.listen.fetched = time.Time{} // forget the cached answer
	if code, res := call("GET", "/api/song?user=alice", "", "", bearer); code != http.StatusBadGateway || res["ok"] != false {
		t.Errorf("Navidrome down: %d %v", code, res)
	}
}

func TestListenLinkAPI(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	call := apiCaller(t, srv)
	bearer := map[string]string{"Authorization": "Bearer key"}

	if code, res := call("GET", "/api/listen?user=alice", "", "", bearer); code != http.StatusNotFound || res["ok"] != false {
		t.Fatalf("API without a key: %d %v", code, res)
	}
	srv.cfg.APIKey = "key"
	srv.cfg.ServiceURL = "https://share.example.com"
	for _, header := range []map[string]string{nil, {"Authorization": "Bearer nope"}, {"X-API-Key": "nope"}} {
		if code, _ := call("GET", "/api/listen?user=alice", "", "", header); code != http.StatusUnauthorized {
			t.Errorf("%v: got %d, want 401", header, code)
		}
	}

	// alice is playing, so the message names the song; the link opens her page.
	code, res := call("GET", "/api/listen?user=alice", "", "", bearer)
	link, _ := res["url"].(string)
	if code != 200 || !strings.HasPrefix(link, "https://share.example.com/listen/alice?exp=") {
		t.Fatalf("listen link: %d %v", code, res)
	}
	if want := "🎧 Listen along to Ärtist — Song/One: " + link; res["message"] != want {
		t.Errorf("message = %q, want %q", res["message"], want)
	}
	if expires, err := time.Parse(time.RFC3339, res["expires"].(string)); err != nil || time.Until(expires) < 23*time.Hour {
		t.Errorf("expires = %v", res["expires"])
	}
	u, _ := url.Parse(link)
	if w := get(srv, "GET", u.RequestURI(), "Mozilla/5.0"); w.Code != 200 || !strings.Contains(w.Body.String(), "listen") {
		t.Errorf("the link does not open the page: %d", w.Code)
	}

	// The user can come as JSON, a form or plain text; nobody playing gives a plain message.
	for _, body := range []struct{ body, contentType string }{
		{`{"user": "carol"}`, "application/json"},
		{"user=carol", "application/x-www-form-urlencoded"},
		{"carol\n", "text/plain"},
		{"carol", "application/x-www-form-urlencoded"},
	} {
		code, res := call("POST", "/api/listen", body.body, body.contentType, map[string]string{"X-API-Key": "key"})
		if code != 200 || res["playing"] != nil || res["message"] != "🎧 Listen along: "+res["url"].(string) || !strings.Contains(res["url"].(string), "/listen/carol?") {
			t.Errorf("%q: %d %v", body.body, code, res)
		}
	}

	// Names are escaped in the link, and the link still works.
	_, res = call("GET", "/api/listen?user="+url.QueryEscape("a b/c"), "", "", bearer)
	u, _ = url.Parse(res["url"].(string))
	if !strings.HasPrefix(u.RequestURI(), "/listen/a%20b%2Fc?") {
		t.Errorf("escaped link: %v", res["url"])
	}
	if w := get(srv, "GET", u.RequestURI(), "Mozilla/5.0"); w.Code != 200 {
		t.Errorf("escaped link does not open: %d", w.Code)
	}

	if code, _ := call("POST", "/api/listen", "", "text/plain", bearer); code != http.StatusBadRequest {
		t.Errorf("no user: got %d", code)
	}
	if code, _ := call("POST", "/api/listen", strings.Repeat("x", maxAPIBody+1), "text/plain", bearer); code != http.StatusRequestEntityTooLarge {
		t.Errorf("big body: got %d", code)
	}
	if code, _ := call("DELETE", "/api/listen?user=alice", "", "", bearer); code != http.StatusNotFound {
		t.Errorf("DELETE: got %d", code)
	}

	// Without SERVICE_URL, the address comes from the request (behind a proxy, its headers).
	srv.cfg.ServiceURL = ""
	_, res = call("GET", "/api/listen?user=alice", "", "", map[string]string{"Authorization": "Bearer key", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "frasmotic.io"})
	if !strings.HasPrefix(res["url"].(string), "https://frasmotic.io/listen/alice?") {
		t.Errorf("derived URL: %v", res["url"])
	}
}
