package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const songURL = "https://www.last.fm/music/Artist/_/Song"

var song = lastfmTrack{Title: "Song", Artist: "Artist", Album: "Album", URL: songURL}

// fakeLastfm answers user.getRecentTracks with recent, and says every track lasts duration.
type fakeLastfm struct {
	mu       sync.Mutex
	recent   string
	duration time.Duration
}

func (f *fakeLastfm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Query().Get("api_key") != "key" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch r.URL.Query().Get("method") {
	case "user.getrecenttracks":
		w.Write([]byte(f.recent))
	case "track.getInfo":
		fmt.Fprintf(w, `{"track":{"duration":"%d"}}`, f.duration.Milliseconds())
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeLastfm) plays(tracks ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recent = `{"recenttracks":{"track":[` + strings.Join(tracks, ",") + `]}}`
}

const playingNow = `{"name":"Song","artist":{"#text":"Artist"},"album":{"#text":"Album"},` +
	`"url":"` + songURL + `","image":[{"#text":"small.jpg"},{"#text":"big.jpg"}],` +
	`"@attr":{"nowplaying":"true"}}`

func scrobbled(title string, at time.Time) string {
	return fmt.Sprintf(`{"name":%q,"artist":{"#text":"Artist"},"date":{"uts":"%d"}}`,
		title, at.Unix())
}

func lastfmServer(t *testing.T, nd *fakeNavidrome) (*Server, *fakeDiscordAPI, *fakeLastfm) {
	srv, discord := presenceServer(t)
	nd.t = t
	ndServer := httptest.NewServer(nd)
	t.Cleanup(ndServer.Close)
	srv.navidrome = &subsonicClient{BaseURL: ndServer.URL, User: "svc", Password: "pw"}
	lastfm := &fakeLastfm{duration: 200 * time.Second}
	api := httptest.NewServer(lastfm)
	t.Cleanup(api.Close)
	srv.lastfmAPIURL = api.URL
	srv.cfg.LastFM = lastfmSettings{APIKey: "key"}
	srv.users.update("alice", func(r *userRecord) { r.LastFM = "lfmalice" })
	return srv, discord, lastfm
}

func TestRecentTracks(t *testing.T) {
	srv, _, lastfm := lastfmServer(t, &fakeNavidrome{})
	lastfm.plays(playingNow, scrobbled("Before", time.Unix(1700000000, 0)))
	tracks, err := srv.recentTracks(context.Background(), "lfmalice")
	if err != nil {
		t.Fatal(err)
	}
	want := []lastfmTrack{
		{Title: "Song", Artist: "Artist", Album: "Album", URL: songURL, Image: "big.jpg",
			NowPlaying: true},
		{Title: "Before", Artist: "Artist", PlayedAt: 1700000000000},
	}
	if fmt.Sprint(tracks) != fmt.Sprint(want) {
		t.Errorf("got %+v", tracks)
	}
	lastfm.mu.Lock()
	lastfm.recent = `{"recenttracks":{"track":` + scrobbled("Only", time.Unix(1, 0)) + `}}`
	lastfm.mu.Unlock()
	if tracks, _ := srv.recentTracks(context.Background(), "lfmalice"); len(tracks) != 1 {
		t.Errorf("a single track: %+v", tracks)
	}
	if largestImage([]lastfmText{{Text: "https://x/" + lastfmNoArtworkTag + ".png"}}) != "" {
		t.Errorf("placeholder artwork kept")
	}
}

func TestBestMatch(t *testing.T) {
	track := lastfmTrack{Title: "Song (Live)", Artist: "The Artist", Album: "Album", MBID: "mb1"}
	cases := map[string]struct {
		songs []librarySong
		want  string
	}{
		"MusicBrainz ID first": {[]librarySong{
			{ID: "a", Title: "Song (Live)", Artist: "The Artist", Album: "Album"},
			{ID: "b", Title: "Other", MBID: "mb1"}}, "b"},
		"however written": {[]librarySong{{ID: "a", Title: "song live", Artist: "the artist!"}}, "a"},
		"same album first": {[]librarySong{
			{ID: "a", Title: "Song (Live)", Artist: "The Artist", Album: "Best of"},
			{ID: "b", Title: "Song (Live)", Artist: "The Artist", Album: "album"}}, "b"},
		"not another song": {[]librarySong{{ID: "a", Title: "Song", Artist: "The Artist"}}, ""},
	}
	for name, c := range cases {
		if found, _ := bestMatch(c.songs, track); found.ID != c.want {
			t.Errorf("%s: found %q", name, found.ID)
		}
	}
}

func TestEstimateStart(t *testing.T) {
	srv, _, _ := lastfmServer(t, &fakeNavidrome{})
	seenAt := int64(1_700_000_000_000)
	st := lastfmState{TrackKey: song.key(), SeenAfter: seenAt - 10_000, SeenAt: seenAt}
	own := song
	own.PlayedAt = seenAt - 6_000
	cases := map[string]struct {
		last  lastfmTrack
		start int64
		exact bool
	}{
		"as the play before ended": {
			lastfmTrack{Title: "Before", Artist: "Artist", PlayedAt: seenAt - 204_000},
			seenAt - 4_000, true},
		"from its own scrobble": {own, seenAt - 6_000, true},
		"between checks after a break": {
			lastfmTrack{Title: "Before", Artist: "Artist", PlayedAt: seenAt - 3_600_000},
			seenAt - 5_000, false},
	}
	for name, c := range cases {
		start, exact := srv.estimateStart(context.Background(), st, c.last)
		if start != c.start || exact != c.exact {
			t.Errorf("%s: %d, %v", name, start, exact)
		}
	}
}

func TestLastfmPlayIsShown(t *testing.T) {
	srv, discord, lastfm := lastfmServer(t, &fakeNavidrome{})
	now := srv.now()
	lastfm.plays(playingNow, scrobbled("Before", now.Add(-205*time.Second)))
	if err := srv.checkLastfmUser(context.Background(), "alice", "lfmalice"); err != nil {
		t.Fatal(err)
	}
	posts, _, _ := discord.snapshot()
	if len(posts) != 1 {
		t.Fatalf("posts %v", posts)
	}
	for _, want := range []string{
		`"name":"music on last.fm"`, `"details_url":"` + songURL + `"`,
		`"state_url":"https://www.last.fm/music/Artist"`, `"large_image":"big.jpg"`,
	} {
		if !strings.Contains(posts[0], want) {
			t.Errorf("activity lacks %s: %s", want, posts[0])
		}
	}
	st := srv.lastfm.state("alice")
	if !st.Exact || st.Start/1000 != now.Add(-5*time.Second).Unix() || !st.Showing {
		t.Errorf("state %+v", st)
	}
	if st.End != st.Start+200_000 {
		t.Errorf("end %d, start %d", st.End, st.Start)
	}
}

func TestLastfmPlayInTheLibraryLinksToIt(t *testing.T) {
	nd := &fakeNavidrome{search: `{"id":"track1","title":"Song","artist":"Artist","duration":190}`}
	srv, discord, lastfm := lastfmServer(t, nd)
	srv.cfg.LastFM.ActivityName = "{artist} elsewhere"
	lastfm.plays(playingNow)
	srv.checkLastfmUser(context.Background(), "alice", "lfmalice")
	posts, _, _ := discord.snapshot()
	for _, want := range []string{
		`"name":"Artist elsewhere"`, `"details_url":"` + testServiceURL + `/id/track1?`,
		`"large_image":"` + testServiceURL + `/id/track1/art?`, `"label":"Play on Navidrome"`,
	} {
		if len(posts) != 1 || !strings.Contains(posts[0], want) {
			t.Errorf("activity lacks %s: %v", want, posts)
		}
	}
	if st := srv.lastfm.state("alice"); st.End-st.Start != 190_000 {
		t.Errorf("not the library's length: %+v", st)
	}
}

func TestNavidromeComesFirst(t *testing.T) {
	srv, discord, lastfm := lastfmServer(t, &fakeNavidrome{})
	srv.now = func() time.Time { return time.Unix(1700000010, 0) }
	report(srv, "alice", strings.Replace(playingReport, `"title":"Song"`, `"title":"Other"`, 1))
	lastfm.plays(playingNow)
	srv.checkLastfmUser(context.Background(), "alice", "lfmalice")
	if posts, _, _ := discord.snapshot(); len(posts) != 1 {
		t.Errorf("Navidrome's activity replaced: %v", posts)
	}

	report(srv, "alice", `{"state":"stopped"}`)
	lastfm.plays(`{"name":"Other","artist":{"#text":"Artist"},"@attr":{"nowplaying":"true"}}`)
	srv.checkLastfmUser(context.Background(), "alice", "lfmalice")
	if posts, _, _ := discord.snapshot(); len(posts) != 1 {
		t.Errorf("Navidrome's own track shown again from Last.fm: %v", posts)
	}
}

func TestLastfmActivityGoesWhenNothingPlays(t *testing.T) {
	srv, discord, lastfm := lastfmServer(t, &fakeNavidrome{})
	lastfm.plays(playingNow)
	srv.checkLastfmUser(context.Background(), "alice", "lfmalice")
	lastfm.plays(scrobbled("Song", srv.now()))
	srv.checkLastfmUser(context.Background(), "alice", "lfmalice")
	if _, deleted, _ := discord.snapshot(); len(deleted) != 1 {
		t.Errorf("deleted %v", deleted)
	}
	if srv.activitySource("alice") != "" || srv.lastfm.state("alice").Showing {
		t.Errorf("still showing")
	}
}

func TestIdleUsersAreCheckedLessOften(t *testing.T) {
	idle := lastfmState{CheckedAt: 2_000_000, PlayingAt: 1_000}
	if idle.nextCheck() != 2_000_000+lastfmIdleDelay {
		t.Errorf("idle: %d", idle.nextCheck())
	}
	if (lastfmState{CheckedAt: 2_000_000, PlayingAt: 1_990_000}).nextCheck() != 0 {
		t.Errorf("playing lately")
	}
}

func TestSettingsSaveTheLastfmUsername(t *testing.T) {
	srv, _, _ := lastfmServer(t, &fakeNavidrome{})
	page := get(srv, "GET", callbackTarget("good", srv.userToken(signinStatePrefix, "alice",
		signinLifetime)), "")
	if !strings.Contains(page.Body.String(), `name="lastfm"`) {
		t.Fatalf("no settings form: %s", page.Body)
	}
	token := srv.userToken(settingsPrefix, "alice", settingsLifetime)
	for _, c := range []struct {
		token, lastfm string
		status        int
	}{
		{"zzzzzz.YWxpY2U.0000000000000000", "mallory", http.StatusBadRequest},
		{srv.userToken(signinStatePrefix, "alice", settingsLifetime), "mallory", http.StatusBadRequest},
		{token, " newname ", http.StatusOK},
	} {
		form := url.Values{"token": {c.token}, "lastfm": {c.lastfm}}
		req := httptest.NewRequest("POST", settingsPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		if w.Code != c.status {
			t.Errorf("%q: status %d", c.lastfm, w.Code)
		}
	}
	if record, _ := srv.users.get("alice"); record.LastFM != "newname" {
		t.Errorf("Last.fm username %q", record.LastFM)
	}
}
