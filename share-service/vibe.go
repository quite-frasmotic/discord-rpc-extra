package main

// Oooo mode ("vibe" in the code), on both pages: the page goes black and everything but the song's
// title and artist fades away. The visualiser sharpens to twice its resolution, and the stars of its
// cosmos spread out over the rest of the page as a field of twinkling stars and constellations,
// which climaxes in the music light up (see surge in pages.go). Clicking anywhere, or Escape, ends
// it. It is kept for next time, and comes back once the music plays.

const vibeStyle = `#vibe .oooo { font-style: italic; }
/* Turning oooo mode on lights the letters up one after another (each has its own delay). */
#vibe.wave span span { animation: light .6s ease-in-out; }
@keyframes light { 40% { color: var(--accent); text-shadow: 0 0 .5em rgba(var(--accent-rgb), .7); } }
h1, #artist { transition: color 1.5s; }
.state, .timeline, .actions, details, footer { transition: opacity 1.5s, visibility 1.5s; }
body.vibe { background-color: #000; }
body.vibe :is(h1, #artist) { color: var(--accent); }
body.vibe :is(.state, .timeline, .actions, details, footer), body.vibe .visualiser .arrow { opacity: 0; visibility: hidden; }
body.vibe #vis { cursor: inherit; }
#field { position: fixed; inset: 0; width: 100%; height: 100%; z-index: -1; pointer-events: none; }
`

