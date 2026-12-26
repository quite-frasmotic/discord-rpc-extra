package main

// Requests to the share service are signed with the secret it shares with the plugin: an
// HMAC-SHA256, cut to sigHexLen hex characters. The service computes the same (service.go).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

const sigHexLen = 16 // 64 bits

func shareSignature(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))[:sigHexLen]
}

// linkExpiry writes a request's expiry (Unix seconds) in base 36: 6 characters.
func linkExpiry(exp int64) string { return strconv.FormatInt(exp, 36) }

// presenceSignature signs a report of user's playback, sent at time (Unix seconds).
func presenceSignature(secret, user, time string, body []byte) string {
	return shareSignature(secret, "presence:"+user+":"+time+":"+string(body))
}
