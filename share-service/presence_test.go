package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeDiscordAPI answers headless session posts, numbering the sessions it gives out.
type fakeDiscordAPI struct {
	mu       sync.Mutex
	posts    []string // bodies posted to start or keep up a session
	deleted  []string // bodies posted to end one
	notReady int      // how many posts to answer 202 first
	auth     string   // the Authorization header of the last request
}

func (f *fakeDiscordAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body strings.Builder
	json.NewEncoder(&body).Encode(json.RawMessage(readAll(r)))
	f.auth = r.Header.Get("Authorization")
	switch r.URL.Path {
	case "/users/@me/headless-sessions/delete":
		f.deleted = append(f.deleted, strings.TrimSpace(body.String()))
		w.WriteHeader(http.StatusNoContent)
	case "/users/@me/headless-sessions":
		f.posts = append(f.posts, body.String())
		if f.notReady > 0 {
			f.notReady--
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Write([]byte(`{"token":"sess` + strconv.Itoa(len(f.posts)) + `"}`))
	default:
		http.NotFound(w, r)
	}
}

func readAll(r *http.Request) []byte {
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return []byte(b.String())
		}
	}
}

func (f *fakeDiscordAPI) snapshot() ([]string, []string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.posts...), append([]string(nil), f.deleted...), f.auth
}

func presenceServer(t *testing.T) (*Server, *fakeDiscordAPI) {
	srv := signinServer(t)
	discord := &fakeDiscordAPI{}
	api := httptest.NewServer(discord)
	t.Cleanup(api.Close)
	srv.discordAPIURL = api.URL
	srv.cfg.Presence = presenceSettings{PlayButton: true}
	srv.users.update("alice", func(r *userRecord) {
		r.Discord = discordTokens{RefreshToken: "old", AccessToken: "access", ExpiresAt: 1 << 40}
	})
	return srv, discord
}

func report(srv *Server, user, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, signedReport(user, body, srv.now()))
	return w
}

func signedReport(user, body string, at time.Time) *http.Request {
	sent := strconv.FormatInt(at.Unix(), 10)
	req := httptest.NewRequest("POST", presencePath+user, strings.NewReader(body))
	req.Header.Set(presenceTimeHeader, sent)
	req.Header.Set(presenceSigHeader, presenceSignature(testSecret, user, sent, []byte(body)))
	return req
}

const playingReport = `{"state":"playing","positionMs":30000,"playbackRate":1,"timestamp":1700000000,` +
	`"activityName":"my music","track":{"id":"track1","title":"Song","artist":"Artist",` +
	`"album":"Album","duration":200}}`