const vibeScript = `// The visualiser switches resolution while its font is at the size where the switch changes
// nothing on the screen, and only then eases the font to its new size.
let blunting = 0; // the timer that brings the usual resolution back after oooo mode
const vibeFont = () => Math.min(14, (innerWidth - 48) / ((2 * BASE_COLS - 1) * 0.6)); // in px

function sharpen(fine) {
  const k = fine ? 2 : 1;
  cell = 1 / k;
  COLS = (BASE_COLS - 1) * k + 1;
  ROWS = (BASE_ROWS - 1) * k + 1;
  picture = null; // drawn for the other resolution
  vis.classList.add("snap");
  vis.classList.toggle("fine", fine);
  draw();
  void vis.offsetWidth; // takes the new size before transitions come back
  vis.classList.remove("snap");
}

// The switch reads "oooo mode on" or "oooo mode off", one element per letter so that turning it on
// can light them up one after another. "on " keeps the progress line the same length as "off".
function labelVibe(on) {
  let i = 0;
  const letters = (text, className) => {
    const part = document.createElement("span");
    if (className) part.className = className;
    for (const ch of text) {
      const letter = document.createElement("span");
      letter.textContent = ch;
      letter.style.animationDelay = i++ * 45 + "ms";
      part.append(letter);
    }
    return part;
  };
  $("vibe").replaceChildren(letters("oooo", "oooo"), letters(" mode "), letters(on ? "on " : "off", "switch"));
}

function setVibe(on) {
  clearTimeout(blunting);
  if (on && cell === 1) sharpen(true);
  if (!on) blunting = setTimeout(() => sharpen(false), 1600); // once the font has eased back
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

$("vibe").addEventListener("click", () => setVibe(true));
// Any click ends it, and goes no further, so it does not press what is under it.
document.addEventListener("click", e => {
  if (!vibing()) return;
  e.stopPropagation();
  setVibe(false);
}, true);
document.addEventListener("keydown", e => { if (e.key === "Escape" && vibing()) setVibe(false); });
addEventListener("resize", () => { if (vibing()) vis.style.fontSize = vibeFont() + "px"; });
// Without its controls, a page waiting for Play or Join would be stuck, so it waits for the music.
audio.addEventListener("playing", () => {
  try { if (localStorage.getItem("vibe") && !vibing()) setVibe(true); } catch (e) {}
}, { once: true });

// The star field: stars spread over the whole window in the visualiser's cells, lined up with them
// on every frame. A dusty band of the Milky Way crosses it, with a few clusters, constellations
// joined by faint lines, and stars scattered everywhere, all twinkling slowly. Now and then one
// glints in the accent colour. Stars are kept in cells from the middle of the visualiser, laid out
// for the window's size; the field spreads out from the visualiser and back again.
const field = $("field"), pen = field.getContext("2d");
let stars = [], laidOut = "", glints = new Map(); // glints: star to when it began, in seconds
let spread = 0, fieldClock = 0, fieldLast = 0, fieldRunning = false, ink = null;
const GLINT = 4; // seconds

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

// layOutField lays out a field for the window, with the visualiser at its oooo mode size.
function layOutField() {
  const em = vibeFont(), box = vis.getBoundingClientRect();
  const cw = em * 0.6, ch = em * 1.1, rows = 2 * BASE_ROWS - 1, middle = box.top + rows * ch / 2;
  // The window around the visualiser, in cells, and the field twice as far each way, so it still
  // fills the window while the visualiser's font is smaller.
  const view = { left: -innerWidth / 2 / cw, right: innerWidth / 2 / cw, top: -middle / ch, bottom: (innerHeight - middle) / ch };
  const extent = { u: Math.ceil(innerWidth / cw) + 2, v: Math.ceil(2 * Math.max(middle, innerHeight - middle) / ch) + 2 };
  const taken = new Set(), placed = [];
  const put = (u, v, star) => {
    u = Math.round(u); v = Math.round(v);
    if (Math.abs(u) > extent.u || Math.abs(v) > extent.v || taken.has(u + "," + v)) return;
    taken.add(u + "," + v);
    placed.push({ u, v, rate: 2 * Math.PI / (4 + 6 * Math.random()), phase: 7 * Math.random(), ...star });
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
      points.forEach((p, i) => put(p.u, p.v, shape.stars[i][2] ? { glyph: "*", light: 1, depth: 0.25, halo: true } : { glyph: "+", light: 0.85, depth: 0.3, halo: true }));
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
    put(a.u + du * i / dots, a.v + dv * i / dots, { glyph: ".", light: 0.45, depth: 0.5, line: true, rate: 0.5, phase });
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
    put(em.u / 0.6, em.v / 1.1, bright ? { glyph: "+", light: 0.5, depth: 0.45 } : { glyph: ".", light: 0.15 + 0.25 * Math.random(), depth: 0.4 });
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
      put(at.u + r * Math.cos(a) / 0.6, at.v + r * Math.sin(a) / 1.1, { glyph, light: 0.6 + 0.3 * Math.random(), depth: 0.4 });
    }
  }
}

// scatter sprinkles stars everywhere, most of them faint.
function scatter(put, extent) {
  for (let i = 0, count = 4 * extent.u * extent.v * 0.012; i < count; i++) {
    const b = Math.pow(Math.random(), 3);
    const glyph = b > 0.85 ? "*" : b > 0.35 ? "+" : ".";
    put((2 * Math.random() - 1) * extent.u, (2 * Math.random() - 1) * extent.v, { glyph, light: 0.2 + 0.5 * b, depth: 0.5 });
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
    pen.clearRect(0, 0, field.width, field.height);
    return;
  }
  if (!still) fieldClock += dt;
  const size = innerWidth + "x" + innerHeight;
  if (laidOut !== size) { stars = layOutField(); glints.clear(); laidOut = size; }
  if (!still && Math.random() < dt / 0.4) glints.set(stars[Math.floor(Math.random() * stars.length)], fieldClock);
  paintField();
  requestAnimationFrame(fieldFrame);
}

// paintField draws the field around the visualiser, as far out as it has spread, leaving the
// visualiser and the song's title and artist clear.
function paintField() {
  const ratio = devicePixelRatio || 1, w = Math.round(innerWidth * ratio), h = Math.round(innerHeight * ratio);
  if (field.width !== w || field.height !== h) { field.width = w; field.height = h; }
  pen.setTransform(ratio, 0, 0, ratio, 0, 0);
  pen.clearRect(0, 0, innerWidth, innerHeight);
  const box = vis.getBoundingClientRect(), cw = box.width / COLS, ch = box.height / ROWS, em = ch / 1.1;
  const mx = box.left + box.width / 2, my = box.top + box.height / 2;
  const corner = Math.max(Math.hypot(mx, my), Math.hypot(innerWidth - mx, my), Math.hypot(mx, innerHeight - my), Math.hypot(innerWidth - mx, innerHeight - my));
  const inner = (ROWS - 1) / 2 * 1.1, front = inner + (corner / em + 3 - inner) * (1 - Math.pow(1 - spread, 2)); // in em
  const words = wordBoxes(cw, ch), t = sinceSurge();
  pen.font = em + 'px "JetBrains Mono", ui-monospace, Menlo, Consolas, monospace';
  pen.textAlign = "center";
  pen.textBaseline = "middle";
  for (const star of stars) {
    if (Math.abs(star.u) <= (COLS - 1) / 2 && Math.abs(star.v) <= (ROWS - 1) / 2) continue;
    const x = mx + star.u * cw, y = my + star.v * ch, d = Math.hypot(star.u * 0.6, star.v * 1.1);
    if (d > front || x < -cw || y < -ch || x > innerWidth + cw || y > innerHeight + ch) continue;
    if (words.some(r => x > r.left && x < r.right && y > r.top && y < r.bottom)) continue;
    // A bright edge where the field is spreading, and where a surge's wave is passing.
    const edge = spread < 1 ? 0.9 * Math.exp(-Math.pow((front - d) / 2.5, 2)) : 0, wave = t < SURGE ? surgeGlow(d, t) : 0;
    paintStar(star, { x, y }, { lift: edge + wave, flare: star.phase < 2 ? wave : 0 });
  }
  pen.globalAlpha = 1;
  pen.shadowBlur = 0;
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

// paintStar draws a star as bright as its twinkle has it, with glow.lift on top (0 to about 1), in a
// halo if it is a constellation's. It turns to the accent colour while it glints, and by glow.flare.
function paintStar(star, { x, y }, { lift, flare }) {
  const twinkle = 0.5 + 0.5 * Math.sin(fieldClock * star.rate + star.phase);
  const light = Math.min(1, star.light * (1 - star.depth * twinkle) + lift * (star.line ? 0.4 : 1));
  const began = glints.get(star), since = fieldClock - began;
  if (since > GLINT) glints.delete(star);
  const glint = star.line ? 0 : Math.max(since < GLINT ? Math.pow(Math.sin(Math.PI * since / GLINT), 2) : 0, flare);
  const glyph = lift > 0.5 || glint > 0.6 ? brighter(star.glyph) : star.glyph;
  pen.shadowBlur = star.halo ? 6 : 0;
  pen.shadowColor = ink.text;
  pen.fillStyle = ink.text;
  pen.globalAlpha = light * (1 - glint);
  pen.fillText(glyph, x, y);
  if (glint < 0.02) return;
  pen.fillStyle = pen.shadowColor = ink.accent;
  pen.shadowBlur = 8;
  pen.globalAlpha = Math.max(light, 0.8) * glint;
  pen.fillText(glyph, x, y);
}

const brighter = glyph => ({ ".": "+", "+": "*" })[glyph] || glyph;
`
