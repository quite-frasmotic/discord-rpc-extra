package main

import (
	"io"
	"net/http"
	"strconv"
	"strings"
)

// The song page (song.go) and the listen along page (listen.go) share their look, the visualiser,
// the progress line with cosmos mode (vibe.go) and volume, and the footer. Song details come from tags, so the
// scripts only ever insert them as text.

// openIn ends both pages' row of buttons: "open in...", which slides open to the right to links to
// the song on YouTube and Spotify (open.go), after first the links in first ("a / b / ").
func openIn(first string) string {
	return `<span id="openin" class="button openin" hidden><button id="opener" class="inline" aria-expanded="false" aria-controls="sites">Open in...</button><span id="sites"> ` +
		first + `<a id="youtube" target="_blank" rel="noopener">youtube</a> / <a id="spotify" target="_blank" rel="noopener">spotify</a></span></span>
`
}

// The pages, ready to serve.
var (
	listenPage = buildPage("Listen along", "Connecting", listenStyle, listenBody, listenScript)
	songPage   = buildPage("Song", "Loading", songStyle, songBody, songScript)
)

// progressWidth is the width of the progress line, in characters.
const progressWidth = 58

// buildPage puts a page together. title and state show until its script knows better.
func buildPage(title, state, style, body, script string) string {
	return `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + title + `</title>
<link id="icon" rel="icon" href="data:,">
<style>
` + pageStyle + vibeStyle + hdrStyle + style + `</style></head><body>
<canvas id="field" aria-hidden="true"></canvas>
<h1 id="title">` + title + `</h1>
<p id="artist"></p>
<p id="state" class="state">` + state + `</p>
<div id="visualiser" class="visualiser">
<button id="prev" class="arrow" aria-label="Previous visualiser style">&lt;</button>
<pre id="vis" role="button" tabindex="0" aria-expanded="false"></pre>
<button id="next" class="arrow" aria-label="Next visualiser style">&gt;</button>
</div>
<div class="timeline"><button id="vibe" class="inline" aria-label="cosmos mode" aria-pressed="false"><span class="cosmos">cosmos</span> mode <span class="switch">off</span></button>  <span id="progress" aria-hidden="true"></span>  <span id="volume">vol <button id="quieter" class="inline" aria-label="Volume down">-</button> / <button id="louder" class="inline" aria-label="Volume up">+</button></span></div>
` + body + `<footer>
<p class="love">made by morgan with love &lt;3</p>
<p id="expires" class="expires"></p>
</footer>
<audio id="audio" preload="auto"></audio>
<script>
"use strict";
const BAR = ` + strconv.Itoa(progressWidth) + `; // characters in the progress line
` + hdrScript + pageScript + vibeScript + script + `</script>
</body></html>
`
}

// servePage sends a page, with tags (link preview meta tags, see preview.go) at the top of its head.
// Its URL carries the link's signature, so it is not passed on as a referrer.
func servePage(w http.ResponseWriter, html, tags string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	io.WriteString(w, strings.Replace(html, "<title>", tags+"<title>", 1))
}

const pageStyle = `@font-face { font-family: "JetBrains Mono"; src: url("../fonts/JetBrainsMono-ASCII.woff2") format("woff2"); font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Regular.woff2") format("woff2"); font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Bold.woff2") format("woff2"); font-weight: 700; font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Italic.woff2") format("woff2"); font-style: italic; font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-BoldItalic.woff2") format("woff2"); font-weight: 700; font-style: italic; font-display: swap; }
` + themeMark + `
/* The background is the root's, not left to spread from the body's, which Safari does not always do. */
html { background: var(--bg); transition: background-color 2s; }
body { font: 16px/1.5 Hactor, ui-monospace, Menlo, Consolas, monospace; color: var(--fg); max-width: 32rem; margin: 4rem auto; padding: 0 1rem; }
/* The title may use the whole width of the window; on phones that is the page width anyway. */
h1 { font-size: 1.5rem; font-style: italic; line-height: 1.5; width: calc(100vw - 2rem); margin: 0 0 0 calc(50% - 50vw + 1rem); overflow-wrap: anywhere; }
h1, #artist, .state { text-align: center; }
#artist:empty::before { content: "\200b"; } /* keeps its line while there is no artist */
.state { color: var(--accent); font-weight: 600; }
.state.bad { color: var(--bad); }
.state, button, .button { text-transform: lowercase; }
.visualiser { position: relative; display: flex; justify-content: center; align-items: center; gap: .25rem; margin: 2rem 0 0; }
#vis, #ghost { font-family: "JetBrains Mono", ui-monospace, Menlo, Consolas, monospace; font-variant-ligatures: none; font-size: min(17.5px, 2.6vw); line-height: 1.1; margin: 0; }
#vis { cursor: pointer; transition: font-size 1.5s ease, opacity .9s ease; }
/* Twice the cells each way, at the same size. They are a line short, so half a line goes on each side. */
#vis.fine { font-size: min(8.75px, 1.3vw); margin: .55em 0; }
#vis.snap { transition: none; }
/* The progress line sits midway between the visualiser and the buttons. */
.timeline { margin: 1.25rem 0; font-size: min(14px, calc((100vw - 2rem) / 35)); line-height: 1.1; white-space: pre; text-align: center; }
.inline { border: none; padding: 0; white-space: pre; }
#quieter, #louder, #join, #toggle, #play, #vibe .switch { color: var(--accent); }
/* Wide enough for "pause", so switching between play and pause does not move the buttons. */
#toggle, #play { box-sizing: content-box; width: 5ch; }
.arrow { border: none; padding: .5rem; visibility: hidden; }
.visualiser.open .arrow { visibility: visible; }
/* The buttons may use the whole width of the window too, so "open in..." has room to open. */
.actions { display: flex; flex-wrap: wrap; justify-content: center; gap: .75rem; width: calc(100vw - 2rem); margin-left: calc(50% - 50vw + 1rem); }
button, .button { font: inherit; color: inherit; background: none; border: .5px solid var(--line); border-radius: 6px; padding: .25rem 1rem; cursor: pointer; text-decoration: none; }
[hidden] { display: none !important; }
.openin { white-space: pre; }
#sites { display: inline-block; max-width: 0; overflow: hidden; vertical-align: bottom; visibility: hidden; transition: max-width .45s ease, visibility 0s .45s; }
.openin.open #sites { visibility: visible; transition: max-width .45s ease; } /* its max-width is set to fit */
#sites a { color: var(--accent); text-decoration: none; }
#sites a:hover, #sites a:focus-visible { text-decoration: underline; }
footer { margin-top: 4rem; text-align: center; }
footer p { margin: .2rem 0; }
.love { font-style: italic; font-size: .9rem; opacity: .55; }
.expires { font-size: .75rem; opacity: .35; }
`

// pageScript is the script both pages start with. Browsers only allow sound after a click unless
// the visitor has allowed autoplay for the site.
const pageScript = `const $ = id => document.getElementById(id);
const audio = $("audio");
const base = location.pathname.replace(/\/+$/, "");
const endpoint = (name, extra) => base + "/" + name + location.search + (extra ? "&" + new URLSearchParams(extra) : "");

