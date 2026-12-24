package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testServiceURL = "https://share.example.com"

// fakeDiscordToken answers the OAuth2 token endpoint, accepting only the code "good".
func fakeDiscordToken(t *testing.T) *httptest.Server {
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		valid := r.Form.Get("client_id") == "app" && r.Form.Get("client_secret") == "shh" &&
			r.Form.Get("grant_type") == "authorization_code" &&
			r.Form.Get("redirect_uri") == testServiceURL+signinCallbackPath
		if !valid || r.Form.Get("code") != "good" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Write([]byte(`{"access_token":"a","refresh_token":"refresh<&>","expires_in":604800}`))
	}))
	t.Cleanup(discord.Close)
	return discord
}

func signinServer(t *testing.T) *Server {
	srv := newServer(config{
		Secret: testSecret, ServiceURL: testServiceURL,
		Discord: discordApp{ClientID: "app", ClientSecret: "shh"},
	}, nil)
	srv.discordTokenURL = fakeDiscordToken(t).URL
	return srv
}

func TestSigninRedirectsToDiscord(t *testing.T) {
	srv := signinServer(t)
	w := get(srv, "GET", "/discord/signin", "")
	if w.Code != http.StatusFound {
		t.Fatalf("status %d", w.Code)
	}
	link, _ := url.Parse(w.Header().Get("Location"))
	q := link.Query()
	if link.Host != "discord.com" || q.Get("client_id") != "app" || q.Get("scope") != discordScope {
		t.Errorf("authorize link: %s", link)
	}
	if q.Get("redirect_uri") != testServiceURL+signinCallbackPath {
		t.Errorf("redirect_uri: %s", q.Get("redirect_uri"))
	}
	if !srv.validSigninState(q.Get("state")) {
		t.Errorf("state %q does not check out", q.Get("state"))
	}
}

func TestSigninCallbackShowsRefreshToken(t *testing.T) {
	srv := signinServer(t)
	w := get(srv, "GET", callbackTarget("good", srv.signinState()), "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `value="refresh&lt;&amp;&gt;"`) {
		t.Errorf("token not shown, escaped: %s", w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("token page may be cached")
	}
}

func TestSigninCallbackRefusals(t *testing.T) {
	srv := signinServer(t)
	expired := srv.signinState()
	srv.now = func() time.Time { return time.Now().Add(signinLifetime + time.Minute) }
	cases := map[string]struct {
		target string
		status int
	}{
		"discord refused": {signinCallbackPath + "?error=access_denied", http.StatusForbidden},
		"forged state":    {callbackTarget("good", "zzzzzz.0000000000000000"), http.StatusBadRequest},
		"expired state":   {callbackTarget("good", expired), http.StatusBadRequest},
		"bad code":        {callbackTarget("bad", srv.signinState()), http.StatusBadGateway},
	}
	for name, c := range cases {
		w := get(srv, "GET", c.target, "")
		if w.Code != c.status || strings.Contains(w.Body.String(), "refresh") {
			t.Errorf("%s: status %d, body %s", name, w.Code, w.Body)
		}
	}
}

func TestSigninOffWithoutDiscordApp(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	for _, target := range []string{"/discord/signin", callbackTarget("good", srv.signinState())} {
		if w := get(srv, "GET", target, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", target, w.Code)
		}
	}
}

func callbackTarget(code, state string) string {
	return signinCallbackPath + "?" + url.Values{"code": {code}, "state": {state}}.Encode()
}