// Same value as TestPresenceSignatureKnownAnswer in the plugin: both sides must agree.
func TestPresenceSignatureKnownAnswer(t *testing.T) {
	got := presenceSignature("secret", "alice", "1700000000", []byte(`{"state":"stopped"}`))
	if want := "1f4e0536616814ea"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPlayingShowsTheTrack(t *testing.T) {
	srv, discord := presenceServer(t)
	srv.cfg.Presence.ListenButton = true
	if w := report(srv, "alice", playingReport); w.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	posts, _, auth := discord.snapshot()
	if len(posts) != 1 || auth != "Bearer access" {
		t.Fatalf("posts %v, auth %q", posts, auth)
	}
	for _, want := range []string{
		`"name":"my music"`, `"details":"Song"`, `"state":"Artist"`, `"application_id":"app"`,
		`"details_url":"` + testServiceURL + `/id/track1?exp=`,
		`"large_image":"` + testServiceURL + `/id/track1/art?exp=`,
		`"timestamps":{"start":1699999970000,"end":1700000170000}`,
		`{"label":"Play on Navidrome","url":"` + testServiceURL + `/id/track1?`,
		`{"label":"Listen along","url":"` + testServiceURL + `/listen/alice?`,
	} {
		if !strings.Contains(posts[0], want) {
			t.Errorf("activity lacks %s: %s", want, posts[0])
		}
	}
	if srv.activitySource("alice") != fromNavidrome {
		t.Errorf("activity not kept")
	}
}

func TestPausingEndsTheSession(t *testing.T) {
	srv, discord := presenceServer(t)
	report(srv, "alice", playingReport)
	if w := report(srv, "alice", `{"state":"paused"}`); w.Code != http.StatusNoContent {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if _, deleted, _ := discord.snapshot(); len(deleted) != 1 || deleted[0] != `{"token":"sess1"}` {
		t.Errorf("deleted %v", deleted)
	}
	if srv.activitySource("alice") != "" {
		t.Errorf("activity still kept")
	}
}

func TestReportsMustBeSigned(t *testing.T) {
	srv, discord := presenceServer(t)
	forged := signedReport("alice", playingReport, srv.now())
	forged.Header.Set(presenceSigHeader, "0000000000000000")
	otherUser := signedReport("bob", playingReport, srv.now())
	otherUser.URL.Path = presencePath + "alice"
	late := signedReport("alice", playingReport, srv.now().Add(-presenceMaxSkew-time.Minute))
	for name, req := range map[string]*http.Request{
		"forged": forged, "other user": otherUser, "late": late,
	} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
	if posts, _, _ := discord.snapshot(); len(posts) != 0 {
		t.Errorf("posted %v", posts)
	}
}

func TestReportsOfUsersNotSignedInAreLeft(t *testing.T) {
	srv, discord := presenceServer(t)
	if w := report(srv, "bob", playingReport); w.Code != http.StatusAccepted {
		t.Errorf("status %d", w.Code)
	}
	if posts, _, _ := discord.snapshot(); len(posts) != 0 {
		t.Errorf("posted %v", posts)
	}
}

func TestAccessTokensAreRenewed(t *testing.T) {
	srv, discord := presenceServer(t)
	srv.users.update("alice", func(r *userRecord) { r.Discord.ExpiresAt = srv.now().Unix() })
	report(srv, "alice", playingReport)
	if _, _, auth := discord.snapshot(); auth != "Bearer renewed" {
		t.Errorf("auth %q", auth)
	}
	if record, _ := srv.users.get("alice"); record.Discord.RefreshToken != "new" {
		t.Errorf("renewed tokens not kept: %+v", record.Discord)
	}
}

func TestRevokedSignInsAskToSignInAgain(t *testing.T) {
	srv, _ := presenceServer(t)
	srv.users.update("alice", func(r *userRecord) {
		r.Discord = discordTokens{RefreshToken: "revoked", ExpiresAt: srv.now().Unix()}
	})
	if w := report(srv, "alice", playingReport); w.Code != http.StatusConflict {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
}

func TestSessionsAreKeptUp(t *testing.T) {
	srv, discord := presenceServer(t)
	srv.keepAliveDelay = 20 * time.Millisecond
	srv.now = func() time.Time { return time.Unix(1700000010, 0) } // the track plays on
	report(srv, "alice", playingReport)
	posts := waitForPosts(t, discord, 2)
	if !strings.Contains(posts[1], `"token":"sess1"`) {
		t.Errorf("kept up without the session token: %s", posts[1])
	}
}

func TestDiscordNotReadyIsTriedAgain(t *testing.T) {
	srv, discord := presenceServer(t)
	srv.notReadyDelay = 20 * time.Millisecond
	srv.now = func() time.Time { return time.Unix(1700000010, 0) }
	discord.notReady = 1
	if w := report(srv, "alice", playingReport); w.Code != http.StatusNoContent {
		t.Fatalf("status %d", w.Code)
	}
	waitForPosts(t, discord, 2)
}

func TestNavidromeLeavesOtherActivitiesUp(t *testing.T) {
	srv, discord := presenceServer(t)
	srv.showActivity("alice", activity{Name: "elsewhere"}, fromLastFM)
	report(srv, "alice", `{"state":"stopped"}`)
	if _, deleted, _ := discord.snapshot(); len(deleted) != 0 {
		t.Errorf("deleted %v", deleted)
	}
}

func waitForPosts(t *testing.T, discord *fakeDiscordAPI, n int) []string {
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if posts, _, _ := discord.snapshot(); len(posts) >= n {
			return posts
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("fewer than %d posts", n)
	return nil
}
