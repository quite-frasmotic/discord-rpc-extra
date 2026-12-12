package main

import (
	"bytes"
	"embed"
	"net/http"
	"path"
	"time"
)

// HDR, being tried out: on a screen that can show light brighter than white, cosmos mode's highlights
// go past it. Canvas and CSS cannot draw past white in most browsers, so the page either draws the
// star field through a WebGPU canvas in extended range (Chrome, Edge and Safari), or borrows the light
// of an HDR image or video (hdr/make-glow.sh) for the surge on the visualiser.
//
// Modes, picked for the browser, or with ?hdr= (kept for later visits; ?hdr=auto goes back):
//   - full: the star field through WebGPU, and the surge in the HDR image, through background-clip:
//     text (Chrome, Edge, Safari)
//   - cover: HDR video, which Firefox shows only as it is, with nothing such as a mask, blend or
//     opacity on it, plays behind canvases with holes cut in them, as deep as the light should go
//     past white: the field's, filled black, and over the visualiser during a surge, one that draws
//     what would be there. Glints in the accent colour each have a small video of it (hdrglow.go)
//     behind them, as many as GLINT_LIGHTS at once.
//   - off
//
// ?hdrgain= sets how far past white the star field goes (default 2: three times as bright), and
// with ?hdr= given, S starts a surge in cosmos mode.
//
//go:embed hdr/*.avif hdr/*.mp4
var hdrFiles embed.FS

var hdrTypes = map[string]string{".avif": "image/avif", ".mp4": "video/mp4"}

