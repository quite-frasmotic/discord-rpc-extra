package main

// Cosmos mode ("vibe" in the code), on both pages: the page goes black and everything but the song's
// title and artist fades away. The visualiser sharpens to twice its resolution, the cosmos spills
// out past its edges, and its stars spread out over the rest of the page as a field of twinkling
// stars and constellations, which climaxes in the music light up (see surge in pages.go). Clicking
// anywhere, or Escape, ends it. It is kept for next time, and comes back once the music plays.

const vibeStyle = `#vibe .cosmos { font-style: italic; }
/* "cosmos" shimmers in the accent colour, a letter at a time, and turning cosmos mode on lights all
   the letters up one after another. --i is each letter's place. */
#vibe .cosmos span { color: var(--accent); animation: shimmer 4s ease-in-out calc(var(--i) * .3s) infinite; }
#vibe.wave span span { animation: light .6s ease-in-out calc(var(--i) * 45ms); }
@keyframes shimmer { 0%, 100% { color: rgba(var(--accent-rgb), .55); } 50% { color: var(--accent); text-shadow: 0 0 .4em rgba(var(--accent-rgb), .6); } }
@media (prefers-reduced-motion: reduce) { #vibe .cosmos span { animation: none; } }
@keyframes light { 40% { color: var(--accent); text-shadow: 0 0 .5em rgba(var(--accent-rgb), .7); } }
h1, #artist { transition: color 1.5s; }
.state, .timeline, .actions, details, footer { transition: opacity 1.5s, visibility 1.5s; }
html:has(body.vibe) { background-color: #000; overflow: hidden; } /* what is hidden still takes room below */
html:has(body.settling) { overflow: hidden; } /* while the visualiser shrinks back, after cosmos mode */
/* The visualiser at the resolution it is leaving, fading out over the new one. */
#ghost { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); pointer-events: none; transition: opacity .9s ease; }
body.vibe :is(h1, #artist) { color: var(--accent); }
body.vibe :is(.state, .timeline, .actions, details, footer), body.vibe .visualiser .arrow { opacity: 0; visibility: hidden; }
body.vibe #vis { cursor: inherit; }
#field { position: fixed; inset: 0; width: 100%; height: 100%; z-index: -1; pointer-events: none; }
`

