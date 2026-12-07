package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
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
	return baseURL + "/t/" + url.PathEscape(trackID) + "?sig=" + shareSignature(secret, trackID)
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
