# discord-rpc-sharing

Small HTTP service for the Discord Rich Presence plugin. Navidrome plugins can't serve HTTP, so
the plugin links every clickable part of the activity (artwork, title, artist, the "Play on
Navidrome" button) to this service, which serves a page that plays the track.

## Song pages

`/id/<trackId>?exp=<unix time>&sig=<hmac>` (the expiry in base 36) plays one song from the start: the visualiser, a
progress bar you can click to jump around in, volume, cosmos mode and a download button for the
original file. The link works for **24 hours**; its footer counts down.

- The signature is 16 hex characters of HMAC-SHA256 with `SHARE_SECRET`: the first 12 of
  `id:<trackId>:<exp>`'s, so only links the plugin (or this service) made work, and only for that
  song, then the first 4 of `by:<trackId>:<exp>:<user>`'s, for the user sharing it. The link does
  not name them: a preview finds them by trying the users playing on Navidrome when it is made (the
  sharer almost always is), and says nothing if none fits.
- Anyone with a link can play and download the song until it expires.
- Navidrome sharing is not needed; the service plays the song through its own account.

## Listen along

`/listen/<user>?exp=<unix time>&sig=<hmac>` plays what that user is playing, with pause/play,
download and "open in..." buttons, volume, cosmos mode, a history of what you heard and an ASCII
visualiser (cosmos, bars or tunnel: click it for arrows that switch style). On both pages the
visualiser starts with a big bang when the music does, and collapses when it stops, and the tab icon
is a white ASCII ring on black that slowly pulses. The cosmos has a galaxy (on the bass), a nebula (on the mids) and a
four-pointed sparkle star, which grows with the upper mids, throws out looping filaments on hits in
the low mids and sparks on hits in the treble, and trails stardust with the treble's hiss. (Its
pulsar is put away for now: `PULSAR` in `pages.go`, `showPulsar` in `sparkle.go`.) Cosmos mode hides
everything but the song's title and artist, crossfades the visualiser to twice its resolution, lets
the cosmos spill past its edges and spreads its stars over the page as a twinkling field of
constellations, over which patches of shimmer drift. The field lights up at the music's climaxes:
a drop, when the bass comes back after a lull, or the song growing louder than it has been in a
while. A click anywhere ends it. "Open in..." slides open to links to the song on
YouTube and Spotify (on the listen along page, first its song page, named by `SITE_NAME`): the service finds the Spotify track through ListenBrainz (by MusicBrainz ID, or
else artist, title and album, as the plugin does) and the YouTube video through song.link, when the
link is clicked, and searches the site when they do not know the song. The signature covers the user
and the expiry (24 hours).

- Position and pause state come from `getNowPlaying`, so the player must report playback to
  Navidrome, and the service account must have access to the same libraries.
- The page learns of song changes up to a few seconds late, and jumps in where the host is, unless
  it knew the song was coming: with the plugin's "Pre-load the next song for listeners" on, the
  plugin tells the service (`POST /listen/<user>/next?current=&next=&exp=&sig=`, signed with
  `next:<user>:<current>:<next>:<exp>`) the song after the current one in the host's saved play
  queue. The page fetches it whole while the current one plays and starts it the moment the
  current one ends, from the start, without waiting for the host's player to report it.
- While the page waits for **Join**, it fetches the song playing whole, so it starts at once.
- A song over 320 kbps that is not fetched yet starts as a 128 kbps AAC transcode, which plays
  sooner, while the original is fetched whole; then the original takes over where the host is, with
  a moment's gap. This needs an `aac` transcoding in Navidrome (one of its defaults); without one, the
  original streams.
- Near the end of a song the page asks what is playing every half second, rather than every 2,
  so it hears of the next song sooner. Listeners share one `getNowPlaying` answer for 300 ms.
- `?cosmos` on a listen along link (`/listen/<user>?exp=&sig=&cosmos`) opens the page in cosmos
  mode once the music plays.
- When the host's player stops reporting a song, the page keeps it for 4 seconds, as the next song
  usually follows: its title and artist stay, and what is left of it plays on.
- Audio is the original file (`format=raw`), relayed through this service, so each listener costs
  that bandwidth twice (Navidrome to service, service to listener). If a browser cannot decode the
  file, it asks for FLAC, then 320 kbps MP3 (Navidrome may substitute its default format if one is not configured); transcoding needs ffmpeg on the Navidrome host.
- Only the song being played (and, for a minute, the one before), and the one the plugin says is
  next, can be streamed through a link.
  The Download buttons serve the original file of songs the user played in the last 24 hours
  (while someone had the page open).