const MODES = ["raw", "flac", "mp3"]; // the original first, transcodes only if it will not play
// Links stop working at the time in their exp parameter (Unix seconds, in base 36).
const expires = parseInt(new URLSearchParams(location.search).get("exp"), 36) * 1000;
const expired = () => expires > 0 && Date.now() > expires;

function setState(message, bad) {
  $("state").textContent = message;
  $("state").classList.toggle("bad", !!bad);
}

// For example FLAC/96kHz/900kbps.
function quality(s) {
  const parts = [];
  if (s.suffix) parts.push(s.suffix.toUpperCase());
  if (s.samplingRate) parts.push(+(s.samplingRate / 1000).toFixed(1) + "kHz");
  if (s.bitRate) parts.push(s.bitRate + "kbps");
  return parts.join("/");
}

const size = bytes => bytes >= 1e6 ? (bytes / 1e6).toFixed(1) + " MB" : Math.max(1, Math.round(bytes / 1e3)) + " KB";
const downloadLabel = bytes => bytes ? "download: " + size(bytes) : "download";

function clockText(seconds) {
  return Math.floor(seconds / 60) + ":" + String(Math.floor(seconds % 60)).padStart(2, "0");
}

// Where playback is, for the progress line: the page sets this to return { at, length } in seconds,
// or null while there is no song.
let timeline = () => null;

// The progress bar. With the cosmos mode switch on its left and the volume on its right, the line
// has a fixed width of BAR characters.
function progress() {
  const t = timeline();
  const length = t && t.length > 0 ? t.length : 0;
  const at = length ? Math.min(length, Math.max(0, t.at)) : 0;
  const left = length ? clockText(at) : "-:--", right = length ? clockText(length) : "-:--";
  const width = Math.max(1, BAR - $("vibe").textContent.length - $("volume").textContent.length - 4 - left.length - right.length - 4);
  const filled = Math.round(at / (length || 1) * width);
  const fill = filled > 0 ? "=".repeat(filled - 1) + (filled < width ? ">" : "=") : "";
  return left + " [" + fill + ".".repeat(width - filled) + "] " + right;
}

// Shows the song in the system's media controls.
function describeMedia(s, art) {
  if (!("mediaSession" in navigator) || !window.MediaMetadata) return;
  navigator.mediaSession.metadata = new MediaMetadata({
    title: s.title, artist: s.artist, album: s.album, artwork: [{ src: art, sizes: "160x160" }],
  });
}

// ASCII visualiser. Clicking it shows arrows that switch between the styles; the choice is kept.
// In cosmos mode its cells are smaller, cell times the usual size, and there are more of them.
const BASE_COLS = 45, BASE_ROWS = 13; // odd, so the tunnel has a middle
let COLS = BASE_COLS, ROWS = BASE_ROWS, cell = 1;
const vis = $("vis");
const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
let context = null, analyser = null, bins = null;
let live = false;   // sound is playing through the analyser
let clock = 0;      // seconds of motion so far
let lastDraw = performance.now();

function startVisualiser() {
  const AudioContext = window.AudioContext || window.webkitAudioContext;
  if (analyser || !AudioContext) return;
  if (!context) context = new AudioContext();
  const connect = () => {
    // Routing audio through a context that is not running would silence it.
    if (analyser || context.state !== "running") return;
    analyser = context.createAnalyser();
    analyser.fftSize = 2048;
    analyser.maxDecibels = -10; // past the usual -30, so loud bass is not cut off
    bins = new Uint8Array(analyser.frequencyBinCount);
    const source = context.createMediaElementSource(audio);
    gain = context.createGain();
    gain.gain.value = 0; // fades in, as a sudden start can pop
    source.connect(analyser);
    analyser.connect(gain);
    gain.connect(context.destination);
    applyVolume();
  };
  context.resume().then(connect, () => {});
  connect();
}

// The analyser is read every 50 ms, however often the visualiser is drawn, so that its smoothing
// and the beats keep the same pace. A little less, so the steady redraws' timer never skips one.
const HEARING = 45; // ms
let heardAt = -Infinity;

function hear(now) {
  if (live && now - heardAt < HEARING) return;
  heardAt = now;
  if (live) analyser.getByteFrequencyData(bins);
  hearBeats();
  if (live && !still && vibing()) hearClimax(now / 1000);
}

// Levels in n bands, spaced logarithmically from about 40 Hz so the bass does not take up the
// whole width. 1 is -30 dB, where the analyser's range usually ends; loud bass goes on to 9/7, at
// -10 dB. All zero while nothing plays.
function bands(n) {
  const levels = new Array(n).fill(0);
  if (!live) return levels;
  const low = 2, high = bins.length * 0.75;
  let from = low;
  for (let b = 0; b < n; b++) {
    const to = Math.max(from + 1, Math.round(low * Math.pow(high / low, (b + 1) / n)));
    let peak = 0;
    for (let i = from; i < to; i++) peak = Math.max(peak, bins[i]);
    levels[b] = peak / 255 * 9 / 7;
    from = to;
  }
  return levels;
}

// Most music keeps every band fairly high, so stretch the part of the range where it moves.
const punch = level => Math.min(1, Math.max(0, (level - 0.3) / 0.6));
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
const render = grid => grid.map(row => row.join("")).join("\n");

// Each style returns a grid of characters, ROWS by COLS.

// Bars: one column per band.
function bars() {
  const levels = bands(COLS).map(level => level * ROWS);
  return Array.from({ length: ROWS }, (_, y) => {
    const row = ROWS - 1 - y;
    return levels.map(l => l > row + 0.5 ? "|" : l > row ? ":" : row === 0 ? "." : " ");
  });
}

// Tunnel: frames receding towards a vanishing point. Each frame is sized by the band for its depth,
// the bass close by and the treble far away. Louder bands draw bolder frames, and louder music
// moves you through faster.
const FRAMES = 10;
const EDGE = [".", "-", "-", "=", "#"], SIDE = [".", ":", "|", "|", "#"], CORNER = [".", ".", "+", "+", "#"];
let travel = 0;

