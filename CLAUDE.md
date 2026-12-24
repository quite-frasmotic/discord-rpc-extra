# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Layout

Two separate Go modules:

- **Root:** the Navidrome plugin, compiled to WebAssembly (`plugin.wasm`) and packaged with
  `manifest.json` as `discord-rpc-extra.ndp`. It uses the Navidrome plugin PDK.
- **`share-service/`:** `discord-rpc-sharing`, a standalone HTTP service (standard library only,
  plus ffmpeg at runtime). It serves the song pages, listen along pages, link previews and API
  that the plugin links to. It ships as the Docker image `ghcr.io/quite-frasmotic/discord-rpc-sharing`.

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
  State lives in host services: keep-alive schedules are keyed by username, each user's Discord
  session token, activity, image URLs and Spotify URLs live in the host cache, and their renewed
  OAuth tokens live in the KV store.
- `main.go` handles `PlaybackReport` (the play/pause/stop state machine) and the scheduler
  callbacks. `presence.go` sets activities through Discord's headless sessions, posting them again
  every 15 minutes while a track plays. `discordauth.go` renews each user's OAuth tokens from the
  sign-in they pasted. Artwork goes through the Cover Art Archive, then uguu.se, then the direct
  Navidrome URL (`coverart.go`); Discord proxies the URL itself.
- `lastfmpresence.go` shows what users play elsewhere, from Last.fm (`lastfm.go`): `OnInit` sets a
  recurring 10s check, and the progress bar's start is worked out from the scrobbles around the
  play. Tracks found in the library (`librarymatch.go`, via `search3`) link like Navidrome plays.
  Navidrome's own activity wins over Last.fm's.
- Settings are declared in `manifest.json` (its `config.schema`). A new setting needs adding there.
- Plugin tests use Ginkgo/Gomega, with testify mocks of the PDK host services
  (`plugin_suite_test.go`).

## Plugin and service contract

The plugin signs links itself (`sharelink.go`, `listennext.go`). The service checks them
(`song.go`, `listen.go`, `nextsong.go`). Both sides use HMAC-SHA256 with the shared secret, expiry
in base 36, and prefixes such as `id:`, `by:`, `listen:` and `next:`. Known-answer tests on both
sides (`TestShareSignatureKnownAnswer`, `TestSongLinkKnownAnswer`, `TestSignatureKnownAnswer`) must
keep agreeing. Change both sides together.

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
- Discord sign-in (`signin.go`) runs the OAuth flow for the plugin's Discord application and shows
  the refresh token, which users paste into the plugin's settings.
- Service tests use `fakeNavidrome` (`service_test.go`) and `fakeFFmpeg` (`preview_test.go`)
  instead of real servers.
