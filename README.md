# Discord RPC Extra

Shows what you're playing on Navidrome as your Discord status, with song pages and listen along
links. Based on [Navicord].

Two parts work together: a small Navidrome plugin that reports playback, and a Go service in
`share-service/` that signs users in to Discord, sets their activity with Discord's headless
sessions and serves the pages. No Discord login token is needed.

![Rich Presence][screenshot]

## Features

- Track, artist, album art and progress in your Discord status
- Activity name of your choice: Navidrome, track, album, artist or a custom template
- What you play elsewhere, from your Last.fm now playing, linked to your copy when you have it
- **Song pages:** clicking the activity opens a page that plays the song
- **Listen along:** a page that plays in sync with you, with reactions sent to Discord
- **Link previews:** Discord embeds with a video of the song's visualiser
- **HTTP API:** make links from an Apple Shortcut

## Setup

1. Create an application in the [Discord Developer Portal]:
   - Turn on the **Discord Social SDK** for it (its getting started form).
   - Under **OAuth2**, add the redirect `<service URL>/discord/callback`.
   - Copy its **Client ID** and **Client Secret**.
2. Create a Navidrome account for the service that can see your libraries.
3. Run `ghcr.io/quite-frasmotic/discord-rpc-sharing:latest` behind HTTPS (see
   `share-service/compose.yaml` and `.env.example`), with the settings [below](#service-settings).
4. Download `discord-rpc-extra.ndp` from [Releases] into Navidrome's `plugins` folder. In
   **Settings > Plugins > Discord RPC Extra**, enter the service's URL and secret, and enable it.
5. Each user opens `<service URL>/discord/signin`, signs in with their Navidrome account and
   allows the application. They can add their Last.fm username on the page that follows.
6. In Discord, turn on **Activity Privacy > Display current activity as a status message**.

The service renews sign-ins itself. If one stops working (for example, after the user removes the
application in Discord), Navidrome's log says so: the user signs in again.

### Custom activity name

Set **Activity Name Display** to Custom and use these in the template:

| Placeholder  | Value                                                        |
|--------------|--------------------------------------------------------------|
| `{track}`    | Track title                                                  |
| `{artist}`   | Main artist                                                  |
| `{artists}`  | All artists, joined with ` • `                               |
| `{album}`    | Album                                                        |
| `{spec}`     | Format, sample rate and bit rate, e.g. `flac/96khz/1000kbps` |
| `{playlist}` | The playlist you're most likely playing from, or blank       |

`{playlist}` is guessed from the songs played just before. List playlists it should never pick,
such as one with every song, in **Playlists to leave out of {playlist}**.

### Last.fm

With `LASTFM_API_KEY` set (get one at [Last.fm API]), users who gave their Last.fm username also
show what they play on other players. Last.fm is checked every 10 seconds (30 after 10 minutes of
nothing), and again as a track should end. The progress bar counts from when the play before it
ended, from the scrobbles. When the song is in the library, the activity links to it as a
Navidrome play does, without listen along. Navidrome's own plays come first.

## Service settings

The service keeps users' Discord sign-ins in `DATA_DIR`: mount a volume there. Links are signed
with the shared secret and expire after 24 hours.

Required settings:

| Variable                | Value                                                             |
|-------------------------|-------------------------------------------------------------------|
| `NAVIDROME_URL`         | Navidrome as the service reaches it, e.g. `http://navidrome:4533` |
| `NAVIDROME_USER`        | The service account                                               |
| `NAVIDROME_PASSWORD`    | Its password                                                      |
| `SHARE_SECRET`          | A long random string, also entered in the plugin                  |
| `SERVICE_URL`           | Its public URL, for links in activities and the Discord sign-in   |
| `DISCORD_CLIENT_ID`     | The Discord application                                           |
| `DISCORD_CLIENT_SECRET` | Its client secret                                                 |

Optional settings:

| Variable                  | Value                                                                |
|---------------------------|----------------------------------------------------------------------|
| `LISTEN_ADDR`             | Address to listen on, default `:8080`                                |
| `DATA_DIR`                | Where sign-ins are kept, default `./data`                            |
| `MEMBER_LIST`             | Line the member list shows: `artist` (default) or `track`            |
| `PLAY_BUTTON`             | `false` leaves out the **Play on Navidrome** button                  |
| `PLAY_BUTTON_LABEL`       | What that button says                                                |
| `LISTEN_ALONG_BUTTON`     | `true` adds a **Listen along** button, which anyone may follow       |
| `LASTFM_API_KEY`          | Shows what users play elsewhere, from Last.fm                        |
| `LASTFM_ACTIVITY_NAME`    | Their activity name, default `music on last.fm`; takes `{track}` etc |
| `API_KEY`                 | Turns on the HTTP API                                                |
| `EMBED_MODE`              | `video` (default, needs ffmpeg) or `audio`                           |
| `VIDEO_DIR`               | Where preview videos are kept; mount a volume to keep them           |
| `VIDEO_CACHE_MB`          | Space for preview videos, default `2048`                             |
| `VIDEO_WAIT_SECONDS`      | How long a preview waits for its video, default `4`                  |
| `NOTIFY_WEBHOOK_URL`      | Discord webhook for listen along joins and reactions                 |
| `NOTIFY_WEBHOOK_MENTIONS` | Hosts to mention, as `navidromeuser=discorduserid,...`               |
| `NOTIFY_PREVIEW_READY`    | `true` posts to the webhook when an API link's video is ready        |
| `DISPLAY_NAMES`           | `true` shows Navidrome names, not usernames (needs an admin account) |
| `SITE_NAME`               | What the listen page calls the song page                             |
| `ACCENT_COLOUR` etc.      | Page colours as `#rrggbb`: also `BACKGROUND_`, `TEXT_`, `ERROR_`     |

### Pre-loading for listen along

The plugin's **Pre-load the next song for listeners** sends the next song in your saved play
queue, so listeners switch songs without a gap. It needs a player that saves its queue, such as
Feishin.

### HTTP API

With `API_KEY` set, send `Authorization: Bearer <key>` to:

- `/api/song?user=<username>` for a song page link to what the user is playing
- `/api/listen?user=<username>` for a listen along link

Each answer has a `url` and a ready-to-share `message`. In an Apple Shortcut, use **Get Contents
of URL**, then **Get Dictionary Value** `url` and **Share**.

## Development

```sh
make test      # plugin tests
make package   # builds discord-rpc-extra.ndp (TinyGo if installed, else Go)
cd share-service && go test ./...
```

The preview glyph images are drawn by `share-service/fonts/preview-glyphs.py`, which needs Pillow.

[Navicord]: https://github.com/logixism/navicord
[Releases]: https://github.com/quite-frasmotic/discord-rpc-extra/releases
[Discord Developer Portal]: https://discord.com/developers/applications
[Last.fm API]: https://www.last.fm/api/account/create
[screenshot]: .github/ss-richpresence.webp