function tunnel(dt) {
  const levels = bands(FRAMES).map(punch);
  travel = (travel + dt * (0.3 + 1.5 * levels.reduce((sum, l) => sum + l, 0) / FRAMES)) % 1;
  const grid = blank();
  const put = (x, y, ch) => { if (x >= 0 && x < COLS && y >= 0 && y < ROWS) grid[y][x] = ch; };
  for (let k = FRAMES; k >= 0; k--) { // far to near, so near frames cover far ones
    const depth = k - travel; // below 0 the frame is passing you
    const at = Math.min(FRAMES - 1, Math.max(0, depth)), lo = Math.floor(at), hi = Math.min(FRAMES - 1, lo + 1);
    const level = levels[lo] + (levels[hi] - levels[lo]) * (at - lo);
    const size = 0.95 * Math.pow(0.7, depth) * (0.8 + 0.4 * level);
    // The far end drifts from side to side, so the tunnel bends.
    const cx = (COLS - 1) / 2 + 5 / cell * Math.sin(clock * 0.4) * Math.max(0, 1 - size), cy = (ROWS - 1) / 2;
    const x0 = Math.round(cx - size * (COLS - 1) / 2), x1 = Math.round(cx + size * (COLS - 1) / 2);
    const y0 = Math.round(cy - size * (ROWS - 1) / 2), y1 = Math.round(cy + size * (ROWS - 1) / 2);
    const weight = Math.min(4, Math.floor((1 - depth / FRAMES) * (0.4 + 0.6 * level) * 5));
    for (let x = x0 + 1; x < x1; x++) { put(x, y0, EDGE[weight]); put(x, y1, EDGE[weight]); }
    for (let y = y0 + 1; y < y1; y++) { put(x0, y, SIDE[weight]); put(x1, y, SIDE[weight]); }
    for (const [x, y] of [[x0, y0], [x1, y0], [x0, y1], [x1, y1]]) put(x, y, CORNER[weight]);
  }
  return grid;
}

// Cosmos: a grid of points of different sizes forming a galaxy, a nebula, a pulsar and stars.
// The galaxy grows, brightens and winds its arms tighter with the deepest bass, the nebula swells
// and churns with the mids, and the stars twinkle with the treble. The sparkle star (or the pulsar)
// is below the cosmos. Every song gets its own sky.
const POINTS = " .:+*oO@";
let spin = 0, churn = 0, sweep = 0, orbit = 0, sky = null;
let debris = null; // what the sparkle star has thrown out: { motes, filaments, born, dust, was },
                   // where was holds the last reading's kicks
const calm = new Array(8).fill(0);  // each band's recent average, to pick out beats
const beats = new Array(8).fill(0); // each band's level with its kick, as the cosmos moves to them
// The deepest band is loud in most music, so it has a range of its own, from -51 to -19.5 dB.
const deep = level => Math.min(1, Math.max(0, (level - 0.7) / 0.45));

// hearBeats works out each band's level, plus a kick when it jumps above its recent average, so
// beats stand out. It runs with every reading of the analyser, every 50 ms.
function hearBeats() {
  const kicks = bands(8).map((level, b) => {
    const beat = Math.max(0, level - calm[b]) * 2.5;
    if (live) calm[b] += (level - calm[b]) * 0.15;
    beats[b] = Math.min(1, (b ? punch : deep)(level) + beat);
    return beat;
  });
  if (!still) throwDebris(kicks); // it would only pile up, as nothing moves
}
const grain = (x, y) => { const s = Math.sin(x * 12.9898 + y * 78.233) * 43758.5453; return s - Math.floor(s); };

// newSky lays out the cosmos from a song ID, so the same song always gets the same sky.
function newSky(key) {
  let seed = 2166136261;
  for (let i = 0; i < key.length; i++) seed = Math.imul(seed ^ key.charCodeAt(i), 16777619) >>> 0;
  seed = seed % 2147483646 + 1;
  const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  const between = (lo, hi) => lo + (hi - lo) * random();
  const turned = (lo, hi) => { const a = between(lo, hi); return { cos: Math.cos(a), sin: Math.sin(a) }; };
  // The left, middle and right of the field, shared out so the three do not sit on each other.
  const spots = [-7.6, 0, 7.6];
  for (let i = spots.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [spots[i], spots[j]] = [spots[j], spots[i]];
  }
  sky = {
    galaxy: {
      x: spots[0] + between(-1.5, 1.5), y: between(-1.5, 1.5), size: between(3.4, 4.8), flat: between(0.45, 0.9),
      arms: [1, 2, 2, 3][Math.floor(random() * 4)], wind: between(1.6, 3), turn: random() < 0.5 ? -1 : 1, ...turned(-0.7, 0.7),
    },
    nebula: {
      x: spots[1] + between(-1.5, 1.5), y: between(-2.5, 2.5), size: between(3, 4.6), stretch: between(0.45, 0.85),
      f: [between(0.7, 1.4), between(0.7, 1.4), between(0.7, 1.4)], phase: between(0, 6.3), ...turned(-1.2, 1.2),
    },
    // The pulsar's spin axis leans by tilt across the screen and towards us by asin(flat), which is
    // also how flat its disk looks. Its beams turn around the axis at an angle of cone.
    pulsar: {
      x: spots[2] + between(-1, 1), y: between(-0.6, 0.6), disk: between(2.9, 3.6), flat: between(0.38, 0.55),
      tilt: between(-0.4, 0.4), clumps: 2 + Math.floor(random() * 3), turn: random() < 0.5 ? -1 : 1,
      cone: between(0.2, 0.42), speed: between(2.2, 3.6), beam: between(5, 6.2), width: between(0.18, 0.26),
    },
  };
  sky.stars = Array.from({ length: 28 + Math.floor(random() * 16) }, (_, i) => ({
    x: Math.floor(random() * BASE_COLS), y: Math.floor(random() * BASE_ROWS), size: between(0.3, 1), band: 5 + i % 3, phase: random() * 7,
  }));
  sky.sparkle = { x: sky.pulsar.x, y: sky.pulsar.y, reach: between(3.6, 5), tilt: between(-0.25, 0.25), seed: random() * 100 };
  debris = { motes: [], filaments: [], born: 0, dust: 0, was: [0, 0] };
}
newSky("");

