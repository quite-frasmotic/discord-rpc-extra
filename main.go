// Discord Rich Presence Plugin for Navidrome
//
// This plugin shows what Navidrome users are playing as their Discord activity. It sets it through
// Discord's headless sessions (presence.go), with each user's consent given through OAuth
// (discordauth.go), so no Discord login token is needed. It can also show what users play
// elsewhere, from Last.fm (lastfmpresence.go).
//
// Capabilities: Scrobbler, SchedulerCallback, Lifecycle
package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/lifecycle"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scheduler"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
)

// Configuration keys
const (
	clientIDKey             = "clientid"
	clientSecretKey         = "clientsecret"
	usersKey                = "users"
	activityNameKey         = "activityname"
	activityNameTemplateKey = "activitynametemplate"
	excludedPlaylistsKey    = "excludedplaylists"
	memberListKey           = "memberlist"
	playButtonKey           = "playbutton"
	playButtonLabelKey      = "playbuttonlabel"
	listenAlongKey          = "listenalong"
	listenNextKey           = "listennext"
	spotifyLinksKey         = "spotifylinks"
	caaEnabledKey           = "caaenabled"
	uguuEnabledKey          = "uguuenabled"
	shareServiceURLKey      = "shareserviceurl"
	shareServiceSecretKey   = "sharesecret"
	lastfmAPIKeyKey         = "lastfmapikey"
	lastfmActivityNameKey   = "lastfmactivityname"
)

const (
	navidromeWebsiteURL = "https://www.navidrome.org"

	// navidromeLogoURL is used as fallback large image when track artwork is unavailable.
	navidromeLogoURL = "https://raw.githubusercontent.com/navidrome/website/refs/heads/master/assets/icons/logo.webp"
)

// Playback states from PlaybackReportRequest.State
const (
	statePlaying = "playing"
	statePaused  = "paused"
	stateStopped = "stopped"
	stateExpired = "expired"
)

// Activity name display options
const (
	activityNameDefault = "Default"
	activityNameTrack   = "Track"
	activityNameArtist  = "Artist"
	activityNameAlbum   = "Album"
	activityNameCustom  = "Custom"
)

// Activity button labels. The play button's can be changed in the configuration; Discord allows
// labels of up to maxButtonLabelLength characters.
const (
	playButtonLabel      = "Play on Navidrome"
	listenButtonLabel    = "Listen along"
	maxButtonLabelLength = 32
)

// userSignIn is a user's entry in the config: their Navidrome username, Discord sign-in and, if
// their Last.fm plays are shown too, their Last.fm username.
type userSignIn struct {
	Username string `json:"username"`
	SignIn   string `json:"signin"`
	LastFM   string `json:"lastfm"`
}

// discordPlugin implements the scrobbler and scheduler interfaces.
type discordPlugin struct{}

// init registers the plugin capabilities
func init() {
	scrobbler.Register(&discordPlugin{})
	scheduler.Register(&discordPlugin{})
	lifecycle.Register(&discordPlugin{})
}

// OnInit starts the Last.fm checks. Navidrome calls it again when the configuration changes.
func (p *discordPlugin) OnInit() error {
	return startLastfmChecks()
}

// findUser returns the Discord sign-in of a Navidrome user, with the application it is for.
func findUser(username string) (discordUser, error) {
	app, err := loadApp()
	if err != nil {
		return discordUser{}, err
	}
	signIn, ok := loadSignIns()[username]
	if !ok {
		return discordUser{}, fmt.Errorf("%w: user '%s' not authorized",
			scrobbler.ScrobblerErrorNotAuthorized, username)
	}
	return discordUser{app: app, name: username, signIn: signIn}, nil
}

