package main

// The song page's own parts; see pages.go for the rest. Its progress line is wider than the
// listen along page's, and it is a slider.

const songStyle = `.timeline { font-size: min(14px, calc((100vw - 2rem) / 35)); }
#progress { cursor: pointer; }
`

const songBody = `<div class="actions">
<button id="play" hidden>Play</button>
<a id="download" class="button" download hidden>Download</a>
</div>
`

const songScript = `// The song page: one song, played from the start under the visitor's control.
let song = null;
let mode = 0;
let offset = 0;       // where a transcoded stream starts, in seconds
let pending = null;   // where to go once the audio has loaded
let problem = "";     // why the song cannot play, if it cannot
audio.preload = "none";

const here = () => offset + audio.currentTime;
const songLength = () => (song && song.duration) || audio.duration || 0;
awake = () => !audio.paused; // the visualiser's universe lives while the song plays

// The progress bar is a slider: clicking it jumps there, and the arrow keys skip 5 seconds.
const seekBar = $("progress");
seekBar.removeAttribute("aria-hidden");
seekBar.setAttribute("role", "slider");
seekBar.setAttribute("tabindex", "0");
seekBar.setAttribute("aria-label", "Position in the song");
seekBar.setAttribute("aria-valuemin", "0");
timeline = () => {
  if (!song) return null;
  const now = Math.floor(here());
  if (seekBar.getAttribute("aria-valuenow") !== String(now)) {
    seekBar.setAttribute("aria-valuenow", now);
    seekBar.setAttribute("aria-valuemax", Math.floor(songLength()));
    seekBar.setAttribute("aria-valuetext", clockText(now) + " of " + clockText(songLength()));
  }
  return { at: here(), length: songLength() };
};

function describe() {
  $("play").hidden = !song || !!problem;
  $("play").textContent = audio.paused || audio.ended ? "Play" : "Pause";
  if (problem) return setState(problem, true);
  if (!song) return setState("Loading");
  const how = MODES[mode] === "raw" ? quality(song) || "original quality" : "converted for this browser";
  const what = audio.ended ? "Finished"
    : !audio.paused ? (audio.readyState < 3 ? "Loading" : "Playing")
    : here() > 0 ? "Paused" : "Ready to play";
  setState(what + " - " + how);
}

function stop(message) {
  problem = message;
  audio.pause();
  describe();
}

function load(from) {
  offset = MODES[mode] === "raw" ? 0 : Math.max(0, Math.floor(from));
  audio.src = endpoint("audio", MODES[mode] === "raw" ? null : { mode: MODES[mode], offset: offset });
}

function start() {
  if (expired()) return stop("This link has expired");
  if (!audio.getAttribute("src") || (audio.ended && offset > 0)) load(0);
  startVisualiser(); // inside the click, so the visualiser may use the sound
  audio.play().catch(() => {}); // load errors arrive as "error" events
}

function seek(seconds) {
  const end = songLength();
  seconds = Math.max(0, end ? Math.min(end - 0.5, seconds) : seconds);
  if (MODES[mode] !== "raw") {
    load(seconds); // a converted stream cannot jump, so it starts again from there
    start();
  } else if (audio.readyState >= 1) {
    audio.currentTime = seconds;
  } else {
    pending = seconds;
    start();
  }
  describe();
}

seekBar.addEventListener("click", e => {
  if (!song || problem) return;
  const text = seekBar.textContent, box = seekBar.getBoundingClientRect();
  const at = (e.clientX - box.left) / (box.width / text.length); // in characters
  const from = text.indexOf("[") + 1, to = text.lastIndexOf("]");
  seek(Math.min(1, Math.max(0, (at - from) / (to - from))) * songLength());
});
seekBar.addEventListener("keydown", e => {
  if (!song || problem || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) return;
  e.preventDefault();
  seek(here() + (e.key === "ArrowLeft" ? -5 : 5));
});

audio.addEventListener("loadedmetadata", () => {
  if (pending !== null) audio.currentTime = pending;
  pending = null;
});
for (const event of ["play", "pause", "playing", "waiting", "canplay", "ended", "seeked"]) audio.addEventListener(event, describe);
audio.addEventListener("play", startVisualiser); // also when media keys start it
audio.addEventListener("error", () => {
  if (!song || problem || !audio.getAttribute("src")) return;
  if (expired()) return stop("This link has expired");
  if (mode < MODES.length - 1) {
    const at = here();
    mode++;
    load(at);
    start();
  } else {
    stop("This browser cannot play this song");
  }
});
$("play").addEventListener("click", () => { if (audio.paused || audio.ended) start(); else audio.pause(); });

async function loadSong() {
  let res = null;
  try {
    res = await fetch(endpoint("song"), { cache: "no-store" });
    if (res.ok) song = await res.json();
  } catch (e) {}
  if (res && res.status === 410) return stop("This link has expired");
  if (res && res.status === 403) return stop("This link is not valid");
  if (!song) {
    setState("Navidrome is not answering, retrying", true);
    setTimeout(loadSong, 5000);
    return;
  }
  $("title").textContent = song.title;
  $("artist").textContent = song.artist;
  document.title = song.artist + " - " + song.title;
  $("icon").href = endpoint("art"); // the tab icon is the song's cover
  $("download").href = endpoint("download");
  $("download").textContent = downloadLabel(song.size);
  $("download").hidden = false;
  describeMedia(song, $("icon").href);
  newSky(song.id);
  if (song.contentType && !audio.canPlayType(song.contentType) && !/flac|mpeg|mp4|ogg|wav/.test(song.contentType)) mode = 1;
  describe();
}
loadSong();
`
