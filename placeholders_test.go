package main

import (
	"errors"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("activity name placeholders", func() {
	BeforeEach(func() {
		pdk.ResetMock()
		host.CacheMock.ExpectedCalls = nil
		host.CacheMock.Calls = nil
		host.SubsonicAPIMock.ExpectedCalls = nil
		host.SubsonicAPIMock.Calls = nil
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		host.CacheMock.On("SetString", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	})

	answer := func(body string) string { return `{"subsonic-response":{"status":"ok",` + body + `}}` }

	Describe("{spec}", func() {
		It("describes the file from getSong", func() {
			host.CacheMock.On("GetString", "spec.t1").Return("", false, nil)
			host.SubsonicAPIMock.On("Call", "/getSong?id=t1&u=alice").
				Return(answer(`"song":{"suffix":"FLAC","samplingRate":96000,"bitRate":1000}`), nil)

			Expect(lookUpPlaceholders("{track} ({spec})", "alice", "t1")).To(Equal("{track} (flac/96khz/1000kbps)"))
		})

		It("uses what it found before", func() {
			host.CacheMock.On("GetString", "spec.t1").Return("mp3/44.1khz/320kbps", true, nil)

			Expect(lookUpPlaceholders("{spec}", "alice", "t1")).To(Equal("mp3/44.1khz/320kbps"))
			host.SubsonicAPIMock.AssertNotCalled(GinkgoT(), "Call", mock.Anything)
		})

		It("does not keep a failed answer", func() {
			host.CacheMock.On("GetString", "spec.t1").Return("", false, nil)
			host.SubsonicAPIMock.On("Call", "/getSong?id=t1&u=alice").
				Return(`{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`, nil)

			Expect(lookUpPlaceholders("{spec}", "alice", "t1")).To(BeEmpty())
			host.CacheMock.AssertNotCalled(GinkgoT(), "SetString", "spec.t1", mock.Anything, mock.Anything)
		})

		It("is blank when Navidrome cannot say", func() {
			host.CacheMock.On("GetString", "spec.t1").Return("", false, nil)
			host.SubsonicAPIMock.On("Call", mock.Anything).Return("", errors.New("down"))

			Expect(lookUpPlaceholders("[{spec}]", "alice", "t1")).To(Equal("[]"))
			host.CacheMock.AssertNotCalled(GinkgoT(), "SetString", "spec.t1", mock.Anything, mock.Anything)
		})
	})

	Describe("{playlist}", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("GetConfig", excludedPlaylistsKey).Return(" all songs ,Other", true).Maybe()
			host.CacheMock.On("GetString", "playlist.list.alice").Return("", false, nil)
			host.CacheMock.On("GetString", mock.MatchedBy(func(key string) bool { return key != "playlist.history.alice" })).
				Return("", false, nil)
			host.SubsonicAPIMock.On("Call", "/getPlaylists?u=alice").Return(answer(`"playlists":{"playlist":[
				{"id":"p3","name":"All Songs","changed":"c"},
				{"id":"p1","name":"Mixed","changed":"a"},{"id":"p2","name":"Road trip","changed":"b"}]}`), nil)
			host.SubsonicAPIMock.On("Call", "/getPlaylist?id=p1&u=alice").
				Return(answer(`"playlist":{"entry":[{"id":"t3"},{"id":"t9"}]}`), nil)
			host.SubsonicAPIMock.On("Call", "/getPlaylist?id=p2&u=alice").
				Return(answer(`"playlist":{"entry":[{"id":"t1"},{"id":"t2"},{"id":"t3"}]}`), nil)
			host.SubsonicAPIMock.On("Call", "/getPlaylist?id=p3&u=alice").
				Return(answer(`"playlist":{"entry":[{"id":"t1"},{"id":"t2"},{"id":"t3"},{"id":"t9"}]}`), nil)
		})

		It("names the playlist with the tracks played before it", func() {
			host.CacheMock.On("GetString", "playlist.history.alice").Return(`["t1","t2"]`, true, nil)
			host.SubsonicAPIMock.On("Call", "/getPlayQueue?u=alice").Return("", errors.New("no queue"))

			Expect(lookUpPlaceholders("{playlist}", "alice", "t3")).To(Equal("Road trip"))
			host.CacheMock.AssertCalled(GinkgoT(), "SetString", "playlist.history.alice", `["t1","t2","t3"]`, int64(historyCacheTTL))
		})

		It("names the playlist matching the saved play queue", func() {
			host.CacheMock.On("GetString", "playlist.history.alice").Return("", false, nil)
			host.SubsonicAPIMock.On("Call", "/getPlayQueue?u=alice").
				Return(answer(`"playQueue":{"entry":[{"id":"t9"},{"id":"t3"}]}`), nil)

			Expect(lookUpPlaceholders("{playlist}", "alice", "t3")).To(Equal("Mixed"))
		})

		It("leaves out the excluded playlists", func() {
			host.CacheMock.On("GetString", "playlist.history.alice").Return(`["t1","t2"]`, true, nil)
			host.SubsonicAPIMock.On("Call", "/getPlayQueue?u=alice").Return("", errors.New("no queue"))

			Expect(lookUpPlaceholders("{playlist}", "alice", "t3")).To(Equal("Road trip"))
			host.SubsonicAPIMock.AssertNotCalled(GinkgoT(), "Call", "/getPlaylist?id=p3&u=alice")
		})

		It("is blank when nothing else played is in a playlist with the track", func() {
			host.CacheMock.On("GetString", "playlist.history.alice").Return(`["t7"]`, true, nil)
			host.SubsonicAPIMock.On("Call", "/getPlayQueue?u=alice").Return(answer(`"playQueue":{}`), nil)

			Expect(lookUpPlaceholders("{playlist}", "alice", "t3")).To(BeEmpty())
		})
	})
})
