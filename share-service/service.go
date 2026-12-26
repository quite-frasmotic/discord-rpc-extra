package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"image/color"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const sigHexLen = 16 // must match the plugin's sigHexLen: 64 bits

var trackIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// signature is what signs links: an HMAC-SHA256, cut to sigHexLen hex characters. The plugin
// computes the same.
func signature(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

// Links carry their expiry (Unix seconds) in base 36: 6 characters.
func expiryParam(exp int64) string { return strconv.FormatInt(exp, 36) }

// linkExpired says whether a link's exp has passed, or is not one.
func (s *Server) linkExpired(exp string) bool {
	until, err := strconv.ParseInt(exp, 36, 64)
	return err != nil || s.now().Unix() > until
}

type config struct {
	Secret             string
	APIKey             string            // enables the HTTP API (api.go) when set
	ServiceURL         string            // this service's public URL, for links the API hands out; optional
	NotifyWebhook      string            // a Discord webhook told when someone joins a listen along (joined.go) or a preview is ready (previewready.go); optional
	Mentions           map[string]string // Navidrome user to Discord user ID, mentioned in their notices
	EmbedMode          string            // how song page previews offer the song: video or audio (preview.go)
	VideoDir           string            // where videos for previews are kept (video.go)
	VideoCache         int64             // bytes they may take, or 0 for the default
	VideoWait          time.Duration     // how long a preview waits for a video being made, or 0 for the default
	SiteName           string            // what the listen page calls its link to the song page; optional
	Theme              theme             // the pages' colours (theme.go); the zero theme is the default
	DisplayNames       bool              // call users by their Navidrome name in previews and notices (names.go)
	NotifyPreviewReady bool              // tell the webhook when an API song link's video is made (previewready.go)
	Discord            discordApp        // the Discord app activities are shown through (signin.go); optional
	Users              *userStore        // who signed in to Discord (store.go); in memory when nil
	Presence           presenceSettings  // how activities look (activity.go)
	LastFM             lastfmSettings    // shows what users play elsewhere (lastfmwatch.go); optional
}

// Server serves song pages (song.go), listen along pages (listen.go) and the HTTP API (api.go).
type Server struct {
	cfg        config
	navidrome  *subsonicClient
	now        func() time.Time
	listenHTML string        // listenPage, with the site name and colours
	songHTML   string        // songPage, with the colours
	palette    color.Palette // what previews are drawn in

	listen  listenState
	songs   songCache
	videos  *videoMaker
	open    openLinks
	joined  notices // listen along joins announced (joined.go)
	reacted notices // and reactions
	names   displayNames

	accentGlow glowMaker // the accent colour's HDR light (hdrglow.go)

	users              *userStore    // who signed in to Discord
	presence           presenceState // their activities (presence.go)
	lastfm             lastfmWatch   // what the Last.fm checks know (lastfmwatch.go)
	lastfmAPIURL       string
	discordAPIURL      string
	keepAliveDelay     time.Duration
	notReadyDelay      time.Duration
	discordTokenURL    string        // where sign-in codes are swapped for tokens (signin.go)
	signinFailureDelay time.Duration // how long a wrong Navidrome login waits
}

func newServer(cfg config, nd *subsonicClient) *Server {
	if cfg.SiteName == "" {
		cfg.SiteName = "song page"
	}
	if cfg.Theme == (theme{}) {
		cfg.Theme = defaultTheme
	}
	if cfg.Users == nil {
		cfg.Users, _ = openUserStore("")
	}
	s := &Server{cfg: cfg, navidrome: nd, now: time.Now, palette: cfg.Theme.palette(),
		users: cfg.Users, discordTokenURL: discordTokenURL, signinFailureDelay: signinFailureDelay,
		discordAPIURL: discordAPIURL, keepAliveDelay: keepAliveDelay, notReadyDelay: notReadyDelay,
		lastfmAPIURL: lastfmAPIURL}
	s.lastfm.lookups.now = func() time.Time { return s.now() }
	colours := strings.NewReplacer(themeMark, cfg.Theme.css())
	s.listenHTML = colours.Replace(strings.Replace(listenPage, siteNameMark, html.EscapeString(cfg.SiteName), 1))
	s.songHTML = colours.Replace(songPage)
	s.videos = newVideoMaker(s, cfg.VideoDir)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.EscapedPath()
	switch {
	case p == "/healthz":
		text(w, http.StatusOK, "ok")
	case strings.HasPrefix(p, "/api/"):
		s.handleAPI(w, r)
	case r.Method != http.MethodGet && r.Method != http.MethodHead && !(r.Method == http.MethodPost && acceptsPost(p)):
		text(w, http.StatusMethodNotAllowed, "Method not allowed")
	case strings.HasPrefix(p, "/fonts/"):
		serveFont(w, r, strings.TrimPrefix(p, "/fonts/"))
	case p == "/hdr/accent.mp4":
		s.serveAccentGlow(w, r)
	case strings.HasPrefix(p, "/hdr/"):
		serveHDR(w, r, strings.TrimPrefix(p, "/hdr/"))
	case strings.HasPrefix(p, "/id/"):
		s.handleSong(w, r, strings.TrimPrefix(p, "/id/"))
	case strings.HasPrefix(p, "/listen/"):
		s.handleListen(w, r, strings.TrimPrefix(p, "/listen/"))
	case strings.HasPrefix(p, presencePath):
		s.handlePresence(w, r, strings.TrimPrefix(p, presencePath))
	case p == settingsPath:
		s.handleSettings(w, r)
	case p == signinPath:
		s.handleSignin(w, r)
	case p == signinCallbackPath:
		s.handleSigninCallback(w, r)
	default:
		text(w, http.StatusNotFound, "Not found")
	}
}

// acceptsPost says whether p is one of the paths that take a POST: the sign-in form, playback
// reports and some listen along paths.
func acceptsPost(p string) bool {
	if p == signinPath || p == settingsPath || strings.HasPrefix(p, presencePath) {
		return true
	}
	if !strings.HasPrefix(p, "/listen/") {
		return false
	}
	for _, action := range []string{"/joined", "/react", "/next"} {
		if strings.HasSuffix(p, action) {
			return true
		}
	}
	return false
}

func text(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintln(w, body)
}
