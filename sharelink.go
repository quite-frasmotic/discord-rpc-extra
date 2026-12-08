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

// shareSignature returns the signature the share service expects for a track ID.
func shareSignature(secret, trackID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(trackID))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

// shareLinkURL builds the signed link to the share service for a track, or "" when the
// service is not configured or the track has no ID. The service creates the Navidrome
// share when the link is opened.
func shareLinkURL(baseURL, secret, trackID string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || trackID == "" {
		return ""
	}
	return baseURL + "/id/" + url.PathEscape(trackID) + "?sig=" + shareSignature(secret, trackID)
}

// listenLinkTTL is how long a listen along link works, like the 24-hour shares.
const listenLinkTTL = 24 * 60 * 60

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
		add(playButtonLabel, shareLinkURL(baseURL, secret, track.ID))
	}
	if option, _ := pdk.GetConfig(listenAlongKey); option == "true" {
		add(listenButtonLabel, listenLinkURL(baseURL, secret, username, now+listenLinkTTL))
	}
	return labels, urls
}

// resolveShareLink returns the discord-rpc-sharing link for the track from plugin configuration.
func resolveShareLink(track scrobbler.TrackInfo) string {
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	if baseURL == "" {
		return ""
	}
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	return shareLinkURL(baseURL, secret, track.ID)
}
