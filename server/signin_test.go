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
		if r.Form.Get("grant_type") == "refresh_token" {
			renewToken(w, r)
			return
		}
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

// renewToken renews the refresh token "old", and refuses any other.
func renewToken(w http.ResponseWriter, r *http.Request) {
	if r.Form.Get("refresh_token") != "old" || r.Form.Get("client_secret") != "shh" {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"invalid_grant"}`))
		return
	}
	w.Write([]byte(`{"access_token":"renewed","refresh_token":"new","expires_in":604800}`))
}

func signinServer(t *testing.T) *Server {
	srv, _ := setup(t, &fakeNavidrome{})
	srv.cfg.ServiceURL = testServiceURL
	srv.cfg.Discord = discordApp{ClientID: "app", ClientSecret: "shh"}
	srv.discordTokenURL = fakeDiscordToken(t).URL
	srv.signinFailureDelay = 0
	return srv
}

func postLogin(srv *Server, user, password string) *httptest.ResponseRecorder {
	form := url.Values{"username": {user}, "password": {password}}
	req := httptest.NewRequest("POST", signinPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)
	return w
}

func TestSigninAsksForNavidromeLogin(t *testing.T) {
	w := get(signinServer(t), "GET", signinPath, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `name="password"`) {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
}

func TestSigninRefusesWrongNavidromeLogin(t *testing.T) {
	w := postLogin(signinServer(t), "svc", "wrong")
	if w.Code != http.StatusUnauthorized || w.Header().Get("Location") != "" {
		t.Errorf("status %d, location %q", w.Code, w.Header().Get("Location"))
	}
}

func TestSigninRedirectsToDiscord(t *testing.T) {
	srv := signinServer(t)
	w := postLogin(srv, "svc", "pw")
	if w.Code != http.StatusSeeOther {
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
	if user := srv.tokenUser(signinStatePrefix, q.Get("state")); user != "svc" {
		t.Errorf("state %q is for %q", q.Get("state"), user)
	}
}

func TestSigninCallbackKeepsTokens(t *testing.T) {
	srv := signinServer(t)
	w := get(srv, "GET", callbackTarget("good", srv.userToken(signinStatePrefix, "alice", signinLifetime)), "")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	record, ok := srv.users.get("alice")
	if !ok || record.Discord.RefreshToken != "refresh<&>" || record.Discord.AccessToken != "a" {
		t.Errorf("tokens not kept: %+v", record)
	}
	if strings.Contains(w.Body.String(), "refresh") {
		t.Errorf("token shown: %s", w.Body)
	}
}

func TestSigninCallbackRefusals(t *testing.T) {
	srv := signinServer(t)
	expired := srv.userToken(signinStatePrefix, "alice", signinLifetime)
	forged := strings.Replace(srv.userToken(signinStatePrefix, "alice", signinLifetime), "YWxpY2U", "Ym9i", 1)
	srv.now = func() time.Time { return time.Now().Add(signinLifetime + time.Minute) }
	cases := map[string]struct {
		target string
		status int
	}{
		"discord refused": {signinCallbackPath + "?error=access_denied", http.StatusForbidden},
		"forged state":    {callbackTarget("good", "zzzzzz.YQ.0000000000000000"), http.StatusBadRequest},
		"other user":      {callbackTarget("good", forged), http.StatusBadRequest},
		"expired state":   {callbackTarget("good", expired), http.StatusBadRequest},
		"bad code":        {callbackTarget("bad", srv.userToken(signinStatePrefix, "alice", signinLifetime)), http.StatusBadGateway},
	}
	for name, c := range cases {
		if w := get(srv, "GET", c.target, ""); w.Code != c.status {
			t.Errorf("%s: status %d, body %s", name, w.Code, w.Body)
		}
	}
	if names := srv.users.names(); len(names) != 0 {
		t.Errorf("kept sign-ins for %v", names)
	}
}

func TestSigninOffWithoutDiscordApp(t *testing.T) {
	srv, _ := setup(t, &fakeNavidrome{})
	for _, target := range []string{signinPath, callbackTarget("good", srv.userToken(signinStatePrefix, "a", signinLifetime))} {
		if w := get(srv, "GET", target, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", target, w.Code)
		}
	}
}

func callbackTarget(code, state string) string {
	return signinCallbackPath + "?" + url.Values{"code": {code}, "state": {state}}.Encode()
}
