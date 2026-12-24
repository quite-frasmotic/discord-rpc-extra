package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scheduler"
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
		host.CacheMock.ExpectedCalls = nil
		host.CacheMock.Calls = nil
		host.ConfigMock.ExpectedCalls = nil
		host.ConfigMock.Calls = nil
		host.KVStoreMock.ExpectedCalls = nil
		host.KVStoreMock.Calls = nil
		host.SchedulerMock.ExpectedCalls = nil
		host.SchedulerMock.Calls = nil
		host.ArtworkMock.ExpectedCalls = nil
		host.ArtworkMock.Calls = nil
		host.SubsonicAPIMock.ExpectedCalls = nil
		host.SubsonicAPIMock.Calls = nil
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
	})

	Describe("loadSignIns", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		})

		It("returns each user's sign-in", func() {
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"user1","signin":"s1"},{"username":"user2","signin":"s2"}]`, true)
			Expect(loadSignIns()).To(Equal(map[string]string{"user1": "s1", "user2": "s2"}))
		})

		It("skips users without a sign-in", func() {
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"user1","token":"old"}]`, true)
			Expect(loadSignIns()).To(BeEmpty())
		})

		It("returns no users when none are configured", func() {
			pdk.PDKMock.On("GetConfig", usersKey).Return("", false)
			Expect(loadSignIns()).To(BeEmpty())
		})
	})

	Describe("findUser", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"user1","signin":"s1"}]`, true)
		})

		It("returns the user with the application", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("id", true)
			pdk.PDKMock.On("GetConfig", clientSecretKey).Return("secret", true)
			user, err := findUser("user1")
			Expect(err).ToNot(HaveOccurred())
			Expect(user).To(Equal(discordUser{app: discordApp{clientID: "id", clientSecret: "secret"}, name: "user1", signIn: "s1"}))
		})

		It("needs the client secret", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("id", true)
			pdk.PDKMock.On("GetConfig", clientSecretKey).Return("", false)
			_, err := findUser("user1")
			Expect(err).To(MatchError(ContainSubstring("client secret")))
		})
	})

	Describe("IsAuthorized", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		})

		It("returns true for authorized user", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","signin":"signin123"}]`, true)

			authorized, err := plugin.IsAuthorized(scrobbler.IsAuthorizedRequest{
				Username: "testuser",
			})
			Expect(err).ToNot(HaveOccurred())
			Expect(authorized).To(BeTrue())
		})

		It("returns false for unauthorized user", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"otheruser","signin":"signin123"}]`, true)

			authorized, err := plugin.IsAuthorized(scrobbler.IsAuthorizedRequest{
				Username: "testuser",
			})
			Expect(err).ToNot(HaveOccurred())
			Expect(authorized).To(BeFalse())
		})
	})

	Describe("PlaybackReport", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		})

		baseRequest := func(state string) scrobbler.PlaybackReportRequest {
			return scrobbler.PlaybackReportRequest{
				Username:     "testuser",
				State:        state,
				PositionMs:   10000,
				PlaybackRate: 1.0,
				Timestamp:    1714600000,
				Track: scrobbler.TrackInfo{
					ID:       "track1",
					Title:    "Test Song",
					Artist:   "Test Artist",
					Album:    "Test Album",
					Duration: 180,
				},
			}
		}

		// setupSessionMocks lets a session be posted, and returns what was posted.
		setupSessionMocks := func() *string {
			expectSignedIn("testuser")
			host.CacheMock.On("GetString", sessionKey("testuser")).Return("", false, nil)
			host.CacheMock.On("SetString", activityKey("testuser"), mock.Anything, activityTTL).Return(nil)
			host.CacheMock.On("SetString", sessionKey("testuser"), "sess1", sessionCacheTTL).Return(nil)
			host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
			host.SchedulerMock.On("ScheduleOneTime", keepAliveDelay, payloadKeepAlive, "testuser").Return("testuser", nil)
			var posted string
			host.HTTPMock.On("Send", headlessSessionReq).Run(func(args mock.Arguments) {
				posted = string(args.Get(0).(host.HTTPRequest).Body)
			}).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte(`{"token":"sess1"}`)}, nil)
			return &posted
		}

		setupConfigMocks := func() {
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","signin":"test-signin"}]`, true)
			pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
			pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
			pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
			pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
			pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
			pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)
		}

		setupImageMocks := func() {
			host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).Return("https://example.com/art.jpg", nil)
		}

		Context("starting state", func() {
			It("is a no-op", func() {
				err := plugin.PlaybackReport(baseRequest("starting"))
				Expect(err).ToNot(HaveOccurred())
			})
		})

		Context("unknown state", func() {
			It("is a no-op", func() {
				err := plugin.PlaybackReport(baseRequest("unknown"))
				Expect(err).ToNot(HaveOccurred())
			})
		})

		Context("playing state", func() {
			It("returns not authorized error when user not in config", func() {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", clientSecretKey).Return("test-client-secret", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"otheruser","signin":"signin"}]`, true)

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not authorized"))
			})

			It("sends activity with running timestamps and no small overlay", func() {
				setupConfigMocks()
				sent := setupSessionMocks()
				setupImageMocks()

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).ToNot(HaveOccurred())

				Expect(*sent).ToNot(ContainSubstring(`"small_image"`))
				Expect(*sent).ToNot(ContainSubstring(`"buttons"`))
				Expect(*sent).To(ContainSubstring(`"start":`))
				Expect(*sent).To(ContainSubstring(`"end":`))
			})

			It("adjusts end time for non-1.0 playback rate", func() {
				setupConfigMocks()
				sent := setupSessionMocks()
				setupImageMocks()

				req := baseRequest("playing")
				req.PlaybackRate = 2.0

				err := plugin.PlaybackReport(req)
				Expect(err).ToNot(HaveOccurred())

				// With 2x speed: position and duration are both scaled by rate
				// wallElapsed = 10000ms / 2.0 = 5000ms
				// startTime = 1714600000*1000 - 5000 = 1714599995000
				// wallDuration = 180*1000 / 2.0 = 90000ms
				// endTime = 1714599995000 + 90000 = 1714600085000
				Expect(*sent).To(ContainSubstring(`"start":1714599995000`))
				Expect(*sent).To(ContainSubstring(`"end":1714600085000`))
			})
		})

		DescribeTable("ending the session",
			func(state string) {
				deleted := expectSessionEnd("testuser")
				Expect(plugin.PlaybackReport(baseRequest(state))).To(Succeed())
				Expect(*deleted).To(Equal(`{"token":"sess1"}`))
			},
			Entry("when paused", "paused"),
			Entry("when stopped", "stopped"),
			Entry("when expired", "expired"),
		)

		It("clears nothing more when there is no session", func() {
			host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
			host.CacheMock.On("Remove", activityKey("testuser")).Return(nil)
			host.CacheMock.On("GetString", sessionKey("testuser")).Return("", false, nil)

			Expect(plugin.PlaybackReport(baseRequest("stopped"))).To(Succeed())
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
		})

		Context("share service links", func() {
			It("points every clickable part at the signed discord-rpc-sharing link", func() {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","signin":"test-signin"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://share.example.com/", true)
				pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("s3cret", true)
				pdk.PDKMock.On("GetConfig", playButtonKey).Return("", false)
				pdk.PDKMock.On("GetConfig", playButtonLabelKey).Return("", false)
				pdk.PDKMock.On("GetConfig", listenAlongKey).Return("", false)

				sent := setupSessionMocks()
				setupImageMocks()

				Expect(plugin.PlaybackReport(baseRequest("playing"))).To(Succeed())

				// encoding/json writes & as \u0026, which Discord reads back as &.
				link := `https://share.example.com/id/track1?exp=scvohs\u0026sig=ad2d9f1cbb659b02`
				Expect(*sent).To(ContainSubstring(`"details_url":"` + link + `"`))
				Expect(*sent).To(ContainSubstring(`"state_url":"` + link + `"`))
				Expect(*sent).To(ContainSubstring(`"large_url":"` + link + `"`))
				Expect(*sent).To(ContainSubstring(`"buttons":[{"label":"Play on Navidrome","url":"` + link + `"}]`))
				Expect(*sent).ToNot(ContainSubstring("spotify"))
			})
		})

		DescribeTable("activity buttons",
			func(play, listen, label string, expected []string) {
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://share.example.com", true)
				pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("s3cret", true)
				pdk.PDKMock.On("GetConfig", playButtonKey).Return(play, play != "")
				pdk.PDKMock.On("GetConfig", playButtonLabelKey).Return(label, label != "")
				pdk.PDKMock.On("GetConfig", listenAlongKey).Return(listen, listen != "")

				var labels []string
				for _, button := range resolveButtons("testuser", 1000, baseRequest("playing").Track) {
					Expect(button.URL).To(HavePrefix("https://share.example.com/"))
					labels = append(labels, button.Label)
				}
				Expect(labels).To(Equal(expected))
			},
			Entry("play button only by default", "", "", "", []string{"Play on Navidrome"}),
			Entry("both", "true", "true", "", []string{"Play on Navidrome", "Listen along"}),
			Entry("listen along only", "false", "true", "", []string{"Listen along"}),
			Entry("none", "false", "false", "", nil),
			Entry("custom play button text", "", "true", "  Hear it on my server ", []string{"Hear it on my server", "Listen along"}),
			Entry("blank play button text", "", "", "   ", []string{"Play on Navidrome"}),
			// Discord allows 32 characters.
			Entry("long play button text", "", "", strings.Repeat("ab", 20), []string{strings.Repeat("ab", 15) + "a…"}),
		)

		// Same value as TestListenSignatureKnownAnswer in the share service: both sides must agree.
		It("signs listen along links with an expiry", func() {
			Expect(listenLinkURL("https://s.example.com/", "secret", "alice", 1700000000)).To(Equal(
				"https://s.example.com/listen/alice?exp=s44we8&sig=00e764f2138e621d"))
		})

		DescribeTable("activity name configuration",
			func(configValue string, configExists bool, expectedName string) {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","signin":"test-signin"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return(configValue, configExists)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
				pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)

				sent := setupSessionMocks()
				setupImageMocks()

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).ToNot(HaveOccurred())
				Expect(*sent).To(ContainSubstring(fmt.Sprintf(`"name":"%s"`, expectedName)))
			},
			Entry("defaults to Navidrome when not configured", "", false, "Navidrome"),
			Entry("defaults to Navidrome with explicit default value", "Default", true, "Navidrome"),
			Entry("uses track title when configured", "Track", true, "Test Song"),
			Entry("uses track album when configured", "Album", true, "Test Album"),
			Entry("uses track artist when configured", "Artist", true, "Test Artist"),
		)

		DescribeTable("member list configuration",
			func(configValue string, expectedDisplayType int) {
				pdk.PDKMock.On("GetConfig", memberListKey).Return(configValue, configValue != "")
				Expect(resolveStatusDisplayType()).To(Equal(expectedDisplayType))
			},
			Entry("defaults to the artist line", "", statusDisplayState),
			Entry("shows the track line", "Track", statusDisplayDetails),
			Entry("shows the artist line", "Artist", statusDisplayState),
		)

		DescribeTable("custom activity name template",
			func(template string, templateExists bool, artists []scrobbler.ArtistRef, expectedName string) {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","signin":"test-signin"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return("Custom", true)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameTemplateKey).Return(template, templateExists)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
				pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)

				sent := setupSessionMocks()
				setupImageMocks()

				req := baseRequest("playing")
				req.Track.Artists = artists

				err := plugin.PlaybackReport(req)
				Expect(err).ToNot(HaveOccurred())
				Expect(*sent).To(ContainSubstring(fmt.Sprintf(`"name":"%s"`, expectedName)))
			},
			Entry("uses custom template with all placeholders", "{artist} - {track} ({album})", true, nil, "Test Artist - Test Song (Test Album)"),
			Entry("uses custom template with only track", "{track}", true, nil, "Test Song"),
			Entry("uses custom template with only artist", "{artist}", true, nil, "Test Artist"),
			Entry("uses custom template with only album", "{album}", true, nil, "Test Album"),
			Entry("uses custom template with plain text", "Now Playing", true, nil, "Now Playing"),
			Entry("falls back to Navidrome when template is empty", "", false, nil, "Navidrome"),
			Entry("renders {artists} joined with bullet for multiple artists",
				"{artists}", true,
				[]scrobbler.ArtistRef{{Name: "Borgore"}, {Name: "Miley Cyrus"}},
				"Borgore • Miley Cyrus"),
			Entry("renders {artists} as single name when only one artist",
				"{artists}", true,
				[]scrobbler.ArtistRef{{Name: "Solo Artist"}},
				"Solo Artist"),
			Entry("falls back to track.Artist when Artists is empty",
				"{artists}", true,
				nil,
				"Test Artist"),
			Entry("combines {artists} with other placeholders",
				"{artists} - {track}", true,
				[]scrobbler.ArtistRef{{Name: "A"}, {Name: "B"}},
				"A • B - Test Song"),
		)
	})

	Describe("OnCallback", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		})

		It("posts the activity again to keep the session up", func() {
			expectSignedIn("testuser")
			saved, _ := json.Marshal(activity{Name: "Navidrome", Details: "Test Song"})
			host.CacheMock.On("GetString", activityKey("testuser")).Return(string(saved), true, nil)
			host.CacheMock.On("GetString", sessionKey("testuser")).Return("sess1", true, nil)
			host.CacheMock.On("SetString", sessionKey("testuser"), "sess2", sessionCacheTTL).Return(nil)
			host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
			host.SchedulerMock.On("ScheduleOneTime", keepAliveDelay, payloadKeepAlive, "testuser").Return("testuser", nil)
			host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
				return strings.HasSuffix(req.URL, "/headless-sessions") && strings.Contains(string(req.Body), `"token":"sess1"`)
			})).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte(`{"token":"sess2"}`)}, nil)

			err := plugin.OnCallback(scheduler.SchedulerCallbackRequest{ScheduleID: "testuser", Payload: payloadKeepAlive})
			Expect(err).ToNot(HaveOccurred())
			host.CacheMock.AssertCalled(GinkgoT(), "SetString", sessionKey("testuser"), "sess2", sessionCacheTTL)
		})

		It("ends the session once the track is over", func() {
			saved, _ := json.Marshal(activity{Timestamps: activityTimestamps{Start: 1, End: 2}})
			host.CacheMock.On("GetString", activityKey("testuser")).Return(string(saved), true, nil)
			deleted := expectSessionEnd("testuser")

			err := plugin.OnCallback(scheduler.SchedulerCallbackRequest{ScheduleID: "testuser", Payload: payloadKeepAlive})
			Expect(err).ToNot(HaveOccurred())
			Expect(*deleted).To(ContainSubstring(`"token":"sess1"`))
		})

		It("does nothing once the activity is cleared", func() {
			host.CacheMock.On("GetString", activityKey("testuser")).Return("", false, nil)
			err := plugin.OnCallback(scheduler.SchedulerCallbackRequest{ScheduleID: "testuser", Payload: payloadKeepAlive})
			Expect(err).ToNot(HaveOccurred())
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
		})

		It("logs warning for unknown payload", func() {
			err := plugin.OnCallback(scheduler.SchedulerCallbackRequest{
				ScheduleID: "testuser",
				Payload:    "unknown",
			})
			Expect(err).ToNot(HaveOccurred())
		})
	})
})
