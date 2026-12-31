package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// webhookMessages starts a webhook that passes on what it is sent.
func webhookMessages(t *testing.T) (string, <-chan string) {
	sent := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct{ Content string }
		json.NewDecoder(r.Body).Decode(&m)
		sent <- m.Content
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(hook.Close)
	return hook.URL, sent
}

func TestPreviewReadyNotice(t *testing.T) {
	for _, tc := range []struct {
		name    string
		on, bad bool
		want    string
	}{
		{"ready", true, false, "<@123456789012345678> 🎬 The preview of Ärtist - Song/One is ready: https://share.example.com/id/playing1?"},
		{"failed", true, true, "<@123456789012345678> ⚠️ The video preview of Ärtist - Song/One could not be made, so its link shows a picture: <https://share.example.com/id/playing1?"},
		{"off", false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeFFmpeg(t, tc.bad, "mp3", false)
			srv, _ := setup(t, &fakeNavidrome{})
			hook, sent := webhookMessages(t)
			srv.cfg.ServiceURL, srv.cfg.EmbedMode, srv.cfg.APIKey = "https://share.example.com", "video", "key"
			srv.cfg.NotifyWebhook, srv.cfg.NotifyPreviewReady = hook, tc.on
			srv.cfg.Mentions = map[string]string{"alice": "123456789012345678"}
			srv.videos = newVideoMaker(srv, t.TempDir())

			call := apiCaller(t, srv)
			if code, _ := call("GET", "/api/song?user=alice", "", "", map[string]string{"Authorization": "Bearer key"}); code != 200 {
				t.Fatalf("song link: %d", code)
			}
			wait := 2 * time.Second
			if tc.want == "" {
				<-srv.videos.job("playing1", "test").done
				wait = 100 * time.Millisecond
			}
			select {
			case got := <-sent:
				if tc.want == "" || !strings.HasPrefix(got, tc.want) {
					t.Errorf("notice %q, want %q", got, tc.want)
				}
			case <-time.After(wait):
				if tc.want != "" {
					t.Error("no notice")
				}
			}
		})
	}
}
