// Discord Rich Presence Plugin - presence through headless sessions
//
// A headless session shows one activity on a user's profile without a gateway connection. It ends
// after 20 minutes, so it is posted again every keepAliveDelay while a track plays, each post
// handing back the session token for the next. The activity is kept in the cache for that.
//
// References:
//   - Presence and headless sessions (community): https://docs.discord.food/resources/presence
package main

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

// Scheduler callback payload for keeping a session up
const payloadKeepAlive = "keepalive"

const (
	keepAliveDelay  int32 = 15 * 60 // seconds between posts of a session, which lasts 20 minutes
	notReadyDelay   int32 = 5       // seconds before trying again when Discord answers 202
	sessionCacheTTL int64 = 20 * 60
	activityTTL     int64 = 24 * 60 * 60
)

// Discord status_display_type values control how the activity is shown in the member list.
const (
	statusDisplayName    = 0 // Show activity name in member list
	statusDisplayState   = 1 // Show state field in member list
	statusDisplayDetails = 2 // Show details field in member list
)

const activityTypeListening = 2

// activityPlatform is where Discord says the activity is happening.
const activityPlatform = "desktop"

// Discord API field length limits
const (
	maxTextLength = 128 // Max characters for text fields (details, state, name, large_text)
	maxURLLength  = 256 // Max characters for URL fields (details_url, state_url, etc.)
)

// activity represents a Discord activity, as headless sessions take it.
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
	Start int64 `json:"start"`
	End   int64 `json:"end,omitempty"`
}

// activityAssets holds the activity's image. Discord proxies image URLs itself.
type activityAssets struct {
	LargeImage string `json:"large_image"`
	LargeText  string `json:"large_text"`
	LargeURL   string `json:"large_url,omitempty"`
}

type activityButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type sessionRequest struct {
	Token      string     `json:"token,omitempty"`
	Activities []activity `json:"activities"`
}

// showActivity shows an activity for the user, and keeps it up until clearActivity.
func showActivity(user discordUser, act activity) error {
	pdk.Log(pdk.LogInfo, fmt.Sprintf("Sending activity for user %s: %s - %s",
		user.name, act.Details, act.State))
	act = withinLimits(act)
	if err := saveActivity(user.name, act); err != nil {
		return fmt.Errorf("failed to store activity: %w", err)
	}
	return postActivity(user, act)
}

// keepAlive posts the user's activity again, unless it has been cleared or its track is over.
func keepAlive(username string) error {
	act, exists := loadActivity(username)
	if !exists {
		return nil
	}
	if trackOver(act) {
		return clearActivity(username)
	}
	user, err := findUser(username)
	if err != nil {
		return err
	}
	return postActivity(user, act)
}

func trackOver(act activity) bool {
	return act.Timestamps.End != 0 && time.Now().UnixMilli() > act.Timestamps.End
}

// postActivity posts the activity to the user's session, and plans the next post.
func postActivity(user discordUser, act activity) error {
	accessToken, err := user.accessToken()
	if err != nil {
		return err
	}
	resp, err := postSession(accessToken, user.name, act)
	if err != nil {
		return err
	}
	if resp.StatusCode == 202 {
		pdk.Log(pdk.LogInfo, fmt.Sprintf("Discord is not ready for user %s yet, trying again", user.name))
		return scheduleKeepAlive(user.name, notReadyDelay)
	}
	if err := saveSessionToken(user.name, resp.Body); err != nil {
		return err
	}
	return scheduleKeepAlive(user.name, keepAliveDelay)
}

// postSession posts to the user's current session, or starts a new one when Discord turns that
// session down.
func postSession(accessToken, username string, act activity) (*host.HTTPResponse, error) {
	request := sessionRequest{Token: sessionToken(username), Activities: []activity{act}}
	resp, err := discordPost(accessToken, "/users/@me/headless-sessions", request)
	if err == nil && resp.StatusCode >= 400 && request.Token != "" {
		request.Token = ""
		resp, err = discordPost(accessToken, "/users/@me/headless-sessions", request)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to post activity: %w", err)
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("failed to post activity: HTTP %d: %s", resp.StatusCode, resp.Body)
	}
	return resp, nil
}

