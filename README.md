# Discord RPC Extra

A Navidrome plugin that shows what you're playing as your Discord status, plus an optional share
service that turns it into song pages and listen along links. Based on [Navicord].

Each user signs in to Discord once, through your own Discord application, and the plugin sets
their activity with Discord's headless sessions. No Discord login token is needed.

![Rich Presence][screenshot]

## Features

- Track, artist, album art and progress in your Discord status, with a pause timer
- Activity name of your choice: Navidrome, track, album, artist or a custom template
- Album art from Navidrome, the [Cover Art Archive] or temporary [uguu.se] hosting
- Spotify links on the title and artwork, through [ListenBrainz]
- What you play elsewhere, from your Last.fm now playing, linked to your copy when you have it
- With the share service:
  - **Song pages:** clicking the activity opens a page that plays the song
  - **Listen along:** a page that plays in sync with you, with reactions sent to Discord
  - **Link previews:** Discord embeds with a video of the song's visualiser
  - **HTTP API:** make links from an Apple Shortcut

## Plugin setup

Signing in to Discord goes through the [share service](#share-service), so set that up too.

1. Download `discord-rpc-extra.ndp` from [Releases] into Navidrome's `plugins` folder.
2. Create an application in the [Discord Developer Portal]:
   - Turn on the **Discord Social SDK** for it (its getting started form).
   - Under **OAuth2**, add the redirect `<share service URL>/discord/callback`.
   - Copy its **Client ID** and **Client Secret**.
3. Give both to the share service as `DISCORD_CLIENT_ID` and `DISCORD_CLIENT_SECRET`.
4. In Navidrome, open **Settings > Plugins > Discord RPC Extra** and enter the Client ID and
   Client Secret.
5. Each user opens `<share service URL>/discord/signin`, allows the application, and copies what
   the page shows. Add it with their Navidrome username under **Discord Sign-ins**.
6. In Discord, turn on **Activity Privacy > Display current activity as a status message**.
7. Enable the plugin.

A sign-in keeps working while the plugin renews it. If it stops (for example, after the user
removes the application in Discord), Navidrome's log says so: sign in again and paste the new one.

### Album art

Discord must be able to reach the artwork. Pick one:

- **Public Navidrome:** set `ND_BASEURL` to its public URL and restart Navidrome.
- **MusicBrainz-tagged music:** turn on **Use artwork from Cover Art Archive**.
- **Private Navidrome:** turn on **Upload artwork to uguu.se** (files expire after 3 hours).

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

The plugin can also show what users play on other players, from their Last.fm now playing:

1. Get an API key at [Last.fm API] and enter it as **Last.fm API Key**.
2. Add each user's **Last.fm Username** to their sign-in.

Last.fm is checked every 10 seconds (30 after 10 minutes of nothing), and again as a track should
end. The progress bar counts from when the play before it ended, from the scrobbles. When the song
is in the user's library, the activity links to it as a Navidrome play does, without listen along.
Navidrome's own plays come first. **Last.fm Activity Name** takes `{track}`, `{artist}` and
`{album}`, and is `music on last.fm` by default.

## Share service

Navidrome plugins can't serve web pages, so a small Go service in `share-service/` does. Links are
signed with a shared secret and expire after 24 hours.

### Running it

1. Create a Navidrome account for the service that can see your libraries.
2. Run `ghcr.io/quite-frasmotic/discord-rpc-sharing:latest` (see `share-service/compose.yaml`).
3. Put it behind HTTPS and enter its URL and secret in the plugin's **Share Service URL** and
   **Share Service Secret**.

Required settings:

| Variable             | Value                                                             |
|----------------------|-------------------------------------------------------------------|
| `NAVIDROME_URL`      | Navidrome as the service reaches it, e.g. `http://navidrome:4533` |
| `NAVIDROME_USER`     | The service account                                               |
| `NAVIDROME_PASSWORD` | Its password                                                      |
| `SHARE_SECRET`       | A long random string, also entered in the plugin                  |

Optional settings:

| Variable                  | Value                                                                |
|---------------------------|----------------------------------------------------------------------|
| `LISTEN_ADDR`             | Address to listen on, default `:8080`                                |
| `SERVICE_URL`             | Public URL, for links the API makes and the Discord sign-in          |
| `DISCORD_CLIENT_ID`       | The plugin's Discord application, which turns on `/discord/signin`   |
| `DISCORD_CLIENT_SECRET`   | Its client secret                                                    |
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

### Plugin buttons

- **Play on Navidrome** (on by default) opens the song page. Its text can be changed.
- **Listen along** (off by default) opens the listen along page. Anyone who can see your status
  can listen.
- **Pre-load the next song for listeners** sends the next song in your saved play queue, so
  listeners switch songs without a gap. It needs a player that saves its queue, such as Feishin.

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
[Cover Art Archive]: https://coverartarchive.org
[uguu.se]: https://uguu.se
[ListenBrainz]: https://listenbrainz.org
[Releases]: https://github.com/quite-frasmotic/discord-rpc-extra/releases
[Discord Developer Portal]: https://discord.com/developers/applications
[Last.fm API]: https://www.last.fm/api/account/create
[screenshot]: .github/ss-richpresence.webp