function cosmos(dt) {
  const bass = beats[0], mid = (beats[3] + beats[4]) / 2, high = beats[5];
  const { galaxy: G, nebula: N, pulsar: P } = sky;
  spin += dt * (0.3 + 1.5 * bass);
  churn += dt * (0.4 + 1.2 * mid);
  sweep += dt * P.speed * (0.6 + 0.8 * high);
  orbit += dt * (0.25 + 0.35 * high);
  driftDebris(dt);
  const radius = G.size * (0.85 + 0.5 * bass), wind = G.wind + 1.5 + 2 * bass;
  const cloud = N.size * (0.8 + 0.5 * mid);
  const star = PULSAR ? pulsar(P, high) : sparkle(sky.sparkle, high);
  const grid = blank();
  for (let y = 0; y < ROWS; y++) {
    for (let x = 0; x < COLS; x++) {
      // In em of the usual cells, so round shapes stay round in tall character cells.
      const X = (x - (COLS - 1) / 2) * 0.6 * cell, Y = (y - (ROWS - 1) / 2) * 1.1 * cell;
      // Galaxy: a bright core and spiral arms, tilted and seen at an angle.
      const gx = X - G.x, gy = Y - G.y;
      const u = gx * G.cos + gy * G.sin, v = (gy * G.cos - gx * G.sin) / G.flat;
      const r = Math.hypot(u, v) / radius;
      const arm = Math.pow(0.5 + 0.5 * Math.cos(G.arms * Math.atan2(v, u) - G.turn * (wind * Math.log(r + 0.1) + spin)), 2);
      let light = (1.3 * Math.exp(-r * r * 12) + 1.5 * Math.exp(-2.4 * r) * arm) * (0.7 + 0.5 * bass);
      // Nebula: a wispy cloud with gaps, which keeps changing shape.
      const dx = X - N.x, dy = Y - N.y;
      const nx = (dx * N.cos + dy * N.sin) / cloud, ny = (dy * N.cos - dx * N.sin) / (cloud * N.stretch);
      const swirl = Math.sin(nx * 2.6 * N.f[0] + ny * 1.3 + churn + N.phase) * Math.cos(ny * 3.1 * N.f[1] - nx * 0.9 - 0.6 * churn)
        + 0.6 * Math.sin((nx - ny) * 4.2 * N.f[2] + 1.4 * churn);
      light += Math.exp(-0.8 * (nx * nx + ny * ny)) * Math.max(0, 0.2 + 0.45 * swirl) * (0.55 + 0.65 * mid);
      light += star(X, Y);
      light += (grain(x, y) - 0.5) * 0.1;
      grid[y][x] = POINTS[Math.min(POINTS.length - 1, Math.max(0, Math.round(light * (POINTS.length - 1))))];
    }
  }
  for (const star of sky.stars) {
    const x = (COLS - 1) / 2 + (star.x - (BASE_COLS - 1) / 2) / cell, y = (ROWS - 1) / 2 + (star.y - (BASE_ROWS - 1) / 2) / cell;
    if (grid[y][x] !== " ") continue;
    const glow = star.size * (0.25 + 1.4 * beats[star.band]) * (0.85 + 0.15 * Math.sin(clock * 2 + star.phase));
    grid[y][x] = glow > 0.75 ? "*" : glow > 0.45 ? "+" : ".";
  }
  if (!PULSAR) plotDebris(grid, sky.sparkle, high);
  return grid;
}

// The pulsar, put away for now (PULSAR): a star in a soft glow, its accretion disk, and a beam out
// of each pole. pulsar gives the light it shines on a point (X, Y), in em.
const PULSAR = false;

function pulsar(P, high) {
  // Where the beam points on the screen: (bx, by), reach em long. Once a turn it swings nearest to
  // us, and the star flashes.
  const ci = Math.sqrt(1 - P.flat * P.flat), ct = Math.cos(P.tilt), st = Math.sin(P.tilt);
  const along = Math.cos(P.cone) * ci - Math.sin(P.cone) * Math.sin(sweep) * P.flat, across = Math.sin(P.cone) * Math.cos(sweep);
  const seen = Math.hypot(along, across);
  const bx = (along * st + across * ct) / seen, by = (across * st - along * ct) / seen;
  const reach = P.beam * (0.5 + 0.8 * high) * seen, shine = 0.35 + 0.95 * high;
  const flash = Math.pow(Math.max(0, Math.sin(sweep)), 8) * (0.3 + 0.7 * high);
  return (X, Y) => {
    const px = X - P.x, py = Y - P.y, d = Math.hypot(px, py);
    let light = 1.4 * Math.exp(-6 * d * d) + 0.25 * Math.exp(-0.8 * d * d) * (0.5 + 0.5 * high + flash);
    // The disk, in its own plane: brightest near its inner edge, with clumps going round, and
    // brighter on the side coming towards us.
    const du = px * ct + py * st, dv = (py * ct - px * st) / P.flat;
    const rho = Math.hypot(du, dv) / P.disk;
    if (rho > 0.25 && rho < 1) {
      const around = Math.atan2(dv, du);
      const band = 1.3 * Math.min(1, (rho - 0.25) / 0.15) * Math.pow(1 - rho, 0.6);
      const clumps = 1 + 0.5 * Math.cos(P.clumps * around - P.turn * (P.clumps * orbit - 2.5 * Math.log(rho)));
      light += band * clumps * (1 + 0.3 * P.turn * Math.cos(around)) * (0.45 + 0.3 * high);
    }
    const out = Math.abs(px * bx + py * by), off = Math.abs(px * by - py * bx);
    if (out < reach) {
      const width = P.width * (1 + 0.2 * out);
      light += Math.exp(-Math.pow(off / width, 2)) * Math.pow(1 - out / reach, 0.6) * shine * (1 + flash);
    }
    return light;
  };
}

// The sparkle star, in the pulsar's place: a bright core with four long points and four short ones
// between them, growing and shrinking with the upper mids. Hits in the low mids, like a snare's,
// throw out filaments that loop up from it and drift away; hits in the treble throw out sparks;
// and the treble's hiss leaves a trail of stardust.
const sparkleSize = (S, high) => (0.55 + 0.75 * high) * (1 + 0.06 * Math.sin(clock * 2.3 + S.seed));
const ray = (along, across, length, width) => along < length ? Math.exp(-Math.pow(across / width, 2)) * Math.pow(1 - along / length, 1.3) : 0;

function sparkle(S, high) {
  const k = sparkleSize(S, high), reach = S.reach * k, shine = 0.6 + 0.6 * high;
  const c = Math.cos(S.tilt), s = Math.sin(S.tilt), half = Math.sqrt(0.5);
  return (X, Y) => {
    const px = X - S.x, py = Y - S.y, d = Math.hypot(px, py);
    const u = Math.abs(px * c + py * s), v = Math.abs(py * c - px * s);
    const p = Math.abs((px * c + py * s + py * c - px * s) * half), q = Math.abs((py * c - px * s - px * c - py * s) * half);
    const core = 1.5 * Math.exp(-Math.pow(d / (0.25 * k), 2)) + 0.25 * Math.exp(-Math.pow(d / (0.9 * k), 2));
    const points = ray(u, v, reach, 0.4) + ray(v, u, reach, 0.3) + 0.6 * (ray(p, q, reach * 0.4, 0.22) + ray(q, p, reach * 0.4, 0.22));
    return core + points * shine;
  };
}

// The debris starts from the star's middle, and each piece's random numbers come from how many
// came before it, so a song's video throws out the same as its page.
const FLARE = 0.18, RING = 0.22, MOTES = 80;
const chance = (S, i) => grain(debris.born + 0.5, S.seed + i);

