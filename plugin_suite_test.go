package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func TestDiscordPlugin(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Discord Plugin Main Suite")
}

// Shared matchers for tighter mock expectations across all test files.
var (
	headlessSessionReq = mock.MatchedBy(func(req host.HTTPRequest) bool {
		return strings.HasSuffix(req.URL, "/users/@me/headless-sessions")
	})
	spotifyURLKey = mock.MatchedBy(func(key string) bool { return strings.HasPrefix(key, "spotify.url.") })
)

// expectSignedIn configures username as signed in, with an access token that is not due renewal.
func expectSignedIn(username string) {
	pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
	pdk.PDKMock.On("GetConfig", clientSecretKey).Return("test-client-secret", true)
	pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"`+username+`","signin":"test-signin"}]`, true)
	tokens, _ := json.Marshal(discordTokens{
		SignInHash: hashKey("test-signin"), RefreshToken: "refresh", AccessToken: "access",
		ExpiresAt: 1 << 40,
	})
	host.KVStoreMock.On("Get", tokensKey(username)).Return(tokens, true, nil)
}

// expectSessionEnd lets username's session "sess1" be ended, and returns what was posted to end it.
func expectSessionEnd(username string) *string {
	expectSignedIn(username)
	host.SchedulerMock.On("CancelSchedule", username).Return(nil)
	host.CacheMock.On("Remove", activityKey(username)).Return(nil)
	host.CacheMock.On("GetString", sessionKey(username)).Return("sess1", true, nil)
	host.CacheMock.On("Remove", sessionKey(username)).Return(nil)
	var posted string
	host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
		return strings.HasSuffix(req.URL, "/headless-sessions/delete") &&
			req.Headers["Authorization"] == "Bearer access"
	})).Run(func(args mock.Arguments) {
		posted = string(args.Get(0).(host.HTTPRequest).Body)
	}).Return(&host.HTTPResponse{StatusCode: 204}, nil)
	return &posted
}
