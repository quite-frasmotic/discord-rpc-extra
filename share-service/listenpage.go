package main

// listenPage is the listen along page. It is styled like statusPage. Song details come from tags,
// so the script only ever inserts them as text.
//
// Browsers only allow sound after a click unless the visitor has allowed autoplay for the site,
// so the page tries to start by itself and shows a Join button if that is refused.
const listenPage = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Listen along</title>
<link id="icon" rel="icon" href="data:,">
<style>
:root { color-scheme: light dark; --bg:#fff; --fg:#1f2328; --ok:#1a7f37; --bad:#cf222e; }
@media (prefers-color-scheme: dark) { :root { --bg:#0d1117; --fg:#e6edf3; --ok:#3fb950; --bad:#f85149; } }
body { font: 16px/1.5 system-ui, sans-serif; background: var(--bg); color: var(--fg); max-width: 32rem; margin: 4rem auto; padding: 0 1rem; }
.head { display: flex; align-items: center; justify-content: center; gap: .75rem; }
#artist, .state, h1, h2 { text-align: center; }
h1 { font-size: 1.5rem; line-height: 1.5; margin: 0; min-width: 0; overflow-wrap: anywhere; }
#art { width: 2.25rem; height: 2.25rem; object-fit: cover; flex: none; }
.state { color: var(--ok); font-weight: 600; }
.state.bad { color: var(--bad); }
.visualiser { display: flex; justify-content: center; align-items: center; gap: .25rem; margin: 2rem 0 .5rem; }
#vis, #progress { font-family: ui-monospace, Menlo, Consolas, monospace; font-size: min(14px, 2.6vw); line-height: 1.1; margin: 0; }
#vis { cursor: pointer; }
#progress { text-align: center; margin-bottom: 2rem; }
.arrow { font-family: ui-monospace, Menlo, Consolas, monospace; border: none; padding: .5rem; visibility: hidden; }
.visualiser.open .arrow { visibility: visible; }
.actions { display: flex; justify-content: center; gap: .75rem; }
button, .button { font: inherit; color: inherit; background: none; border: 1px solid; border-radius: 6px; padding: .25rem 1rem; cursor: pointer; text-decoration: none; }
[hidden] { display: none !important; }
h2 { font-size: 1rem; margin-top: 3rem; }
ol { padding-left: 1.5rem; }
li { margin: .4rem 0; }
li .button { float: right; margin-left: .75rem; padding: 0 .6rem; font-size: .85rem; }
</style></head><body>
<div class="head"><img id="art" alt="" hidden><h1 id="title">Listen along</h1></div>
<p id="artist"></p>
<p id="state" class="state">Connecting</p>
<div id="visualiser" class="visualiser">
<button id="prev" class="arrow" aria-label="Previous visualiser style">&lt;</button>
<pre id="vis" role="button" tabindex="0" aria-expanded="false"></pre>
<button id="next" class="arrow" aria-label="Next visualiser style">&gt;</button>
</div>
<pre id="progress" aria-hidden="true"></pre>
<div class="actions">
<button id="join" hidden>Join</button>
<button id="toggle" hidden>Pause</button>
<a id="songpage" class="button" target="_blank" rel="noopener" hidden>Song page</a>
<a id="download" class="button" download hidden>Download</a>
</div>
<h2>Listening history</h2>
<ol id="history"></ol>
<audio id="audio" preload="auto"></audio>
<script>
"use strict";
const $ = id => document.getElementById(id);
const audio = $("audio");
const base = location.pathname.replace(/\/+$/, "");
const endpoint = (name, extra) => base + "/" + name + location.search + (extra ? "&" + new URLSearchParams(extra) : "");

const MODES = ["raw", "flac", "mp3"]; // the original first, transcodes only if it will not play
let song = null;      // latest state from the server
let received = 0;     // performance.now() when it arrived
let mode = 0;
let offset = 0;       // where a transcoded stream starts, in seconds
let loadedAt = 0;
let seekedAt = 0;
let blocked = false;
let over = false;     // the link expired
let stopped = false;  // the visitor pressed Pause

const target = () => song.positionMs / 1000 + (song.paused ? 0 : (performance.now() - received) / 1000 * song.playbackRate);

function setState(message, bad) {
  $("state").textContent = message;
  $("state").classList.toggle("bad", !!bad);
}

function describe() {
  $("toggle").hidden = !song || blocked;
  $("toggle").textContent = stopped ? "Play" : "Pause";
  if (!song) return setState("Nothing is playing right now");
  if (blocked) return setState("Press Join to hear it");
  if (stopped) return setState("Press Play to listen along again");
  const how = MODES[mode] === "raw" ? quality(song) || "original quality" : "converted for this browser";
  setState((song.paused ? "Paused" : "Listening along") + " - " + how);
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
const downloadLabel = bytes => bytes ? "Download - " + size(bytes) : "Download";

function clockText(seconds) {
  return Math.floor(seconds / 60) + ":" + String(Math.floor(seconds % 60)).padStart(2, "0");
}

// A text progress bar as wide as the visualiser.
function progress() {
  const length = song && song.duration ? song.duration : 0;
  const at = length ? Math.min(length, Math.max(0, target())) : 0;
  const left = length ? clockText(at) : "-:--", right = length ? clockText(length) : "-:--";
  const width = COLS - left.length - right.length - 4;
  const filled = Math.round(at / (length || 1) * width);
  const bar = filled > 0 ? "=".repeat(filled - 1) + (filled < width ? ">" : "=") : "";
  return left + " [" + bar + ".".repeat(width - filled) + "] " + right;
}

function load() {
  offset = MODES[mode] === "raw" ? 0 : Math.max(0, Math.floor(target()));
  loadedAt = performance.now();
  const extra = { id: song.id };
  if (MODES[mode] !== "raw") { extra.mode = MODES[mode]; extra.offset = offset; }
  audio.src = endpoint("audio", extra);
}

function play() {
  audio.play().then(() => { blocked = false; $("join").hidden = true; startVisualiser(); describe(); })
    .catch(err => {
      if (err.name !== "NotAllowedError") return; // load errors arrive as "error" events
      blocked = true;
      $("join").hidden = false;
      describe();
    });
}

// Drops the audio connection, so nothing more is downloaded.
function disconnect() {
  audio.pause();
  audio.removeAttribute("src");
  audio.load();
}

function sync() {
  if (!song || !audio.getAttribute("src")) return;
  audio.playbackRate = song.playbackRate;
  const raw = MODES[mode] === "raw";
  const want = target();
  if (audio.readyState >= 1 && !audio.seeking) {
    const drift = Math.abs(offset + audio.currentTime - want);
    const now = performance.now();
    if (raw && drift > 1.5 && now - seekedAt > 3000) {
      seekedAt = now;
      audio.currentTime = Math.max(0, want);
    } else if (!raw && drift > 4 && now - loadedAt > 10000) {
      load();
    }
  }
  if (song.paused || (song.duration && want >= song.duration)) audio.pause();
  else if (audio.paused && !blocked) play();
}

function show(next) {
  const changed = !song || !next || song.id !== next.id;
  song = next;
  received = performance.now();
  if (changed) {
    mode = 0;
    seekedAt = 0;
    $("art").hidden = true;
    $("songpage").hidden = $("download").hidden = !song;
    $("title").textContent = song ? song.title : "Listen along";
    $("artist").textContent = song ? song.artist : "";
    document.title = song ? song.artist + " - " + song.title : "Listen along";
    if (!song) {
      $("icon").href = "data:,";
      disconnect();
    } else {
      $("songpage").href = song.songPage;
      $("download").href = endpoint("download", { id: song.id });
      $("download").textContent = downloadLabel(song.size);
      $("art").src = $("icon").href = endpoint("art", { id: song.id }); // the tab icon is the cover too
      if (song.contentType && !audio.canPlayType(song.contentType) && !/flac|mpeg|mp4|ogg|wav/.test(song.contentType)) mode = 1;
      if (stopped) disconnect();
      else load();
    }
  }
  describe();
  sync();
}

async function poll() {
  try {
    const started = performance.now();
    const res = await fetch(endpoint("state"), { cache: "no-store" });
    if (res.status === 403 || res.status === 410) {
      show(null);
      over = true;
      setState("This link has expired. Open Listen Along from Discord again.", true);
      return;
    }
    if (!res.ok) throw new Error(res.status);
    const next = (await res.json()).song;
    if (next && !next.paused) next.positionMs += (performance.now() - started) / 2 * next.playbackRate;
    show(next);
  } catch (e) {
    setState("Connection lost, retrying", true);
  }
  setTimeout(poll, 2000);
}

audio.addEventListener("loadedmetadata", sync);
audio.addEventListener("error", () => {
  if (!song || over || !audio.getAttribute("src")) return;
  if (mode < MODES.length - 1) { mode++; load(); describe(); sync(); }
  else setState("This browser cannot play this song", true);
});
$("art").addEventListener("load", () => { $("art").hidden = false; });
$("join").addEventListener("click", () => {
  blocked = false;
  $("join").hidden = true;
  startVisualiser();
  play(); // inside the click, so the browser allows sound from here on
  describe();
});
document.addEventListener("click", () => startVisualiser());
$("toggle").addEventListener("click", () => {
  stopped = !stopped;
  if (stopped) {
    disconnect();
  } else {
    seekedAt = 0;
    load(); // a fresh connection, then sync catches up to the current position
    play();
  }
  describe();
});

// Listening history: the songs actually heard on this page, kept for this tab.
const historyKey = "history:" + base;
let heard = [];
try { heard = JSON.parse(sessionStorage.getItem(historyKey)) || []; } catch (e) {}

function renderHistory() {
  $("history").replaceChildren(...heard.slice().reverse().map(h => {
    const item = document.createElement("li");
    item.value = h.n;
    const save = document.createElement("a");
    save.className = "button";
    save.download = "";
    save.href = endpoint("download", { id: h.id });
    save.textContent = downloadLabel(h.size);
    item.append(save, h.time + "  " + h.artist + " - " + h.title);
    return item;
  }));
}

audio.addEventListener("playing", () => {
  const last = heard[heard.length - 1];
  if (!song || (last && last.id === song.id)) return;
  heard.push({ n: last ? last.n + 1 : 1, id: song.id, title: song.title, artist: song.artist, size: song.size,
    time: new Date().toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) });
  heard = heard.slice(-200);
  try { sessionStorage.setItem(historyKey, JSON.stringify(heard)); } catch (e) {}
  renderHistory();
});
renderHistory();

// ASCII visualiser. Clicking it shows arrows that switch between the styles; the choice is kept.
const COLS = 45, ROWS = 13; // odd, so the tunnel has a middle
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
    bins = new Uint8Array(analyser.frequencyBinCount);
    const source = context.createMediaElementSource(audio);
    source.connect(analyser);
    analyser.connect(context.destination);
  };
  context.resume().then(connect, () => {});
  connect();
}

// Levels from 0 to 1 in n bands, spaced logarithmically from about 40 Hz so the bass does not
// take up the whole width. All zero while nothing plays.
function bands(n) {
  const levels = new Array(n).fill(0);
  if (!live) return levels;
  const low = 2, high = bins.length * 0.75;
  let from = low;
  for (let b = 0; b < n; b++) {
    const to = Math.max(from + 1, Math.round(low * Math.pow(high / low, (b + 1) / n)));
    let peak = 0;
    for (let i = from; i < to; i++) peak = Math.max(peak, bins[i]);
    levels[b] = peak / 255;
    from = to;
  }
  return levels;
}

// Most music keeps every band fairly high, so stretch the part of the range where it moves.
const punch = level => Math.min(1, Math.max(0, (level - 0.3) / 0.6));
const blank = () => Array.from({ length: ROWS }, () => new Array(COLS).fill(" "));
const render = grid => grid.map(row => row.join("")).join("\n");

// Bars: one column per band.
function bars() {
  const levels = bands(COLS).map(level => level * ROWS);
  const lines = [];
  for (let row = ROWS - 1; row >= 0; row--) {
    lines.push(levels.map(l => l > row + 0.5 ? "|" : l > row ? ":" : row === 0 ? "." : " ").join(""));
  }
  return lines.join("\n");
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
    const cx = (COLS - 1) / 2 + 5 * Math.sin(clock * 0.4) * Math.max(0, 1 - size), cy = (ROWS - 1) / 2;
    const x0 = Math.round(cx - size * (COLS - 1) / 2), x1 = Math.round(cx + size * (COLS - 1) / 2);
    const y0 = Math.round(cy - size * (ROWS - 1) / 2), y1 = Math.round(cy + size * (ROWS - 1) / 2);
    const weight = Math.min(4, Math.floor((1 - depth / FRAMES) * (0.4 + 0.6 * level) * 5));
    for (let x = x0 + 1; x < x1; x++) { put(x, y0, EDGE[weight]); put(x, y1, EDGE[weight]); }
    for (let y = y0 + 1; y < y1; y++) { put(x0, y, SIDE[weight]); put(x1, y, SIDE[weight]); }
    for (const [x, y] of [[x0, y0], [x1, y0], [x0, y1], [x1, y1]]) put(x, y, CORNER[weight]);
  }
  return render(grid);
}