// throwDebris throws out what a reading's kicks call for, as they rise past FLARE and RING.
function throwDebris(kicks) {
  const S = sky.sparkle, d = debris, flare = kicks[2], ring = Math.max(kicks[6], kicks[7]);
  if (flare > FLARE && d.was[0] <= FLARE && d.filaments.length < 4) d.filaments.push(filament(S));
  if (ring > RING && d.was[1] <= RING) for (let n = 3 + Math.floor(4 * chance(S, 9)); n > 0; n--) d.motes.push(mote(S, false));
  for (d.dust += 0.3 * beats[7]; d.dust >= 1; d.dust--) d.motes.push(mote(S, true));
  if (d.motes.length > MOTES) d.motes.splice(0, d.motes.length - MOTES);
  d.was = [flare, ring];
}

function filament(S) {
  const f = { angle: 2 * Math.PI * chance(S, 0), spread: 0.35 + 0.35 * chance(S, 1), height: 1.6 + 1.8 * chance(S, 2),
    curl: 2 * chance(S, 3) - 1, age: 0, life: 1.8 + 1.2 * chance(S, 4) };
  debris.born++;
  return f;
}

// A mote is a spark, quick and bright, or a speck of dust, slow and faint.
function mote(S, dust) {
  const a = 2 * Math.PI * chance(S, 0), speed = dust ? 0.4 + 0.8 * chance(S, 1) : 2.5 + 4 * chance(S, 1);
  const m = { x: 0.4 * Math.cos(a), y: 0.4 * Math.sin(a), vx: speed * Math.cos(a), vy: speed * Math.sin(a),
    age: 0, life: dust ? 2.5 + 1.5 * chance(S, 2) : 0.9 + 0.9 * chance(S, 2), phase: 6.3 * chance(S, 3), dust };
  debris.born++;
  return m;
}

function driftDebris(dt) {
  if (!dt) return;
  for (const m of debris.motes) {
    const drag = Math.exp(-(m.dust ? 0.3 : 1.5) * dt);
    m.age += dt;
    m.x += m.vx * dt;
    m.y += m.vy * dt;
    m.vx *= drag;
    m.vy *= drag;
  }
  for (const f of debris.filaments) f.age += dt;
  debris.motes = debris.motes.filter(m => m.age < m.life);
  debris.filaments = debris.filaments.filter(f => f.age < f.life);
}

// debrisCell is the visualiser's cell, [column, row], at (x, y) em from the star's middle, or null
// off the grid.
function debrisCell(S, x, y) {
  const col = Math.round((S.x + x) / (0.6 * cell) + (COLS - 1) / 2), row = Math.round((S.y + y) / (1.1 * cell) + (ROWS - 1) / 2);
  return row < 0 || row >= ROWS || col < 0 || col >= COLS ? null : [col, row];
}

// plotDebris draws the debris over the grid, where it outshines what is there. A filament arches
// up from the star over its first third, then lets go and drifts off, fading.
function plotDebris(grid, S, high) {
  const plot = (x, y, light) => {
    const at = debrisCell(S, x, y);
    if (!at) return;
    const [col, row] = at, k = Math.min(POINTS.length - 1, Math.max(0, Math.round(light * (POINTS.length - 1))));
    if (k > POINTS.indexOf(grid[row][col])) grid[row][col] = POINTS[k];
  };
  const base = 0.45 * sparkleSize(S, high);
  for (const f of debris.filaments) {
    const t = f.age / f.life, up = 1 - Math.pow(1 - Math.min(1, t / 0.35), 2), away = 3 * Math.max(0, t - 0.35);
    const fade = t < 0.35 ? 1 : 1 - (t - 0.35) / 0.65;
    for (let i = 0; i <= 36; i++) {
      const s = i / 36, arch = Math.sin(Math.PI * s);
      const a = f.angle + f.spread * (2 * s - 1) + 0.35 * f.curl * arch * up, r = base + f.height * arch * up + away;
      plot(r * Math.cos(a), r * Math.sin(a), 0.58 * fade * (0.7 + 0.3 * Math.sin(9 * s + 7 * f.age)));
    }
  }
  for (const m of debris.motes) {
    const fade = 1 - m.age / m.life;
    plot(m.x, m.y, m.dust ? 0.3 * fade * (0.7 + 0.3 * Math.sin(5 * m.age + m.phase)) : 0.62 * fade * (0.55 + 0.45 * Math.sin(18 * m.age + m.phase)));
  }
}

const STYLES = { bars, tunnel, cosmos };
const NAMES = Object.keys(STYLES);
let style = NAMES.indexOf("cosmos"); // the default, until the visitor picks another
let drawn = null; // the grid on the screen
try {
  const saved = NAMES.indexOf(localStorage.getItem("visualiser"));
  if (saved >= 0) style = saved;
} catch (e) {}

// "Open in...": clicking it slides out links to the song on YouTube and Spotify, which go through
// the song page's open endpoints. showOpenIn points them at a song page, or hides them without one.
$("opener").addEventListener("click", () => {
  const open = $("openin").classList.toggle("open");
  $("opener").setAttribute("aria-expanded", open);
  $("sites").style.maxWidth = open ? $("sites").scrollWidth + "px" : "";
});
function showOpenIn(page) {
  $("openin").hidden = !page;
  if (!page) return;
  for (const site of ["youtube", "spotify"]) {
    const link = new URL(page, location.href);
    link.pathname = link.pathname.replace(/\/+$/, "") + "/open/" + site;
    $(site).href = link.href;
  }
}

// The tab icon: a white ASCII ring on black that slowly swells and brightens, and settles back.
// One breath's frames are drawn once, in the visualiser's font, then shown in turn. It stays still
// for visitors who prefer less motion.
function startIcon() {
  const SIZE = 64, ACROSS = 11, DOWN = 6, FRAMES = 40, BREATH = 4000; // pixels, cells, ms
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = SIZE;
  const g = canvas.getContext("2d");
  const cellW = SIZE / ACROSS, cellH = SIZE / DOWN;
  const frames = Array.from({ length: still ? 1 : FRAMES }, (_, f) => {
    const pulse = still ? 0 : Math.sin(f / FRAMES * 2 * Math.PI);
    const radius = 2.05 + 0.3 * pulse, bright = 0.8 + 0.25 * pulse; // in em, as the cells are
    g.fillStyle = "#000";
    g.fillRect(0, 0, SIZE, SIZE);
    g.fillStyle = "#fff";
    g.font = cellH / 1.1 + 'px "JetBrains Mono", ui-monospace, Menlo, Consolas, monospace';
    g.textAlign = "center";
    g.textBaseline = "middle";
    for (let y = 0; y < DOWN; y++) {
      for (let x = 0; x < ACROSS; x++) {
        const d = Math.hypot((x - (ACROSS - 1) / 2) * 0.6, (y - (DOWN - 1) / 2) * 1.1);
        const light = Math.exp(-Math.pow((d - radius) / 0.6, 2)) * bright;
        const point = POINTS[Math.min(POINTS.length - 1, Math.round(light * (POINTS.length - 1)))];
        if (point !== " ") g.fillText(point, (x + 0.5) * cellW, (y + 0.5) * cellH);
      }
    }
    return canvas.toDataURL();
  });
  let shown = 0;
  $("icon").href = frames[0];
  if (frames.length > 1) setInterval(() => { shown = (shown + 1) % frames.length; $("icon").href = frames[shown]; }, BREATH / FRAMES);
}
document.fonts.load('10px "JetBrains Mono"').then(startIcon, startIcon);