- Browsers may require a click on **Join** before playing sound.
- With `NOTIFY_WEBHOOK_URL` set, a Discord channel hears from listeners. The page waits for **Join**,
  which has a box for an optional name ("lets the host know you're listening!"), and the channel is
  told "🎧 Sam joined <user>'s listen along: <artist> - <title>" (or "Someone") once the audio
  starts. Then a button beside Pause sends 🔥, ❤️, ❓ or ⏭ about the song playing ("🔥 Sam thinks
  this is fire (<artist> - <title>)"), sweeping the emoji's shape over the visualiser, then letting the visualiser back, or
  with "..." a message of up to 50 characters ("💬 Sam: <message>"). Names are whatever the
  listener types: nobody signs in. With `NOTIFY_WEBHOOK_MENTIONS`, the host's Discord account is
  mentioned in each notice, and a join reads "joined your listen along". A visitor is
  announced once a minute and may react every second.
- The page uses the [Hactor](https://github.com/dqisme/Hactor) font (MIT licence,
  `fonts/LICENSE-Hactor`) and the visualiser [JetBrains Mono](https://www.jetbrains.com/lp/mono/)
  (SIL OFL, `fonts/OFL-JetBrainsMono.txt`), both served by this service.
- Media keys play and pause the page like its buttons do.
- On an HDR screen, cosmos mode's highlights go brighter than white, as bright as the screen can
  go (being tried out; see `hdr.go`): the star field's glints and waves, and on the visualiser, the
  surge, the big bang, reactions, the sparkle star and glints over the galaxy and the nebula. Chrome,
  Edge and Safari draw them through WebGPU in extended range; Firefox shows HDR videos through holes
  cut in canvases, with a video in the accent colour, made with ffmpeg, behind its glints.
  `?hdr=full|cover|off` picks a mode (kept until `?hdr=auto`), `?hdrpeak=` how many times as bright
  as white full mode goes at most (default 16), and with `?hdr=` given, S starts a surge. The white
  HDR videos are made by `hdr/make-glow.sh`.
- Both pages share their design: the parts they have in common are in `pages.go`.

## Link previews

When a link is posted in Discord (or Slack, Telegram and other apps whose bots fetch previews), the
bot gets the page with Open Graph tags. People opening the link get the page as before.

- **Listen along:** "<user> has invited you to listen along with them", what they are playing, and a picture of that song's cosmos
  with *care to listen with me?* below it.
- **Song pages:** the length and file at the top (e.g. `4:01 - flac/96khz/800kbps file`, as
  `og:site_name`, followed by "- preview below" when there is a video), artist and title, "<user> has shared a
  song with you" when the preview can tell who shared it, the song's cosmos, and the song in one of fxdrome's modes, set with `EMBED_MODE`:
  - `video` (default): an MP4 of the song's cosmos moving to its music, as the page's visualiser
    does, from the big bang as the song starts to the wave running back in after it ends, with the
    song's audio, at 620x366 (Discord shows it smaller still). The service hears the song as the
    page's analyser does and draws the frames at 20 fps on a few cores; ffmpeg decodes the song and
    encodes the frames. Making it starts as soon as a link is made through the API or someone opens
    the song page, so it is usually ready by the time the link is posted (about 2 seconds for four
    minutes on an Apple M-series Mac; allow longer on a small server). Each song's video is kept
    for later links to it, up to `VIDEO_CACHE_MB` in all, the least recently used going first. A
    preview only offers a finished video: one still being made after `VIDEO_WAIT_SECONDS` (default
    4) would time out, so the preview shows the picture alone.
    AAC, MP3, FLAC and Opus audio is copied as it is; other formats, and copies over 100 MB, are
    encoded as AAC, while the frames are drawn. Songs are cut at 10 minutes; a video over 100 MB is
    not offered either.
  - `audio-video`: the original file as both `og:audio` and `og:video`, with the picture as the
    player's first frame. Nothing to make, but Discord only documents MP4, WebM and MOV videos.
  - `audio`: the original file as `og:audio`. Discord does not play it.

  Discord leaves out a video preview's description, so with a video (`video` and `audio-video`)
  who shared it comes as an oEmbed author line (`/id/<trackId>/oembed.json`), which Discord
  shows above the title.

  Try a link in Discord's [Embed Debugger](https://discord.com/developers/embeds).
- The picture is the sky the page shows for that song (with the music in full swing), drawn by the
  service: `preview.go` follows the page's script, and a test (it needs Node.js) checks that they
  agree. The glyphs come from the page's fonts, drawn by `fonts/preview-glyphs.py` (needs Pillow).
- Links in the tags use `SERVICE_URL` if set, like the API. Discord keeps a preview for about 30 minutes.

## HTTP API and Apple Shortcut

Set `API_KEY` (e.g. `openssl rand -hex 32`) to turn on the API. Every request needs
`Authorization: Bearer <API_KEY>` (or `X-API-Key`).

- `GET` or `POST /api/listen?user=<Navidrome username>` makes a listen along link for that user,
  valid for 24 hours. The user can also be sent as JSON `{"user": "..."}`, a form field or plain text.
- The answer has `url`, `expires`, `playing` (`title` and `artist`, or null) and a ready-to-show
  `message`, e.g. `🎧 Listen along to Artist — Title: <link>`.
- `GET` or `POST /api/song?user=<Navidrome username>` links to the song page of what that user is
  playing, valid for 24 hours, with the same fields (`message` is e.g. `🎵 Artist — Title: <link>`).
  When nothing is playing it answers 404 with `ok: false` and a `message` saying so.
- Links use `SERVICE_URL` if set, otherwise the address the request came to (`X-Forwarded-Proto` and
  `X-Forwarded-Host` behind a proxy).

Shortcut: **Get Contents of URL** `https://share.example.com/api/listen?user=<you>`, header
`Authorization: Bearer <key>`. Then **Get Dictionary Value** `url` → **Share** (or **Copy to
Clipboard**), or `message` → **Show Notification**. For the song page, use `/api/song` instead.

## Setup

1. Create a Navidrome account for the service. It must be able to see the libraries the songs are in.
2. Run the service (stdlib only; ffmpeg for video previews, which the image includes):

   | Variable | Meaning |
   |---|---|
   | `NAVIDROME_URL` | Navidrome URL as seen from the service, e.g. `http://navidrome:4533` |
   | `NAVIDROME_USER` / `NAVIDROME_PASSWORD` | the service account |
   | `SHARE_SECRET` | long random string, also entered in the plugin |
   | `LISTEN_ADDR` | default `:8080` |
   | `API_KEY` | optional: turns on the HTTP API (see above) |
   | `SERVICE_URL` | optional: this service's public URL, for links the API makes |
   | `EMBED_MODE` | optional: `video` (default, needs ffmpeg), `audio-video` or `audio` (see link previews) |
   | `VIDEO_DIR` | optional: where preview videos are kept, by default in the temp folder; mount a volume there to keep them across restarts |
   | `VIDEO_WAIT_SECONDS` | optional: how long a preview waits for a video still being made before showing the picture instead, default `4` |
   | `VIDEO_CACHE_MB` | optional: how much space preview videos may take, default `2048` (about 55 four-minute songs with FLAC audio, or 150 with 320 kbps MP3) |
   | `ACCENT_COLOUR`, `BACKGROUND_COLOUR`, `TEXT_COLOUR`, `ERROR_COLOUR` | optional: the pages' colours as `#rrggbb`, by default `#03f807`, `#0b0e13`, `#e6edf3` and `#f85149`. Previews are drawn in the background and text colours, and Discord edges embeds with the accent |
   | `SITE_NAME` | optional: what the listen along page's "open in..." calls the song page, default `song page` |
   | `NOTIFY_WEBHOOK_URL` | optional: a Discord webhook (channel settings, Integrations, Webhooks) told when someone joins a listen along, and of their reactions |
   | `NOTIFY_WEBHOOK_MENTIONS` | optional: hosts to mention in their notices, as `navidromeuser=discorduserid,...` (copy a user ID with Developer Mode on) |
   | `NOTIFY_PREVIEW_READY` | optional: `true` tells the `NOTIFY_WEBHOOK_URL` channel when the video preview of a song link made by the API is ready to post, mentioning the user if `NOTIFY_WEBHOOK_MENTIONS` names them. Needs `EMBED_MODE=video` |
   | `DISPLAY_NAMES` | optional: `true` calls users by their Navidrome name, not their username, in link previews and webhook notices. `NAVIDROME_USER` must be an admin to read the names; users without a name, or any failure, keep the username |

   The image is built by CI: `ghcr.io/quite-frasmotic/discord-rpc-sharing:latest` (see `compose.yaml`).
   To test changes on a VM first, `./dev-deploy.sh [compose dir]` builds an arm64 image, loads it on
   the VM over SSH (it asks for the host, or set `HOST`) and, given the directory, restarts compose with it.
   To build it yourself:

   ```sh
   docker build -t discord-rpc-sharing . && docker run -d -p 8080:8080 --env-file .env discord-rpc-sharing
   ```

3. Put it behind HTTPS on a public hostname and enter that URL and the same secret in the plugin
   settings (**Share Service URL**, **Share Service Secret**).

Test: `go test ./...`
