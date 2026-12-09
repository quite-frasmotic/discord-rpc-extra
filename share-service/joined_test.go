package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestListenNotices(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer hook.Close()
	// Notices are sent in the background: messages waits for the nth.
	messages := func(n int) []map[string]any {
		for range 100 {
			mu.Lock()
			have := len(got)
			mu.Unlock()
			if have >= n {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond) // and for any it should not have sent
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), got...)
	}
	last := func(n int) string {
		m := messages(n)
		if len(m) != n {
			t.Fatalf("%d notices, want %d: %v", len(m), n, m)
		}
		return m[n-1]["content"].(string)
	}

	srv, _ := setup(t, &fakeNavidrome{})
	now := time.Now()
	srv.now = func() time.Time { return now }
	exp := now.Add(time.Hour).Unix()
	send := func(user, what, method string, note any) int {
		body, _ := json.Marshal(note)
		req := httptest.NewRequest(method, listenLink(user, what, exp, ""), strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Code
	}
	const visitor = "0123456789abcdef0123456789abcdef"
	note := func(name, kind, text string) listenerNote { return listenerNote{visitor, name, kind, text} }
	state := func() bool {
		var res struct{ Notify bool }
		json.Unmarshal(get(srv, "GET", listenLink("alice", "state", exp, ""), "").Body.Bytes(), &res)
		return res.Notify
	}

	// Without a webhook, joining is fine and nothing is sent; the page is told.
	if code := send("alice", "joined", "POST", note("", "", "")); code != http.StatusNoContent || len(messages(0)) != 0 || state() {
		t.Fatalf("no webhook: %d", code)
	}

	srv.cfg.ListenWebhook = hook.URL
	srv.cfg.Mentions = map[string]string{"alice": "123456789012345678"}
	if !state() {
		t.Error("the page is not told about notices")
	}
	if code := send("alice", "joined", "POST", note("", "", "")); code != http.StatusNoContent {
		t.Fatalf("join: %d", code)
	}
	// The host is mentioned, and nobody else can be.
	m := messages(1)
	if len(m) != 1 || m[0]["content"] != "<@123456789012345678> 🎧 Someone joined your listen along: Ärtist - Song/One" {
		t.Fatalf("notice: %v", m)
	}
	if mentions, _ := json.Marshal(m[0]["allowed_mentions"]); string(mentions) != `{"parse":[],"users":["123456789012345678"]}` {
		t.Errorf("mentions allowed: %s", mentions)
	}

	// The same visitor is announced again after a minute, with the name they typed.
	send("alice", "joined", "POST", note("", "", ""))
	now = now.Add(joinedGap)
	send("alice", "joined", "POST", note("  Sam\n*the* <@1> ", "", ""))
	if got := last(2); got != `<@123456789012345678> 🎧 **Sam \*the\* \<@`+"​"+`1\>** joined your listen along: Ärtist - Song/One` {
		t.Errorf("named: %q", got)
	}

	// Without a mention, the host is named.
	send("bob", "joined", "POST", note("Sam", "", ""))
	if got := last(3); got != "🎧 **Sam** joined bob's listen along" {
		t.Errorf("unmentioned: %q", got)
	}

	// Reactions and messages; bob has no Discord ID, so nobody is mentioned.
	for i, c := range []struct{ user, kind, text, want string }{
		{"alice", "fire", "", "<@123456789012345678> 🔥 **Sam** thinks this is fire (Ärtist - Song/One)"},
		{"bob", "love", "", "❤️ **Sam** loves this"}, // bob is playing a song without tags
		{"bob", "what", "", "❓ **Sam** wants to know what this is"},
		{"bob", "skip", "", "⏭️ **Sam** would skip this"},
		{"bob", "say", " this one's " + strings.Repeat("great ", 20), "💬 **Sam**: this one's great great great great great great gre"}, // 50 characters
	} {
		now = now.Add(reactGap)
		if code := send(c.user, "react", "POST", note("Sam", c.kind, c.text)); code != http.StatusNoContent {
			t.Errorf("%s: %d", c.kind, code)
		}
		if got := last(4 + i); got != c.want {
			t.Errorf("%s: %q, want %q", c.kind, got, c.want)
		}
	}
	// Too soon after the last, or nothing to say, or something unknown.
	for _, c := range []struct {
		what, method string
		note         any
		want         int
	}{
		{"react", "POST", note("", "fire", ""), http.StatusTooManyRequests},
		{"react", "POST", note("", "say", "  "), http.StatusBadRequest},
		{"react", "POST", note("", "boo", ""), http.StatusBadRequest},
		{"joined", "POST", listenerNote{Visitor: "not hex"}, http.StatusBadRequest},
		{"joined", "POST", "not json", http.StatusBadRequest},
		{"react", "GET", note("", "fire", ""), http.StatusMethodNotAllowed},
	} {
		if code := send("bob", c.what, c.method, c.note); code != c.want {
			t.Errorf("%s %v: %d, want %d", c.what, c.note, code, c.want)
		}
	}
	if n := len(messages(8)); n != 8 {
		t.Errorf("%d notices, want 8", n)
	}

	// Other POSTs are still refused, and so are bad signatures.
	if w := get(srv, "POST", listenLink("alice", "state", exp, ""), ""); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST state: %d", w.Code)
	}
	bad := httptest.NewRequest("POST", strings.Replace(listenLink("alice", "react", exp, ""), "sig=", "sig=0", 1), strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	if srv.ServeHTTP(rec, bad); rec.Code != http.StatusForbidden {
		t.Errorf("bad signature: %d", rec.Code)
	}
}

func TestNoticeLimits(t *testing.T) {
	var n notices
	now := time.Now()
	if !n.allow("alice", "v1", time.Minute, now) || n.allow("alice", "v1", time.Minute, now.Add(59*time.Second)) {
		t.Error("a visitor is heard from again too soon")
	}
	if !n.allow("alice", "v1", time.Minute, now.Add(time.Minute)) || !n.allow("alice", "v2", time.Minute, now.Add(time.Minute)) ||
		!n.allow("bob", "v1", time.Minute, now.Add(time.Minute)) {
		t.Error("not heard from again, or visitors limit each other")
	}
	// Nothing limits a user's listeners together.
	for i := range 1000 {
		if !n.allow("carol", fmt.Sprint(i), time.Minute, now) {
			t.Fatalf("visitor %d refused", i)
		}
	}
}

func TestParseMentions(t *testing.T) {
	m, err := parseMentions(" kira = 123456789012345678 , bob=98765432109876543 ")
	if err != nil || len(m) != 2 || m["kira"] != "123456789012345678" || m["bob"] != "98765432109876543" {
		t.Errorf("got %v, %v", m, err)
	}
	if m, err := parseMentions(""); err != nil || len(m) != 0 {
		t.Errorf("empty: %v, %v", m, err)
	}
	for _, bad := range []string{"kira", "kira=@kira", "=123456789012345678"} {
		if _, err := parseMentions(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