// The big bang. When the music starts, a flash with rays bursts from the middle and falls back into
// itself, then a wave sweeps out to the edges and leaves the visualiser behind it. When the music
// stops, the wave runs back in, without the flash, and only a speck is left.
const FLASH = 0.55, SWEEP = 1.1, BORN = FLASH + SWEEP; // seconds
let awake = () => false; // whether the music is on: each page says
let birth = 0;           // seconds into the big bang: 0 before it, BORN once it is over
let rays = [], seed = 0;
let frame = 0;

function bang() {
  const n = 14 + Math.floor(Math.random() * 6);
  rays = Array.from({ length: n }, (_, i) => ({ angle: (i + 0.2 + 0.6 * Math.random()) / n * 2 * Math.PI, length: 6 + 8 * Math.random() }));
  seed = Math.random() * 100;
}

function grow(elapsed) {
  const on = awake();
  if (still) {
    birth = on ? BORN : 0;
  } else if (on) {
    if (birth === 0) bang();
    birth = Math.min(BORN, birth + elapsed);
  } else if (birth > 0 && birth < FLASH) {
    birth += elapsed; // a flash already going falls back into itself, but no wave follows
    if (birth >= FLASH) birth = 0;
  } else if (birth > 0) {
    birth -= elapsed;
    if (birth <= FLASH) birth = 0;
  }
}

// The character for a ray going out at angle a (in em, y down).
function rayLine(a) {
  const slope = Math.abs(Math.atan(Math.tan(a)));
  return slope < 0.4 ? "-" : slope > 1.2 ? "|" : Math.tan(a) > 0 ? "\\" : "/";
}

// universe covers the visualiser's grid with the big bang, as far as it has got.
function universe(grid) {
  if (birth >= BORN) return grid;
  const out = blank(), cx = (COLS - 1) / 2, cy = (ROWS - 1) / 2;
  if (birth <= 0) {
    out[cy][cx] = ".";
    return out;
  }
  const flashing = birth < FLASH, e = birth / FLASH;
  // The flash bursts out over its first third, then falls back in, faster and faster.
  const size = !flashing ? 0 : e < 0.3 ? 1 - Math.pow(1 - e / 0.3, 3) : 1 - Math.pow((e - 0.3) / 0.7, 2);
  const s = flashing ? 0 : (birth - FLASH) / SWEEP, front = bangFront(s);
  for (let y = 0; y < ROWS; y++) {
    for (let x = 0; x < COLS; x++) {
      const X = (x - cx) * 0.6 * cell, Y = (y - cy) * 1.1 * cell, d = Math.hypot(X, Y);
      if (flashing) {
        const core = 1.6 * Math.exp(-Math.pow(d / (0.35 + 2.4 * size), 2)) * (0.6 + 0.4 * size);
        let ray = 0;
        for (const r of rays) {
          const reach = r.length * size, toward = X * Math.cos(r.angle) + Y * Math.sin(r.angle);
          if (toward <= 0 || d >= reach) continue;
          const off = Math.abs(Y * Math.cos(r.angle) - X * Math.sin(r.angle));
          ray = Math.max(ray, Math.exp(-Math.pow(off / (0.24 + 0.03 * d), 2)) * Math.pow(1 - d / reach, 0.5));
        }
        if (ray > 0.35 && ray > core) out[y][x] = rayLine(Math.atan2(Y, X));
        else out[y][x] = POINTS[Math.min(POINTS.length - 1, Math.round(Math.max(core, ray * 0.6) * (POINTS.length - 1)))];
      } else {
        out[y][x] = crest(x, y, front, s) || (d < front ? grid[y][x] : " ");
      }
    }
  }
  return out;
}

// How far the big bang's wave has got, s of the way out (0 to 1), in em from the middle. It ends
// past the corners.
const waveFront = s => (Math.hypot((COLS - 1) / 2 * 0.6 * cell, (ROWS - 1) / 2 * 1.1 * cell) + 1) * (1 - Math.pow(1 - s, 2));
// The big bang's own: in cosmos mode, it goes on over the star field (vibe.go) past the window's corners.
const bangFront = s => (vibing() ? Math.max(waveFront(1), cornerReach() * cell) : waveFront(1)) * (1 - Math.pow(1 - s, 2));

// cornerReach is how far the window's farthest corner is from the middle of the visualiser, and a
// little more, in em of its cells.
function cornerReach() {
  const box = vis.getBoundingClientRect(), mx = box.left + box.width / 2, my = box.top + box.height / 2;
  return Math.hypot(Math.max(mx, innerWidth - mx), Math.max(my, innerHeight - my)) / (box.height / ROWS / 1.1) + 1;
}
// How far cell (x, y) is from the middle of the visualiser, across and down, and all told, in em.
const emAcross = x => (x - (COLS - 1) / 2) * 0.6 * cell, emDown = y => (y - (ROWS - 1) / 2) * 1.1 * cell;
const fromMiddle = (x, y) => Math.hypot(emAcross(x), emDown(y));

// The wave at cell (x, y), when its front is that far out: a band of stars and dust, fading as it
// spreads out, or "" off the band.
function crest(x, y, front, s) {
  const wave = crestLight(x, y, front, s);
  return wave > 0.2 ? POINTS[Math.min(POINTS.length - 1, Math.round(wave * (POINTS.length - 1)))] : "";
}

const crestLight = (x, y, front, s) => Math.exp(-Math.pow((fromMiddle(x, y) - front) / 0.7, 2)) * (1 - 0.6 * s) * (0.25 + 0.85 * grain(x + seed, y - seed));

// Pictures: showPicture sweeps an emoji's shape onto the visualiser with a wave like the big bang's,
// covering it. A moment after all of it is there, while the wave runs on to the edges, the
// visualiser comes back from the middle out, under a front of its own that is not seen.
const UNVEIL = 0.7; // seconds for a front to sweep out past the corners
const SHOWN = 0.1;  // seconds the whole picture stays before the visualiser comes back
const shapes = {};
let picture = null; // { grid, shown, start }: shown is when the visualiser starts coming back

