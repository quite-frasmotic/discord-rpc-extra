# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Layout

Two separate Go modules:

- **Root:** the Navidrome plugin, compiled to WebAssembly (`plugin.wasm`) and packaged with
  `manifest.json` as `discord-rpc-extra.ndp`. It uses the Navidrome plugin PDK, and only reports
  playback to the service.
- **`share-service/`:** `discord-rpc-sharing`, a standalone HTTP service (standard library only,
  plus ffmpeg at runtime). It signs users in to Discord, shows their activities, checks Last.fm,
  and serves the song pages, listen along pages, link previews and API. It ships as the Docker
  image `ghcr.io/quite-frasmotic/discord-rpc-sharing`.

## Commands

```sh
make test                         # plugin tests (go test -race ./...)
make package                      # plugin .ndp (TinyGo if installed, else GOOS=wasip1 go build)
go test -run TestDiscordPlugin ./... -ginkgo.focus "<description>"   # one plugin spec

cd share-service
go test ./...                     # service tests
go test -run TestPreviewTags .    # one service test
./dev-deploy.sh [compose dir]     # build an arm64 image and load it on a VM over SSH
```

CI (`.github/workflows/build.yml`) runs both test suites, builds the plugin with TinyGo, and pushes
the service image from `master`.

## Plugin architecture

- Navidrome plugins are stateless: every call builds a fresh instance and reloads its settings.
  The host cache keeps looked-up file details, playlists and the next song sent.
- `main.go` turns each `PlaybackReport` into a signed `POST /presence/<user>` to the service,
  with the activity name worked out here, as it needs Navidrome as the user ({spec} and
  {playlist}, `placeholders.go`). `listennext.go` tells listen along the next song in the queue.
- Settings are declared in `manifest.json` (its `config.schema`). A new setting needs adding there.
- Plugin tests use Ginkgo/Gomega, with testify mocks of the PDK host services.

## Plugin and service contract

The plugin signs its requests (`signing.go`, `listennext.go`). The service checks them
(`presenceapi.go`, `nextsong.go`). Both sides use HMAC-SHA256 with the shared secret, cut to 16
hex characters, with prefixes such as `presence:` and `next:`. Known-answer tests on both sides
(`TestShareSignatureKnownAnswer`, `TestPresenceSignatureKnownAnswer`, `TestSignatureKnownAnswer`)
must keep agreeing. Change both sides together. The service alone signs and checks song page and
listen along links.

## Share service architecture

- Settings come only from environment variables, read in `main.go`; its doc comment lists them.
  They become `config` in `service.go`, and `Server.ServeHTTP` routes requests.
- The pages are HTML/CSS/JS kept as Go strings: `pages.go` holds the parts both pages share,
  `songpage.go` and `listenpage.go` hold the rest.
- Navidrome is reached through the Subsonic API (`subsonic.go`). The listen along state comes from
  `getNowPlaying` (`listen.go`). Display names use Navidrome's own API (`names.go`).
- Link previews (`preview.go`) serve Open Graph tags to bots only (`isBot`), plus oEmbed author
  lines. `preview.go` ports the page's cosmos visualiser to Go. `TestCosmosMatchesPage` runs the
  page's script under Node.js (and is skipped without it) to check that the two agree, so a cosmos change in `pages.go` must
  be mirrored in `preview.go` and `motion.go`.
- Video previews (`video.go`) render frames in Go and mux them with ffmpeg, and are cached on
  disk. Bump `videoSuffix` whenever videos would look different, so cached ones are made again.
- The glyph PNGs in `fonts/` are drawn by `fonts/preview-glyphs.py`, which needs Pillow. Run it
  again after changing fonts or the caption.
- Webhook notices (`joined.go`, `previewready.go`) go to `NOTIFY_WEBHOOK_URL`.
- Discord sign-in (`signin.go`) checks the user's Navidrome login, runs the OAuth flow and keeps
  their tokens in `DATA_DIR/users.json` (`store.go`). `settings.go` takes their Last.fm username.
- Activities (`presence.go`) go through Discord's headless sessions (`discord.go`), posted again
  every 15 minutes with `time.AfterFunc`. `activity.go` builds them with signed song page, artwork
  and listen along links. Navidrome's activity comes first: one from Last.fm never replaces it.
- `lastfmwatch.go` checks Last.fm every 10s (`lastfm.go`), working out the progress bar's start
  from the scrobbles around the play, and links tracks found in the library (`librarymatch.go`).
- Service tests use `fakeNavidrome` (`service_test.go`), `fakeFFmpeg` (`preview_test.go`),
  `fakeDiscordAPI` (`presence_test.go`) and `fakeLastfm` (`lastfm_test.go`) instead of real
  servers.