const vibeScript = `// The visualiser switches resolution at a font size where its cells stay the same size on the
// screen, crossfading from the old resolution to the new, while its font eases to its new size.
// In cosmos mode the cosmos spills SPILL of the usual cells past each edge, which negative margins
// keep from moving anything else.
const vibeFont = () => Math.min(14, (innerWidth - 48) / ((2 * BASE_COLS - 1) * 0.6)); // in px
const SPILL = { cols: 8, rows: 5 }, FADE = 900; // ms
const ghost = vis.cloneNode(false);
let fading = null, faded = 0; // the resolution the ghost shows while it fades, and its timer

ghost.id = "ghost";
ghost.hidden = true;
ghost.setAttribute("aria-hidden", "true");
for (const name of ["role", "tabindex", "aria-expanded", "aria-label"]) ghost.removeAttribute(name);
$("visualiser").append(ghost);

function sharpen(fine) {
  const before = { cell, COLS, ROWS }, size = parseFloat(getComputedStyle(vis).fontSize);
  const k = fine ? 2 : 1, spill = fine && NAMES[style] === "cosmos" ? SPILL : { cols: 0, rows: 0 };
  cell = 1 / k;
  COLS = (BASE_COLS - 1 + 2 * spill.cols) * k + 1;
  ROWS = (BASE_ROWS - 1 + 2 * spill.rows) * k + 1;
  picture = null; // drawn for the other resolution
  vis.classList.add("snap");
  vis.classList.toggle("fine", fine);
  vis.style.fontSize = size * cell / before.cell + "px";
  vis.style.margin = spill.cols ? (0.55 - 2 * spill.rows * 1.1) + "em " + -2 * spill.cols * 0.6 + "em" : "";
  draw();
  crossFade(before);
  void vis.offsetWidth; // takes the new size before transitions come back
  vis.classList.remove("snap");
  vis.style.opacity = "";
}

// crossFade fades the ghost, at the old resolution, out over the visualiser at the new one.
function crossFade(before) {
  if (still) return;
  const started = !fading;
  fading = before;
  ghost.hidden = false;
  vis.style.opacity = 0;
  ghost.style.transition = "none";
  ghost.style.opacity = 1;
  paintGhost();
  void ghost.offsetWidth;
  ghost.style.transition = "";
  ghost.style.opacity = 0;
  clearTimeout(faded);
  faded = setTimeout(() => { fading = null; ghost.hidden = true; ghost.textContent = ""; }, FADE);
  if (started) requestAnimationFrame(fadeFrame);
}

function fadeFrame() {
  if (!fading) return;
  draw();
  paintGhost();
  requestAnimationFrame(fadeFrame);
}

// paintGhost draws the visualiser as it is now at the old resolution, at the size it would have.
function paintGhost() {
  const now = { cell, COLS, ROWS };
  ({ cell, COLS, ROWS } = fading);
  try { ghost.textContent = render(surge(universe(STYLES[NAMES[style]](0)))); } finally { ({ cell, COLS, ROWS } = now); }
  ghost.style.fontSize = parseFloat(getComputedStyle(vis).fontSize) * fading.cell / cell + "px";
}

// The switch reads "cosmos mode on" or "cosmos mode off", one element per letter so that turning it on
// can light them up one after another. "on " keeps the progress line the same length as "off".
function labelVibe(on) {
  let i = 0;
  const letters = (text, className) => {
    const part = document.createElement("span");
    if (className) part.className = className;
    for (const ch of text) {
      const letter = document.createElement("span");
      letter.textContent = ch;
      letter.style.setProperty("--i", i++);
      part.append(letter);
    }
    return part;
  };
  $("vibe").replaceChildren(letters("cosmos", "cosmos"), letters(" mode "), letters(on ? "on " : "off", "switch"));
}

const SETTLE = 1500; // ms: the visualiser's font size transition
let settled = 0; // the timer for the page to settle after cosmos mode

function setVibe(on) {
  if (!on && vibing()) settle();
  if (on !== cell < 1) sharpen(on);
  if (on) scrollTo({ top: 0, behavior: still ? "auto" : "smooth" });
  document.body.classList.toggle("vibe", on);
  vis.style.fontSize = on ? vibeFont() + "px" : "";
  $("visualiser").classList.remove("open");
  vis.setAttribute("aria-expanded", false);
  $("vibe").setAttribute("aria-pressed", on);
  $("vibe").classList.toggle("wave", on && !still);
  labelVibe(on);
  try { localStorage.setItem("vibe", on ? "on" : ""); } catch (e) {}
  startField();
}

labelVibe(false); // in letters, so that "cosmos" shimmers
// settle keeps the page from scrolling while the visualiser shrinks back, which it would for a moment.
function settle() {
  document.body.classList.add("settling");
  clearTimeout(settled);
  settled = setTimeout(() => document.body.classList.remove("settling"), SETTLE);
}

$("vibe").addEventListener("click", () => setVibe(true));
// Any press ends it, on pointerdown, as Safari drops clicks on the visualiser, whose text changes
// between press and release. The click that follows goes no further, so it does not press what is under it.
let endingVibe = false;
document.addEventListener("pointerdown", e => {
  endingVibe = vibing() && e.button === 0;
  if (endingVibe) setVibe(false);
}, true);
document.addEventListener("click", e => {
  if (!endingVibe) return;
  endingVibe = false;
  e.stopPropagation();
}, true);
document.addEventListener("keydown", e => { if (e.key === "Escape" && vibing()) setVibe(false); });
addEventListener("resize", () => { if (vibing()) vis.style.fontSize = vibeFont() + "px"; });
// Without its controls, a page waiting for Play or Join would be stuck, so it waits for the music.
audio.addEventListener("playing", () => {
  try { if (localStorage.getItem("vibe") && !vibing()) setVibe(true); } catch (e) {}
}, { once: true });

// The star field: stars spread over the whole window in the visualiser's cells, lined up with them
// on every frame. A dusty band of the Milky Way crosses it, with a few clusters, constellations
// joined by faint lines, and stars scattered everywhere, all twinkling slowly, while patches of
// shimmer drift over them. Now and then one glints in the accent colour. Stars are kept in cells from the middle of the visualiser, laid out
// for the window's size; the field spreads out from the visualiser and back again.
const field = $("field"), pen = field.getContext("2d");
let stars = [], starAt = new Set(), laidOut = "", glints = new Map(); // glints: star to when it began, in seconds
let spread = 0, fieldClock = 0, fieldLast = 0, fieldRunning = false, ink = null;
const GLINT = 4; // seconds

// Shimmer: where three slow ripples, each going its own way, crest together, a soft patch of light
// gathers and drifts on, so that stars near each other brighten, glow and scintillate together.
const RIPPLES = Array.from({ length: 3 }, (_, i) => {
  const angle = (i + 0.6 * Math.random()) * 2 * Math.PI / 3;
  return { u: Math.cos(angle), v: Math.sin(angle), size: 2.5 + 2 * Math.random(), speed: 0.3 + 0.25 * Math.random(), phase: 7 * Math.random() };
});

// shimmer is how much a patch lights a point x, y em from the middle of the visualiser: 0 to 1.
const shimmer = (x, y) => RIPPLES.reduce((light, r) => light * (0.5 + 0.5 * Math.sin((x * r.u + y * r.v) / r.size - fieldClock * r.speed + r.phase)), 1);

// Constellations, as stars ([x, y, 1 if bright]) and the lines between them, y down.
const CONSTELLATIONS = [
  { stars: [[0, .6, 1], [1, .3, 1], [2, .25, 1], [3, .35], [3.2, 1.1, 1], [4.4, 1.2, 1], [4.5, .4, 1]],
    lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [6, 3]] }, // the Plough
  { stars: [[0, .3, 1], [1, 1, 1], [2, .5, 1], [3, 1.1, 1], [4, 0, 1]], lines: [[0, 1], [1, 2], [2, 3], [3, 4]] }, // Cassiopeia
  { stars: [[0, 0, 1], [2.2, .2, 1], [1.1, -.9], [.8, 2, 1], [1.2, 1.9, 1], [1.6, 1.8, 1], [.3, 3.6], [2.5, 3.3, 1]],
    lines: [[0, 2], [2, 1], [0, 3], [1, 5], [3, 4], [4, 5], [3, 6], [5, 7]] }, // Orion
  { stars: [[0, 0, 1], [.9, .9, 1], [1.7, 1.7], [2.7, 2.6, 1], [1.9, .1], [.1, 1.8]], lines: [[0, 1], [1, 2], [2, 3], [4, 1], [1, 5]] }, // Cygnus
  { stars: [[0, 0, 1], [.6, .6], [1.2, .7], [1, 1.7], [.4, 1.6]], lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 1]] }, // Lyra
  { stars: [[.5, 0, 1], [.6, 2, 1], [0, 1, 1], [1.2, .9], [.8, 1.3]], lines: [[0, 1], [2, 3]] }, // the Southern Cross
  { stars: [[0, 2, 1], [.2, 1.3], [.6, .8, 1], [.6, .2], [1.1, 0], [1.4, .4], [2.8, .8], [4, 1.4, 1], [2.8, 1.6]],
    lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [2, 6], [6, 7], [7, 8], [8, 0]] }, // Leo
];

// layOutField lays out a field for the window, with the visualiser at its cosmos mode size.
function layOutField() {
  // The middle of the visualiser once its font has eased to em: it grows down from its top.
  const em = vibeFont(), box = vis.getBoundingClientRect(), now = box.height / ROWS / 1.1;
  const cw = em * 0.6, ch = em * 1.1, middle = box.top + box.height / 2 + BASE_ROWS * 1.1 * (em - now);
  // The window around the visualiser, in cells, and the field twice as far each way, so it still
  // fills the window while the visualiser's font is smaller.
  const view = { left: -innerWidth / 2 / cw, right: innerWidth / 2 / cw, top: -middle / ch, bottom: (innerHeight - middle) / ch };
  const extent = { u: Math.ceil(innerWidth / cw) + 2, v: Math.ceil(2 * Math.max(middle, innerHeight - middle) / ch) + 2 };
  const taken = new Set(), placed = [];
  const put = (u, v, star) => {
    u = Math.round(u); v = Math.round(v);
    if (Math.abs(u) > extent.u || Math.abs(v) > extent.v || taken.has(u + "," + v)) return;
    taken.add(u + "," + v);
    placed.push({ u, v, rate: 2 * Math.PI / (3 + 5 * Math.random()), phase: 7 * Math.random(), ...star });
  };
  // Constellations keep clear of the visualiser and the title above it.
  const clear = [{ left: -BASE_COLS - 3, right: BASE_COLS + 3, top: -(middle - $("title").getBoundingClientRect().top) / ch - 3, bottom: BASE_ROWS + 2 }];
  placeConstellations(put, view, clear);
  placeMilkyWay(put, extent);
  placeClusters(put, view, clear);
  scatter(put, extent);
  return placed;
}

const overlaps = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

// placeConstellations fits in as many as it can, each turned a little, where clear.
function placeConstellations(put, view, clear) {
  const shuffled = CONSTELLATIONS.slice().sort(() => Math.random() - 0.5);
  for (const shape of shuffled) {
    for (let attempt = 0; attempt < 60; attempt++) {
      const size = 3.6 + 1.2 * Math.random(), turn = 0.8 * (Math.random() - 0.5); // em per unit, radians
      const at = { u: view.left + (view.right - view.left) * Math.random(), v: view.top + (view.bottom - view.top) * Math.random() };
      const points = shape.stars.map(([x, y]) => ({
        u: Math.round(at.u + size * (x * Math.cos(turn) - y * Math.sin(turn)) / 0.6),
        v: Math.round(at.v + size * (x * Math.sin(turn) + y * Math.cos(turn)) / 1.1),
      }));
      const box = { left: Math.min(...points.map(p => p.u)) - 4, right: Math.max(...points.map(p => p.u)) + 4,
        top: Math.min(...points.map(p => p.v)) - 2, bottom: Math.max(...points.map(p => p.v)) + 2 };
      const inside = box.left > view.left && box.right < view.right && box.top > view.top && box.bottom < view.bottom;
      if (!inside || clear.some(c => overlaps(c, box))) continue;
      clear.push(box);
      points.forEach((p, i) => put(p.u, p.v, shape.stars[i][2] ? { glyph: "*", light: 1, depth: 0.45, halo: true } : { glyph: "+", light: 0.85, depth: 0.5, halo: true }));
      for (const [a, b] of shape.lines) joinStars(put, points[a], points[b]);
      break;
    }
  }
}

// joinStars draws a faint dotted line between two stars.
function joinStars(put, a, b) {
  const du = b.u - a.u, dv = b.v - a.v, dots = Math.round(Math.hypot(du * 0.6, dv * 1.1) / 0.8);
  const phase = 7 * Math.random();
  for (let i = 1; i < dots; i++) {
    put(a.u + du * i / dots, a.v + dv * i / dots, { glyph: ".", light: 0.45, depth: 0.6, line: true, rate: 0.5, phase });
  }
}

// placeMilkyWay lays a band of dust across the field, clumped, and split along by a dark rift.
function placeMilkyWay(put, extent) {
  const angle = Math.random() * Math.PI, along = { u: Math.cos(angle), v: Math.sin(angle) }; // in em
  const width = 0.12 * Math.hypot(extent.u * 0.6, extent.v * 1.1), offset = (Math.random() - 0.5) * width * 2;
  const length = Math.hypot(extent.u * 0.6, extent.v * 1.1), count = length * width * 1.4;
  for (let i = 0; i < count; i++) {
    const a = (2 * Math.random() - 1) * length;
    const p = offset + width * (Math.random() + Math.random() + Math.random() - 1.5); // roughly normal
    const clumps = 0.5 + 0.5 * Math.sin(a * 0.11 + 2 * Math.sin(a * 0.037)) * Math.cos(p * 0.2 - a * 0.05);
    const rift = Math.exp(-Math.pow((p - offset - 0.25 * width * Math.sin(a * 0.04)) / (0.12 * width), 2));
    if (Math.random() > (0.3 + 0.7 * clumps) * (1 - 0.85 * rift)) continue;
    const em = { u: a * along.u - p * along.v, v: a * along.v + p * along.u };
    const bright = Math.random() < 0.08;
    put(em.u / 0.6, em.v / 1.1, bright ? { glyph: "+", light: 0.5, depth: 0.7 } : { glyph: ".", light: 0.15 + 0.25 * Math.random(), depth: 0.7 });
  }
}

// placeClusters gathers a few tight knots of stars, where clear.
function placeClusters(put, view, clear) {
  for (let n = 0; n < 3; n++) {
    const at = { u: view.left + (view.right - view.left) * Math.random(), v: view.top + (view.bottom - view.top) * Math.random() };
    if (clear.some(c => overlaps(c, { left: at.u - 6, right: at.u + 6, top: at.v - 3, bottom: at.v + 3 }))) continue;
    for (let i = 0, count = 6 + Math.floor(6 * Math.random()); i < count; i++) {
      const r = 1.8 * Math.sqrt(-2 * Math.log(1 - Math.random())), a = 2 * Math.PI * Math.random(); // em
      const glyph = i < 2 ? "*" : i < 6 ? "+" : ".";
      put(at.u + r * Math.cos(a) / 0.6, at.v + r * Math.sin(a) / 1.1, { glyph, light: 0.6 + 0.3 * Math.random(), depth: 0.65 });
    }
  }
}

// scatter sprinkles stars everywhere, most of them faint.
function scatter(put, extent) {
  for (let i = 0, count = 4 * extent.u * extent.v * 0.012; i < count; i++) {
    const b = Math.pow(Math.random(), 3);
    const glyph = b > 0.85 ? "*" : b > 0.35 ? "+" : ".";
    put((2 * Math.random() - 1) * extent.u, (2 * Math.random() - 1) * extent.v, { glyph, light: 0.2 + 0.5 * b, depth: 0.8 });
  }
}

function startField() {
  if (fieldRunning) return;
  fieldRunning = true;
  const css = getComputedStyle(document.documentElement);
  ink = { text: css.getPropertyValue("--fg").trim(), accent: css.getPropertyValue("--accent").trim() };
  fieldLast = performance.now();
  requestAnimationFrame(fieldFrame);
}

// Spreading out takes a little longer than gathering back in.
function fieldFrame(now) {
  const dt = Math.min(0.1, (now - fieldLast) / 1000), on = vibing();
  fieldLast = now;
  spread = still ? +on : Math.min(1, Math.max(0, spread + (on ? dt / 2.4 : -dt / 1.4)));
  if (!on && !spread) {
    fieldRunning = false;
    painter.clear();
    return;
  }
  if (!still) fieldClock += dt;
  const size = innerWidth + "x" + innerHeight;
  if (laidOut !== size) {
    stars = layOutField();
    starAt = new Set(stars.map(star => star.u + "," + star.v));
    glints.clear();
    laidOut = size;
  }
  if (!still && Math.random() < dt / 0.4) glints.set(stars[Math.floor(Math.random() * stars.length)], fieldClock);
  paintField();
  requestAnimationFrame(fieldFrame);
}

// paintField draws the field around the visualiser, as far out as it has spread, leaving the
// visualiser and the song's title and artist clear.
function paintField() {
  const box = vis.getBoundingClientRect(), cw = box.width / COLS, ch = box.height / ROWS, em = ch / 1.1;
  const mx = box.left + box.width / 2, my = box.top + box.height / 2;
  const corner = Math.max(Math.hypot(mx, my), Math.hypot(innerWidth - mx, my), Math.hypot(mx, innerHeight - my), Math.hypot(innerWidth - mx, innerHeight - my));
  const core = { u: (BASE_COLS - 1) / 2 / cell, v: (BASE_ROWS - 1) / 2 / cell }; // the visualiser without its spill
  const inner = core.v * 1.1, front = inner + (corner / em + 3 - inner) * (1 - Math.pow(1 - spread, 2)); // in em
  const words = wordBoxes(cw, ch), t = sinceSurge();
  painter.begin(em);
  for (const star of stars) {
    if ((Math.abs(star.u) <= core.u && Math.abs(star.v) <= core.v) || shining(star)) continue;
    const x = mx + star.u * cw, y = my + star.v * ch, d = Math.hypot(star.u * 0.6, star.v * 1.1);
    if (d > front || x < -cw || y < -ch || x > innerWidth + cw || y > innerHeight + ch) continue;
    if (words.some(r => x > r.left && x < r.right && y > r.top && y < r.bottom)) continue;
    // A bright edge where the field is spreading, and where a surge's wave is passing.
    const edge = spread < 1 ? 0.9 * Math.exp(-Math.pow((front - d) / 2.5, 2)) : 0, wave = t < SURGE ? surgeGlow(d, t) : 0;
    paintStar(star, { x, y }, { lift: edge + wave, flare: star.phase < 2 ? wave : 0, shine: shimmer(star.u * 0.6, star.v * 1.1) });
  }
  paintWaves({ mx, my, cw, ch }, words);
  painter.end();
}

// The field is drawn by a painter: the canvas's own, or in HDR's full mode, WebGPU (hdr.go).
// begin(em) starts a frame with the font em pixels high; glyph(glyph, x, y, look) draws a glyph
// centred on x, y (in CSS pixels), with look { colour: "text" or "accent", alpha, blur (of its halo,
// in the canvas's pixels), boost (how far past white it goes, 0 to 1, where it can) }; end() ends
// the frame; clear() clears the field.
const FONT = '"JetBrains Mono", ui-monospace, Menlo, Consolas, monospace';
const canvasPainter = {
  begin(em) {
    const ratio = devicePixelRatio || 1, w = Math.round(innerWidth * ratio), h = Math.round(innerHeight * ratio);
    if (field.width !== w || field.height !== h) { field.width = w; field.height = h; }
    pen.setTransform(ratio, 0, 0, ratio, 0, 0);
    pen.clearRect(0, 0, innerWidth, innerHeight);
    pen.font = em + "px " + FONT;
    pen.textAlign = "center";
    pen.textBaseline = "middle";
  },
  glyph(glyph, x, y, { colour, alpha, blur }) {
    pen.shadowBlur = blur;
    pen.shadowColor = pen.fillStyle = ink[colour];
    pen.globalAlpha = alpha;
    pen.fillText(glyph, x, y);
  },
  end() {
    pen.globalAlpha = 1;
    pen.shadowBlur = 0;
  },
  clear() {
    pen.clearRect(0, 0, field.width, field.height);
  },
};
let painter = canvasPainter;

// The waves that run out from the visualiser, the big bang's (see universe in pages.go) and a surge's
// (see surge), go on over the field's empty cells, as the visualiser would show them there.
function paintWaves(at, words) {
  const t = sinceSurge(), sweeping = vibing() && birth > FLASH && birth < BORN;
  if (t >= SURGE && !sweeping) return;
  const half = { u: (COLS - 1) / 2, v: (ROWS - 1) / 2 }, s = (birth - FLASH) / SWEEP, front = bangFront(s);
  paintBeyond(at, words, waveBands(t, sweeping && front), (u, v) => {
    const wave = sweeping && crest(u + half.u, v + half.v, front, s);
    if (wave) return { glyph: wave, boost: 0 };
    const glow = t < SURGE ? surgeGlow(Math.hypot(u * 0.6, v * 1.1), t) : 0;
    const dust = glow > 0.6 ? POINTS[Math.round(1.8 * glow * grain(u + half.u + 3.7, v + half.v - 7.1))] : " ";
    return { glyph: dust, boost: glow };
  });
}

// waveBands are the rings, [inner, outer] in em from the middle, where the waves can show anything:
// the big bang's crest around bangFront, when given, and where a surge's glow is past 0.6.
function waveBands(t, bangFront) {
  const bands = [], fade = 1 - t / SURGE;
  const crestHalf = 0.7 * Math.sqrt(Math.log(1.1 / 0.2)); // where crest's wave, at most 1.1, falls to 0.2
  if (bangFront) bands.push([(bangFront - crestHalf) / cell, (bangFront + crestHalf) / cell]);
  if (t < SURGE && fade > 0.6) {
    const front = surgeFront(t), over = Math.log(fade / 0.6);
    bands.push([front - 8 * over, front + 1.2 * Math.sqrt(over)]);
  }
  return bands;
}

// paintBeyond draws what glyphAt(u, v) gives for each cell in the bands outside the visualiser,
// without a star or words: { glyph, boost }, how far past white it goes (see painter).
function paintBeyond({ mx, my, cw, ch }, words, bands, glyphAt) {
  const half = { u: (COLS - 1) / 2, v: (ROWS - 1) / 2 }, seen = new Set();
  const view = { left: Math.floor(-mx / cw), right: Math.ceil((innerWidth - mx) / cw), top: Math.floor(-my / ch), bottom: Math.ceil((innerHeight - my) / ch) };
  for (const [u, v] of bands.flatMap(band => ringCells(band, view))) {
    const key = u + "," + v;
    if ((Math.abs(u) <= half.u && Math.abs(v) <= half.v) || starAt.has(key) || seen.has(key)) continue;
    seen.add(key);
    const { glyph, boost } = glyphAt(u, v), x = mx + u * cw, y = my + v * ch;
    if (glyph === " " || words.some(r => x > r.left && x < r.right && y > r.top && y < r.bottom)) continue;
    painter.glyph(glyph, x, y, { colour: "text", alpha: 1, blur: 0, boost });
  }
}

// ringCells lists the cells [u, v] in view that are inner to outer em from the middle.
function ringCells([inner, outer], { left, right, top, bottom }) {
  const cells = [];
  for (let v = top; v <= bottom; v++) {
    const y = Math.abs(v) * 1.1;
    if (outer <= y) continue;
    const from = Math.floor(Math.sqrt(Math.max(0, inner * inner - y * y)) / 0.6), to = Math.ceil(Math.sqrt(outer * outer - y * y) / 0.6);
    for (let a = from; a <= to; a++) {
      if (a <= right) cells.push([a, v]);
      if (a > 0 && -a >= left) cells.push([-a, v]);
    }
  }
  return cells;
}

// shining says whether the visualiser shows something where a star is, in its spill.
function shining(star) {
  const ch = drawn && drawn[star.v + (ROWS - 1) / 2] && drawn[star.v + (ROWS - 1) / 2][star.u + (COLS - 1) / 2];
  return !!ch && ch !== " ";
}

// wordBoxes are where the title and artist are, a little bigger.
function wordBoxes(cw, ch) {
  const range = document.createRange(), boxes = [];
  for (const id of ["title", "artist"]) {
    range.selectNodeContents($(id));
    for (const r of range.getClientRects()) boxes.push({ left: r.left - cw, right: r.right + cw, top: r.top - ch / 2, bottom: r.bottom + ch / 2 });
  }
  return boxes;
}

// paintStar draws a star as bright as its twinkle and glow.shine, the shimmer where it is, have it,
// with glow.lift on top (0 to about 1), in a halo if it is a constellation's or the shimmer is bright.
// Now and then a twinkle peaks well above the star's usual light. It turns to the accent colour while
// it glints, and by glow.flare.
function paintStar(star, { x, y }, { lift, flare, shine }) {
  const turn = fieldClock * star.rate + star.phase, twinkle = 0.5 + 0.5 * Math.sin(turn);
  const peak = 0.6 * Math.pow(Math.max(0, Math.sin(0.29 * turn + 2 * star.phase)), 16);
  const scintillate = 1 - 0.4 * shine * (0.5 + 0.5 * Math.sin(9 * fieldClock + 5 * star.phase));
  const shimmered = (0.65 + 1.6 * shine) * scintillate * (1 - 0.6 * star.depth * twinkle + peak);
  const light = Math.min(1, star.light * shimmered + lift * (star.line ? 0.4 : 1));
  const began = glints.get(star), since = fieldClock - began;
  if (since > GLINT) glints.delete(star);
  const glint = star.line ? 0 : Math.max(since < GLINT ? Math.pow(Math.sin(Math.PI * since / GLINT), 2) : 0, flare);
  const glyph = lift > 0.5 || glint > 0.6 || (shine > 0.5 && !star.line) ? brighter(star.glyph) : star.glyph;
  const blur = star.halo ? 6 : shine > 0.5 ? 8 * shine : 0;
  const boost = star.line ? 0.4 * lift : Math.max(glint, peak / 0.6, 2 * shine - 1, lift);
  painter.glyph(glyph, x, y, { colour: "text", alpha: light * (1 - glint), blur, boost });
  if (glint < 0.02) return;
  painter.glyph(glyph, x, y, { colour: "accent", alpha: Math.max(light, 0.8) * glint, blur: 8, boost });
}

const brighter = glyph => ({ ".": "+", "+": "*" })[glyph] || glyph;
`
