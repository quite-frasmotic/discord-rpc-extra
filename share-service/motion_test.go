package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"testing"
)

// The videos must move as the page's visualiser does, so motion.go has to follow the page's
// bands, beat kicks and cosmos. If this fails after those changed in pages.go, change motion.go.
func TestMotionMatchesPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node.js to run the page's script")
	}
	// Some loud, some quiet, some silent frames of analyser bins.
	state := uint32(7)
	var frames [][]uint8
	for f := range 40 {
		bins := make([]uint8, fftSize/2)
		for i := range bins {
			state = state*1664525 + 1013904223
			if f < 30 {
				bins[i] = uint8(state>>24) / uint8(1+f%3)
			}
		}
		frames = append(frames, bins)
	}
	const id, dt = "4yGRnL0aK2xvQ1pT8bWcZe", 0.05

	from, to := strings.Index(pageScript, "function bands("), strings.Index(pageScript, "const blank")
	cFrom, cTo := strings.Index(pageScript, "const POINTS"), strings.Index(pageScript, "const STYLES")
	if from < 0 || to < from || cFrom < 0 || cTo < cFrom {
		t.Fatal("cannot find bands and the cosmos in pageScript")
	}
	asNumbers := make([][]int, len(frames)) // not []uint8, which JSON makes base64
	for f, bins := range frames {
		for _, b := range bins {
			asNumbers[f] = append(asNumbers[f], int(b))
		}
	}
	data, _ := json.Marshal(asNumbers)
	cmd := exec.Command(node)
	cmd.Stdin = strings.NewReader(`"use strict";
const BASE_COLS = 45, BASE_ROWS = 13, COLS = 45, ROWS = 13, cell = 1;
let clock = 0, live = true, still = false, bins = [];
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
` + pageScript[from:to] + pageScript[cFrom:cTo] + `
newSky(` + "`" + id + "`" + `);
console.log(JSON.stringify(` + string(data) + `.map(b => {
  bins = Uint8Array.from(b);
  clock += ` + fmt.Sprint(dt) + `;
  hearBeats();
  return cosmos(` + fmt.Sprint(dt) + `).map(row => row.join("")).join("\n");
})));`)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var want []string
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatalf("node: %v: %s", err, out)
	}

	s, m := newSky(id), &motion{}
	for i, bins := range frames {
		grid := m.step(s, bins, dt)
		rows := make([]string, len(grid))
		for y := range grid {
			rows[y] = string(grid[y][:])
		}
		if got := strings.Join(rows, "\n"); got != want[i] {
			t.Fatalf("frame %d differs from the page's.\npage:\n%s\nvideo:\n%s", i, want[i], got)
		}
	}
}

// The analyser hears a tone in the band it is in, and nothing in silence.
func TestAnalyser(t *testing.T) {
	a := newAnalyser()
	var samples [fftSize]float32
	a.hear(&samples)
	for k, b := range a.bins {
		if b != 0 {
			t.Fatalf("silence: bin %d is %d", k, b)
		}
	}
	// 1 kHz is bin 42.7, in band 4 (bins 39 to 81) of 8.
	for range 20 {
		for n := range samples {
			samples[n] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(n)/analyserRate))
		}
		a.hear(&samples)
	}
	levels := bands(a.bins[:], 8)
	for b, level := range levels {
		if b != 4 && level >= levels[4] {
			t.Errorf("1 kHz: band %d (%.2f) is as loud as band 4 (%.2f): %v", b, level, levels[4], levels)
		}
	}
	if levels[4] < 0.9 {
		t.Errorf("1 kHz: band 4 is only %.2f", levels[4])
	}
}

// Frames are the video's size, with the sky's colours: background where it is dark.
func TestFrames(t *testing.T) {
	f := newFrameWriter(defaultTheme.palette())
	w, h := videoSize()
	if frameBytes() != w*h*3/2 || w%2 != 0 || h%2 != 0 {
		t.Fatalf("frames of %d bytes for %dx%d", frameBytes(), w, h)
	}
	frame := make([]byte, frameBytes())
	f.draw(frame, previewSky(newSky("playing1")))
	if frame[0] != f.y[0] || frame[len(frame)-1] != f.v[0] {
		t.Error("corner is not the background")
	}
	bright := 0
	for _, y := range frame[:w*h] {
		if y > f.y[128] {
			bright++
		}
	}
	if bright < 1000 {
		t.Errorf("only %d bright pixels", bright)
	}
}