// Cosmos: a grid of points of different sizes forming a galaxy, a nebula, a ring nebula and stars.
// The galaxy grows with the bass and winds its arms tighter with the low mids, the nebula swells
// and churns with the mids, the ring widens with the upper mids and the stars twinkle with the treble.
const POINTS = " .:+*oO@";
let spin = 0, churn = 0;
const grain = (x, y) => { const s = Math.sin(x * 12.9898 + y * 78.233) * 43758.5453; return s - Math.floor(s); };
let seed = 2026;
const random = () => (seed = seed * 16807 % 2147483647) / 2147483647; // seeded, so the sky never changes
const stars = Array.from({ length: 36 }, (_, i) => ({
  x: Math.floor(random() * COLS), y: Math.floor(random() * ROWS), size: 0.3 + 0.7 * random(), band: 5 + i % 3, phase: random() * 7,
}));

function cosmos(dt) {
  const l = bands(8).map(punch);
  const bass = Math.max(l[0], l[1]), low = l[2], mid = (l[3] + l[4]) / 2, high = l[5];
  spin += dt * (0.25 + 0.75 * bass);
  churn += dt * (0.2 + 0.8 * mid);
  const radius = 4.2 * (0.8 + 0.4 * bass), wind = 2.2 + 2.6 * low;
  const cloud = 4.2 * (0.75 + 0.45 * mid), ring = 1.5 * (0.85 + 0.6 * high);
  const grid = blank();
  for (let y = 0; y < ROWS; y++) {
    for (let x = 0; x < COLS; x++) {
      // In em, so round shapes stay round in tall character cells.
      const X = (x - (COLS - 1) / 2) * 0.6, Y = (y - (ROWS - 1) / 2) * 1.1;
      // Galaxy: a bright core and two spiral arms, tilted and seen at an angle.
      const gx = X + 6, gy = Y - 0.3;
      const u = gx * 0.95 + gy * 0.3, v = (gy * 0.95 - gx * 0.3) / 0.7;
      const r = Math.hypot(u, v) / radius;
      const arm = Math.pow(0.5 + 0.5 * Math.cos(2 * Math.atan2(v, u) - wind * Math.log(r + 0.1) - spin), 2);
      let light = (1.3 * Math.exp(-r * r * 12) + 1.5 * Math.exp(-2.4 * r) * arm) * (0.55 + 0.45 * bass);
      // Nebula: a wispy cloud with gaps, which keeps changing shape.
      const nx = (X - 4.6) / cloud, ny = (Y + 2) / cloud;
      const swirl = Math.sin(nx * 2.6 + ny * 1.3 + churn) * Math.cos(ny * 3.1 - nx * 0.9 - 0.6 * churn) + 0.6 * Math.sin((nx - ny) * 4.2 + 1.4 * churn);
      light += Math.exp(-(0.8 * nx * nx + 1.6 * ny * ny)) * Math.max(0, 0.2 + 0.45 * swirl) * (0.5 + 0.5 * mid);
      // Ring nebula around a small star.
      const d = Math.hypot(X - 9.4, Y - 3.6);
      light += (Math.exp(-Math.pow((d - ring) / 0.45, 2)) + 0.8 * Math.exp(-4 * d * d)) * (0.4 + 0.6 * high);
      light += (grain(x, y) - 0.5) * 0.1;
      grid[y][x] = POINTS[Math.min(POINTS.length - 1, Math.max(0, Math.round(light * (POINTS.length - 1))))];
    }
  }
  for (const star of stars) {
    if (grid[star.y][star.x] !== " ") continue;
    const glow = star.size * (0.35 + 0.9 * l[star.band]) * (0.85 + 0.15 * Math.sin(clock * 2 + star.phase));
    grid[star.y][star.x] = glow > 0.75 ? "*" : glow > 0.45 ? "+" : ".";
  }
  return render(grid);
}

const STYLES = { bars, tunnel, cosmos };
const NAMES = Object.keys(STYLES);
let style = 0;
try { style = Math.max(0, NAMES.indexOf(localStorage.getItem("visualiser"))); } catch (e) {}

function draw() {
  const now = performance.now();
  live = !!analyser && !audio.paused;
  if (live) analyser.getByteFrequencyData(bins);
  // Motion only while playing, and not for visitors who prefer less of it. Clamped, because
  // background tabs run timers rarely and the scene should not leap ahead.
  const dt = live && !still ? Math.min(0.1, (now - lastDraw) / 1000) : 0;
  lastDraw = now;
  clock += dt;
  vis.textContent = STYLES[NAMES[style]](dt);
  $("progress").textContent = progress();
}

function labelVisualiser() {
  vis.setAttribute("aria-label", "Visualiser: " + NAMES[style] + ". Press to change the style");
}

function switchStyle(step) {
  style = (style + step + NAMES.length) % NAMES.length;
  try { localStorage.setItem("visualiser", NAMES[style]); } catch (e) {}
  labelVisualiser();
  draw();
}

function toggleArrows() {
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

poll();
</script>
</body></html>
`