// clearActivity ends the user's session, which removes the activity from their profile.
func clearActivity(username string) error {
	pdk.Log(pdk.LogInfo, fmt.Sprintf("Clearing activity for user %s", username))
	_ = host.SchedulerCancelSchedule(username)
	_ = host.CacheRemove(activityKey(username))
	token := sessionToken(username)
	if token == "" {
		return nil
	}
	_ = host.CacheRemove(sessionKey(username))
	return deleteSession(username, token)
}

func deleteSession(username, token string) error {
	user, err := findUser(username)
	if err != nil {
		return err
	}
	accessToken, err := user.accessToken()
	if err != nil {
		return err
	}
	request := map[string]string{"token": token}
	resp, err := discordPost(accessToken, "/users/@me/headless-sessions/delete", request)
	if err != nil {
		return fmt.Errorf("failed to clear activity: %w", err)
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("failed to clear activity: HTTP %d", resp.StatusCode)
	}
	return nil
}

func scheduleKeepAlive(username string, delaySeconds int32) error {
	_ = host.SchedulerCancelSchedule(username)
	if _, err := host.SchedulerScheduleOneTime(delaySeconds, payloadKeepAlive, username); err != nil {
		return fmt.Errorf("failed to schedule keeping the activity up: %w", err)
	}
	return nil
}

func discordPost(accessToken, path string, payload any) (*host.HTTPResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return host.HTTPSend(host.HTTPRequest{
		Method: "POST",
		URL:    discordAPI + path,
		Headers: map[string]string{
			"Authorization": "Bearer " + accessToken,
			"Content-Type":  "application/json",
		},
		Body: body,
	})
}

// ============================================================================
// Session state in the cache
// ============================================================================

func sessionKey(username string) string  { return "discord.session." + username }
func activityKey(username string) string { return "discord.activity." + username }

func sessionToken(username string) string {
	token, _, _ := host.CacheGetString(sessionKey(username))
	return token
}

// saveSessionToken keeps the token from Discord's answer, which changes with every post.
func saveSessionToken(username string, answer []byte) error {
	var session struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(answer, &session); err != nil || session.Token == "" {
		return fmt.Errorf("no session token in Discord's answer")
	}
	return host.CacheSetString(sessionKey(username), session.Token, sessionCacheTTL)
}

func saveActivity(username string, act activity) error {
	raw, err := json.Marshal(act)
	if err != nil {
		return err
	}
	return host.CacheSetString(activityKey(username), string(raw), activityTTL)
}

// activityShown tells whether an activity is up for the user.
func activityShown(username string) bool {
	_, shown := loadActivity(username)
	return shown
}

func loadActivity(username string) (activity, bool) {
	raw, exists, err := host.CacheGetString(activityKey(username))
	var act activity
	if err != nil || !exists || json.Unmarshal([]byte(raw), &act) != nil {
		return activity{}, false
	}
	return act, true
}

// ============================================================================
// Discord's limits
// ============================================================================

// withinLimits cuts text to Discord's limits, drops URLs over them and falls back to the Navidrome
// logo when there is no artwork.
func withinLimits(act activity) activity {
	act.Name = truncateText(act.Name)
	act.Details = truncateText(act.Details)
	act.State = truncateText(act.State)
	act.Assets.LargeText = truncateText(act.Assets.LargeText)
	act.DetailsURL = truncateURL(act.DetailsURL)
	act.StateURL = truncateURL(act.StateURL)
	act.Assets.LargeURL = truncateURL(act.Assets.LargeURL)
	if act.Assets.LargeImage == "" {
		act.Assets.LargeImage = navidromeLogoURL
	}
	return act
}

// truncateText truncates s to maxTextLength runes, appending "…" if truncated.
func truncateText(s string) string {
	runes := []rune(s)
	if len(runes) <= maxTextLength {
		return s
	}
	return string(runes[:maxTextLength-1]) + "…"
}

// truncateURL returns s unchanged if within maxURLLength, otherwise returns ""
// (a truncated URL would be broken, so we omit it entirely).
func truncateURL(s string) string {
	if len(s) <= maxURLLength {
		return s
	}
	return ""
}
