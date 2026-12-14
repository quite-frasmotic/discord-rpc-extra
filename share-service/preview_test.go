package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"image/png"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type cosmosPose struct {
	ID                               string
	Levels                           [8]float64
	Spin, Churn, Sweep, Orbit, Clock float64
}

// pageCosmos runs the page's own newSky and cosmos (from pageScript) in Node.js, for each pose.
func pageCosmos(t *testing.T, poses []cosmosPose) []string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node.js to run the page's script")
	}
	from, to := strings.Index(pageScript, "const POINTS"), strings.Index(pageScript, "const STYLES")
	if from < 0 || to < from {
		t.Fatal("cannot find the cosmos in pageScript")
	}
	data, _ := json.Marshal(poses)
	cmd := exec.Command(node)
	cmd.Stdin = strings.NewReader(`"use strict";
const BASE_COLS = 45, BASE_ROWS = 13, COLS = 45, ROWS = 13, cell = 1;
let clock = 0;
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
` + pageScript[from:to] + `
console.log(JSON.stringify(` + string(data) + `.map(p => {
  newSky(p.ID);
  beats.splice(0, 8, ...p.Levels);
  [spin, churn, sweep, orbit, clock] = [p.Spin, p.Churn, p.Sweep, p.Orbit, p.Clock];
  return cosmos(0).map(row => row.join("")).join("\n");
})));`)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var grids []string
	if err := json.Unmarshal(out, &grids); err != nil {
		t.Fatalf("node: %v: %s", err, out)
	}
	return grids
}

func goCosmos(p cosmosPose) string {
	grid := cosmos(newSky(p.ID), pose{l: p.Levels, spin: p.Spin, churn: p.Churn, sweep: p.Sweep, orbit: p.Orbit, clock: p.Clock})
	rows := make([]string, len(grid))
	for y := range grid {
		rows[y] = string(grid[y][:])
	}
	return strings.Join(rows, "\n")
}

// The pictures must show the sky the page draws, so the port in preview.go has to follow the
// page's script. If this fails after the cosmos changed in pages.go, change preview.go to match.
func TestCosmosMatchesPage(t *testing.T) {
	var poses []cosmosPose
	for i, id := range []string{"", "playing1", "4yGRnL0aK2xvQ1pT8bWcZe", "9b1f2c7e5d3a4086b2e1c0f9a8d7e6b5"} {
		poses = append(poses, cosmosPose{ID: id, Levels: previewLevels, Sweep: math.Pi * (1 + float64(i)/4)})
	}
	poses = append(poses,
		cosmosPose{ID: "quiet"},
		cosmosPose{ID: "loud", Levels: [8]float64{1, 0.9, 0.8, 0.9, 0.7, 1, 0.8, 0.9}, Spin: 3.7, Churn: 12.2, Sweep: 7.9, Orbit: 2.2, Clock: 41},
	)
	for i, want := range pageCosmos(t, poses) {
		if got := goCosmos(poses[i]); got != want {
			t.Errorf("%q: the picture's sky differs from the page's.\npage:\n%s\npicture:\n%s", poses[i].ID, want, got)
		}
	}
}

