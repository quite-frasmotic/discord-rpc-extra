package main

import (
	"cmp"
	"context"
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The plugin shows each user's activity through Discord's headless sessions, which need the user's
// consent through OAuth. /discord/signin sends the user to Discord to give it, and
// /discord/callback swaps the code Discord sends back for a refresh token and shows it, for the
// user to paste into the plugin's settings. The plugin keeps it fresh from then on.

const (
	discordAuthorizeURL = "https://discord.com/oauth2/authorize"
	discordTokenURL     = "https://discord.com/api/v10/oauth2/token"
	discordScope        = "sdk.social_layer_presence"
	signinCallbackPath  = "/discord/callback"
	signinStatePrefix   = "signin:"
	signinLifetime      = 10 * time.Minute
)

// discordApp is the Discord application the plugin shows activities through.
type discordApp struct {
	ClientID     string
	ClientSecret string
}

func (a discordApp) configured() bool { return a.ClientID != "" && a.ClientSecret != "" }

// handleSignin sends the user to Discord to allow the application to set their activity.
func (s *Server) handleSignin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Discord.configured() {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	http.Redirect(w, r, s.discordAuthorizeLink(r), http.StatusFound)
}

func (s *Server) discordAuthorizeLink(r *http.Request) string {
	return discordAuthorizeURL + "?" + url.Values{
		"client_id":     {s.cfg.Discord.ClientID},
		"response_type": {"code"},
		"redirect_uri":  {s.signinRedirectURI(r)},
		"scope":         {discordScope},
		"state":         {s.signinState()},
	}.Encode()
}

func (s *Server) signinRedirectURI(r *http.Request) string {
	return s.selfURL(r) + signinCallbackPath
}

// signinState ties Discord's answer to a sign-in this service started, for signinLifetime.
func (s *Server) signinState() string {
	exp := expiryParam(s.now().Add(signinLifetime).Unix())
	return exp + "." + signature(s.cfg.Secret, signinStatePrefix+exp)
}

func (s *Server) validSigninState(state string) bool {
	exp, sig, _ := strings.Cut(state, ".")
	want := signature(s.cfg.Secret, signinStatePrefix+exp)
	return !s.linkExpired(exp) && hmac.Equal([]byte(sig), []byte(want))
}

// handleSigninCallback shows the refresh token for the code Discord sent back.
func (s *Server) handleSigninCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Discord.configured() {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	q := r.URL.Query()
	switch {
	case q.Get("error") != "":
		s.serveSigninPage(w, http.StatusForbidden, signinNotice{
			Heading: "Not signed in",
			Message: "Discord said: " + cmp.Or(q.Get("error_description"), q.Get("error")),
		})
	case !s.validSigninState(q.Get("state")):
		s.serveSigninPage(w, http.StatusBadRequest, signinNotice{
			Heading: "Sign-in expired",
			Message: "This sign-in took too long, or was not started here. Start again.",
		})
	default:
		s.finishSignin(w, r, q.Get("code"))
	}
}

func (s *Server) finishSignin(w http.ResponseWriter, r *http.Request, code string) {
	token, err := s.exchangeSigninCode(r.Context(), code, s.signinRedirectURI(r))
	if err != nil {
		log.Printf("discord sign-in: %v", err)
		s.serveSigninPage(w, http.StatusBadGateway, signinNotice{
			Heading: "Not signed in",
			Message: "Discord did not finish the sign-in. Start again.",
		})
		return
	}
	s.serveSigninPage(w, http.StatusOK, signinNotice{
		Heading: "Signed in to Discord",
		Message: "Paste this into the Discord sign-in field next to your Navidrome username, " +
			"in the Discord RPC Extra plugin's settings. Anyone with it can set your Discord " +
			"activity, so keep it private.",
		Token: token,
	})
}

// exchangeSigninCode swaps an authorization code for a refresh token.
func (s *Server) exchangeSigninCode(ctx context.Context, code, redirectURI string) (string, error) {
	form := url.Values{
		"client_id":     {s.cfg.Discord.ClientID},
		"client_secret": {s.cfg.Discord.ClientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
	}
	body, err := postForm(ctx, s.discordTokenURL, form)
	if err != nil {
		return "", err
	}
	var tokens struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tokens); err != nil || tokens.RefreshToken == "" {
		return "", fmt.Errorf("no refresh token in Discord's answer")
	}
	return tokens.RefreshToken, nil
}

func postForm(ctx context.Context, target string, form url.Values) ([]byte, error) {
	body := strings.NewReader(form.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request: HTTP %d: %s", res.StatusCode, answer)
	}
	return answer, nil
}
