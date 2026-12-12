package main

import (
	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("telling listen along the next song", func() {
	const queue = `{"subsonic-response":{"status":"ok","playQueue":{"entry":[{"id":"t1"},{"id":"t2"},{"id":"t3"}]}}}`
	// Same value as TestNextSignatureKnownAnswer in the share service: both sides must agree.
	const notice = "https://s.example.com/listen/alice/next?current=t2&exp=s44we8&next=t3&sig=1a4cb6fc76d77a5f"

	BeforeEach(func() {
		pdk.ResetMock()
		host.CacheMock.ExpectedCalls, host.CacheMock.Calls = nil, nil
		host.SubsonicAPIMock.ExpectedCalls, host.SubsonicAPIMock.Calls = nil, nil
		host.HTTPMock.ExpectedCalls, host.HTTPMock.Calls = nil, nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://s.example.com/", true)
		pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("secret", true)
		pdk.PDKMock.On("GetConfig", listenAlongKey).Return("true", true)
		host.SubsonicAPIMock.On("Call", "/getPlayQueue?u=alice").Return(queue, nil).Maybe()
		host.CacheMock.On("SetString", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	})

	sends := func(link string) *mock.Call {
		return host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return req.Method == "POST" && req.URL == link
		}))
	}

	It("signs the notice with the user, both songs and an expiry", func() {
		Expect(nextSongURL("https://s.example.com/", "secret", "alice", "t2", "t3", 1700000000)).To(Equal(notice))
	})

	It("sends the song after the one playing, and remembers it", func() {
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("", false)
		host.CacheMock.On("GetString", "listen.next.alice").Return("", false, nil)
		sends(notice).Return(&host.HTTPResponse{StatusCode: 204}, nil)

		tellNextSong("alice", "t2", 1700000000-nextNoticeTTL)
		host.CacheMock.AssertCalled(GinkgoT(), "SetString", "listen.next.alice", "t2\x00t3", int64(nextNoticeTTL))
	})

	It("does not send the same again", func() {
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("true", true)
		host.CacheMock.On("GetString", "listen.next.alice").Return("t2\x00t3", true, nil)

		tellNextSong("alice", "t2", 1700000000)
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})

	It("sends nothing when no song follows and none was sent", func() {
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("", false)
		host.CacheMock.On("GetString", "listen.next.alice").Return("", false, nil)

		tellNextSong("alice", "t3", 1700000000)
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})

	It("does not remember a failed notice", func() {
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("", false)
		host.CacheMock.On("GetString", "listen.next.alice").Return("", false, nil)
		sends(notice).Return(&host.HTTPResponse{StatusCode: 502}, nil)

		tellNextSong("alice", "t2", 1700000000-nextNoticeTTL)
		host.CacheMock.AssertNotCalled(GinkgoT(), "SetString", mock.Anything, mock.Anything, mock.Anything)
	})

	It("is off when turned off", func() {
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("false", true)

		tellNextSong("alice", "t2", 1700000000)
		host.SubsonicAPIMock.AssertNotCalled(GinkgoT(), "Call", mock.Anything)
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})
})