// The big bang must look as the page's does, so motion.go has to follow the page's grow and
// universe. If this fails after those changed in pages.go, change motion.go to match.
func TestBigBangMatchesPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node.js to run the page's script")
	}
	const id = "playing1"
	sky := previewSky(newSky(id))
	b := newBang(id)
	// Through the flash and the wave as the music starts, then back as it stops, and a flash that
	// is cut short.
	type moment struct {
		On          bool
		From, Birth float64
	}
	var moments []moment
	birth := 0.0
	step := func(on bool) {
		from := birth
		birth = grow(birth, on, 0.05)
		moments = append(moments, moment{on, from, birth})
	}
	for range 40 {
		step(true)
	}
	for range 30 {
		step(false)
	}
	birth = 0.3
	for range 10 {
		step(false)
	}

	rows := make([]string, cosmosRows)
	for y := range sky {
		rows[y] = string(sky[y][:])
	}
	from, to := strings.Index(pageScript, "const FLASH"), strings.Index(pageScript, "function draw()")
	if from < 0 || to < from {
		t.Fatal("cannot find the big bang in pageScript")
	}
	var rays [][2]float64
	for _, r := range b.rays {
		rays = append(rays, [2]float64{r.angle, r.length})
	}
	input, _ := json.Marshal(map[string]any{"rays": rays, "seed": b.seed, "sky": rows, "moments": moments})
	cmd := exec.Command(node)
	cmd.Stdin = strings.NewReader(`"use strict";
const BASE_COLS = 45, BASE_ROWS = 13, COLS = 45, ROWS = 13, cell = 1, POINTS = " .:+*oO@", still = false;
const grain = (x, y) => { const s = Math.sin(x * 12.9898 + y * 78.233) * 43758.5453; return s - Math.floor(s); };
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
const document = { body: { classList: { contains: () => false } } }; // not in cosmos mode
` + pageScript[from:to] + `
const input = ` + string(input) + `;
rays = input.rays.map(([angle, length]) => ({ angle, length }));
seed = input.seed;
bang = () => {};
const sky = input.sky.map(row => row.split(""));
console.log(JSON.stringify(input.moments.map(m => {
  awake = () => m.On;
  birth = m.From;
  grow(0.05);
  return [birth, universe(sky).map(row => row.join("")).join("\n")];
})));`)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var want [][2]any
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatalf("node: %v: %s", err, out)
	}
	for i, m := range moments {
		if pageBirth := want[i][0].(float64); math.Abs(pageBirth-m.Birth) > 1e-9 {
			t.Fatalf("moment %d: birth %v, the page's %v", i, m.Birth, pageBirth)
		}
		grid := b.universe(sky, m.Birth)
		got := make([]string, len(grid))
		for y := range grid {
			got[y] = string(grid[y][:])
		}
		if g := strings.Join(got, "\n"); g != want[i][1] {
			t.Fatalf("moment %d (birth %.2f) differs from the page's.\npage:\n%s\nvideo:\n%s", i, m.Birth, want[i][1], g)
		}
	}
}

// The frames drawn alongside come out in order, as drawn one by one.
func TestFramePipe(t *testing.T) {
	s, b, m := newSky("playing1"), newBang("playing1"), &motion{}
	var poses []pose
	bins := make([]uint8, fftSize/2)
	for i := range 60 {
		for k := range bins {
			bins[k] = uint8(k * i)
		}
		poses = append(poses, m.advance(s, bins, 0.05))
	}
	birth := func(i int) float64 { return float64(i) * 0.04 } // through the big bang
	f := newFrameWriter(defaultTheme.palette())
	var want bytes.Buffer
	frame := make([]byte, frameBytes())
	for i, p := range poses {
		f.draw(frame, b.universe(p.sky(s), birth(i)))
		want.Write(frame)
	}

	var got bytes.Buffer
	pipe := newFramePipe(&got, defaultTheme.palette(), s, b, 4)
	for i, p := range poses {
		if !pipe.add(p, birth(i)) {
			t.Fatal("add failed")
		}
	}
	if n, err := pipe.close(); n != len(poses) || err != nil {
		t.Fatalf("%d frames, %v", n, err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Error("the frames differ from those drawn one by one")
	}

	// When writing fails, adding stops and close says why.
	pipe = newFramePipe(failingWriter{}, defaultTheme.palette(), s, b, 4)
	added := 0
	for added < 1000 && pipe.add(poses[0], 1) {
		added++
	}
	if n, err := pipe.close(); added == 1000 || n != 0 || err == nil {
		t.Errorf("failing writer: added %d, wrote %d, %v", added, n, err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }
