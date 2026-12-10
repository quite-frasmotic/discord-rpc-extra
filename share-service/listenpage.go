package main

// The listen along page's own parts; see pages.go for the rest. It tries to start playing by
// itself and shows a Join button if the browser refuses. When the service tells the host about
// listeners (LISTEN_WEBHOOK_URL), it always waits for Join, which has a box for the listener's name,
// and then offers reactions and a message to send the host.

const listenStyle = `summary { font-weight: 700; margin-top: 3rem; cursor: pointer; list-style: none; text-align: center; text-transform: lowercase; }
summary::-webkit-details-marker { display: none; }
summary::after { content: " +"; color: var(--accent); }
details[open] summary::after { content: " -"; }
ol { padding-left: 1.5rem; }
li { margin: .4rem 0; }
li .button { float: right; width: 18ch; margin-left: .75rem; padding: 0 .6rem; font-size: .85rem; text-align: center; }
/* Join, with the listener's name to its right when the host is told. */
.joinbox { display: inline-flex; align-items: center; gap: .6rem; padding-right: .6rem; }
.joinbox input, .reacts input { font: inherit; color: inherit; background: none; border: none; padding: 0; width: 15ch; outline: none; }
#name { margin-left: .4rem; } /* with the gap, as far from Join as Join is from the left edge */
.joinbox input::placeholder, .reacts input::placeholder { color: var(--fg); opacity: .4; text-transform: lowercase; }
.help { position: relative; display: inline-grid; place-items: center; width: 1.1em; height: 1.1em; border: .5px solid var(--line); border-radius: 50%; font-size: .75rem; line-height: 1; cursor: help; opacity: .7; }
.help::after { content: attr(data-tip); position: absolute; top: calc(100% + .5rem); left: 50%; transform: translateX(-50%); white-space: nowrap; padding: .2rem .5rem; border: .5px solid var(--line); border-radius: 6px; background: var(--bg); font-size: .8rem; opacity: 0; pointer-events: none; transition: opacity .2s; }
.help:hover::after, .help:focus-visible::after { opacity: 1; }
/* Reactions: emoji shaded in the accent colour. Under the emoji is its silhouette in the accent
   colour; over it, the emoji in grey, which lends the silhouette its light and shade. */
.reacts { white-space: pre; }
.reacts .inline { padding: 0 .1rem; }
#more, #send { color: var(--accent); }
/* ⏭'s emoji is a filled key, so it is drawn as text, in the accent colour itself. */
.glyph { display: inline-block; color: var(--accent); }
.tint { position: relative; display: inline-block; color: transparent; text-shadow: 0 0 0 var(--accent); }
.tint::after { content: attr(data-e); position: absolute; left: 0; top: 0; text-shadow: none; filter: grayscale(1) contrast(1.2); mix-blend-mode: luminosity; }
`

var listenBody = `<div class="actions">
<span id="joinbox" class="button joinbox" hidden><button id="join" class="inline">Join</button><input id="name" maxlength="32" placeholder="name (optional)" autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore aria-label="Your name (optional)" hidden><span id="help" class="help" tabindex="0" data-tip="lets the host know you're listening!" aria-label="lets the host know you're listening!" hidden>?</span></span>
<button id="toggle" hidden>Pause</button>
<span id="reacts" class="button reacts" hidden><span id="emojis"><button class="inline react" data-kind="fire" aria-label="Fire"><span class="tint" data-e="🔥">🔥</span></button> / <button class="inline react" data-kind="love" aria-label="Love it"><span class="tint" data-e="❤️">❤️</span></button> / <button class="inline react" data-kind="what" aria-label="What is this?"><span class="tint" data-e="❓">❓</span></button> / <button class="inline react" data-kind="skip" aria-label="Skip it"><span class="glyph">⏭︎</span></button> / <button id="more" class="inline" aria-label="Send a message">...</button></span><span id="say" hidden><input id="message" maxlength="50" placeholder="message" aria-label="Message to the host"> <button id="send" class="inline">send</button></span></span>
<a id="download" class="button" download hidden>Download</a>
` + openIn(`<a id="site" target="_blank" rel="noopener">`+siteNameMark+`</a> / `) + `</div>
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
let goneAt = 0;       // when the host's player stopped reporting the song, while it lingers
const LINGER = 4000;  // ms
// A song the host started less than START seconds ago is played from its start, lag seconds behind
// the host, rather than cut to catch up: by the time the page hears of it and loads it, the host is
// a few seconds in. fromTop holds until it plays, as loading adds to the lag.
const START = 8;
let lag = 0, fromTop = false;

const target = () => song.positionMs / 1000 + (song.paused ? 0 : (performance.now() - received) / 1000 * song.playbackRate);
const playhead = () => Math.max(0, target() - lag);

timeline = () => song ? { at: playhead(), length: song.duration } : null;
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
  offset = MODES[mode] === "raw" ? 0 : Math.floor(playhead());
  loadedAt = performance.now();
  const extra = { id: song.id };
  if (MODES[mode] !== "raw") { extra.mode = MODES[mode]; extra.offset = offset; }
  audio.src = endpoint("audio", extra);
}

// Telling the host: once the visitor has joined, and when they react (LISTEN_WEBHOOK_URL).
let notify = null; // whether the service tells the host, once the first state says
let joined = false;
const visitor = Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, "0")).join("");
const nameKey = "listen-name";
try { $("name").value = localStorage.getItem(nameKey) || ""; } catch (e) {}
const listener = () => $("name").value.trim();
const tell = (what, note) =>
  fetch(endpoint(what), { method: "POST", body: JSON.stringify({ visitor, name: listener(), ...note }), keepalive: true }).catch(() => {});

function setNotify(on) {
  if (notify !== null) return;
  notify = on;
  $("name").hidden = $("help").hidden = !on;
  if (on) { blocked = true; $("joinbox").hidden = false; } // wait for Join, and the name
}

function announce() {
  if (joined) return;
  joined = true;
  if (!notify) return;
  try { localStorage.setItem(nameKey, listener()); } catch (e) {}
  tell("joined", {});
  $("reacts").hidden = over;
}

function play() {
  audio.play().then(() => { blocked = false; $("joinbox").hidden = true; startVisualiser(); describe(); announce(); })
    .catch(err => {
      if (err.name !== "NotAllowedError") return; // load errors arrive as "error" events
      blocked = true;
      $("joinbox").hidden = false;
      describe();
    });
}

// A reaction's emoji sweeps over the visualiser and away again.
for (const button of document.querySelectorAll(".react")) {
  button.addEventListener("click", () => {
    showPicture(button.textContent);
    tell("react", { kind: button.dataset.kind });
  });
}

function saying(on) {
  $("emojis").hidden = on;
  $("say").hidden = !on;
  if (on) $("message").focus();
  else $("message").value = "";
}
function sendMessage() {
  const text = $("message").value.trim();
  if (text) tell("react", { kind: "say", text });
  saying(false);
}
$("more").addEventListener("click", () => saying(true));
$("send").addEventListener("click", sendMessage);
$("message").addEventListener("keydown", e => {
  if (e.key === "Enter") sendMessage();
  else if (e.key === "Escape") saying(false);
});
$("name").addEventListener("keydown", e => { if (e.key === "Enter") $("join").click(); });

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
  const want = playhead();
  if (audio.readyState >= 1 && !audio.seeking && !fromTop) {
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
    fromTop = !!song && target() < START;
    lag = fromTop ? target() : 0;
    $("download").hidden = !song;
    showOpenIn(song && song.songPage);
    $("title").textContent = song ? song.title : "Listen along";
    $("artist").textContent = song ? song.artist : "";
    document.title = song ? song.artist + " - " + song.title : "Listen along";
    if (!song) {
      disconnect();
    } else {
      $("site").href = song.songPage;
      $("download").href = endpoint("download", { id: song.id });
      $("download").textContent = downloadLabel(song.size);
      describeMedia(song, endpoint("art", { id: song.id }));
      newSky(song.id);
      if (song.contentType && !audio.canPlayType(song.contentType) && !/flac|mpeg|mp4|ogg|wav/.test(song.contentType)) mode = 1;
      if (stopped) disconnect();
      else load();
    }
  }
  describe();
  sync();
}

// lingers keeps a song on the page for a while after the host's player stops reporting it, as the
// next song usually follows: its title and artist stay, and what is left of it plays on.
function lingers(next) {
  if (next || !song) {
    goneAt = 0;
    return false;
  }
  goneAt = goneAt || performance.now();
  return performance.now() - goneAt < LINGER;
}

function linkExpired() {
  show(null);
  over = true;
  $("reacts").hidden = true;
  setState("This link has expired. Open Listen along from Discord again.", true);
}

async function poll() {
  try {
    const started = performance.now();
    const res = await fetch(endpoint("state"), { cache: "no-store" });
    if (res.status === 403 || res.status === 410) return linkExpired();
    if (!res.ok) throw new Error(res.status);
    const state = await res.json();
    setNotify(!!state.notify);
    const next = state.song;
    if (next && !next.paused) next.positionMs += (performance.now() - started) / 2 * next.playbackRate;
    if (!lingers(next)) show(next);
  } catch (e) {
    setState("Connection lost, retrying", true);
  }
  setTimeout(poll, 2000);
}

audio.addEventListener("loadedmetadata", sync);
audio.addEventListener("playing", () => {
  if (!fromTop) return;
  fromTop = false;
  lag = Math.max(0, target() - offset - audio.currentTime);
  if (lag > START) lag = 0; // it waited for Join: catch up with the host instead
  sync();
});
audio.addEventListener("error", () => {
  if (!song || over || !audio.getAttribute("src")) return;
  if (expired()) return linkExpired();
  if (mode < MODES.length - 1) { mode++; load(); describe(); sync(); }
  else setState("This browser cannot play this song", true);
});
$("join").addEventListener("click", () => {
  blocked = false;
  $("joinbox").hidden = true;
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

// siteNameMark stands in the listen page for SITE_NAME, the name of its link to the song page.
const siteNameMark = "{{site name}}"