func loadApp() (discordApp, error) {
	clientID, _ := pdk.GetConfig(clientIDKey)
	clientSecret, _ := pdk.GetConfig(clientSecretKey)
	if clientID == "" || clientSecret == "" {
		return discordApp{}, fmt.Errorf("missing Discord client ID or client secret in configuration")
	}
	return discordApp{clientID: clientID, clientSecret: clientSecret}, nil
}

// loadSignIns returns each configured user's Discord sign-in, by Navidrome username.
func loadSignIns() map[string]string {
	signIns := make(map[string]string)
	for _, entry := range loadUserEntries() {
		signIns[entry.Username] = entry.SignIn
	}
	return signIns
}

// loadUserEntries returns the users in the config with a username and a Discord sign-in.
func loadUserEntries() []userSignIn {
	usersJSON, _ := pdk.GetConfig(usersKey)
	var entries []userSignIn
	if usersJSON != "" && json.Unmarshal([]byte(usersJSON), &entries) != nil {
		pdk.Log(pdk.LogError, "failed to parse users config")
	}
	var complete []userSignIn
	for _, entry := range entries {
		if entry.Username != "" && entry.SignIn != "" {
			complete = append(complete, entry)
		}
	}
	return complete
}

// ============================================================================
// Scrobbler Implementation
// ============================================================================

// IsAuthorized checks if a user is authorized for Discord Rich Presence.
func (p *discordPlugin) IsAuthorized(input scrobbler.IsAuthorizedRequest) (bool, error) {
	_, authorized := loadSignIns()[input.Username]
	pdk.Log(pdk.LogInfo, fmt.Sprintf("IsAuthorized for user %s: %v", input.Username, authorized))
	return authorized, nil
}

// NowPlaying is a no-op — playback state is handled by PlaybackReport.
func (p *discordPlugin) NowPlaying(_ scrobbler.NowPlayingRequest) error {
	return nil
}

// Scrobble handles scrobble requests (no-op for Discord).
func (p *discordPlugin) Scrobble(_ scrobbler.ScrobbleRequest) error {
	// Discord Rich Presence doesn't need scrobble events
	return nil
}

// PlaybackReport handles playback state reports from Navidrome.
func (p *discordPlugin) PlaybackReport(input scrobbler.PlaybackReportRequest) error {
	pdk.Log(pdk.LogDebug, fmt.Sprintf("PlaybackReport request: %s", formatRequest(input)))
	switch input.State {
	case statePlaying:
		return p.handlePlaying(input)
	case statePaused, stateStopped, stateExpired:
		return p.handleStopped(input)
	default:
		return nil
	}
}

func formatRequest(input scrobbler.PlaybackReportRequest) string {
	return fmt.Sprintf("state=%s user=%s track=%q artist=%q pos=%dms rate=%.1f player=%s",
		input.State, input.Username, input.Track.Title, input.Track.Artist,
		input.PositionMs, input.PlaybackRate, input.PlayerName)
}

func (p *discordPlugin) handlePlaying(input scrobbler.PlaybackReportRequest) error {
	pdk.Log(pdk.LogInfo, fmt.Sprintf("Setting presence for user %s, track: %s", input.Username, input.Track.Title))

	user, err := findUser(input.Username)
	if err != nil {
		return err
	}

	spotifyURL, artistSearchURL := resolveLinks(input.Username, input.Track, input.Timestamp)

	rate := input.PlaybackRate
	if rate <= 0 {
		rate = 1.0
	}

	// Convert track-time position to wall-clock elapsed time
	wallElapsedMs := int64(float64(input.PositionMs) / rate)
	wallDurationMs := int64(float64(int64(input.Track.Duration)*1000) / rate)

	ts := activityTimestamps{
		Start: input.Timestamp*1000 - wallElapsedMs,
		End:   input.Timestamp*1000 - wallElapsedMs + wallDurationMs,
	}
	assets := activityAssets{
		LargeImage: getImageURL(input.Username, input.Track),
		LargeText:  input.Track.Album,
		LargeURL:   spotifyURL,
	}

	act := activity{
		Application:       user.app.clientID,
		Platform:          activityPlatform,
		Name:              resolveActivityName(input.Username, input.Track),
		Type:              activityTypeListening,
		Details:           input.Track.Title,
		DetailsURL:        spotifyURL,
		State:             input.Track.Artist,
		StateURL:          artistSearchURL,
		StatusDisplayType: resolveStatusDisplayType(),
		Timestamps:        ts,
		Assets:            assets,
		Buttons:           resolveButtons(input.Username, input.Timestamp, input.Track),
	}

	noteNavidromePlay(input.Username, input.Track)
	err = showActivity(user, act)
	tellNextSong(input.Username, input.Track.ID, input.Timestamp) // after: Discord should not wait for it
	return err
}

