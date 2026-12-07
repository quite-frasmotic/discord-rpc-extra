# discord-rpc-sharing

Small HTTP service for the Discord Rich Presence plugin. Navidrome plugins can't serve HTTP, so
the plugin links every clickable part of the activity (artwork, title, artist) to this service.
When someone opens the link, the service creates a Navidrome share for that track with a
**24-hour expiry** and redirects to it. If Navidrome takes more than ~2 seconds, a status page
(styled after the navilinks grabsong status page) refreshes until the share is ready.

- Links look like `https://share.example.com/t/<trackId>?sig=<hmac>`. The signature is an
  HMAC-SHA256 (first 32 hex chars) of the track ID with `SHARE_SECRET`, so only links the plugin
  generated can create shares.
- An existing share is reused while it has more than an hour left, so repeated clicks don't pile up shares.
- `HEAD` requests and link unfurlers (Discordbot etc.) never create shares.

## Setup

1. Navidrome must have sharing enabled: `ND_ENABLESHARING=true`. Set `ND_SHAREURL` if Navidrome
   is behind a proxy.
2. Create a Navidrome account for the service (it owns the shares and must be able to see the library).
3. Run the service (stdlib only, no dependencies):

   | Variable | Meaning |
   |---|---|
   | `NAVIDROME_URL` | Navidrome URL as seen from the service, e.g. `http://navidrome:4533` |
   | `NAVIDROME_PUBLIC_URL` | Public Navidrome URL; visitors are redirected to `<this>/share/<id>` |
   | `NAVIDROME_USER` / `NAVIDROME_PASSWORD` | the service account |
   | `SHARE_SECRET` | long random string, also entered in the plugin |
   | `LISTEN_ADDR` | default `:8080` |

   ```sh
   docker build -t discord-rpc-sharing . && docker run -d -p 8080:8080 --env-file .env discord-rpc-sharing
   ```

4. Put it behind HTTPS on a public hostname and enter that URL and the same secret in the plugin
   settings (**Share Service URL**, **Share Service Secret**).

Test: `go test ./...`
