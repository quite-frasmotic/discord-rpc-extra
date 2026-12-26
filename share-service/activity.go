package main

// The activity as Discord's headless sessions take it, and the settings for how it looks.

import (
	"net/url"
	"time"
)

const (
	activityTypeListening = 2
	activityPlatform      = "desktop" // where Discord says the activity is happening
	maxTextLength         = 128       // characters in a text field (details, state, name, ...)
	maxURLLength          = 256       // characters in a URL field
	maxButtonLabelLength  = 32
	defaultPlayLabel      = "Play on Navidrome"
	listenButtonLabel     = "Listen along"
)

// Which line of the activity the member list shows (status_display_type)
const (
	statusDisplayState   = 1 // the artist
	statusDisplayDetails = 2 // the track
)

// presenceSettings say how activities look. They come from the environment (main.go).
type presenceSettings struct {
	MemberListTrack bool   // the member list shows the track, not the artist
	PlayButton      bool   // a button opens the song page
	PlayButtonLabel string // what it says, or "" for defaultPlayLabel
	ListenButton    bool   // a button opens the user's listen along page
}

func (p presenceSettings) statusDisplayType() int {
	if p.MemberListTrack {
		return statusDisplayDetails
	}
	return statusDisplayState
}

func (p presenceSettings) playLabel() string {
	if p.PlayButtonLabel == "" {
		return defaultPlayLabel
	}
	return truncate(p.PlayButtonLabel, maxButtonLabelLength)
}

type activity struct {
	Name              string             `json:"name"`
	Type              int                `json:"type"`
	Details           string             `json:"details"`
	DetailsURL        string             `json:"details_url,omitempty"`
	State             string             `json:"state"`
	StateURL          string             `json:"state_url,omitempty"`
	Application       string             `json:"application_id"`
	Platform          string             `json:"platform"`
	StatusDisplayType int                `json:"status_display_type"`
	Timestamps        activityTimestamps `json:"timestamps"`
	Assets            activityAssets     `json:"assets"`
	Buttons           []activityButton   `json:"buttons,omitempty"`
}

type activityTimestamps struct {
	Start int64 `json:"start"` // Unix milliseconds
	End   int64 `json:"end,omitempty"`
}

// activityAssets holds the activity's image. Discord proxies image URLs itself.
type activityAssets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text"`
	LargeURL   string `json:"large_url,omitempty"`
}

type activityButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func (a activity) trackOver(now time.Time) bool {
	return a.Timestamps.End != 0 && now.UnixMilli() > a.Timestamps.End
}

// withinLimits cuts text to Discord's limits and drops URLs over them, which would break.
func withinLimits(act activity) activity {
	act.Name = truncate(act.Name, maxTextLength)
	act.Details = truncate(act.Details, maxTextLength)
	act.State = truncate(act.State, maxTextLength)
	act.Assets.LargeText = truncate(act.Assets.LargeText, maxTextLength)
	act.DetailsURL = usableURL(act.DetailsURL)
	act.StateURL = usableURL(act.StateURL)
	act.Assets.LargeURL = usableURL(act.Assets.LargeURL)
	act.Assets.LargeImage = usableURL(act.Assets.LargeImage)
	return act
}

// truncate cuts s to max characters, ending in "…" when cut.
func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func usableURL(link string) string {
	if len(link) > maxURLLength {
		return ""
	}
	return link
}

// songActivity describes a track in the library, linking to its song page, shared by user.
func (s *Server) songActivity(user string, track reportedTrack) activity {
	exp := s.now().Add(linkTTL).Unix()
	link := s.songLink(track.ID, user, "", exp)
	act := activity{
		Application:       s.cfg.Discord.ClientID,
		Platform:          activityPlatform,
		Type:              activityTypeListening,
		Details:           track.Title,
		DetailsURL:        link,
		State:             track.Artist,
		StateURL:          link,
		StatusDisplayType: s.cfg.Presence.statusDisplayType(),
		Assets: activityAssets{
			LargeImage: s.songLink(track.ID, user, "/art", exp), LargeText: track.Album,
			LargeURL: link,
		},
	}
	if s.cfg.Presence.PlayButton {
		act.Buttons = addButton(act.Buttons, s.cfg.Presence.playLabel(), link)
	}
	return act
}

// songLink links to a song page, or to one of its parts (such as "/art"), signed until exp.
func (s *Server) songLink(id, by, part string, exp int64) string {
	e := expiryParam(exp)
	return s.cfg.ServiceURL + "/id/" + url.PathEscape(id) + part + "?exp=" + e +
		"&sig=" + songSignature(s.cfg.Secret, id, by, e)
}

// listenLink links to the user's listen along page, signed until exp.
func (s *Server) listenLink(user string, exp int64) string {
	e := expiryParam(exp)
	return s.cfg.ServiceURL + "/listen/" + url.PathEscape(user) + "?exp=" + e +
		"&sig=" + listenSignature(s.cfg.Secret, user, e)
}

// addButton adds a button, unless its link is too long for Discord.
func addButton(buttons []activityButton, label, link string) []activityButton {
	if usableURL(link) == "" {
		return buttons
	}
	return append(buttons, activityButton{Label: label, URL: link})
}
