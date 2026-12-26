// discord-rpc-sharing shows what Navidrome users play as their Discord activity, as the plugin
// reports it (presenceapi.go) or Last.fm says (lastfmwatch.go), and serves the pages activities
// link to: a song page for each track and a listen along page for each user, both valid for 24
// hours, plus an HTTP API.
//
// Environment:
//
//	NAVIDROME_URL         Navidrome URL reachable from this service, e.g. http://navidrome:4533
//	NAVIDROME_USER        Navidrome account the service uses (must see the libraries)
//	NAVIDROME_PASSWORD    its password
//	SHARE_SECRET          secret shared with the plugin's "Share Service Secret" setting
//	LISTEN_ADDR           default :8080
//	API_KEY               optional: turns on the HTTP API for Apple Shortcuts (api.go)
//	SERVICE_URL           optional: this service's public URL, e.g. https://share.example.com;
//	                      by default the API works it out from each request
//	EMBED_MODE            how song page link previews offer the song: video (default; needs ffmpeg)
//	                      or audio, as in fxdrome
//	VIDEO_DIR             optional: where preview videos are kept, by default in the temp folder
//	VIDEO_CACHE_MB        optional: how much space they may take, by default 2048
//	SITE_NAME             optional: what the listen page calls its link to the song page
//	NOTIFY_PREVIEW_READY  optional: true tells NOTIFY_WEBHOOK_URL when the video preview of a song
//	                      link made by the API is ready to post (needs EMBED_MODE=video)
//	DISPLAY_NAMES         optional: true calls users by their Navidrome name in previews and
//	                      notices, rather than their username; NAVIDROME_USER must be an admin
//	ACCENT_COLOUR, BACKGROUND_COLOUR, TEXT_COLOUR, ERROR_COLOUR
//	                      optional: the pages' colours, as #rrggbb (theme.go)
//	DISCORD_CLIENT_ID, DISCORD_CLIENT_SECRET
//	                      optional: the Discord application activities are shown through, which
//	                      turns on /discord/signin (signin.go); its OAuth2 redirects must include
//	                      SERVICE_URL/discord/callback
//	DATA_DIR              where users' Discord sign-ins are kept, by default ./data
//	MEMBER_LIST           optional: which line of the activity the member list shows, artist
//	                      (default) or track
//	PLAY_BUTTON           optional: false leaves out the activity's button to the song page
//	PLAY_BUTTON_LABEL     optional: what that button says, by default "Play on Navidrome"
//	LISTEN_ALONG_BUTTON   optional: true adds a button to the user's listen along page
//	LASTFM_API_KEY        optional: shows what users play elsewhere, from their Last.fm now
//	                      playing, once they give their Last.fm username after signing in
//	LASTFM_ACTIVITY_NAME  optional: the activity name for those plays, by default
//	                      "music on last.fm"; takes {track}, {artist} and {album}
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	get := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	trim := func(s string) string { return strings.TrimRight(s, "/") }

	var missing []string
	for _, k := range []string{"NAVIDROME_URL", "NAVIDROME_USER", "NAVIDROME_PASSWORD", "SHARE_SECRET"} {
		if get(k) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		log.Fatalf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	addr := get("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	mode := strings.ToLower(get("EMBED_MODE"))
	switch mode {
	case "":
		mode = "video"
	case "video", "audio":
	default:
		log.Fatalf("EMBED_MODE must be video or audio, not %q", mode)
	}
	webhook := get("NOTIFY_WEBHOOK_URL")
	if webhook != "" && !strings.HasPrefix(webhook, "https://") {
		log.Fatalf("NOTIFY_WEBHOOK_URL must be an https:// URL")
	}
	mentions, err := parseMentions(get("NOTIFY_WEBHOOK_MENTIONS"))
	if err != nil {
		log.Fatalf("NOTIFY_WEBHOOK_MENTIONS: %v", err)
	}
	displayNames, err := strconv.ParseBool(cmp.Or(get("DISPLAY_NAMES"), "false"))
	if err != nil {
		log.Fatalf("DISPLAY_NAMES must be true or false, not %q", get("DISPLAY_NAMES"))
	}
	notifyPreview, err := strconv.ParseBool(cmp.Or(get("NOTIFY_PREVIEW_READY"), "false"))
	if err != nil {
		log.Fatalf("NOTIFY_PREVIEW_READY must be true or false, not %q", get("NOTIFY_PREVIEW_READY"))
	}
	if notifyPreview && (webhook == "" || mode != "video") {
		log.Fatal("NOTIFY_PREVIEW_READY needs NOTIFY_WEBHOOK_URL and EMBED_MODE=video")
	}
	colours, err := parseTheme(get)
	if err != nil {
		log.Fatal(err)
	}
	discord := discordApp{
		ClientID: get("DISCORD_CLIENT_ID"), ClientSecret: get("DISCORD_CLIENT_SECRET"),
	}
	if (discord.ClientID == "") != (discord.ClientSecret == "") {
		log.Fatal("DISCORD_CLIENT_ID and DISCORD_CLIENT_SECRET must be set together")
	}
	if discord.configured() && get("SERVICE_URL") == "" {
		log.Fatal("DISCORD_CLIENT_ID needs SERVICE_URL, for the links in activities")
	}
	presence, err := parsePresence(get)
	if err != nil {
		log.Fatal(err)
	}
	users, err := openUsers(cmp.Or(get("DATA_DIR"), "data"))
	if err != nil {
		log.Fatalf("DATA_DIR: %v", err)
	}
	videoDir := get("VIDEO_DIR")
	if videoDir == "" {
		videoDir = filepath.Join(os.TempDir(), "discord-rpc-sharing-videos")
	}
	var videoCache int64
	if mb := get("VIDEO_CACHE_MB"); mb != "" {
		n, err := strconv.ParseInt(mb, 10, 64)
		if err != nil || n <= 0 {
			log.Fatalf("VIDEO_CACHE_MB must be a number of megabytes, not %q", mb)
		}
		videoCache = n << 20
	}
	var videoWait time.Duration
	if secs := get("VIDEO_WAIT_SECONDS"); secs != "" {
		n, err := strconv.ParseFloat(secs, 64)
		if err != nil || n <= 0 {
			log.Fatalf("VIDEO_WAIT_SECONDS must be a number of seconds, not %q", secs)
		}
		videoWait = time.Duration(n * float64(time.Second))
	}
	if mode == "video" {
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			log.Fatal("EMBED_MODE=video needs ffmpeg")
		}
		if err := os.MkdirAll(videoDir, 0o700); err != nil {
			log.Fatal(err)
		}
	}

	srv := newServer(
		config{
			Secret: get("SHARE_SECRET"), APIKey: get("API_KEY"), ServiceURL: trim(get("SERVICE_URL")),
			NotifyWebhook: webhook, Mentions: mentions,
			EmbedMode: mode, VideoDir: videoDir, VideoCache: videoCache, VideoWait: videoWait, SiteName: get("SITE_NAME"), Theme: colours,
			DisplayNames: displayNames, NotifyPreviewReady: notifyPreview, Discord: discord,
			Users: users, Presence: presence,
			LastFM: lastfmSettings{APIKey: get("LASTFM_API_KEY"), ActivityName: get("LASTFM_ACTIVITY_NAME")},
		},
		&subsonicClient{BaseURL: trim(get("NAVIDROME_URL")), User: get("NAVIDROME_USER"), Password: get("NAVIDROME_PASSWORD")},
	)
	if mode == "video" {
		go func() {
			for ; ; time.Sleep(time.Hour) {
				srv.videos.cleanVideos()
			}
		}()
	}
	if discord.configured() && get("LASTFM_API_KEY") != "" {
		go srv.watchLastfm(context.Background())
	}
	log.Printf("discord-rpc-sharing listening on %s (previews: %s)", addr, mode)
	log.Fatal((&http.Server{Addr: addr, Handler: srv, ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
}

// openUsers opens the store of users who signed in, in dir, making dir if needed.
func openUsers(dir string) (*userStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return openUserStore(filepath.Join(dir, "users.json"))
}

// parsePresence reads how activities look.
func parsePresence(get func(string) string) (presenceSettings, error) {
	settings := presenceSettings{PlayButtonLabel: get("PLAY_BUTTON_LABEL")}
	switch strings.ToLower(get("MEMBER_LIST")) {
	case "", "artist":
	case "track":
		settings.MemberListTrack = true
	default:
		return settings, fmt.Errorf("MEMBER_LIST must be artist or track, not %q", get("MEMBER_LIST"))
	}
	var err error
	if settings.PlayButton, err = parseBool(get, "PLAY_BUTTON", true); err != nil {
		return settings, err
	}
	settings.ListenButton, err = parseBool(get, "LISTEN_ALONG_BUTTON", false)
	return settings, err
}

func parseBool(get func(string) string, key string, fallback bool) (bool, error) {
	if get(key) == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(get(key))
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, not %q", key, get(key))
	}
	return value, nil
}
