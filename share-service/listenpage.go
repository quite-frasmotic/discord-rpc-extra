package main

// The listen along page's own parts; see pages.go for the rest. It tries to start playing by
// itself and shows a Join button if the browser refuses.

const listenStyle = `summary { font-weight: 700; margin-top: 3rem; cursor: pointer; list-style: none; text-align: center; text-transform: lowercase; }
summary::-webkit-details-marker { display: none; }
summary::after { content: " +"; color: var(--accent); }
details[open] summary::after { content: " -"; }
ol { padding-left: 1.5rem; }
li { margin: .4rem 0; }
li .button { float: right; width: 18ch; margin-left: .75rem; padding: 0 .6rem; font-size: .85rem; text-align: center; }
`

const listenBody = `<div class="actions">
<button id="join" hidden>Join</button>
<button id="toggle" hidden>Pause</button>
<a id="songpage" class="button" target="_blank" rel="noopener" hidden>Song page</a>
<a id="download" class="button" download hidden>Download</a>
</div>
<details id="past">
<summary>Listening history</summary>
<ol id="history"></ol>
</details>
`

const listenScript = `// The listen along page: plays what someone is playing, at the same place in the song.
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

timeline = () => song ? { at: target(), length: song.duration } : null;
// The visualiser's universe lives while the page plays along, through song changes too.
awake = () => !!song && !song.paused && !stopped && !blocked && !over;

function describe() {
  $("toggle").hidden = !song || blocked;
  $("toggle").textContent = stopped ? "Play" : "Pause";
  if (!song) return setState("Nothing is playing right now");
  if (blocked) return setState("Press Join to listen in");
  if (stopped) return setState("Press Play to listen along again");
  const how = MODES[mode] === "raw" ? quality(song) || "original quality" : "converted for this browser";
  setState((song.paused ? "Paused" : "Listening along") + " - " + how);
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
      describeMedia(song, $("icon").href);
      newSky(song.id);
      if (song.contentType && !audio.canPlayType(song.contentType) && !/flac|mpeg|mp4|ogg|wav/.test(song.contentType)) mode = 1;
      if (stopped) disconnect();
      else load();
    }
  }
  describe();
  sync();
}

function linkExpired() {
  show(null);
  over = true;
  setState("This link has expired. Open Listen along from Discord again.", true);
}

async function poll() {
  try {
    const started = performance.now();
    const res = await fetch(endpoint("state"), { cache: "no-store" });
    if (res.status === 403 || res.status === 410) return linkExpired();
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
  if (expired()) return linkExpired();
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

poll();
`