function showPicture(emoji) {
  const key = emoji + COLS;
  shapes[key] = shapes[key] || shapeOf(emoji);
  picture = { grid: shapes[key], shown: uncovered(shapes[key]) + SHOWN, start: performance.now() };
  draw();
}

// uncovered says how many seconds a wave takes to go past all of a shape's points, the band of
// the wave included.
function uncovered(grid) {
  let reach = 0;
  grid.forEach((row, y) => row.forEach((ch, x) => { if (ch !== " ") reach = Math.max(reach, fromMiddle(x, y) + 1); }));
  return UNVEIL * (1 - Math.sqrt(1 - Math.min(1, reach / waveFront(1)))); // waveFront, solved for s
}

// shapeOf draws the emoji, and reads it back as the visualiser's points: brighter where it is
// brighter and more solid. Fonts sit emoji differently in their boxes, so it is drawn on a canvas
// with room around it and centred halfway between its outline's middle and its weight's, which looks
// centred: a heart's tip is slight.
function shapeOf(emoji) {
  const CW = 5, CH = 9; // pixels per cell, as tall for their width as the visualiser's cells
  const width = COLS * CW, height = ROWS * CH, canvas = document.createElement("canvas");
  canvas.width = 2 * width;
  canvas.height = 2 * height;
  const g = canvas.getContext("2d", { willReadFrequently: true });
  g.font = Math.round(height * 0.85) + 'px "Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", sans-serif';
  g.fillStyle = "#fff";
  g.textAlign = "center";
  g.textBaseline = "middle";
  g.fillText(emoji, width, height);
  const pixels = g.getImageData(0, 0, canvas.width, canvas.height).data, middle = inkMiddle(pixels, canvas.width);
  const left = Math.round(middle.x - width / 2), top = Math.round(middle.y - height / 2);
  return Array.from({ length: ROWS }, (_, y) => Array.from({ length: COLS }, (_, x) => {
    let light = 0;
    for (let py = top + y * CH; py < top + (y + 1) * CH; py++) {
      for (let px = left + x * CW; px < left + (x + 1) * CW; px++) {
        if (px < 0 || py < 0 || px >= canvas.width || py >= canvas.height) continue;
        const i = (py * canvas.width + px) * 4;
        const luma = (0.3 * pixels[i] + 0.59 * pixels[i + 1] + 0.11 * pixels[i + 2]) / 255;
        light += pixels[i + 3] / 255 * (0.35 + 0.65 * luma);
      }
    }
    return POINTS[Math.min(POINTS.length - 1, Math.round(1.2 * light / (CW * CH) * (POINTS.length - 1)))];
  }));
}

// inkMiddle is halfway between the middle of the box around what is drawn on a canvas width pixels
// wide and the middle of its weight.
function inkMiddle(pixels, width) {
  const box = { left: Infinity, right: -Infinity, top: Infinity, bottom: -Infinity }, weight = { x: 0, y: 0, total: 0 };
  for (let i = 3; i < pixels.length; i += 4) {
    const alpha = pixels[i], x = (i - 3) / 4 % width + 0.5, y = Math.floor((i - 3) / 4 / width) + 0.5;
    weight.x += alpha * x;
    weight.y += alpha * y;
    weight.total += alpha;
    if (alpha < 32) continue;
    box.left = Math.min(box.left, x);
    box.right = Math.max(box.right, x);
    box.top = Math.min(box.top, y);
    box.bottom = Math.max(box.bottom, y);
  }
  return { x: (box.left + box.right) / 4 + weight.x / weight.total / 2, y: (box.top + box.bottom) / 4 + weight.y / weight.total / 2 };
}

// unveil covers grid with the picture, between the wave sweeping it on and the front bringing the
// visualiser back behind it.
function unveil(grid) {
  if (!picture) return grid;
  const t = (performance.now() - picture.start) / 1000;
  if (t >= picture.shown + UNVEIL) picture = null;
  if (!picture || still) return picture ? picture.grid : grid;
  const s = Math.min(1, t / UNVEIL), on = waveFront(s), back = waveFront(Math.max(0, t - picture.shown) / UNVEIL);
  const covered = d => d < on && (t < picture.shown || d >= back);
  return grid.map((row, y) => row.map((ch, x) => (s < 1 && crest(x, y, on, s)) || (covered(fromMiddle(x, y)) ? picture.grid[y][x] : ch)));
}

// Climaxes: in cosmos mode, when the music comes back in full after a lull, as at a drop after a
// build-up, or grows louder than it has been in a while, a wave of light runs out from the middle
// of the visualiser and on over the star field (vibe.go). The ear hears the levels of eight bands
// in dB, the bass counting most, as a drop brings it back. Tried on songs with known drops, it
// finds nine in ten of them.
const RUSH = 2.2, SURGE = 3.5; // seconds for the wave to reach the farthest corner, and to fade
let surgeAt = -Infinity;       // when the last wave began, in seconds of performance.now()
let surgeReach = 0;            // how far it goes, in em from the middle of the visualiser
const WEIGHTS = [2, 1.5, 1, 1, 1, 1, 0.5, 0.3], WEIGHED = WEIGHTS.reduce((sum, w) => sum + w);
const CLIMAX = {
  now: 0.5, before: [6, 1.5], // seconds: what it hears now, and what it compares that with
  lift: 6,                    // dB above before, to come back
  gate: 3,                    // dB below the song's usual loudness, at most, to come back in full
  rise: 2,                    // dB above the loudest it has been, to grow louder
  memory: 90, settled: 30,    // seconds of loudness kept, and needed to know the loudest
  warm: 15, rested: 12,       // seconds heard before the first wave, and between waves
};
// The ear's loudness is the last 4 s's, each second; climax is whether it heard one last time.
const ear = { readings: [], loudness: [], seconds: 0, since: 0, climax: false, sky: null };
const vibing = () => document.body.classList.contains("vibe");
const sinceSurge = () => performance.now() / 1000 - surgeAt;

// hearClimax hears a reading of the analyser, t seconds in, and starts a wave as a climax begins.
// After a break in hearing, or for a new sky, it starts listening afresh.
function hearClimax(t) {
  const latest = ear.readings[ear.readings.length - 1];
  if (ear.sky !== sky || !latest || t - latest.t > 1) Object.assign(ear, { readings: [], loudness: [], seconds: 0, since: t, climax: false, sky });
  ear.readings.push({ t, levels: eightBands() });
  while (t - ear.readings[0].t > CLIMAX.before[0]) ear.readings.shift();
  if (t - ear.since >= ear.seconds) remember(weigh(heardBetween(t, 4, 0)));
  const climax = comesBack(t) || growsLouder(), begins = climax && !ear.climax;
  ear.climax = climax;
  if (begins && t - ear.since > CLIMAX.warm && sinceSurge() > CLIMAX.rested) startSurge();
}

