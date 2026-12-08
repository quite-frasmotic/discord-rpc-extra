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
@font-face { font-family: "JetBrains Mono"; src: url("../fonts/JetBrainsMono-ASCII.woff2") format("woff2"); font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Regular.woff2") format("woff2"); font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Bold.woff2") format("woff2"); font-weight: 700; font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-Italic.woff2") format("woff2"); font-style: italic; font-display: swap; }
@font-face { font-family: Hactor; src: url("../fonts/Hactor-BoldItalic.woff2") format("woff2"); font-weight: 700; font-style: italic; font-display: swap; }
:root { color-scheme: dark; --bg: #0b0e13; --fg: #e6edf3; --accent: #03f807; --bad: #f85149; --line: rgba(230, 237, 243, .3); }
body { font: 16px/1.5 Hactor, ui-monospace, Menlo, Consolas, monospace; background: var(--bg); color: var(--fg); max-width: 32rem; margin: 4rem auto; padding: 0 1rem; transition: background-color 2s; }
/* The title may use the whole width of the window; on phones that is the page width anyway. */
h1 { font-size: 1.5rem; font-style: italic; line-height: 1.5; width: calc(100vw - 2rem); margin: 0 0 0 calc(50% - 50vw + 1rem); overflow-wrap: anywhere; }
h1, #artist, .state, summary { text-align: center; }
.state { color: var(--accent); font-weight: 600; }
.state.bad { color: var(--bad); }
.state, button, .button, summary { text-transform: lowercase; }
.visualiser { display: flex; justify-content: center; align-items: center; gap: .25rem; margin: 2rem 0 .5rem; }
#vis { font-family: "JetBrains Mono", ui-monospace, Menlo, Consolas, monospace; font-variant-ligatures: none; font-size: min(17.5px, 2.6vw); line-height: 1.1; margin: 0; cursor: pointer; transition: font-size 1.5s ease; }
.timeline { padding-top: .25rem; margin-bottom: 1.75rem; font-size: min(14px, 2.6vw); line-height: 1.1; white-space: pre; text-align: center; }
.inline { border: none; padding: 0; white-space: pre; }
.timeline .accent, #quieter, #louder { color: var(--accent); }
.arrow { border: none; padding: .5rem; visibility: hidden; }
.visualiser.open .arrow { visibility: visible; }
.actions { display: flex; flex-wrap: wrap; justify-content: center; gap: .75rem; }
button, .button { font: inherit; color: inherit; background: none; border: .5px solid var(--line); border-radius: 6px; padding: .25rem 1rem; cursor: pointer; text-decoration: none; }
[hidden] { display: none !important; }
summary { font-weight: 700; margin-top: 3rem; cursor: pointer; list-style: none; }
summary::-webkit-details-marker { display: none; }
summary::after { content: " +"; color: var(--accent); }
details[open] summary::after { content: " -"; }
ol { padding-left: 1.5rem; }
li { margin: .4rem 0; }
li .button { float: right; margin-left: .75rem; padding: 0 .6rem; font-size: .85rem; }
h1, #artist, .state, .timeline, .actions, details, .arrow { transition: opacity 1.5s; }
body.vibe { background-color: #000; }
body.vibe :is(h1, #artist, .state, .timeline, .actions, details, .arrow) { opacity: .4; }
body.vibe #vis { font-size: min(22.75px, calc((100vw - 5rem) / 27.1)); }
#glow { position: fixed; inset: 0; z-index: -1; overflow: hidden; pointer-events: none; opacity: 0; }
#glow span { position: absolute; left: 0; top: 0; border-radius: 50%; will-change: transform;
  background: radial-gradient(closest-side, rgba(3, 248, 7, .15), rgba(3, 248, 7, .05) 60%, transparent); }
</style></head><body>
<div id="glow" aria-hidden="true"><span></span><span></span><span></span></div>
<h1 id="title">Listen along</h1>
<p id="artist"></p>
<p id="state" class="state">Connecting</p>
<div id="visualiser" class="visualiser">
<button id="prev" class="arrow" aria-label="Previous visualiser style">&lt;</button>
<pre id="vis" role="button" tabindex="0" aria-expanded="false"></pre>
<button id="next" class="arrow" aria-label="Next visualiser style">&gt;</button>
</div>
<div class="timeline"><button id="vibe" class="inline" aria-label="Vibe mode" aria-pressed="false">vibe <span class="accent">off</span></button>  <span id="progress" aria-hidden="true"></span>  <span id="volume">vol <button id="quieter" class="inline" aria-label="Volume down">-</button> / <button id="louder" class="inline" aria-label="Volume up">+</button></span></div>
<div class="actions">
<button id="join" hidden>Join</button>
<button id="toggle" hidden>Pause</button>
<a id="songpage" class="button" target="_blank" rel="noopener" hidden>Song page</a>
<a id="download" class="button" download hidden>Download</a>
</div>
<details id="past">
<summary>Listening history</summary>
<ol id="history"></ol>
</details>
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
  if (blocked) return setState("Press Join to listen in");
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
const downloadLabel = bytes => bytes ? "download: " + size(bytes) : "download";

function clockText(seconds) {
  return Math.floor(seconds / 60) + ":" + String(Math.floor(seconds % 60)).padStart(2, "0");
}

// The progress bar. With the vibe mode switch on its left and the volume on its right, the line has
// a fixed width, about that of the buttons below it.
const BAR = 45; // characters in the whole line
function progress() {
  const length = song && song.duration ? song.duration : 0;
  const at = length ? Math.min(length, Math.max(0, target())) : 0;
  const left = length ? clockText(at) : "-:--", right = length ? clockText(length) : "-:--";
  const width = Math.max(1, BAR - $("vibe").textContent.length - $("volume").textContent.length - 4 - left.length - right.length - 4);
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
      $("icon").href = endpoint("art", { id: song.id }); // the tab icon is the song's cover
      if ("mediaSession" in navigator && window.MediaMetadata) {
        navigator.mediaSession.metadata = new MediaMetadata({
          title: song.title, artist: song.artist, album: song.album, artwork: [{ src: $("icon").href, sizes: "160x160" }],
        });
      }
      newSky(song.id);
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
$("join").addEventListener("click", () => {
  blocked = false;
  $("join").hidden = true;
  startVisualiser();
  play(); // inside the click, so the browser allows sound from here on
  describe();
});
document.addEventListener("click", () => startVisualiser());
$("toggle").addEventListener("click", () => setStopped(!stopped));

function setStopped(on) {
  stopped = on;
  if (stopped) {
    disconnect();
  } else if (song) {
    seekedAt = 0;
    load(); // a fresh connection, then sync catches up to the current position
    play();
  }
  describe();
}

// Media keys and the system's media controls work like the page's own buttons. Seeking and skipping
// stay off: the page follows someone else's playback.
if ("mediaSession" in navigator) {
  const handle = (action, handler) => { try { navigator.mediaSession.setActionHandler(action, handler); } catch (e) {} };
  handle("play", () => { if (blocked) $("join").click(); else setStopped(false); });
  handle("pause", () => setStopped(true));
  handle("stop", () => setStopped(true));
}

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
    gain = context.createGain();
    source.connect(analyser);
    analyser.connect(gain);
    gain.connect(context.destination);
    applyVolume();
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
// and churns with the mids, the ring widens with the upper mids and the stars twinkle with the
// treble. Every song gets its own sky.
const POINTS = " .:+*oO@";
let spin = 0, churn = 0, sky = null;
const calm = new Array(8).fill(0); // each band's recent average, to pick out beats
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
    ring: { x: spots[2] + between(-1.5, 1.5), y: between(-2.5, 2.5), size: between(1.2, 1.9), squash: between(0.75, 1.3) },
  };
  sky.stars = Array.from({ length: 28 + Math.floor(random() * 16) }, (_, i) => ({
    x: Math.floor(random() * COLS), y: Math.floor(random() * ROWS), size: between(0.3, 1), band: 5 + i % 3, phase: random() * 7,
  }));
}
newSky("");

function cosmos(dt) {
  // Each band's level, plus a kick when it jumps above its recent average, so beats stand out.
  const l = bands(8).map((level, b) => {
    const beat = Math.max(0, level - calm[b]) * 2.5;
    if (live) calm[b] += (level - calm[b]) * 0.15;
    return Math.min(1, punch(level) + beat);
  });
  const bass = Math.max(l[0], l[1]), low = l[2], mid = (l[3] + l[4]) / 2, high = l[5];
  const { galaxy: G, nebula: N, ring: R } = sky;
  spin += dt * (0.2 + 1.5 * bass);
  churn += dt * (0.2 + 1.6 * mid);
  const radius = G.size * (0.65 + 0.7 * bass), wind = G.wind + 3.5 * low;
  const cloud = N.size * (0.6 + 0.8 * mid), ring = R.size * (0.7 + 1.1 * high);
  const grid = blank();
  for (let y = 0; y < ROWS; y++) {
    for (let x = 0; x < COLS; x++) {
      // In em, so round shapes stay round in tall character cells.
      const X = (x - (COLS - 1) / 2) * 0.6, Y = (y - (ROWS - 1) / 2) * 1.1;
      // Galaxy: a bright core and spiral arms, tilted and seen at an angle.
      const gx = X - G.x, gy = Y - G.y;
      const u = gx * G.cos + gy * G.sin, v = (gy * G.cos - gx * G.sin) / G.flat;
      const r = Math.hypot(u, v) / radius;
      const arm = Math.pow(0.5 + 0.5 * Math.cos(G.arms * Math.atan2(v, u) - G.turn * (wind * Math.log(r + 0.1) + spin)), 2);
      let light = (1.3 * Math.exp(-r * r * 12) + 1.5 * Math.exp(-2.4 * r) * arm) * (0.4 + 0.8 * bass);
      // Nebula: a wispy cloud with gaps, which keeps changing shape.
      const dx = X - N.x, dy = Y - N.y;
      const nx = (dx * N.cos + dy * N.sin) / cloud, ny = (dy * N.cos - dx * N.sin) / (cloud * N.stretch);
      const swirl = Math.sin(nx * 2.6 * N.f[0] + ny * 1.3 + churn + N.phase) * Math.cos(ny * 3.1 * N.f[1] - nx * 0.9 - 0.6 * churn)
        + 0.6 * Math.sin((nx - ny) * 4.2 * N.f[2] + 1.4 * churn);
      light += Math.exp(-0.8 * (nx * nx + ny * ny)) * Math.max(0, 0.2 + 0.45 * swirl) * (0.35 + 0.9 * mid);
      // Ring nebula around a small star.
      const d = Math.hypot(X - R.x, (Y - R.y) / R.squash);
      light += (Math.exp(-Math.pow((d - ring) / 0.45, 2)) + 0.8 * Math.exp(-4 * d * d)) * (0.3 + 0.9 * high);
      light += (grain(x, y) - 0.5) * 0.1;
      grid[y][x] = POINTS[Math.min(POINTS.length - 1, Math.max(0, Math.round(light * (POINTS.length - 1))))];
    }
  }
  for (const star of sky.stars) {
    if (grid[star.y][star.x] !== " ") continue;
    const glow = star.size * (0.25 + 1.4 * l[star.band]) * (0.85 + 0.15 * Math.sin(clock * 2 + star.phase));
    grid[star.y][star.x] = glow > 0.75 ? "*" : glow > 0.45 ? "+" : ".";
  }
  return render(grid);
}

const STYLES = { bars, tunnel, cosmos };
const NAMES = Object.keys(STYLES);
let style = NAMES.indexOf("cosmos"); // the default, until the visitor picks another
try {
  const saved = NAMES.indexOf(localStorage.getItem("visualiser"));
  if (saved >= 0) style = saved;
} catch (e) {}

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
    gain.gain.value = level;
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

// Vibe mode: a black page, dimmed text and buttons, a bigger visualiser, and a soft glow of the
// accent colour drifting at the pace of a lava lamp. The glow slows down and fades out whenever the
// music stops (nothing playing, paused or buffering) and when vibe mode is turned off.
const blobs = [...document.querySelectorAll("#glow span")].map((element, i) => {
  const size = [70, 60, 55][i]; // vmax
  element.style.width = element.style.height = size + "vmax";
  return {
    element, size,
    home: [[0.3, 0.35], [0.7, 0.6], [0.5, 0.8]][i],       // fraction of the window
    periods: [[41, 53, 37], [47, 31, 43], [59, 43, 29]][i], // seconds per sway across, up and down, and per swell
  };
});
let glowTime = 0, glowSpeed = 0, glowLevel = 0, glowLast = 0, glowRunning = false;

function glowFrame(now) {
  const dt = Math.min(0.1, (now - glowLast) / 1000);
  glowLast = now;
  const on = document.body.classList.contains("vibe") && !audio.paused && audio.readyState >= 3;
  // Ease towards moving and shown, or towards still and gone, over a few seconds.
  const ease = 1 - Math.exp(-dt / 1.5);
  glowSpeed += ((on ? 1 : 0) - glowSpeed) * ease;
  glowLevel += ((on ? 1 : 0) - glowLevel) * ease;
  if (!on && glowLevel < 0.003) {
    glowRunning = false;
    glowSpeed = glowLevel = 0;
    $("glow").style.opacity = 0;
    return;
  }
  if (!still) glowTime += dt * glowSpeed;
  const unit = Math.max(innerWidth, innerHeight) / 100; // 1vmax in pixels
  const swirl = glowTime * 2 * Math.PI / 120; // the whole glow turns once every two minutes
  for (const b of blobs) {
    const sway = period => Math.sin(2 * Math.PI * glowTime / period + b.home[0] * 9);
    // Sway around the blob's home, then swirl around the middle of the window.
    const x = (b.home[0] - 0.5) * innerWidth + 18 * unit * sway(b.periods[0]);
    const y = (b.home[1] - 0.5) * innerHeight + 14 * unit * sway(b.periods[1]);
    const left = innerWidth / 2 + x * Math.cos(swirl) - y * Math.sin(swirl) - b.size * unit / 2;
    const top = innerHeight / 2 + x * Math.sin(swirl) + y * Math.cos(swirl) - b.size * unit / 2;
    b.element.style.transform = "translate(" + left + "px, " + top + "px) scale(" + (1 + 0.15 * sway(b.periods[2])) + ")";
  }
  $("glow").style.opacity = glowLevel;
  requestAnimationFrame(glowFrame);
}

function startGlow() {
  if (glowRunning) return;
  glowRunning = true;
  glowLast = performance.now();
  requestAnimationFrame(glowFrame);
}

function setVibe(on) {
  document.body.classList.toggle("vibe", on);
  $("vibe").setAttribute("aria-pressed", on);
  $("vibe").querySelector(".accent").textContent = on ? "on " : "off"; // the same width either way
  try { localStorage.setItem("vibe", on ? "on" : ""); } catch (e) {}
  startGlow();
}
$("vibe").addEventListener("click", () => setVibe(!document.body.classList.contains("vibe")));
audio.addEventListener("playing", startGlow);
try { if (localStorage.getItem("vibe")) setVibe(true); } catch (e) {}

poll();
</script>
</body></html>
`
