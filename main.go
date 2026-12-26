// Discord Rich Presence Plugin for Navidrome
//
// This plugin reports what Navidrome users play to the share service (share-service/), which
// shows it as their Discord activity. The plugin works out what needs Navidrome as the user: the
// activity name ({spec} and {playlist}, placeholders.go) and the next song for listen along
// (listennext.go).
//
// Capabilities: Scrobbler
package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
)

// Configuration keys
const (
	shareServiceURLKey      = "shareserviceurl"
	shareServiceSecretKey   = "sharesecret"
	activityNameKey         = "activityname"
	activityNameTemplateKey = "activitynametemplate"
	excludedPlaylistsKey    = "excludedplaylists"
	listenNextKey           = "listennext"
)

// Activity name display options
const (
	activityNameDefault = "Default"
	activityNameTrack   = "Track"
	activityNameArtist  = "Artist"
	activityNameAlbum   = "Album"
	activityNameCustom  = "Custom"
)

const (
	statePlaying  = "playing"
	reportTimeout = 20000 // ms
)

// playbackReport is what the share service is told of a user's playback (its presenceapi.go).
type playbackReport struct {
	State        string              `json:"state"`
	PositionMs   int64               `json:"positionMs"`
	PlaybackRate float64             `json:"playbackRate"`
	Timestamp    int64               `json:"timestamp"`
	ActivityName string              `json:"activityName,omitempty"`
	Track        scrobbler.TrackInfo `json:"track"`
}

type discordPlugin struct{}

func init() {
	scrobbler.Register(&discordPlugin{})
}

// IsAuthorized lets every user's plays through: the share service shows only those of users who
// signed in to Discord there.
func (p *discordPlugin) IsAuthorized(_ scrobbler.IsAuthorizedRequest) (bool, error) {
	return true, nil
}

// NowPlaying is a no-op: playback is reported by PlaybackReport.
func (p *discordPlugin) NowPlaying(_ scrobbler.NowPlayingRequest) error { return nil }

// Scrobble is a no-op: Discord has no use for finished plays.
func (p *discordPlugin) Scrobble(_ scrobbler.ScrobbleRequest) error { return nil }

// PlaybackReport tells the share service what the user is playing, or that they stopped.
func (p *discordPlugin) PlaybackReport(input scrobbler.PlaybackReportRequest) error {
	report := playbackReport{
		State: input.State, PositionMs: input.PositionMs, PlaybackRate: float64(input.PlaybackRate),
		Timestamp: input.Timestamp, Track: input.Track,
	}
	if input.State == statePlaying {
		report.ActivityName = resolveActivityName(input.Username, input.Track)
	}
	err := sendReport(input.Username, report)
	if input.State == statePlaying {
		tellNextSong(input.Username, input.Track.ID, input.Timestamp)
	}
	return err
}

// sendReport posts the report to the share service, signed.
func sendReport(user string, report playbackReport) error {
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	if baseURL == "" || secret == "" {
		return fmt.Errorf("missing Share Service URL or secret in configuration")
	}
	body, err := json.Marshal(report)
	if err != nil {
		return err
	}
	sent := strconv.FormatInt(time.Now().Unix(), 10)
	res, err := host.HTTPSend(host.HTTPRequest{
		Method: "POST",
		URL:    baseURL + "/presence/" + url.PathEscape(user),
		Headers: map[string]string{
			"Content-Type":         "application/json",
			"X-Presence-Time":      sent,
			"X-Presence-Signature": presenceSignature(secret, user, sent, body),
		},
		Body:      body,
		TimeoutMs: reportTimeout,
	})
	return reportOutcome(res, err, baseURL)
}

func reportOutcome(res *host.HTTPResponse, err error, baseURL string) error {
	switch {
	case err != nil:
		return fmt.Errorf("could not reach the share service: %w", err)
	case res.StatusCode == 202 || res.StatusCode == 204:
		return nil
	case res.StatusCode == 409:
		return fmt.Errorf("%s: sign in again at %s/discord/signin", res.Body, baseURL)
	default:
		return fmt.Errorf("the share service answered HTTP %d: %s", res.StatusCode, res.Body)
	}
}

func resolveActivityName(user string, track scrobbler.TrackInfo) string {
	option, _ := pdk.GetConfig(activityNameKey)
	switch option {
	case activityNameTrack:
		return track.Title
	case activityNameAlbum:
		return track.Album
	case activityNameArtist:
		return track.Artist
	case activityNameCustom:
		return customActivityName(user, track)
	}
	return ""
}

// customActivityName fills in the configured template, or is "" (the service's default) without
// one.
func customActivityName(user string, track scrobbler.TrackInfo) string {
	template, _ := pdk.GetConfig(activityNameTemplateKey)
	if template == "" {
		return ""
	}
	r := strings.NewReplacer(
		"{track}", track.Title,
		"{artist}", track.Artist,
		"{artists}", joinArtists(track),
		"{album}", track.Album,
	)
	return lookUpPlaceholders(r.Replace(template), user, track.ID)
}

func joinArtists(track scrobbler.TrackInfo) string {
	if len(track.Artists) == 0 {
		return track.Artist
	}
	names := make([]string, len(track.Artists))
	for i, a := range track.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, " • ")
}

func main() {}