func TestPreviewPictures(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	exp := time.Now().Add(time.Hour).Unix()
	song := "/id/track1/cosmos.png?" + strings.SplitN(srv.songQuery("track1", "", exp), "?", 2)[1]
	listen := func(id string) string { return listenLink("alice", "cosmos.png", exp, "&id="+id) }

	for _, c := range []struct {
		target  string
		caption bool
	}{{song, false}, {listen("playing1"), true}, {listen(""), true}} {
		w := get(srv, "GET", c.target, "Discordbot")
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%s: %d %s", c.target, w.Code, w.Header().Get("Content-Type"))
		}
		img, err := png.Decode(bytes.NewReader(w.Body.Bytes()))
		if err != nil {
			t.Fatalf("%s: %v", c.target, err)
		}
		if width, height := previewSize(c.caption); img.Bounds().Dx() != width || img.Bounds().Dy() != height {
			t.Errorf("%s: %v, want %dx%d as the tags say", c.target, img.Bounds(), width, height)
		}
	}
	// Each song has its own picture, always the same.
	a, b := get(srv, "GET", listen("playing1"), "").Body.Bytes(), get(srv, "GET", listen("other"), "").Body.Bytes()
	if bytes.Equal(a, b) || !bytes.Equal(a, get(srv, "GET", listen("playing1"), "").Body.Bytes()) {
		t.Error("pictures do not follow the song")
	}

	if w := get(srv, "GET", listen("../x"), ""); w.Code != http.StatusNotFound {
		t.Errorf("bad song ID: %d", w.Code)
	}
	if w := get(srv, "GET", strings.Replace(song, "sig=", "sig=0", 1), ""); w.Code != http.StatusForbidden {
		t.Errorf("bad signature: %d", w.Code)
	}
	gone := time.Now().Add(-time.Minute).Unix()
	if w := get(srv, "GET", listenLink("alice", "cosmos.png", gone, "&id=playing1"), ""); w.Code != http.StatusGone {
		t.Errorf("expired link: %d", w.Code)
	}
}

func TestPreviewTags(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	srv.cfg.ServiceURL = "https://share.example.com"
	const bot = "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)"
	exp := time.Now().Add(time.Hour).Unix()
	query := strings.SplitN(srv.songQuery("html1", "", exp), "?", 2)[1]

	// People get the page as it is; bots get it with tags that describe the song.
	if w := get(srv, "GET", "/id/html1?"+query, "Mozilla/5.0 Chrome/140"); w.Body.String() != srv.songHTML {
		t.Error("people get preview tags")
	}
	page := get(srv, "GET", "/id/html1?"+query, bot).Body.String()
	head, _, _ := strings.Cut(page, "<title>")
	width, height := previewSize(false)
	for _, want := range []string{
		`<meta property="og:title" content="Fish &amp; &#34;Chips&#34; - &lt;b&gt;Live&lt;/b&gt;">`,
		`<meta property="og:site_name" content="3:00 - flac/96khz/900kbps file">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<meta property="og:image" content="https://share.example.com/id/html1/cosmos.png?` + strings.ReplaceAll(query, "&", "&amp;") + `">`,
		fmt.Sprintf(`<meta property="og:image:width" content="%d">`, width),
		fmt.Sprintf(`<meta property="og:image:height" content="%d">`, height),
		`<meta property="og:audio" content="https://share.example.com/id/html1/audio?` + strings.ReplaceAll(query, "&", "&amp;") + `">`,
		`<meta property="og:audio:type" content="audio/flac">`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("song page: no %s in\n%s", want, head)
		}
	}
	if strings.Count(page, "<title>") != 1 || !strings.HasSuffix(page, srv.songHTML[strings.Index(srv.songHTML, "<title>"):]) {
		t.Error("the tags changed the page")
	}

	// The listen along page names what is playing, and its picture is that song's.
	page = get(srv, "GET", listenLink("alice", "", exp, ""), bot).Body.String()
	for _, want := range []string{
		`<meta property="og:title" content="alice has invited you to listen along with them">`,
		`<meta property="og:description" content="Ärtist - Song/One">`,
		`<meta property="og:image" content="https://share.example.com/listen/alice/cosmos.png?exp=`,
		`&amp;id=playing1">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("listen page: no %s", want)
		}
	}
	// Nobody playing: still a preview, with the sky the page starts with.
	page = get(srv, "GET", listenLink("carol", "", exp, ""), bot).Body.String()
	if !strings.Contains(page, `&amp;id=">`) || strings.Contains(page, "og:description") {
		t.Errorf("listen page, nothing playing: %s", page[:strings.Index(page, "<title>")])
	}
}

