package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("discordPlugin", func() {
	var plugin discordPlugin

	BeforeEach(func() {
		plugin = discordPlugin{}
		pdk.ResetMock()
		for _, m := range []*mock.Mock{&host.CacheMock.Mock, &host.HTTPMock.Mock,
			&host.SubsonicAPIMock.Mock} {
			m.ExpectedCalls, m.Calls = nil, nil
		}
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return(" https://share.example.com/ ", true)
		pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("secret", true)
		pdk.PDKMock.On("GetConfig", listenNextKey).Return("false", true)
	})

	request := func(state string) scrobbler.PlaybackReportRequest {
		return scrobbler.PlaybackReportRequest{
			Username: "test user", State: state, PositionMs: 10000, PlaybackRate: 1.5,
			Timestamp: 1714600000,
			Track: scrobbler.TrackInfo{
				ID: "track1", Title: "Test Song", Artist: "Test Artist", Album: "Test Album",
				Duration: 180,
			},
		}
	}

	// answerReports answers reports with status, and returns the last request.
	answerReports := func(status int32, body string) *host.HTTPRequest {
		var sent host.HTTPRequest
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return strings.Contains(req.URL, "/presence/")
		})).Run(func(args mock.Arguments) {
			sent = args.Get(0).(host.HTTPRequest)
		}).Return(&host.HTTPResponse{StatusCode: status, Body: []byte(body)}, nil)
		return &sent
	}

	sentReport := func(req *host.HTTPRequest) playbackReport {
		var report playbackReport
		Expect(json.Unmarshal(req.Body, &report)).To(Succeed())
		return report
	}

	It("lets every user's plays through to the share service", func() {
		Expect(plugin.IsAuthorized(scrobbler.IsAuthorizedRequest{Username: "anyone"})).To(BeTrue())
	})

	It("reports what the user plays, signed", func() {
		pdk.PDKMock.On("GetConfig", activityNameKey).Return("Track", true)
		sent := answerReports(204, "")

		Expect(plugin.PlaybackReport(request("playing"))).To(Succeed())
		Expect(sent.Method).To(Equal("POST"))
		Expect(sent.URL).To(Equal("https://share.example.com/presence/test%20user"))
		report := sentReport(sent)
		Expect(report.State).To(Equal("playing"))
		Expect(report.PositionMs).To(Equal(int64(10000)))
		Expect(report.PlaybackRate).To(Equal(1.5))
		Expect(report.ActivityName).To(Equal("Test Song"))
		Expect(report.Track.ID).To(Equal("track1"))
		at := sent.Headers["X-Presence-Time"]
		Expect(strconv.ParseInt(at, 10, 64)).To(BeNumerically("~", time.Now().Unix(), 5))
		Expect(sent.Headers["X-Presence-Signature"]).To(
			Equal(presenceSignature("secret", "test user", at, sent.Body)))
	})

	It("reports stopping, without an activity name", func() {
		sent := answerReports(204, "")

		Expect(plugin.PlaybackReport(request("paused"))).To(Succeed())
		Expect(sentReport(sent).State).To(Equal("paused"))
		Expect(string(sent.Body)).ToNot(ContainSubstring("activityName"))
	})

	It("is fine with users who have not signed in", func() {
		pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
		answerReports(202, "Not signed in to Discord")
		Expect(plugin.PlaybackReport(request("playing"))).To(Succeed())
	})

	It("says where to sign in again when the sign-in stopped working", func() {
		pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
		answerReports(409, "the Discord sign-in no longer works")
		Expect(plugin.PlaybackReport(request("playing"))).To(MatchError(
			ContainSubstring("https://share.example.com/discord/signin")))
	})

	It("reports the share service failing", func() {
		answerReports(502, "Discord did not take the activity")
		Expect(plugin.PlaybackReport(request("stopped"))).To(MatchError(ContainSubstring("502")))
	})

	DescribeTable("activity name",
		func(option, template string, artists []scrobbler.ArtistRef, expected string) {
			pdk.PDKMock.On("GetConfig", activityNameKey).Return(option, option != "")
			pdk.PDKMock.On("GetConfig", activityNameTemplateKey).Return(template, template != "")
			track := request("playing").Track
			track.Artists = artists
			Expect(resolveActivityName("testuser", track)).To(Equal(expected))
		},
		Entry("left to the service by default", "", "", nil, ""),
		Entry("left to the service with Default", "Default", "", nil, ""),
		Entry("the track", "Track", "", nil, "Test Song"),
		Entry("the album", "Album", "", nil, "Test Album"),
		Entry("the artist", "Artist", "", nil, "Test Artist"),
		Entry("a template", "Custom", "{artist} - {track} ({album})", nil,
			"Test Artist - Test Song (Test Album)"),
		Entry("plain text", "Custom", "Now Playing", nil, "Now Playing"),
		Entry("left to the service without a template", "Custom", "", nil, ""),
		Entry("{artists} joined with bullets", "Custom", "{artists}",
			[]scrobbler.ArtistRef{{Name: "Borgore"}, {Name: "Miley Cyrus"}},
			"Borgore • Miley Cyrus"),
		Entry("{artists} falls back to the artist", "Custom", "{artists}", nil, "Test Artist"),
	)
})
