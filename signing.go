package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
)

// sigHexLen is the number of hex characters of the HMAC kept in a link. 16 hex = 64 bits,
// which keeps links short (Discord limits activity URLs to 256 characters).
const sigHexLen = 16

// A song link's signature is in two parts: songAccessHex characters that make the link work, and
// the rest, which tell the service who shared it (it tries the users playing). The service
// computes the same.
const songAccessHex = 12

// shareSignature signs data for a link to the share service: an HMAC-SHA256, cut to sigHexLen hex
// characters. The service computes the same.
func shareSignature(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

// linkTTL is how long song page and listen along links work, in seconds.
const linkTTL = 24 * 60 * 60

// linkExpiry writes a link's expiry (Unix seconds) in base 36: 6 characters.
func linkExpiry(exp int64) string { return strconv.FormatInt(exp, 36) }

// songSignature signs a song page link shared by the user by.
func songSignature(secret, trackID, by, e string) string {
	return shareSignature(secret, "id:"+trackID+":"+e)[:songAccessHex] +
		shareSignature(secret, "by:"+trackID+":"+e+":"+by)[:sigHexLen-songAccessHex]
}

// shareLinkURL builds the signed link to a track's song page on the share service, valid until exp
// (Unix seconds), or "" when the service is not configured or the track has no ID. Its previews
// name the user sharing it (by).
func shareLinkURL(baseURL, secret, trackID, by string, exp int64) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || trackID == "" {
		return ""
	}
	e := linkExpiry(exp)
	return baseURL + "/id/" + url.PathEscape(trackID) + "?exp=" + e +
		"&sig=" + songSignature(secret, trackID, by, e)
}

// listenLinkURL builds the signed listen along link for a user, valid until exp (Unix seconds),
// or "" when the service is not configured.
func listenLinkURL(baseURL, secret, username string, exp int64) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || username == "" {
		return ""
	}
	e := linkExpiry(exp)
	return baseURL + "/listen/" + url.PathEscape(username) + "?exp=" + e +
		"&sig=" + shareSignature(secret, "listen:"+username+":"+e)
}

// resolveButtons returns the activity buttons enabled in the configuration. Both need the share
// service. Discord allows two.
func resolveButtons(username string, now int64, track scrobbler.TrackInfo) []activityButton {
	buttons := playButtons(username, now, track.ID)
	link := shareServiceLink(func(baseURL, secret string) string {
		return listenLinkURL(baseURL, secret, username, now+linkTTL)
	})
	if link == "" {
		return buttons
	}
	if option, _ := pdk.GetConfig(listenAlongKey); option == "true" {
		buttons = addButton(buttons, listenButtonLabel, link)
	}
	return buttons
}

// playButtons returns the button that plays the track, when enabled in the configuration.
func playButtons(username string, now int64, trackID string) []activityButton {
	link := shareServiceLink(func(baseURL, secret string) string {
		return shareLinkURL(baseURL, secret, trackID, username, now+linkTTL)
	})
	if link == "" {
		return nil
	}
	if option, _ := pdk.GetConfig(playButtonKey); option == "false" {
		return nil
	}
	return addButton(nil, resolvePlayButtonLabel(), link)
}

// addButton adds a button, unless its link is missing or too long for Discord.
func addButton(buttons []activityButton, label, link string) []activityButton {
	if link == "" || truncateURL(link) == "" {
		return buttons
	}
	return append(buttons, activityButton{Label: label, URL: link})
}

// shareServiceLink builds a link to the share service, or "" when it is not configured.
func shareServiceLink(build func(baseURL, secret string) string) string {
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	if baseURL == "" {
		return ""
	}
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	return build(baseURL, secret)
}

// resolvePlayButtonLabel returns the play button's text from the configuration, or the default when
// none is set. Longer text is cut to what Discord accepts.
func resolvePlayButtonLabel() string {
	label, _ := pdk.GetConfig(playButtonLabelKey)
	label = strings.TrimSpace(label)
	if label == "" {
		return playButtonLabel
	}
	if runes := []rune(label); len(runes) > maxButtonLabelLength {
		label = strings.TrimSpace(string(runes[:maxButtonLabelLength-1])) + "…"
	}
	return label
}

// resolveShareLink returns the link to the track's song page from plugin configuration, valid for
// 24 hours from now (Unix seconds), shared by username.
func resolveShareLink(username string, track scrobbler.TrackInfo, now int64) string {
	return shareServiceLink(func(baseURL, secret string) string {
		return shareLinkURL(baseURL, secret, track.ID, username, now+linkTTL)
	})
}
