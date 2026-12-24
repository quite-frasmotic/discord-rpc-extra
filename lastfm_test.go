package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Last.fm", func() {
	const songURL = "https://www.last.fm/music/Artist/_/Song"
	listener := lastfmListener{name: "testuser", lastfm: "lfmuser", apiKey: "key"}
	lastfmUsers := `[{"username":"testuser","signin":"test-signin","lastfm":"lfmuser"}]`
	song := lastfmTrack{Title: "Song", Artist: "Artist", Album: "Album", URL: songURL}

	BeforeEach(func() {
		pdk.ResetMock()
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		for _, m := range []*mock.Mock{&host.CacheMock.Mock, &host.SchedulerMock.Mock,
			&host.HTTPMock.Mock, &host.KVStoreMock.Mock, &host.SubsonicAPIMock.Mock,
			&host.ArtworkMock.Mock} {
			m.ExpectedCalls = nil
			m.Calls = nil
		}
		host.CacheMock.On("SetString", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	})

	cacheHas := func(prefix, value string) {
		host.CacheMock.On("GetString", mock.MatchedBy(func(key string) bool {
			return strings.HasPrefix(key, prefix)
		})).Return(value, true, nil)
	}
	notInLibrary := func() { cacheHas("lastfm.match.", "") }
	lastsSeconds := func(seconds int) { cacheHas("lastfm.duration.", fmt.Sprint(seconds*1000)) }

	answerLastfm := func(body string) {
		host.HTTPMock.On("Send", mock.MatchedBy(func(req host.HTTPRequest) bool {
			return strings.HasPrefix(req.URL, lastfmAPI) && strings.Contains(req.URL, "getrecenttracks")
		})).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte(body)}, nil)
	}
	recent := func(tracks ...string) string {
		return `{"recenttracks":{"track":[` + strings.Join(tracks, ",") + `]}}`
	}
	playingNow := `{"name":"Song","artist":{"#text":"Artist"},"album":{"#text":"Album"},` +
		`"url":"` + songURL + `","image":[{"#text":"small.jpg"},{"#text":"big.jpg"}],` +
		`"@attr":{"nowplaying":"true"}}`
	scrobbled := func(title string, playedAt int64) string {
		return fmt.Sprintf(`{"name":%q,"artist":{"#text":"Artist"},"date":{"uts":"%d"}}`,
			title, playedAt/1000)
	}

	Describe("recentTracks", func() {
		It("reads the track playing and the plays before it", func() {
			answerLastfm(recent(playingNow, scrobbled("Before", 1700000000000)))
			tracks, err := recentTracks("key", "lfmuser")
			Expect(err).ToNot(HaveOccurred())
			Expect(tracks).To(Equal([]lastfmTrack{
				{Title: "Song", Artist: "Artist", Album: "Album", URL: songURL, Image: "big.jpg",
					NowPlaying: true},
				{Title: "Before", Artist: "Artist", PlayedAt: 1700000000000},
			}))
		})

		It("reads a single track, which Last.fm sends as an object", func() {
			answerLastfm(`{"recenttracks":{"track":` + scrobbled("Only", 1700000000000) + `}}`)
			tracks, err := recentTracks("key", "lfmuser")
			Expect(err).ToNot(HaveOccurred())
			Expect(tracks).To(HaveLen(1))
			Expect(tracks[0].Title).To(Equal("Only"))
		})

		It("leaves out Last.fm's placeholder artwork", func() {
			Expect(largestImage([]lastfmText{{Text: "https://x/" + lastfmNoArtworkTag + ".png"}})).
				To(BeEmpty())
		})
	})

	DescribeTable("finding a play in the library",
		func(songs []librarySong, expectedID string) {
			t := lastfmTrack{Title: "Song (Live)", Artist: "The Artist", Album: "Album", MBID: "mb1"}
			found, ok := bestMatch(songs, t)
			Expect(ok).To(Equal(expectedID != ""))
			Expect(found.ID).To(Equal(expectedID))
		},
		Entry("by MusicBrainz ID first",
			[]librarySong{{ID: "a", Title: "Song (Live)", Artist: "The Artist", Album: "Album"},
				{ID: "b", Title: "Other", MBID: "mb1"}}, "b"),
		Entry("by artist and title, however written",
			[]librarySong{{ID: "a", Title: "song live", Artist: "the artist!"}}, "a"),
		Entry("on the same album first",
			[]librarySong{{ID: "a", Title: "Song (Live)", Artist: "The Artist", Album: "Best of"},
				{ID: "b", Title: "Song (Live)", Artist: "The Artist", Album: "album"}}, "b"),
		Entry("not another song", []librarySong{{ID: "a", Title: "Song", Artist: "The Artist"}}, ""),
	)

	Describe("estimating when the track started", func() {
		const seenAt = int64(1_700_000_000_000)
		st := lastfmState{TrackKey: song.key(), SeenAfter: seenAt - 10_000, SeenAt: seenAt}

		BeforeEach(func() {
			notInLibrary()
			lastsSeconds(180)
		})

		It("starts it as the play scrobbled before it ended", func() {
			before := lastfmTrack{Title: "Before", Artist: "Artist", PlayedAt: seenAt - 184_000}
			start, exact := listener.estimateStart(st, before)
			Expect(start).To(Equal(seenAt - 4_000))
			Expect(exact).To(BeTrue())
		})

		It("takes the start from the track's own scrobble", func() {
			own := song
			own.PlayedAt = seenAt - 6_000
			start, exact := listener.estimateStart(st, own)
			Expect(start).To(Equal(seenAt - 6_000))
			Expect(exact).To(BeTrue())
		})

		It("starts it between the checks after a break", func() {
			before := lastfmTrack{Title: "Before", Artist: "Artist", PlayedAt: seenAt - 3_600_000}
			start, exact := listener.estimateStart(st, before)
			Expect(start).To(Equal(seenAt - 5_000))
			Expect(exact).To(BeFalse())
		})
	})

	Describe("checks", func() {
		BeforeEach(func() {
			pdk.PDKMock.On("GetConfig", usersKey).Return(lastfmUsers, true)
			pdk.PDKMock.On("GetConfig", lastfmAPIKeyKey).Return("key", true)
			pdk.PDKMock.On("GetConfig", lastfmActivityNameKey).Return("", false)
			pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
		})

		savedState := func() lastfmState {
			var st lastfmState
			for _, call := range host.CacheMock.Calls {
				if call.Method == "SetString" && call.Arguments.String(0) == lastfmStateKey("testuser") {
					_ = json.Unmarshal([]byte(call.Arguments.String(1)), &st)
				}
			}
			return st
		}

		withState := func(st lastfmState) {
			raw, _ := json.Marshal(st)
			host.CacheMock.On("GetString", lastfmStateKey("testuser")).Return(string(raw), true, nil)
		}
		activityUp := func(up bool) {
			host.CacheMock.On("GetString", activityKey("testuser")).Return("{}", up, nil)
		}
		noNavidromeTrack := func() {
			host.CacheMock.On("GetString", navidromeTrackKey("testuser")).Return("", false, nil)
		}
		expectPosted := func() *string {
			expectSignedIn("testuser")
			host.CacheMock.On("GetString", sessionKey("testuser")).Return("", false, nil)
			host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
			host.SchedulerMock.On("ScheduleOneTime", keepAliveDelay, payloadKeepAlive, "testuser").
				Return("testuser", nil)
			var posted string
			host.HTTPMock.On("Send", headlessSessionReq).Run(func(args mock.Arguments) {
				posted = string(args.Get(0).(host.HTTPRequest).Body)
			}).Return(&host.HTTPResponse{StatusCode: 200, Body: []byte(`{"token":"sess1"}`)}, nil)
			return &posted
		}

		It("shows the track playing on Last.fm, from when the play before it ended", func() {
			now := time.Now().UnixMilli()
			withState(lastfmState{})
			activityUp(false)
			noNavidromeTrack()
			notInLibrary()
			lastsSeconds(200)
			answerLastfm(recent(playingNow, scrobbled("Before", now-205_000)))
			posted := expectPosted()

			Expect(checkLastfmUser("testuser")).To(Succeed())
			Expect(*posted).To(ContainSubstring(`"name":"music on last.fm"`))
			Expect(*posted).To(ContainSubstring(`"details_url":"` + songURL + `"`))
			Expect(*posted).To(ContainSubstring(`"state_url":"https://www.last.fm/music/Artist"`))
			Expect(*posted).To(ContainSubstring(`"large_image":"big.jpg"`))
			Expect(*posted).ToNot(ContainSubstring(`"buttons"`))
			Expect(savedState().Exact).To(BeTrue())
			Expect(savedState().Start).To(BeNumerically("~", now-5_000, 1_000))
			Expect(savedState().End).To(Equal(savedState().Start + 200_000))
			Expect(savedState().Showing).To(BeTrue())
		})

		It("leaves Navidrome's activity alone", func() {
			withState(lastfmState{})
			activityUp(true)

			Expect(checkLastfmUser("testuser")).To(Succeed())
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
		})

		It("does not show again the track Navidrome played", func() {
			withState(lastfmState{})
			activityUp(false)
			host.CacheMock.On("GetString", navidromeTrackKey("testuser")).Return(song.key(), true, nil)
			answerLastfm(recent(playingNow))

			Expect(checkLastfmUser("testuser")).To(Succeed())
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", headlessSessionReq)
			Expect(savedState().TrackKey).To(BeEmpty())
		})

		It("takes the activity down when nothing plays", func() {
			withState(lastfmState{TrackKey: song.key(), Showing: true})
			activityUp(true)
			noNavidromeTrack()
			answerLastfm(recent(scrobbled("Song", time.Now().UnixMilli()-200_000)))
			posted := expectSessionEnd("testuser")

			Expect(checkLastfmUser("testuser")).To(Succeed())
			Expect(*posted).To(Equal(`{"token":"sess1"}`))
			Expect(savedState().Showing).To(BeFalse())
		})

		It("checks again just after the track's end", func() {
			now := time.Now().UnixMilli()
			st := lastfmState{TrackKey: song.key(), Start: now - 195_000, End: now + 5_000,
				Exact: true, Showing: true, CheckedAt: now - 10_000}
			withState(st)
			activityUp(true)
			noNavidromeTrack()
			notInLibrary()
			lastsSeconds(200)
			answerLastfm(recent(playingNow))
			host.SchedulerMock.On("ScheduleOneTime", mock.Anything, payloadLastfmCheck,
				lastfmEndCheckID+"testuser").Return("", nil)

			Expect(checkLastfmUser("testuser")).To(Succeed())
			host.SchedulerMock.AssertCalled(GinkgoT(), "ScheduleOneTime", mock.MatchedBy(
				func(seconds int32) bool { return seconds >= 6 && seconds <= 8 }),
				payloadLastfmCheck, lastfmEndCheckID+"testuser")
			host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", headlessSessionReq)
		})

		It("waits longer after a while with nothing playing", func() {
			Expect(lastfmState{CheckedAt: 2_000_000, PlayingAt: 1_000}.nextCheck()).
				To(Equal(2_000_000 + lastfmIdleDelay))
			Expect(lastfmState{CheckedAt: 2_000_000, PlayingAt: 1_990_000}.nextCheck()).
				To(BeZero())
		})

		It("are scheduled when a user has a Last.fm username", func() {
			host.SchedulerMock.On("CancelSchedule", lastfmTickID).Return(nil)
			host.SchedulerMock.On("ScheduleRecurring", "10s", payloadLastfmTick, lastfmTickID).
				Return(lastfmTickID, nil)

			Expect(startLastfmChecks()).To(Succeed())
			host.SchedulerMock.AssertCalled(GinkgoT(), "ScheduleRecurring", "10s",
				payloadLastfmTick, lastfmTickID)
		})
	})

	Describe("a play found in the library", func() {
		It("links to the user's copy, with the play button only", func() {
			pdk.PDKMock.On("GetConfig", lastfmActivityNameKey).Return("{artist} on last.fm", true)
			pdk.PDKMock.On("GetConfig", memberListKey).Return("", false)
			pdk.PDKMock.On("GetConfig", shareServiceURLKey).Return("https://share.example.com", true)
			pdk.PDKMock.On("GetConfig", shareServiceSecretKey).Return("s3cret", true)
			pdk.PDKMock.On("GetConfig", playButtonKey).Return("", false)
			pdk.PDKMock.On("GetConfig", playButtonLabelKey).Return("", false)
			pdk.PDKMock.On("GetConfig", caaEnabledKey).Return("", false)
			pdk.PDKMock.On("GetConfig", uguuEnabledKey).Return("", false)
			found, _ := json.Marshal(librarySong{ID: "track1", Title: "Song", Artist: "Artist"})
			cacheHas("lastfm.match.", string(found))
			host.ArtworkMock.On("GetTrackUrl", "track1", int32(300)).
				Return("https://nd.example.com/art.jpg", nil)

			act := listener.activity(discordApp{clientID: "id"}, song, lastfmState{CheckedAt: 1e12})
			Expect(act.Name).To(Equal("Artist on last.fm"))
			Expect(act.DetailsURL).To(HavePrefix("https://share.example.com/id/track1?"))
			Expect(act.StateURL).To(Equal(act.DetailsURL))
			Expect(act.Assets.LargeImage).To(Equal("https://nd.example.com/art.jpg"))
			Expect(act.Buttons).To(HaveLen(1))
			Expect(act.Buttons[0].Label).To(Equal(playButtonLabel))
		})
	})

	It("lets Navidrome's play take over", func() {
		pdk.PDKMock.On("GetConfig", usersKey).Return(lastfmUsers, true)
		host.CacheMock.On("Remove", lastfmStateKey("testuser")).Return(nil)

		noteNavidromePlay("testuser", scrobbler.TrackInfo{Title: "Song", Artist: "Artist", Duration: 200})
		host.CacheMock.AssertCalled(GinkgoT(), "SetString", navidromeTrackKey("testuser"),
			song.key(), int64(200)+navidromeTrackLinger)
		host.CacheMock.AssertCalled(GinkgoT(), "Remove", lastfmStateKey("testuser"))
	})
})
