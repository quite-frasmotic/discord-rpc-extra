package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"net/http"
	"os/exec"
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
const COLS = 45, ROWS = 13;
let clock = 0, live = false, levels = [];
const bands = () => levels, punch = level => level;
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
` + pageScript[from:to] + `
calm.fill(1); // no beat kicks: cosmos uses the levels as they are
console.log(JSON.stringify(` + string(data) + `.map(p => {
  newSky(p.ID);
  levels = p.Levels;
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
	grid := cosmos(newSky(p.ID), p.Levels, p.Spin, p.Churn, p.Sweep, p.Orbit, p.Clock)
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
	song := "/id/track1/cosmos.png?" + strings.SplitN(srv.songQuery("track1", exp), "?", 2)[1]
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
	query := strings.SplitN(srv.songQuery("html1", exp), "?", 2)[1]

	// People get the page as it is; bots get it with tags that describe the song.
	if w := get(srv, "GET", "/id/html1?"+query, "Mozilla/5.0 Chrome/140"); w.Body.String() != songPage {
		t.Error("people get preview tags")
	}
	page := get(srv, "GET", "/id/html1?"+query, bot).Body.String()
	head, _, _ := strings.Cut(page, "<title>")
	width, height := previewSize(false)
	for _, want := range []string{
		`<meta property="og:title" content="Fish &amp; &#34;Chips&#34; — &lt;b&gt;Live&lt;/b&gt;">`,
		`<meta property="og:description" content="Test Album • 3:00">`,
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
	if strings.Count(page, "<title>") != 1 || !strings.HasSuffix(page, songPage[strings.Index(songPage, "<title>"):]) {
		t.Error("the tags changed the page")
	}

	// The listen along page names what is playing, and its picture is that song's.
	page = get(srv, "GET", listenLink("alice", "", exp, ""), bot).Body.String()
	for _, want := range []string{
		`<meta property="og:title" content="Listen along">`,
		`<meta property="og:description" content="Ärtist — Song/One">`,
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
