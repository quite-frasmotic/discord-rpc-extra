package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
)

// The listen along page loads the host's next song while the current one plays, so it can start it
// the moment the current one ends. Only the plugin can read the host's saved play queue (the
// service has its own Navidrome account), so it tells the service which song is next.

const (
	nextNoticeTTL   = 60 // seconds a notice is good for, and before the same one is sent again
	nextNoticeLimit = 5000
)

// tellNextSong tells the share service which song follows trackID in the user's saved play queue,
// when listen along and its pre-loading are on and the answer changed since it was last sent.
func tellNextSong(user, trackID string, now int64) {
	baseURL, _ := pdk.GetConfig(shareServiceURLKey)
	if baseURL == "" || !listenNextEnabled() {
		return
	}
	next := nextInQueue(user, trackID)
	key := "listen.next." + user
	sent, _, _ := host.CacheGetString(key)
	if sent == trackID+"\x00"+next || (sent == "" && next == "") {
		return
	}
	secret, _ := pdk.GetConfig(shareServiceSecretKey)
	link := nextSongURL(baseURL, secret, user, trackID, next, now+nextNoticeTTL)
	if link == "" {
		return
	}
	res, err := host.HTTPSend(host.HTTPRequest{Method: "POST", URL: link, TimeoutMs: nextNoticeLimit})
	if err != nil || res.StatusCode != 204 {
		pdk.Log(pdk.LogWarn, fmt.Sprintf("Could not tell the share service the next song: %v", describeFailure(res, err)))
		return
	}
	_ = host.CacheSetString(key, trackID+"\x00"+next, nextNoticeTTL)
}

func listenNextEnabled() bool {
	if listen, _ := pdk.GetConfig(listenAlongKey); listen != "true" {
		return false
	}
	preload, _ := pdk.GetConfig(listenNextKey)
	return preload != "false"
}

func describeFailure(res *host.HTTPResponse, err error) any {
	if err != nil {
		return err
	}
	return fmt.Sprintf("HTTP %d", res.StatusCode)
}

// nextInQueue returns the track after trackID in the user's saved play queue, or "".
func nextInQueue(user, trackID string) string {
	queue := playQueue(user)
	for i, id := range queue {
		if id == trackID && i+1 < len(queue) {
			return queue[i+1]
		}
	}
	return ""
}

// nextSongURL builds the signed request telling the service that next follows current for user,
// valid until exp (Unix seconds), or "" when the service is not configured.
func nextSongURL(baseURL, secret, user, current, next string, exp int64) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || secret == "" || user == "" || current == "" {
		return ""
	}
	e := linkExpiry(exp)
	q := url.Values{"current": {current}, "next": {next}, "exp": {e},
		"sig": {shareSignature(secret, "next:"+user+":"+current+":"+next+":"+e)}}
	return baseURL + "/listen/" + url.PathEscape(user) + "/next?" + q.Encode()
}