// fakeFFmpeg puts an ffmpeg first in PATH that decodes a fifth of a second of silence, takes the
// frames, and writes "mp4 <audio codec>" as its output, or fails, and an ffprobe that finds the
// given codec. With failCopy, copying the audio fails.
func fakeFFmpeg(t *testing.T, fail bool, codec string, failCopy bool) {
	dir := t.TempDir()
	// It writes "mp4 <audio codec>" to its output; muxing copies the codec of encoded audio.
	script := "#!/bin/sh\ncodec= audio=\n" +
		"for last; do case $prev in -c:a|-c) codec=$last;; -i) audio=$last;; esac; prev=$last; done\n" +
		"[ \"$last\" = pipe:1 ] && { head -c 38400 /dev/zero; exit 0; }\n" +
		"for a; do [ \"$a\" = pipe:0 ] && cat > /dev/null; done\n"
	if failCopy {
		script += "[ \"$codec\" = copy ] && [ \"$(cat \"$audio\")\" != \"mp4 aac\" ] && exit 1\n"
	}
	script += "[ \"$codec\" = copy ] && [ \"$(cat \"$audio\" 2>/dev/null)\" = \"mp4 aac\" ] && codec=aac\n" +
		"echo mp4 $codec > \"$last\"\n"
	if fail {
		script = "#!/bin/sh\necho broken >&2\nexit 1\n"
	}
	probe := "#!/bin/sh\necho " + codec + "\n"
	for name, s := range map[string]string{"ffmpeg": script, "ffprobe": probe} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestAudioSpec(t *testing.T) {
	for _, c := range []struct {
		info songInfo
		want string
	}{
		{songInfo{Suffix: "FLAC", SamplingRate: 96000, BitRate: 800}, "flac/96khz/800kbps"},
		{songInfo{Suffix: "mp3", SamplingRate: 44100, BitRate: 320}, "mp3/44.1khz/320kbps"},
		{songInfo{Suffix: "opus"}, "opus"},
		{songInfo{}, ""},
	} {
		if got := audioSpec(c.info); got != c.want {
			t.Errorf("%+v: %q, want %q", c.info, got, c.want)
		}
	}
}

func TestPreviewModes(t *testing.T) {
	const bot = "Discordbot/2.0"
	exp := time.Now().Add(time.Hour).Unix()
	tags := func(srv *Server, id string, by ...string) string {
		query := strings.SplitN(srv.songQuery(id, strings.Join(by, ""), exp), "?", 2)[1]
		page := get(srv, "GET", "/id/"+id+"?"+query, bot).Body.String()
		head, _, _ := strings.Cut(page, "<title>")
		return head
	}
	newSrv := func(mode string) *Server {
		srv, _ := setup(t, &fakeNavidrome{})
		srv.cfg.ServiceURL, srv.cfg.EmbedMode = "https://share.example.com", mode
		srv.videos = newVideoMaker(srv, t.TempDir())
		return srv
	}

	// audio-video: the audio file as og:video too, played in a player with the picture first.
	head := tags(newSrv("audio-video"), "track1")
	for _, want := range []string{`og:audio" content="https://share.example.com/id/track1/audio?`, `og:video" content="https://share.example.com/id/track1/audio?`,
		`og:video:type" content="audio/flac">`, `twitter:card" content="player">`, `og:type" content="video.other">`, `og:image" content="https://share.example.com/id/track1/cosmos.png?`} {
		if !strings.Contains(head, want) {
			t.Errorf("audio-video: no %s in\n%s", want, head)
		}
	}

	// video: an MP4 of the cosmos moving and the audio, made by ffmpeg.
	fakeFFmpeg(t, false, "aac", false)
	srv := newSrv("video")
	head = tags(srv, "track1")
	for _, want := range []string{`og:video" content="https://share.example.com/id/track1/video.mp4?`, `og:video:type" content="video/mp4">`, `twitter:card" content="player">`} {
		if !strings.Contains(head, want) {
			t.Errorf("video: no %s in\n%s", want, head)
		}
	}
	if strings.Contains(head, "og:audio") {
		t.Error("video: also og:audio")
	}
	// The length and file go at the top; who shared the link, found among the users playing (alice),
	// in oEmbed's line above the title, as Discord leaves out a video's description.
	head = tags(srv, "track1", "alice")
	shared := strings.SplitN(srv.songQuery("track1", "alice", exp), "?", 2)[1]
	for _, want := range []string{
		`og:site_name" content="3:00 - flac/96khz/900kbps file">`,
		`og:title" content="Test Artist - Test Song">`,
		`og:description" content="alice has shared a song with you (preview below)">`,
		`<link rel="alternate" type="application/json+oembed" href="https://share.example.com/id/track1/oembed.json?` + html.EscapeString(shared) + `">`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("video shared by alice: no %s in\n%s", want, head)
		}
	}
	oEmbed := func(query string) map[string]string {
		w := get(srv, "GET", "/id/track1/oembed.json?"+query, "")
		var answer map[string]string
		if json.Unmarshal(w.Body.Bytes(), &answer); w.Header().Get("Content-Type") != "application/json" || answer["type"] != "link" || answer["version"] != "1.0" {
			t.Errorf("oembed: %d %s", w.Code, w.Body)
		}
		return answer
	}
	if got := oEmbed(shared)["author_name"]; got != "alice has shared a song with you (preview below)" {
		t.Errorf("oembed author: %q", got)
	}
	// Shared by someone not playing: no line, and no oEmbed.
	head = tags(srv, "track1", "dave")
	if strings.Contains(head, "og:description") || strings.Contains(head, "oembed") || !strings.Contains(head, `og:site_name" content="3:00`) {
		t.Errorf("shared by someone not playing: %s", head)
	}
	if got, ok := oEmbed(strings.SplitN(srv.songQuery("track1", "dave", exp), "?", 2)[1])["author_name"]; ok {
		t.Errorf("oembed author for dave: %q", got)
	}
	query := strings.SplitN(srv.songQuery("track1", "", exp), "?", 2)[1]
	if w := get(srv, "GET", "/id/track1/video.mp4?"+query, ""); w.Code != 200 || w.Header().Get("Content-Type") != "video/mp4" || w.Body.String() != "mp4 copy\n" {
		t.Errorf("video: %d %s %q", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	if w := get(srv, "GET", "/id/track1/video.mp4?"+query, ""); w.Code != 200 {
		t.Errorf("video again: %d", w.Code)
	}
	if w := get(newSrv("audio"), "GET", "/id/track1/video.mp4?"+query, ""); w.Code != http.StatusNotFound {
		t.Errorf("video without video mode: %d", w.Code)
	}

	// The audio is copied when it can be, and encoded when it cannot or copying fails.
	for _, c := range []struct {
		codec    string
		failCopy bool
		want     string
	}{{"flac", false, "copy"}, {"alac", false, "aac"}, {"mp3", false, "copy"}, {"opus", true, "aac"}} {
		fakeFFmpeg(t, false, c.codec, c.failCopy)
		srv := newSrv("video")
		query := strings.SplitN(srv.songQuery("track1", "", exp), "?", 2)[1]
		if w := get(srv, "GET", "/id/track1/video.mp4?"+query, ""); w.Body.String() != "mp4 "+c.want+"\n" {
			t.Errorf("%s (copy fails: %v): %d %q, want audio %s", c.codec, c.failCopy, w.Code, w.Body, c.want)
		}
	}

	// Without a video, the preview has the picture alone.
	fakeFFmpeg(t, true, "", false)
	srv = newSrv("video")
	head = tags(srv, "track2")
	if strings.Contains(head, "og:video") || strings.Contains(head, "oembed") || !strings.Contains(head, `twitter:card" content="summary_large_image">`) {
		t.Errorf("failed video: %s", head)
	}
	query = strings.SplitN(srv.songQuery("track2", "", exp), "?", 2)[1]
	if w := get(srv, "GET", "/id/track2/video.mp4?"+query, ""); w.Code != http.StatusServiceUnavailable {
		t.Errorf("failed video: %d", w.Code)
	}
}

// Videos are started when a link is made or the song page is opened, so they are ready when the
// link is posted; a bot is only offered a finished one.
func TestVideosStartEarly(t *testing.T) {
	fakeFFmpeg(t, false, "mp3", false)
	// An ffmpeg that takes a while.
	fake, _ := exec.LookPath("ffmpeg")
	slow := t.TempDir()
	if err := os.WriteFile(filepath.Join(slow, "ffmpeg"), []byte("#!/bin/sh\nsleep 0.5\nexec "+fake+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", slow+string(os.PathListSeparator)+os.Getenv("PATH"))
	srv, _ := setup(t, &fakeNavidrome{})
	srv.cfg.VideoWait = 50 * time.Millisecond
	srv.cfg.ServiceURL, srv.cfg.EmbedMode, srv.cfg.APIKey = "https://share.example.com", "video", "key"
	srv.videos = newVideoMaker(srv, t.TempDir())
	started := func(id string) bool {
		srv.videos.mu.Lock()
		defer srv.videos.mu.Unlock()
		_, ok := srv.videos.jobs[id]
		return ok
	}
	exp := time.Now().Add(time.Hour).Unix()
	page := "/id/" + srv.songQuery("track1", "", exp)

	// Opening the song page starts its video; a bot meanwhile gets the picture alone.
	get(srv, "GET", page, "Mozilla/5.0")
	if !started("track1") {
		t.Fatal("opening the song page did not start its video")
	}
	if head := get(srv, "GET", page, "Discordbot/2.0").Body.String(); strings.Contains(head, "og:video") {
		t.Error("a video being made was offered")
	}
	<-srv.videos.job("track1", "test").done
	if head := get(srv, "GET", page, "Discordbot/2.0").Body.String(); !strings.Contains(head, "og:video") {
		t.Error("a finished video was not offered")
	}

	// Making a link starts the video of the song playing.
	call := apiCaller(t, srv)
	if code, _ := call("GET", "/api/song?user=alice", "", "", map[string]string{"Authorization": "Bearer key"}); code != 200 || !started("playing1") {
		t.Errorf("making a link did not start its video: %d", code)
	}
	<-srv.videos.job("playing1", "test").done
}

// Videos are kept while they fit, the most recently used first; earlier kinds and leftovers go.
func TestCleanVideos(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	srv.cfg.VideoCache = 2500
	dir := t.TempDir()
	v := newVideoMaker(srv, dir)
	now := time.Now()
	put := func(name string, size int, age time.Duration) {
		path := filepath.Join(dir, name)
		if strings.HasSuffix(name, "/") {
			os.Mkdir(path, 0o700)
		} else {
			os.WriteFile(path, make([]byte, size), 0o600)
		}
		os.Chtimes(path, now.Add(-age), now.Add(-age))
	}
	put(v.name("new"), 1000, time.Minute)
	put(v.name("used"), 1000, 72*time.Hour)   // the oldest, but used now
	put(v.name("unused"), 1000, 48*time.Hour) // would go over the space
	put("old.mp4", 10, 0)                     // earlier kinds of video
	put("older.cosmos.mp4", 10, 0)
	put("making-123/", 0, time.Minute)
	put("leftover-456/", 0, time.Hour)
	// Using a video keeps it.
	if file, err := v.make("used", "test"); err != nil || filepath.Base(file) != v.name("used") {
		t.Fatalf("used: %s %v", file, err)
	}
	v.cleanVideos()
	var left []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if want := []string{"making-123", v.name("new"), v.name("used")}; !slices.Equal(left, want) {
		t.Errorf("left %v, want %v", left, want)
	}
}
