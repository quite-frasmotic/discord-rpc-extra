package main

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/stretchr/testify/mock"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("accessToken", func() {
	user := discordUser{app: discordApp{clientID: "id", clientSecret: "secret"}, name: "alice", signIn: "pasted"}
	tokenReq := mock.MatchedBy(func(req host.HTTPRequest) bool { return strings.HasSuffix(req.URL, "/oauth2/token") })

	BeforeEach(func() {
		pdk.ResetMock()
		host.KVStoreMock.ExpectedCalls = nil
		host.KVStoreMock.Calls = nil
		host.HTTPMock.ExpectedCalls = nil
		host.HTTPMock.Calls = nil
	})

	stored := func(tokens discordTokens) {
		raw, _ := json.Marshal(tokens)
		host.KVStoreMock.On("Get", tokensKey("alice")).Return(raw, true, nil)
	}
	renewalAnswers := func(status int, body string) *url.Values {
		var form url.Values
		host.HTTPMock.On("Send", tokenReq).Run(func(args mock.Arguments) {
			form, _ = url.ParseQuery(string(args.Get(0).(host.HTTPRequest).Body))
		}).Return(&host.HTTPResponse{StatusCode: int32(status), Body: []byte(body)}, nil)
		return &form
	}
	var savedTokens *discordTokens
	expectSave := func() {
		savedTokens = &discordTokens{}
		host.KVStoreMock.On("Set", tokensKey("alice"), mock.Anything).Run(func(args mock.Arguments) {
			_ = json.Unmarshal(args.Get(1).([]byte), savedTokens)
		}).Return(nil)
	}

	It("uses a stored access token that is not due renewal", func() {
		stored(discordTokens{SignInHash: hashKey("pasted"), AccessToken: "access", ExpiresAt: 1 << 40})
		Expect(user.accessToken()).To(Equal("access"))
		host.HTTPMock.AssertNotCalled(GinkgoT(), "Send", mock.Anything)
	})

	It("renews with the latest refresh token, and keeps the new one", func() {
		stored(discordTokens{SignInHash: hashKey("pasted"), RefreshToken: "latest", AccessToken: "old", ExpiresAt: 1})
		form := renewalAnswers(200, `{"access_token":"new","refresh_token":"next","expires_in":604800}`)
		expectSave()

		Expect(user.accessToken()).To(Equal("new"))
		Expect(form.Get("refresh_token")).To(Equal("latest"))
		Expect(form.Get("client_secret")).To(Equal("secret"))
		Expect(savedTokens.RefreshToken).To(Equal("next"))
		Expect(savedTokens.SignInHash).To(Equal(hashKey("pasted")))
	})

	It("starts from the pasted sign-in after signing in again", func() {
		stored(discordTokens{SignInHash: hashKey("earlier"), RefreshToken: "stale", AccessToken: "old", ExpiresAt: 1 << 40})
		form := renewalAnswers(200, `{"access_token":"new","refresh_token":"next","expires_in":604800}`)
		expectSave()

		Expect(user.accessToken()).To(Equal("new"))
		Expect(form.Get("refresh_token")).To(Equal("pasted"))
	})

	It("asks to sign in again when Discord turns the refresh token down", func() {
		host.KVStoreMock.On("Get", tokensKey("alice")).Return([]byte(nil), false, nil)
		renewalAnswers(400, `{"error":"invalid_grant"}`)

		_, err := user.accessToken()
		Expect(err).To(MatchError(errSignInAgain))
	})
})