// handleStopped clears the activity when playback pauses or stops. Discord shows a counting timer
// on any activity without an end time, so a paused activity can't be displayed without one.
func (p *discordPlugin) handleStopped(input scrobbler.PlaybackReportRequest) error {
	if err := clearActivity(input.Username); err != nil {
		return fmt.Errorf("failed to clear activity: %w", err)
	}
	return nil
}

func resolveActivityName(user string, track scrobbler.TrackInfo) string {
	activityNameOption, _ := pdk.GetConfig(activityNameKey)
	switch activityNameOption {
	case activityNameTrack:
		return track.Title
	case activityNameAlbum:
		return track.Album
	case activityNameArtist:
		return track.Artist
	case activityNameCustom:
		template, _ := pdk.GetConfig(activityNameTemplateKey)
		if template != "" {
			artists := track.Artist
			if len(track.Artists) > 0 {
				names := make([]string, len(track.Artists))
				for i, a := range track.Artists {
					names[i] = a.Name
				}
				artists = strings.Join(names, " • ")
			}
			r := strings.NewReplacer(
				"{track}", track.Title,
				"{artist}", track.Artist,
				"{artists}", artists,
				"{album}", track.Album,
			)
			return lookUpPlaceholders(r.Replace(template), user, track.ID)
		}
	}
	return "Navidrome"
}

// resolveStatusDisplayType picks the activity line shown in the member list: the track title
// line or, by default, the artist line.
func resolveStatusDisplayType() int {
	if option, _ := pdk.GetConfig(memberListKey); option == activityNameTrack {
		return statusDisplayDetails
	}
	return statusDisplayState
}

// resolveLinks returns the (track/album URL, artist URL) for the activity. When the
// share service is configured, every clickable part opens the track's song page there, through a
// link that works for 24 hours. Otherwise the Spotify links apply.
func resolveLinks(username string, track scrobbler.TrackInfo, now int64) (string, string) {
	if link := resolveShareLink(username, track, now); link != "" {
		return link, link
	}
	spotifyLinksOption, _ := pdk.GetConfig(spotifyLinksKey)
	if spotifyLinksOption != "true" {
		return "", ""
	}
	return resolveSpotifyURL(track), spotifySearchURL(track.Artist)
}

// ============================================================================
// Scheduler Callback Implementation
// ============================================================================

// OnCallback handles scheduler callbacks.
func (p *discordPlugin) OnCallback(input scheduler.SchedulerCallbackRequest) error {
	pdk.Log(pdk.LogDebug, fmt.Sprintf("Scheduler callback: id=%s, payload=%s, recurring=%v", input.ScheduleID, input.Payload, input.IsRecurring))

	switch input.Payload {
	case payloadKeepAlive:
		return keepAlive(input.ScheduleID)
	case payloadLastfmTick:
		checkLastfm()
	case payloadLastfmCheck:
		return checkLastfmUser(strings.TrimPrefix(input.ScheduleID, lastfmEndCheckID))
	default:
		pdk.Log(pdk.LogWarn, fmt.Sprintf("Unknown scheduler callback payload: %s", input.Payload))
	}

	return nil
}

func main() {}