// serveHDR serves one of the HDR glow files.
func serveHDR(w http.ResponseWriter, r *http.Request, name string) {
	data, err := hdrFiles.ReadFile("hdr/" + name)
	if err != nil {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	w.Header().Set("Content-Type", hdrTypes[path.Ext(name)])
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

const hdrBody = `<div id="hdr-glow" aria-hidden="true" hidden><pre id="hdr-text"></pre></div>
`

const hdrStyle = `#field-hdr { position: fixed; inset: 0; width: 100%; height: 100%; z-index: -1; pointer-events: none; }
#hdr-glow { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); pointer-events: none; }
#hdr-text { font-family: "JetBrains Mono", ui-monospace, Menlo, Consolas, monospace; font-variant-ligatures: none; line-height: 1.1; margin: 0; }
#hdr-glow.image #hdr-text { color: transparent; background: url("../hdr/glow.avif") center / cover; -webkit-background-clip: text; background-clip: text; }
#hdr-cover { position: absolute; visibility: hidden; pointer-events: none; }
#hdr-cover.lit { visibility: visible; }
body.vibe :is(h1, #artist) { position: relative; z-index: 1; } /* over the cover, which spills under them */
#hdr-cover > * { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: fill; }
.field-light { position: fixed; z-index: -2; visibility: hidden; pointer-events: none; object-fit: fill; }
#field-glow { inset: 0; width: 100%; height: 100%; }
.field-light.lit { visibility: visible; }
`

const hdrScript = `// HDR (see hdr.go). This runs before the rest of the page's script, so it only reaches into it
// from the functions the page calls.
const HDR = hdrSettings();
const hdrGlow = document.getElementById("hdr-glow"), hdrText = document.getElementById("hdr-text");
const hdrCover = document.createElement("div"), coverCanvas = document.createElement("canvas"), coverPen = coverCanvas.getContext("2d");

function hdrSettings() {
  const query = new URLSearchParams(location.search), asked = query.get("hdr");
  try {
    if (asked === "auto") localStorage.removeItem("hdr");
    else if (asked) localStorage.setItem("hdr", asked);
  } catch (e) {}
  let kept = null;
  try { kept = localStorage.getItem("hdr"); } catch (e) {}
  const gain = parseFloat(query.get("hdrgain"));
  return { mode: kept || autoHDR(), testing: !!kept, gain: gain >= 0 ? gain : 2 };
}

// autoHDR picks the mode that should work in this browser, on a screen that can show HDR.
function autoHDR() {
  if (!matchMedia("(dynamic-range: high)").matches) return "off";
  const agent = navigator.userAgent;
  if (/Firefox\//.test(agent)) return "cover";
  return navigator.gpu ? "full" : "cover";
}

(function setUpGlow() {
  if (HDR.mode === "cover") return setUpCover();
  if (HDR.mode !== "full") return;
  hdrGlow.className = "image";
  startFieldHDR();
})();

function setUpCover() {
  hdrCover.id = "hdr-cover";
  hdrCover.setAttribute("aria-hidden", "true");
  hdrCover.append(glowVideo(), coverCanvas);
  hdrGlow.after(hdrCover);
  const fieldGlow = glowVideo();
  fieldGlow.id = "field-glow";
  fieldGlow.className = "field-light";
  document.body.prepend(fieldGlow);
  addEventListener("DOMContentLoaded", () => { painter = coverPainter(fieldGlow); }); // once the page's painter is there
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

// glowSurge lays the HDR light over the visualiser's points that the surge's wave lights up.
function glowSurge(grid) {
  if (HDR.mode === "cover") return coverSurge(grid);
  if (!hdrGlow.className) return;
  const t = sinceSurge(), lit = t < SURGE && vibing() ? render(litBySurge(grid, t)) : "";
  hdrGlow.hidden = !lit.trim();
  if (hdrGlow.hidden) return;
  hdrText.textContent = lit;
  hdrGlow.style.fontSize = getComputedStyle(vis).fontSize;
  hdrGlow.style.opacity = 1 - t / SURGE;
}

function coverSurge(grid) {
  const t = sinceSurge(), lit = t < SURGE && vibing() ? litBySurge(grid, t) : null;
  const shown = !!lit && lit.some(row => row.some(ch => ch !== " "));
  hdrCover.classList.toggle("lit", shown);
  if (shown) paintCover(grid, lit, 1 - t / SURGE);
}

// coverPainter draws the field on its canvas, as the page's own painter does, but in cosmos mode,
// fills it black over the white HDR glow and cuts holes in it where stars go past white, as deep as
// they go. Glints in the accent colour have the accent's glow put behind them, while there is one
// to spare, and their holes show it instead.
const GLINT_LIGHTS = 12, HOLE_DEPTH = 0.2; // how deep a hole a boost of 1 cuts, of the light's alpha, per HDR.gain
function coverPainter(fieldGlow) {
  const lights = [];
  let lit = false, used = 0, em = 0;
  const light = (x, y) => {
    if (used >= GLINT_LIGHTS) return false;
    if (!lights[used]) lights[used] = accentLight();
    const video = lights[used++], size = 3 * em;
    if (video.failed) return false;
    Object.assign(video.style, { left: x - size / 2 + "px", top: y - size / 2 + "px", width: size + "px", height: size + "px" });
    video.classList.add("lit");
    return true;
  };
  const putOut = () => lights.slice(used).forEach(video => video.classList.remove("lit"));
  return {
    begin(size) {
      canvasPainter.begin(size);
      em = size;
      used = 0;
      lit = vibing();
      fieldGlow.classList.toggle("lit", lit);
      if (lit) Object.assign(pen, { fillStyle: "#000", globalAlpha: 1, shadowBlur: 0 }).fillRect(0, 0, innerWidth, innerHeight);
    },
    glyph(glyph, x, y, look) {
      canvasPainter.glyph(glyph, x, y, look);
      if (!lit || look.boost <= 0.01 || (look.colour === "accent" && !light(x, y))) return;
      pen.globalCompositeOperation = "destination-out";
      pen.globalAlpha = Math.min(1, look.alpha * look.boost * HDR.gain * HOLE_DEPTH);
      pen.fillText(glyph, x, y);
      pen.globalCompositeOperation = "source-over";
    },
    end() {
      putOut();
      canvasPainter.end();
    },
    clear() {
      used = 0;
      putOut();
      fieldGlow.classList.remove("lit");
      canvasPainter.clear();
    },
  };
}

// accentLight is a video of the accent colour's HDR light, behind the field, for a glint.
function accentLight() {
  const video = glowVideo(["accent.mp4"]);
  video.className = "field-light";
  video.addEventListener("error", () => { video.failed = true; }, true); // a source's error does not bubble
  $("field-glow").after(video);
  return video;
}

// paintCover draws, over the visualiser, the star field under it and its points, with holes, as deep
// as fade, where lit has points: there the HDR video behind shows through.
function paintCover(grid, lit, fade) {
  const ratio = devicePixelRatio || 1, box = vis.getBoundingClientRect(), w = Math.round(box.width * ratio), h = Math.round(box.height * ratio);
  const around = hdrCover.parentElement.getBoundingClientRect();
  Object.assign(hdrCover.style, { left: box.left - around.left + "px", top: box.top - around.top + "px", width: box.width + "px", height: box.height + "px" });
  if (coverCanvas.width !== w || coverCanvas.height !== h) { coverCanvas.width = w; coverCanvas.height = h; }
  const style = getComputedStyle(vis), cw = w / COLS, ch = h / ROWS;
  Object.assign(coverPen, { globalCompositeOperation: "source-over", globalAlpha: 1, fillStyle: "#000", font: parseFloat(style.fontSize) * ratio + "px " + FONT, textAlign: "center", textBaseline: "alphabetic" });
  // Each line's baseline, where CSS puts it: the font's ascent below the line's half-leading.
  const { fontBoundingBoxAscent: ascent, fontBoundingBoxDescent: descent } = coverPen.measureText("M"), baseline = (ch - ascent - descent) / 2 + ascent;
  const points = from => from.forEach((row, y) => row.forEach((point, x) => { if (point !== " ") coverPen.fillText(point, (x + 0.5) * cw, y * ch + baseline); }));
  coverPen.fillRect(0, 0, w, h);
  coverPen.drawImage(field, box.left * ratio, box.top * ratio, w, h, 0, 0, w, h);
  coverPen.fillStyle = style.color;
  points(grid);
  Object.assign(coverPen, { globalCompositeOperation: "destination-out", globalAlpha: fade });
  points(lit);
}

const litBySurge = (grid, t) => grid.map((row, y) => row.map((ch, x) => ch !== " " && surgeGlow(fromMiddle(x, y) / cell, t) > 0.15 ? ch : " "));

// The star field, in full mode, is drawn by WebGPU on a canvas in extended range, over the field's
// own canvas, which it stands in for once it is ready (see painter in vibe.go). Each glyph, with its
// halo at each blur, is drawn once with the canvas's own text onto a sheet of sprites, and the GPU
// places one for each star, tinted and brightened past white by its boost. If WebGPU fails, the
// field stays on its canvas.
async function startFieldHDR() {
  try {
    const canvas = document.createElement("canvas");
    canvas.id = "field-hdr";
    canvas.setAttribute("aria-hidden", "true");
    const gpuPainter = await hdrPainter(canvas);
    field.after(canvas);
    painter.clear();
    field.style.visibility = "hidden";
    painter = gpuPainter;
  } catch (e) {
    console.warn("HDR star field unavailable:", e);
  }
}

const SPRITE_GLYPHS = ".:+*oO@", SPRITE_BLURS = [0, 4, 5, 6, 7, 8], SPRITE_PAD = 16; // pixels
const MARK_FLOATS = 8; // x, y, sprite, r, g, b, alpha, boost

const HDR_SHADER = ` + "`" + `
struct Settings { look: vec4f, sizes: vec4f }; // gain, cell, columns; screen width and height, sheet width and height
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
  let bright = pow(1.0 + settings.look.x * mark.boost, 1.0 / 2.2);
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
      device.queue.writeBuffer(settings, 0, new Float32Array([HDR.gain, sheet.cell, SPRITE_GLYPHS.length, 0, w, h, sheet.width, sheet.height]));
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
