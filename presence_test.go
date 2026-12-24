package main

import (
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("presence", func() {
	user := discordUser{app: discordApp{clientID: "id", clientSecret: "secret"}, name: "testuser", signIn: "test-signin"}

	BeforeEach(func() {
		pdk.ResetMock()
		pdk.PDKMock.On("Log", mock.Anything, mock.Anything).Maybe()
		for _, m := range []*mock.Mock{&host.CacheMock.Mock, &host.SchedulerMock.Mock, &host.HTTPMock.Mock, &host.KVStoreMock.Mock} {
			m.ExpectedCalls = nil
			m.Calls = nil
		}
		expectSignedIn("testuser")
		host.CacheMock.On("SetString", activityKey("testuser"), mock.Anything, activityTTL).Return(nil)
		host.SchedulerMock.On("CancelSchedule", "testuser").Return(nil)
	})

	answerSession := func(status int32, body string) {
		host.HTTPMock.On("Send", headlessSessionReq).Return(&host.HTTPResponse{StatusCode: status, Body: []byte(body)}, nil).Once()
	}

	It("tries again soon when Discord is not ready", func() {
		host.CacheMock.On("GetString", sessionKey("testuser")).Return("", false, nil)
		answerSession(202, `{"retry_after":4}`)
		host.SchedulerMock.On("ScheduleOneTime", notReadyDelay, payloadKeepAlive, "testuser").Return("testuser", nil)

		Expect(showActivity(user, activity{Name: "Navidrome"})).To(Succeed())
		host.SchedulerMock.AssertCalled(GinkgoT(), "ScheduleOneTime", notReadyDelay, payloadKeepAlive, "testuser")
	})

	It("starts a new session when Discord turns down the old one", func() {
		host.CacheMock.On("GetString", sessionKey("testuser")).Return("gone", true, nil)
		host.CacheMock.On("SetString", sessionKey("testuser"), "fresh", sessionCacheTTL).Return(nil)
		host.SchedulerMock.On("ScheduleOneTime", keepAliveDelay, payloadKeepAlive, "testuser").Return("testuser", nil)
		var bodies []string
		host.HTTPMock.On("Send", headlessSessionReq).Run(func(args mock.Arguments) {
			bodies = append(bodies, string(args.Get(0).(host.HTTPRequest).Body))
		}).Return(&host.HTTPResponse{StatusCode: 404, Body: []byte(`{"code":10000}`)}, nil).Once()
		answerSession(200, `{"token":"fresh"}`)

		Expect(showActivity(user, activity{Name: "Navidrome"})).To(Succeed())
		Expect(bodies[0]).To(ContainSubstring(`"token":"gone"`))
		host.CacheMock.AssertCalled(GinkgoT(), "SetString", sessionKey("testuser"), "fresh", sessionCacheTTL)
	})

	It("reports Discord refusing the activity", func() {
		host.CacheMock.On("GetString", sessionKey("testuser")).Return("", false, nil)
		answerSession(400, `{"message":"Invalid Form Body"}`)

		err := showActivity(user, activity{Name: "Navidrome"})
		Expect(err).To(MatchError(ContainSubstring("HTTP 400")))
	})

	Describe("withinLimits", func() {
		It("cuts long text, drops long URLs and falls back to the Navidrome logo", func() {
			long := strings.Repeat("a", 300)
			act := withinLimits(activity{Name: long, Details: long, State: long, DetailsURL: "https://x/" + long,
				Assets: activityAssets{LargeText: long, LargeURL: "https://x/" + long}})

			for _, text := range []string{act.Name, act.Details, act.State, act.Assets.LargeText} {
				Expect([]rune(text)).To(HaveLen(maxTextLength))
			}
			Expect(act.DetailsURL).To(BeEmpty())
			Expect(act.Assets.LargeURL).To(BeEmpty())
			Expect(act.Assets.LargeImage).To(Equal(navidromeLogoURL))
		})

		It("keeps the track's artwork", func() {
			act := withinLimits(activity{Assets: activityAssets{LargeImage: "https://example.com/art.jpg"}})
			Expect(act.Assets.LargeImage).To(Equal("https://example.com/art.jpg"))
		})
	})

	Describe("truncateText", func() {
		It("returns short strings unchanged", func() {
			Expect(truncateText("hello")).To(Equal("hello"))
		})

		It("returns exactly 128-char strings unchanged", func() {
			s := strings.Repeat("a", 128)
			Expect(truncateText(s)).To(Equal(s))
		})

		It("handles multi-byte characters correctly", func() {
			runes := []rune(truncateText(strings.Repeat("あ", 130)))
			Expect(runes).To(HaveLen(128))
			Expect(string(runes[127])).To(Equal("…"))
		})
	})

	Describe("truncateURL", func() {
		It("returns exactly 256-char URLs unchanged", func() {
			u := "https://example.com/" + strings.Repeat("a", 236)
			Expect(truncateURL(u)).To(Equal(u))
		})

		It("returns empty string for URLs over 256 chars", func() {
			Expect(truncateURL("https://example.com/" + strings.Repeat("a", 237))).To(Equal(""))
		})
	})
})
