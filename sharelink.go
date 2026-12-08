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

// sigHexLen is the number of hex characters of the HMAC kept in a link. 32 hex = 128 bits,
// which keeps links short (Discord limits activity URLs to 256 characters).
const sigHexLen = 32

// shareSignature signs data for a link to the share service: an HMAC-SHA256, cut to sigHexLen hex
// characters. The service computes the same.
func shareSignature(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

// linkTTL is how long song page and listen along links work, in seconds.
const linkTTL = 24 * 60 * 60

// shareLinkURL builds the signed link to a track's song page on the share service, valid until exp
// (Unix seconds), or "" when the service is not configured or the track has no ID.
func shareLinkURL(baseURL, secret, trackID string, exp int64) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || trackID == "" {
		return ""
	}
	e := strconv.FormatInt(exp, 10)
	return baseURL + "/id/" + url.PathEscape(trackID) + "?exp=" + e + "&sig=" + shareSignature(secret, "id:"+trackID+":"+e)
}

// listenLinkURL builds the signed listen along link for a user, valid until exp (Unix seconds),
// or "" when the service is not configured.
func listenLinkURL(baseURL, secret, username string, exp int64) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || username == "" {
		return ""
	}
	e := strconv.FormatInt(exp, 10)
	return baseURL + "/listen/" + url.PathEscape(username) + "?exp=" + e + "&sig=" + shareSignature(secret, "listen:"+username+":"+e)
}

// resolveButtons returns the activity buttons enabled in the configuration. Both need the share
// service. Discord allows two.
func resolveButtons(username string, now int64, track scrobbler.TrackInfo) (labels, urls []string) {
	add := func(label, link string) {
		// A button without a usable URL is useless
		if link != "" && truncateURL(link) != "" {
			labels, urls = append(labels, label), append(urls, link)
		}
	}
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	if baseURL == "" {
		return nil, nil
	}
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	if option, _ := pdk.GetConfig(playButtonKey); option != "false" {
		add(resolvePlayButtonLabel(), shareLinkURL(baseURL, secret, track.ID, now+linkTTL))
	}
	if option, _ := pdk.GetConfig(listenAlongKey); option == "true" {
		add(listenButtonLabel, listenLinkURL(baseURL, secret, username, now+linkTTL))
	}
	return labels, urls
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
// 24 hours from now (Unix seconds).
func resolveShareLink(track scrobbler.TrackInfo, now int64) string {
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	if baseURL == "" {
		return ""
	}
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	return shareLinkURL(baseURL, secret, track.ID, now+linkTTL)
}