// eightBands are the levels of eight bands, low to high, in dB above the analyser's floor.
function eightBands() {
  const levels = bands(32);
  return WEIGHTS.map((_, b) => 70 * (levels[4 * b] + levels[4 * b + 1] + levels[4 * b + 2] + levels[4 * b + 3]) / 4);
}

function remember(loudness) {
  ear.seconds++;
  ear.loudness.push(loudness);
  if (ear.loudness.length > CLIMAX.memory) ear.loudness.shift();
}

// Each band's level, on average, from "from" to "to" seconds ago, and the bands weighed together.
function heardBetween(t, from, to) {
  const span = ear.readings.filter(r => t - r.t <= from && t - r.t >= to);
  return WEIGHTS.map((_, b) => span.reduce((sum, r) => sum + r.levels[b], 0) / span.length);
}
const weigh = levels => levels.reduce((sum, level, b) => sum + WEIGHTS[b] * level, 0) / WEIGHED;

// comesBack says whether the music has just come back from a lull, as loud as it usually is.
function comesBack(t) {
  const now = heardBetween(t, CLIMAX.now, 0), before = heardBetween(t, ...CLIMAX.before);
  const past = lately().sort((a, b) => a - b), usual = past[Math.floor(0.7 * (past.length - 1))];
  return weigh(now.map((level, b) => Math.max(0, level - before[b]))) > CLIMAX.lift && weigh(now) >= usual - CLIMAX.gate;
}

// lately is the loudness over the last while, less the last 4 s, which it is compared with.
const lately = () => ear.loudness.slice(0, -4);

// growsLouder says whether the music is louder than it has been for a while.
function growsLouder() {
  const past = lately();
  return past.length >= CLIMAX.settled && ear.loudness[ear.loudness.length - 1] > Math.max(...past) + CLIMAX.rise;
}

function startSurge() {
  surgeAt = performance.now() / 1000;
  const em = vis.getBoundingClientRect().height / ROWS / 1.1;
  surgeReach = Math.hypot(innerWidth, innerHeight) / em;
}

const surgeFront = t => surgeReach * (1 - Math.pow(1 - Math.min(1, t / RUSH), 2)); // in em

// How brightly the wave lights a point d em from the middle, t seconds in: most at its front, then
// less and less behind it.
function surgeGlow(d, t) {
  const behind = surgeFront(t) - d;
  return Math.max(0, 1 - t / SURGE) * (behind < 0 ? Math.exp(-Math.pow(behind / 1.2, 2)) : Math.exp(-behind / 8));
}

// surge brightens the visualiser's points where the wave is, and leaves dust along its front.
function surge(grid) {
  const t = sinceSurge();
  if (t >= SURGE) return grid;
  return grid.map((row, y) => row.map((ch, x) => {
    const at = POINTS.indexOf(ch);
    if (at < 0) return ch;
    const glow = surgeGlow(fromMiddle(x, y) / cell, t);
    const lift = at > 0 ? 2.5 * glow : glow > 0.6 ? 1.8 * glow * grain(x + 3.7, y - 7.1) : 0;
    return POINTS[Math.min(POINTS.length - 1, at + Math.round(lift))];
  }));
}

function draw() {
  const now = performance.now();
  // Clamped, because background tabs run timers rarely and the scene should not leap ahead.
  const elapsed = Math.min(0.1, (now - lastDraw) / 1000);
  lastDraw = now;
  live = !!analyser && !audio.paused;
  hear(now);
  // Motion only while playing, and not for visitors who prefer less of it.
  const dt = live && !still ? elapsed : 0;
  clock += dt;
  grow(elapsed);
  drawn = surge(unveil(universe(STYLES[NAMES[style]](dt))));
  vis.textContent = render(drawn);
  shineHDR(drawn);
  $("progress").textContent = progress();
  // The waves are quick, so they get every frame the screen can show.
  const waving = (birth > 0 && birth < BORN) || (picture && !still) || sinceSurge() < SURGE;
  if (waving && !frame) frame = requestAnimationFrame(() => { frame = 0; draw(); });
}

function labelVisualiser() {
  vis.setAttribute("aria-label", "Visualiser: " + NAMES[style] + ". Press to change the style");
}

// Cosmos mode keeps the style as it is.
function switchStyle(step) {
  if (vibing()) return;
  style = (style + step + NAMES.length) % NAMES.length;
  try { localStorage.setItem("visualiser", NAMES[style]); } catch (e) {}
  labelVisualiser();
  draw();
}

function toggleArrows() {
  if (vibing()) return;
  vis.setAttribute("aria-expanded", $("visualiser").classList.toggle("open"));
}

vis.addEventListener("click", toggleArrows);
vis.addEventListener("keydown", e => {
  if (e.key === "Enter" || e.key === " ") { e.preventDefault(); toggleArrows(); }
  if (e.key === "ArrowLeft" || e.key === "ArrowRight") switchStyle(e.key === "ArrowLeft" ? -1 : 1);
});
$("prev").addEventListener("click", () => switchStyle(-1));
$("next").addEventListener("click", () => switchStyle(1));
labelVisualiser();
draw();
setInterval(draw, still ? 500 : 50);

// Volume, kept between visits. Once the audio runs through the visualiser, a gain node after the
// analyser sets it: that also works on iPhones, where the audio element's own volume is fixed, and
// the visualiser keeps seeing the full signal.
let volume = 1, gain = null;
try {
  const saved = parseFloat(localStorage.getItem("volume"));
  if (saved >= 0 && saved <= 1) volume = saved;
} catch (e) {}

function applyVolume() {
  const level = volume * volume; // closer to how loudness is heard
  if (gain) {
    gain.gain.setTargetAtTime(level, context.currentTime, 0.015);
    audio.volume = 1;
  } else {
    audio.volume = level;
  }
  $("volume").title = "volume " + Math.round(volume * 100) + "%";
}

function changeVolume(step) {
  volume = Math.round(Math.min(1, Math.max(0, volume + step)) * 10) / 10;
  try { localStorage.setItem("volume", volume); } catch (e) {}
  applyVolume();
}
$("quieter").addEventListener("click", () => changeVolume(-0.1));
$("louder").addEventListener("click", () => changeVolume(0.1));
applyVolume();

// The footer counts down to when the link stops working.
function describeExpiry() {
  if (!expires) return;
  const left = expires - Date.now();
  const hours = Math.floor(left / 3600000), minutes = Math.floor(left / 60000) % 60;
  const count = (n, unit) => n + " " + unit + (n === 1 ? "" : "s");
  $("expires").textContent = left <= 0 ? "this page has expired"
    : "this page expires in " + (hours ? count(hours, "hour") + (minutes ? ", " + count(minutes, "minute") : "")
      : minutes ? count(minutes, "minute") : "less than a minute");
}
describeExpiry();
setInterval(describeExpiry, 15000);
`
