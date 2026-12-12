package main

import (
	"bytes"
	"embed"
	"net/http"
	"time"
)

// HDR, being tried out: on a screen that can show light brighter than white, cosmos mode's highlights
// go past it, as far as the screen can go. No browser tells a page how far that is, so the page asks
// for more than any screen shows and lets the screen hold it to its own peak. Canvas and CSS cannot
// draw past white in most browsers, so the page draws through WebGPU canvases in extended range
// (Chrome, Edge and Safari), or borrows the light of HDR videos (hdr/make-glow.sh, hdrglow.go).
//
// What goes past white: the star field's glints, shimmer, surge and spreading edge (vibe.go), and on
// the visualiser, as shineOf has it, the surge's wave, the big bang's flash and wave, a picture's
// wave, the sparkle star's core and sparks, and glints over the galaxy and the nebula.
//
// Modes, picked for the browser, or with ?hdr= (kept for later visits; ?hdr=auto goes back):
//   - full: the star field through one WebGPU canvas, under the visualiser, and its points past
//     white through another, over it (Chrome, Edge, Safari)
//   - cover: HDR video, which Firefox shows only as it is, with nothing such as a mask, blend or
//     opacity on it, plays behind canvases with holes cut in them, as deep as the light should go:
//     the field's, filled black, and over the visualiser while something on it shines, one that
//     draws what would be there. Glints in the accent colour each have a small video of it behind
//     them, as many as GLINT_LIGHTS at once.
//   - off
//
// ?hdrpeak= sets how many times as bright as white full mode goes at most (default 16, the most
// any Mac allows), and with ?hdr= given, S starts a surge in cosmos mode.
//
//go:embed hdr/*.mp4
var hdrFiles embed.FS

