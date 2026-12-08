package main

import (
	"errors"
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
		host.WebSocketMock.ExpectedCalls = nil
		host.WebSocketMock.Calls = nil
		host.SchedulerMock.ExpectedCalls = nil
		host.SchedulerMock.Calls = nil
		host.ArtworkMock.ExpectedCalls = nil
		host.ArtworkMock.Calls = nil
		host.SubsonicAPIMock.ExpectedCalls = nil
		host.SubsonicAPIMock.Calls = nil
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
	})

	Describe("getConfig", func() {
		It("returns config values when properly set", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"user1","token":"token1"},{"username":"user2","token":"token2"}]`, true)
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()

			clientID, users, err := getConfig()
			Expect(err).ToNot(HaveOccurred())
			Expect(clientID).To(Equal("test-client-id"))
			Expect(users).To(HaveLen(2))
			Expect(users["user1"]).To(Equal("token1"))
			Expect(users["user2"]).To(Equal("token2"))
		})

		It("returns empty client ID when not set", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("", false)
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()

			clientID, users, err := getConfig()
			Expect(err).ToNot(HaveOccurred())
			Expect(clientID).To(BeEmpty())
			Expect(users).To(BeNil())
		})

		It("returns nil users when users not configured", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return("", false)
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()

			clientID, users, err := getConfig()
			Expect(err).ToNot(HaveOccurred())
			Expect(clientID).To(Equal("test-client-id"))
			Expect(users).To(BeNil())
		})
	})

	Describe("IsAuthorized", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		})

		It("returns true for authorized user", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","token":"token123"}]`, true)

			authorized, err := plugin.IsAuthorized(scrobbler.IsAuthorizedRequest{
				Username: "testuser",
			})
			Expect(err).ToNot(HaveOccurred())
			Expect(authorized).To(BeTrue())
		})

		It("returns false for unauthorized user", func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"otheruser","token":"token123"}]`, true)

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

		setupConnectMocks := func() {
			host.CacheMock.On("GetInt", "discord.seq.testuser").Return(int64(0), false, errors.New("not found"))
			gatewayResp := []byte(`{"url":"wss://gateway.discord.gg"}`)
			host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
				return req.Method == "GET" && req.URL == "https://discord.com/api/gateway"
			})).Return(&host.HTTPResponse{StatusCode: 200, Body: gatewayResp}, nil)
			host.WebSocketMock.On("Connect", mock.MatchedBy(func(url string) bool {
				return strings.Contains(url, "gateway.discord.gg")
			}), mock.Anything, "testuser").Return("testuser", nil)
			host.SchedulerMock.On("ScheduleRecurring", mock.Anything, payloadHeartbeat, "testuser").Return("testuser", nil)
		}

		setupConfigMocks := func() {
			pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
			pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","token":"test-token"}]`, true)
			pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
			pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
			pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
			pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
			pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
			pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)
		}

		setupImageMocks := func() {
			host.CacheMock.On("GetString", discordImageKey).Return("", false, nil)
			host.CacheMock.On("SetString", discordImageKey, mock.Anything, mock.Anything).Return(nil)
			host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).Return("https://example.com/art.jpg", nil)
			host.HTTPMock.On("Send", externalAssetsReq).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte(`[{"external_asset_path":"external/art"}]`)}, nil)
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
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"otheruser","token":"token"}]`, true)

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not authorized"))
			})

			It("sends activity with running timestamps and no small overlay", func() {
				setupConfigMocks()
				setupConnectMocks()
				setupImageMocks()

				var sentPayload string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sentPayload = args.Get(1).(string)
				}).Return(nil)

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).ToNot(HaveOccurred())

				Expect(sentPayload).ToNot(ContainSubstring(`"small_image"`))
				Expect(sentPayload).ToNot(ContainSubstring(`"buttons"`))
				Expect(sentPayload).To(ContainSubstring(`"start":`))
				Expect(sentPayload).To(ContainSubstring(`"end":`))
			})

			It("adjusts end time for non-1.0 playback rate", func() {
				setupConfigMocks()
				setupConnectMocks()
				setupImageMocks()

				var sentPayload string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sentPayload = args.Get(1).(string)
				}).Return(nil)

				req := baseRequest("playing")
				req.PlaybackRate = 2.0

				err := plugin.PlaybackReport(req)
				Expect(err).ToNot(HaveOccurred())

				// With 2x speed: position and duration are both scaled by rate
				// wallElapsed = 10000ms / 2.0 = 5000ms
				// startTime = 1714600000*1000 - 5000 = 1714599995000
				// wallDuration = 180*1000 / 2.0 = 90000ms
				// endTime = 1714599995000 + 90000 = 1714600085000
				Expect(sentPayload).To(ContainSubstring(`"start":1714599995000`))
				Expect(sentPayload).To(ContainSubstring(`"end":1714600085000`))
			})
		})

		Context("paused state", func() {
			It("clears the activity but keeps the connection", func() {
				var sent []string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sent = append(sent, args.Get(1).(string))
				}).Return(nil)

				err := plugin.PlaybackReport(baseRequest("paused"))
				Expect(err).ToNot(HaveOccurred())

				Expect(sent).To(HaveLen(1))
				Expect(sent[0]).To(ContainSubstring(`"op":3`))
				Expect(sent[0]).To(ContainSubstring(`"activities":null`))
				host.WebSocketMock.AssertNotCalled(GinkgoT(), "CloseConnection", mock.Anything, mock.Anything, mock.Anything)
			})
		})

		Context("stopped state", func() {
			It("clears activity and disconnects", func() {
				host.WebSocketMock.On("SendText", "testuser", mock.MatchedBy(func(msg string) bool {
					return strings.Contains(msg, `"op":3`) && strings.Contains(msg, `"activities":null`)
				})).Return(nil)
				host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
				host.WebSocketMock.On("CloseConnection", "testuser", int32(1000), "Navidrome disconnect").Return(nil)

				err := plugin.PlaybackReport(baseRequest("stopped"))
				Expect(err).ToNot(HaveOccurred())
			})
		})

		Context("share service links", func() {
			It("points every clickable part at the signed discord-rpc-sharing link", func() {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","token":"test-token"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return("", false)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://share.example.com/", true)
				pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("s3cret", true)
				pdk.PDKMock.On("GetConfig", playButtonKey).Return("", false)
				pdk.PDKMock.On("GetConfig", playButtonLabelKey).Return("", false)
				pdk.PDKMock.On("GetConfig", listenAlongKey).Return("", false)

				setupConnectMocks()
				setupImageMocks()

				var sentPayload string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sentPayload = args.Get(1).(string)
				}).Return(nil)

				Expect(plugin.PlaybackReport(baseRequest("playing"))).To(Succeed())

				// encoding/json writes & as \u0026, which Discord reads back as &.
				link := `https://share.example.com/id/track1?exp=1714686400\u0026sig=` + shareSignature("s3cret", "id:track1:1714686400")
				Expect(sentPayload).To(ContainSubstring(`"details_url":"` + link + `"`))
				Expect(sentPayload).To(ContainSubstring(`"state_url":"` + link + `"`))
				Expect(sentPayload).To(ContainSubstring(`"large_url":"` + link + `"`))
				Expect(sentPayload).To(ContainSubstring(`"buttons":["Play on Navidrome"]`))
				Expect(sentPayload).To(ContainSubstring(`"metadata":{"button_urls":["` + link + `"]}`))
				Expect(sentPayload).ToNot(ContainSubstring("spotify"))
			})
		})

		DescribeTable("activity buttons",
			func(play, listen, label string, expected []string) {
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://share.example.com", true)
				pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("s3cret", true)
				pdk.PDKMock.On("GetConfig", playButtonKey).Return(play, play != "")
				pdk.PDKMock.On("GetConfig", playButtonLabelKey).Return(label, label != "")
				pdk.PDKMock.On("GetConfig", listenAlongKey).Return(listen, listen != "")

				labels, urls := resolveButtons("testuser", 1000, baseRequest("playing").Track)
				Expect(labels).To(Equal(expected))
				Expect(urls).To(HaveLen(len(expected)))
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
				"https://s.example.com/listen/alice?exp=1700000000&sig=299d36940a6860d0b00f7aa49e7937e0"))
		})

		Context("expired state", func() {
			It("clears activity and disconnects (same as stopped)", func() {
				host.WebSocketMock.On("SendText", "testuser", mock.MatchedBy(func(msg string) bool {
					return strings.Contains(msg, `"op":3`) && strings.Contains(msg, `"activities":null`)
				})).Return(nil)
				host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
				host.WebSocketMock.On("CloseConnection", "testuser", int32(1000), "Navidrome disconnect").Return(nil)

				err := plugin.PlaybackReport(baseRequest("expired"))
				Expect(err).ToNot(HaveOccurred())
			})
		})

		DescribeTable("activity name configuration",
			func(configValue string, configExists bool, expectedName string) {
				pdk.PDKMock.On("GetConfig", clientIDKey).Return("test-client-id", true)
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","token":"test-token"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return(configValue, configExists)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
				pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)

				setupConnectMocks()
				setupImageMocks()

				var sentPayload string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sentPayload = args.Get(1).(string)
				}).Return(nil)

				err := plugin.PlaybackReport(baseRequest("playing"))
				Expect(err).ToNot(HaveOccurred())
				Expect(sentPayload).To(ContainSubstring(fmt.Sprintf(`"name":"%s"`, expectedName)))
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
				pdk.PDKMock.On("GetConfig", usersKey).Return(`[{"username":"testuser","token":"test-token"}]`, true)
				pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameKey).Return("Custom", true)
				pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
				pdk.PDKMock.On("GetConfig", activityNameTemplateKey).Return(template, templateExists)
				pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("", false)
				pdk.PDKMock.On("GetConfig", spotifyLinksKey).Return("", false)

				setupConnectMocks()
				setupImageMocks()

				var sentPayload string
				host.WebSocketMock.On("SendText", "testuser", mock.Anything).Run(func(args mock.Arguments) {
					sentPayload = args.Get(1).(string)
				}).Return(nil)

				req := baseRequest("playing")
				req.Track.Artists = artists

				err := plugin.PlaybackReport(req)
				Expect(err).ToNot(HaveOccurred())
				Expect(sentPayload).To(ContainSubstring(fmt.Sprintf(`"name":"%s"`, expectedName)))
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

		It("handles heartbeat callback", func() {
			host.CacheMock.On("GetInt", "discord.seq.testuser").Return(int64(42), true, nil)
			host.WebSocketMock.On("SendText", "testuser", mock.Anything).Return(nil)

			err := plugin.OnCallback(scheduler.SchedulerCallbackRequest{
				ScheduleID:  "testuser",
				Payload:     payloadHeartbeat,
				IsRecurring: true,
			})
			Expect(err).ToNot(HaveOccurred())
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
