package main

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDisplayNames(t *testing.T) {
	f := &fakeNavidrome{}
	srv, _ := setup(t, f)
	now := time.Now()
	srv.now = func() time.Time { return now }
	ctx := context.Background()

	if got := srv.displayName(ctx, "alice"); got != "alice" || f.userList.Load() != 0 {
		t.Errorf("off: %q, %d user lists", got, f.userList.Load())
	}

	srv.cfg.DisplayNames = true
	for user, want := range map[string]string{"alice": "Alice A", "bob": "bob", "carol": "carol"} {
		if got := srv.displayName(ctx, user); got != want {
			t.Errorf("%s: got %q, want %q", user, got, want)
		}
	}
	if n := f.userList.Load(); n != 1 {
		t.Errorf("user list fetched %d times, want 1", n)
	}

	// A failed fetch keeps the names known before.
	f.notAdmin = true
	now = now.Add(namesTTL)
	if got := srv.displayName(ctx, "alice"); got != "Alice A" || f.userList.Load() != 2 {
		t.Errorf("after a failed fetch: %q, %d user lists", got, f.userList.Load())
	}
}

func TestDisplayNamesNotAdmin(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{notAdmin: true})
	srv.cfg.DisplayNames = true
	if got := srv.displayName(context.Background(), "alice"); got != "alice" {
		t.Errorf("got %q, want the username", got)
	}
}

func TestDisplayNamesInPreviews(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	srv.cfg.DisplayNames = true
	exp := time.Now().Add(time.Hour).Unix()
	page := get(srv, "GET", listenLink("alice", "", exp, ""), "Discordbot/2.0").Body.String()
	if want := `og:title" content="Alice A has invited you`; !strings.Contains(page, want) {
		t.Errorf("listen page: no %s", want)
	}
	q, _ := url.ParseQuery(strings.SplitN(srv.songQuery("track1", "alice", exp), "?", 2)[1])
	if got := srv.sharedLine(context.Background(), "track1", q.Get("exp"), q.Get("sig")); !strings.HasPrefix(got, "Alice A has shared") {
		t.Errorf("shared line: %q", got)
	}
	if got := srv.whoseListenAlong(context.Background(), "alice"); got != "Alice A's listen along" {
		t.Errorf("notice: %q", got)
	}
}