// serveHDR serves one of the HDR glow videos.
func serveHDR(w http.ResponseWriter, r *http.Request, name string) {
	data, err := hdrFiles.ReadFile("hdr/" + name)
	if err != nil {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

const hdrStyle = `#field-hdr, #vis-hdr { position: fixed; inset: 0; width: 100%; height: 100%; z-index: -1; pointer-events: none; }
#vis-hdr { z-index: 2; }
#hdr-cover { position: absolute; visibility: hidden; pointer-events: none; }
#hdr-cover.lit { visibility: visible; }
body.vibe :is(h1, #artist) { position: relative; z-index: 1; } /* over the cover, which spills under them */
#hdr-cover > * { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: fill; }
/* Inside the canvas's edges, which fall between pixels as the visualiser resizes, where both would
   be blended and the video would show through. */
#hdr-cover > video { inset: 3px; width: calc(100% - 6px); height: calc(100% - 6px); }
.field-light { position: fixed; z-index: -2; visibility: hidden; pointer-events: none; object-fit: fill; }
#field-glow { inset: 0; width: 100%; height: 100%; }
.field-light.lit { visibility: visible; }
`

const hdrScript = `// HDR (see hdr.go). This runs before the rest of the page's script, so it only reaches into it
// from the functions the page calls.
const HDR = hdrSettings();
const hdrCover = document.createElement("div"), coverCanvas = document.createElement("canvas"), coverPen = coverCanvas.getContext("2d");
let visPainter = null; // full mode's painter over the visualiser
let shone = false;     // whether anything on the visualiser shone last time it was drawn

function hdrSettings() {
  const query = new URLSearchParams(location.search), asked = query.get("hdr");
  try {
    if (asked === "auto") localStorage.removeItem("hdr");
    else if (asked) localStorage.setItem("hdr", asked);
  } catch (e) {}
  let kept = null;
  try { kept = localStorage.getItem("hdr"); } catch (e) {}
  const peak = parseFloat(query.get("hdrpeak"));
  return { mode: kept || autoHDR(), testing: !!kept, peak: peak >= 1 ? peak : 16 };
}

// autoHDR picks the mode that should work in this browser, on a screen that can show HDR. Firefox
// says only that it can show HDR video (video-dynamic-range), which is all cover mode needs.
function autoHDR() {
  const screen = matchMedia("(dynamic-range: high)").matches;
  if (!screen && !matchMedia("(video-dynamic-range: high)").matches) return "off";
  return screen && navigator.gpu && !/Firefox\//.test(navigator.userAgent) ? "full" : "cover";
}

(function setUpHDR() {
  if (HDR.mode === "cover") setUpCover();
  else if (HDR.mode === "full") startHDR();
})();

function setUpCover() {
  hdrCover.id = "hdr-cover";
  hdrCover.setAttribute("aria-hidden", "true");
  hdrCover.append(glowVideo(), coverCanvas);
  const fieldGlow = glowVideo();
  fieldGlow.id = "field-glow";
  fieldGlow.className = "field-light";
  document.body.prepend(fieldGlow);
  addEventListener("DOMContentLoaded", () => { // once the page's painter and visualiser are there
    painter = coverPainter(fieldGlow);
    vis.after(hdrCover);
  });
}

function glowVideo(files = ["glow-av1.mp4", "glow-hevc.mp4"]) {
  const video = document.createElement("video");
  video.setAttribute("aria-hidden", "true");
  Object.assign(video, { muted: true, loop: true, autoplay: true, playsInline: true });
  for (const file of files) {
    const source = document.createElement("source");
    Object.assign(source, { src: "../hdr/" + file, type: "video/mp4" }); // the next is tried if one fails
    video.append(source);
  }
  return video;
}

addEventListener("keydown", e => {
  if (HDR.testing && (e.key === "s" || e.key === "S") && vibing()) startSurge();
});

// shineHDR lights the visualiser's points past white, as far as shineOf says, in cosmos mode.
function shineHDR(grid) {
  if (HDR.mode === "cover" ? !hdrCover.isConnected : !visPainter) return;
  const shine = vibing() ? shineOf(grid) : null, shining = !!shine && shine.some(row => row.some(s => s > 0.02));
  if (!shining && !shone) return;
  shone = shining;
  hdrCover.classList.toggle("lit", shining);
  if (HDR.mode === "cover" && shining) paintCover(grid, shine);
  else if (HDR.mode === "full") paintOverVis(grid, shining && shine);
}

// shineOf says how far past white each of the visualiser's points goes, 0 to 1.
function shineOf(grid) {
  const lights = [surgeShine(), bangShine(), pictureShine(), sparkleShine(), glintShine()].filter(Boolean);
  return grid.map((row, y) => row.map((ch, x) => ch === " " ? 0 : Math.min(1, lights.reduce((most, light) => Math.max(most, light(x, y, ch)), 0))));
}

function surgeShine() {
  const t = sinceSurge();
  return t < SURGE && ((x, y) => Math.min(1, 1.5 * surgeGlow(fromMiddle(x, y) / cell, t)) * (1 - t / SURGE));
}

// The big bang's flash shines as it bursts out, its brightest points most, and fades as it falls
// back in; then its wave shines along its crest.
function bangShine() {
  if (birth <= 0 || birth >= BORN) return null;
  if (birth >= FLASH) {
    const s = (birth - FLASH) / SWEEP, front = bangFront(s);
    return (x, y) => crestShine(x, y, front, s);
  }
  const e = birth / FLASH, burst = e < 0.3 ? e / 0.3 : 1 - (e - 0.3) / 0.7;
  return (x, y, ch) => burst * (POINTS.includes(ch) ? POINTS.indexOf(ch) / (POINTS.length - 1) : 1); // a ray's line, fully
}

function pictureShine() {
  if (!picture || still) return null;
  const s = (performance.now() - picture.start) / 1000 / UNVEIL;
  return s < 1 && ((x, y) => crestShine(x, y, waveFront(s), s));
}

const crestShine = (x, y, front, s) => { const light = crestLight(x, y, front, s); return light > 0.2 ? light : 0; };

// The sparkle star's core shines with the hits in the low mids and the treble, and its sparks as
// they fly.
function sparkleShine() {
  if (!live || still || PULSAR || NAMES[style] !== "cosmos") return null;
  const S = sky.sparkle, core = 0.4 * sparkleSize(S, beats[5]), hit = 0.35 + 0.65 * Math.max(beats[2], beats[5]);
  const sparks = new Map();
  for (const m of debris.motes) {
    const at = !m.dust && debrisCell(S, m.x, m.y);
    if (at) sparks.set(at.join(), Math.max(sparks.get(at.join()) || 0, 1 - m.age / m.life));
  }
  return (x, y) => Math.max(hit * Math.exp(-Math.pow(Math.hypot(emAcross(x) - S.x, emDown(y) - S.y) / core, 2)), sparks.get(x + "," + y) || 0);
}

// Glints come and go over the cosmos's brighter points, the galaxy's and the nebula's, each point at
// its own pace.
function glintShine() {
  if (!live || still || NAMES[style] !== "cosmos") return null;
  return (x, y, ch) => {
    if (POINTS.indexOf(ch) < 3) return 0;
    const g = grain(x + 0.31, y + 0.77);
    return Math.pow(Math.max(0, Math.sin(clock * (0.6 + 0.8 * g) + 60 * g)), 80);
  };
}

// visLayout is where the visualiser's cells are, in CSS pixels: its box, each cell's size, and how
// far down a cell its line's baseline is, as CSS puts it, and the middle of its em box, where canvas
// text's middle baseline goes.
function visLayout() {
  const box = vis.getBoundingClientRect(), size = parseFloat(getComputedStyle(vis).fontSize), ch = box.height / ROWS;
  coverPen.font = size + "px " + FONT;
  const m = coverPen.measureText("M"), baseline = (ch - m.fontBoundingBoxAscent - m.fontBoundingBoxDescent) / 2 + m.fontBoundingBoxAscent;
  return { box, size, cw: box.width / COLS, ch, baseline, middle: baseline - (m.emHeightAscent - m.emHeightDescent) / 2 };
}

const eachPoint = (grid, put) => grid.forEach((row, y) => row.forEach((point, x) => { if (point !== " ") put(point, x, y); }));

// paintOverVis draws the points that shine over the visualiser's own, past white.
function paintOverVis(grid, shine) {
  const at = visLayout();
  visPainter.begin(at.size);
  if (shine) eachPoint(grid, (point, x, y) => {
    if (shine[y][x] > 0.02) visPainter.glyph(point, at.box.left + (x + 0.5) * at.cw, at.box.top + y * at.ch + at.middle, { colour: "text", alpha: 1, blur: 0, boost: shine[y][x] });
  });
  visPainter.end();
}

// coverPainter draws the field on its canvas, as the page's own painter does, but in cosmos mode,
// fills it black over the white HDR glow and cuts holes in it where stars go past white, as deep as
// they go. Glints in the accent colour have the accent's glow put behind them, while there is one
// to spare, and their holes show it instead. The accent's videos stay visible all through cosmos
// mode, those not in use tucked into a corner, as Firefox stops decoding hidden videos and takes a
// moment to start again: until it does, a glint's hole would show nothing.
const GLINT_LIGHTS = 12;
function coverPainter(fieldGlow) {
  const lights = []; // the accent's videos, made on first going into cosmos mode
  let lit = false, used = 0, em = 0;
  const light = (x, y) => {
    if (used >= lights.length) return false;
    const video = lights[used++], size = 3 * em;
    if (video.failed) return false;
    place(video, x - size / 2, y - size / 2, size);
    return true;
  };
  const place = (video, left, top, size) => Object.assign(video.style, { left: left + "px", top: top + "px", width: size + "px", height: size + "px" });
  const putAway = () => lights.slice(used).forEach(video => place(video, 0, 0, 2));
  const show = on => [fieldGlow, ...lights].forEach(video => video.classList.toggle("lit", on));
  return {
    begin(size) {
      canvasPainter.begin(size);
      em = size;
      used = 0;
      lit = vibing();
      if (lit && !lights.length) for (let i = 0; i < GLINT_LIGHTS; i++) lights.push(accentLight()); // loading before they are needed
      show(lit);
      if (lit) Object.assign(pen, { fillStyle: "#000", globalAlpha: 1, shadowBlur: 0 }).fillRect(0, 0, innerWidth, innerHeight);
    },
    glyph(glyph, x, y, look) {
      canvasPainter.glyph(glyph, x, y, look);
      if (!lit || look.boost <= 0.01 || (look.colour === "accent" && !light(x, y))) return;
      cutLight(glyph, x, y, look);
    },
    end() {
      putAway();
      canvasPainter.end();
    },
    clear() {
      used = 0;
      putAway();
      show(false);
      canvasPainter.clear();
    },
  };
}

// cutLight cuts a glyph's hole, and its halo's, as deep as it shines but no deeper than it is
// solid, so that both fade together, as in full mode. The halo is cut with a blur as wide as its
// shadow's, as Firefox draws shadows as usual when cutting.
function cutLight(glyph, x, y, { alpha, blur, boost }) {
  Object.assign(pen, { globalCompositeOperation: "destination-out", globalAlpha: Math.min(1, alpha, boost), shadowBlur: 0 });
  pen.fillText(glyph, x, y);
  if (blur > 0) {
    pen.filter = "blur(" + blur / 2 + "px)";
    pen.fillText(glyph, x, y);
    pen.filter = "none";
  }
  pen.globalCompositeOperation = "source-over";
}

// accentLight is a video of the accent colour's HDR light, behind the field, for a glint.
function accentLight() {
  const video = glowVideo(["accent.mp4"]);
  video.className = "field-light";
  video.addEventListener("error", () => { video.failed = true; }, true); // a source's error does not bubble
  $("field-glow").after(video);
  return video;
}

// paintCover draws, over the visualiser, the star field under it and its points, with holes where
// they shine, as deep as they do: there the HDR video behind shows through. The field is black in
// cosmos mode but for its own holes, which are kept, so its stars under the visualiser shine too,
// though in white, not the accent colour.
function paintCover(grid, shine) {
  const ratio = devicePixelRatio || 1, at = visLayout(), box = at.box, w = Math.round(box.width * ratio), h = Math.round(box.height * ratio);
  const around = hdrCover.parentElement.getBoundingClientRect();
  Object.assign(hdrCover.style, { left: box.left - around.left + "px", top: box.top - around.top + "px", width: box.width + "px", height: box.height + "px" });
  if (coverCanvas.width !== w || coverCanvas.height !== h) { coverCanvas.width = w; coverCanvas.height = h; }
  coverPen.setTransform(ratio, 0, 0, ratio, 0, 0);
  Object.assign(coverPen, { globalCompositeOperation: "copy", globalAlpha: 1, font: at.size + "px " + FONT, textAlign: "center", textBaseline: "alphabetic" });
  const put = (point, x, y) => coverPen.fillText(point, (x + 0.5) * at.cw, y * at.ch + at.baseline);
  coverPen.drawImage(field, box.left * ratio, box.top * ratio, w, h, 0, 0, box.width, box.height);
  Object.assign(coverPen, { globalCompositeOperation: "source-over", fillStyle: getComputedStyle(vis).color });
  eachPoint(grid, put);
  coverPen.globalCompositeOperation = "destination-out";
  eachPoint(grid, (point, x, y) => { if (shine[y][x] > 0.02) { coverPen.globalAlpha = shine[y][x]; put(point, x, y); } });
}

// In full mode, WebGPU draws on canvases in extended range: the star field on one over the field's
// own canvas, which it stands in for once it is ready (see painter in vibe.go), and the visualiser's
// shining points on one over the visualiser. Each glyph, with its halo at each blur, is drawn once
// with the canvas's own text onto a sheet of sprites, and the GPU places one for each point, tinted
// and brightened past white by its boost, up to HDR.peak times. If WebGPU fails, nothing goes past
// white.
async function startHDR() {
  try {
    const fieldCanvas = hdrCanvas("field-hdr"), visCanvas = hdrCanvas("vis-hdr");
    const fieldPainter = await hdrPainter(fieldCanvas);
    visPainter = await hdrPainter(visCanvas);
    field.after(fieldCanvas);
    document.body.append(visCanvas);
    painter.clear();
    field.style.visibility = "hidden";
    painter = fieldPainter;
  } catch (e) {
    console.warn("HDR unavailable:", e);
  }
}

function hdrCanvas(id) {
  const canvas = document.createElement("canvas");
  canvas.id = id;
  canvas.setAttribute("aria-hidden", "true");
  return canvas;
}

const SPRITE_GLYPHS = ".:+*oO@-|/\\", SPRITE_BLURS = [0, 4, 5, 6, 7, 8], SPRITE_PAD = 16; // pixels
const MARK_FLOATS = 8; // x, y, sprite, r, g, b, alpha, boost

const HDR_SHADER = ` + "`" + `
struct Settings { look: vec4f, sizes: vec4f }; // peak, cell, columns; screen width and height, sheet width and height
@group(0) @binding(0) var soft: sampler;
@group(0) @binding(1) var sheet: texture_2d<f32>;
@group(0) @binding(2) var<uniform> settings: Settings;
struct Mark { @location(0) at: vec2f, @location(1) sprite: f32, @location(2) colour: vec3f, @location(3) alpha: f32, @location(4) boost: f32 };
struct Corner { @builtin(position) at: vec4f, @location(0) uv: vec2f, @location(1) tint: vec4f };
@vertex fn place(@builtin(vertex_index) i: u32, mark: Mark) -> Corner {
  let corner = vec2f(f32(i & 1u), f32(i >> 1u));
  let cell = settings.look.y;
  let px = mark.at + (corner - 0.5) * cell;
  let clip = vec2f(px.x / settings.sizes.x * 2.0 - 1.0, 1.0 - px.y / settings.sizes.y * 2.0);
  let sprite = vec2f(mark.sprite % settings.look.z, floor(mark.sprite / settings.look.z));
  let bright = pow(settings.look.x, mark.boost / 2.2); // peak^boost times the light, in sRGB's coding
  return Corner(vec4f(clip, 0.0, 1.0), (sprite + corner) * cell / settings.sizes.zw, vec4f(mark.colour * bright, mark.alpha));
}
@fragment fn shade(c: Corner) -> @location(0) vec4f {
  let a = textureSample(sheet, soft, c.uv).a * c.tint.a;
  return vec4f(c.tint.rgb * a, a);
}
` + "`" + `;

// hdrPainter sets canvas up for extended range and returns a painter that draws on it.
async function hdrPainter(canvas) {
  const adapter = await navigator.gpu.requestAdapter();
  if (!adapter) throw new Error("no WebGPU adapter");
  const device = await adapter.requestDevice(), gpu = canvas.getContext("webgpu");
  gpu.configure({ device, format: "rgba16float", alphaMode: "premultiplied", toneMapping: { mode: "extended" } });
  const pipeline = markPipeline(device);
  const settings = device.createBuffer({ size: 32, usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST });
  const soft = device.createSampler({ magFilter: "linear", minFilter: "linear" });
  let colours = null, sheet = null, marks = new Float32Array(MARK_FLOATS * 1024), count = 0, buffer = null, group = null;
  const render = () => {
    if (!buffer || buffer.size < count * MARK_FLOATS * 4) buffer = device.createBuffer({ size: marks.byteLength, usage: GPUBufferUsage.VERTEX | GPUBufferUsage.COPY_DST });
    if (count) device.queue.writeBuffer(buffer, 0, marks, 0, count * MARK_FLOATS);
    const encoder = device.createCommandEncoder();
    const pass = encoder.beginRenderPass({ colorAttachments: [{ view: gpu.getCurrentTexture().createView(), loadOp: "clear", storeOp: "store", clearValue: [0, 0, 0, 0] }] });
    if (count && group) {
      pass.setPipeline(pipeline);
      pass.setBindGroup(0, group);
      pass.setVertexBuffer(0, buffer);
      pass.draw(4, count);
    }
    pass.end();
    device.queue.submit([encoder.finish()]);
  };
  return {
    begin(em) {
      const ratio = devicePixelRatio || 1, w = Math.round(innerWidth * ratio), h = Math.round(innerHeight * ratio);
      if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; }
      colours = colours || { text: rgbOf(ink.text), accent: rgbOf(ink.accent) }; // once the field knows its ink
      const size = Math.round(em * ratio * 4) / 4;
      if (!sheet || sheet.size !== size) {
        if (sheet) sheet.texture.destroy();
        sheet = spriteSheet(device, size);
        group = device.createBindGroup({ layout: pipeline.getBindGroupLayout(0), entries: [
          { binding: 0, resource: soft }, { binding: 1, resource: sheet.texture.createView() }, { binding: 2, resource: { buffer: settings } }] });
      }
      device.queue.writeBuffer(settings, 0, new Float32Array([HDR.peak, sheet.cell, SPRITE_GLYPHS.length, 0, w, h, sheet.width, sheet.height]));
      count = 0;
    },
    glyph(glyph, x, y, { colour, alpha, blur, boost }) {
      const column = SPRITE_GLYPHS.indexOf(glyph);
      if (column < 0 || alpha <= 0) return;
      if ((count + 1) * MARK_FLOATS > marks.length) { const more = new Float32Array(marks.length * 2); more.set(marks); marks = more; }
      const ratio = devicePixelRatio || 1, [r, g, b] = colours[colour];
      marks.set([x * ratio, y * ratio, blurLevel(blur) * SPRITE_GLYPHS.length + column, r, g, b, Math.min(1, alpha), Math.min(1, Math.max(0, boost))], count++ * MARK_FLOATS);
    },
    end: render,
    clear() { count = 0; render(); },
  };
}

function markPipeline(device) {
  const module = device.createShaderModule({ code: HDR_SHADER });
  const attributes = [["float32x2", 0], ["float32", 8], ["float32x3", 12], ["float32", 24], ["float32", 28]]
    .map(([format, offset], shaderLocation) => ({ format, offset, shaderLocation }));
  const blend = { srcFactor: "one", dstFactor: "one-minus-src-alpha" };
  return device.createRenderPipeline({ layout: "auto", primitive: { topology: "triangle-strip" },
    vertex: { module, entryPoint: "place", buffers: [{ arrayStride: MARK_FLOATS * 4, stepMode: "instance", attributes }] },
    fragment: { module, entryPoint: "shade", targets: [{ format: "rgba16float", blend: { color: blend, alpha: blend } }] } });
}

// blurLevel is the row of sprites with the halo nearest blur.
const blurLevel = blur => blur <= 0 ? 0 : Math.min(SPRITE_BLURS.length - 1, Math.max(1, Math.round(blur) - 3));

// spriteSheet draws each glyph, size pixels high, in white with its halo at each blur, in cells
// SPRITE_PAD wider each way, a row for each blur, and puts the sheet in a texture.
function spriteSheet(device, size) {
  const cell = Math.ceil(size + 2 * SPRITE_PAD), canvas = document.createElement("canvas");
  canvas.width = cell * SPRITE_GLYPHS.length;
  canvas.height = cell * SPRITE_BLURS.length;
  const sketch = canvas.getContext("2d");
  sketch.font = size + "px " + FONT;
  sketch.textAlign = "center";
  sketch.textBaseline = "middle";
  sketch.fillStyle = sketch.shadowColor = "#fff";
  SPRITE_BLURS.forEach((blur, row) => [...SPRITE_GLYPHS].forEach((glyph, column) => {
    sketch.shadowBlur = blur;
    sketch.fillText(glyph, (column + 0.5) * cell, (row + 0.5) * cell);
  }));
  const texture = device.createTexture({ size: [canvas.width, canvas.height], format: "rgba8unorm",
    usage: GPUTextureUsage.TEXTURE_BINDING | GPUTextureUsage.COPY_DST | GPUTextureUsage.RENDER_ATTACHMENT });
  device.queue.copyExternalImageToTexture({ source: canvas }, { texture, premultipliedAlpha: true }, [canvas.width, canvas.height]);
  return { texture, size, cell, width: canvas.width, height: canvas.height };
}

// rgbOf turns a CSS colour into its red, green and blue, 0 to 1.
function rgbOf(colour) {
  const sketch = document.createElement("canvas").getContext("2d");
  sketch.fillStyle = colour;
  sketch.fillRect(0, 0, 1, 1);
  return [...sketch.getImageData(0, 0, 1, 1).data.slice(0, 3)].map(c => c / 255);
}
`
