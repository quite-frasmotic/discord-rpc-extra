package main

import (
	"cmp"
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The service shows each user's activity through Discord's headless sessions, which need the
// user's consent through OAuth. /discord/signin asks for the user's Navidrome login, to know whose
// activity it is, then sends them to Discord to give it. /discord/callback swaps the code Discord
// sends back for tokens, and keeps them for that user (store.go).

const (
	discordAuthorizeURL = "https://discord.com/oauth2/authorize"
	discordTokenURL     = "https://discord.com/api/v10/oauth2/token"
	discordScope        = "sdk.social_layer_presence"
	signinPath          = "/discord/signin"
	signinCallbackPath  = "/discord/callback"
	signinStatePrefix   = "signin:"
	signinLifetime      = 10 * time.Minute
	settingsPath        = "/discord/settings"
	settingsPrefix      = "settings:"
	settingsLifetime    = time.Hour
	signinFailureDelay  = time.Second // slows down guessing passwords
)

// discordApp is the Discord application activities are shown through.
type discordApp struct {
	ClientID     string
	ClientSecret string
}

func (a discordApp) configured() bool { return a.ClientID != "" && a.ClientSecret != "" }

// handleSignin asks for the user's Navidrome login, then sends them to Discord.
func (s *Server) handleSignin(w http.ResponseWriter, r *http.Request) {
	switch {
	case !s.cfg.Discord.configured():
		text(w, http.StatusNotFound, "Not found")
	case r.Method == http.MethodPost:
		s.checkNavidromeLogin(w, r)
	default:
		s.serveSigninPage(w, http.StatusOK, signinNotice{
			Heading: "Show your music on Discord",
			Message: "Sign in with your Navidrome account first.",
			Form:    true,
		})
	}
}

func (s *Server) checkNavidromeLogin(w http.ResponseWriter, r *http.Request) {
	user := strings.TrimSpace(r.PostFormValue("username"))
	if user == "" || !s.navidromeLoginWorks(r.Context(), user, r.PostFormValue("password")) {
		time.Sleep(s.signinFailureDelay)
		s.serveSigninPage(w, http.StatusUnauthorized, signinNotice{
			Heading: "Show your music on Discord",
			Message: "That Navidrome username or password did not work.",
			Form:    true,
		})
		return
	}
	http.Redirect(w, r, s.discordAuthorizeLink(r, user), http.StatusSeeOther)
}

// navidromeLoginWorks asks Navidrome whether the username and password are right.
func (s *Server) navidromeLoginWorks(ctx context.Context, user, password string) bool {
	login := &subsonicClient{
		BaseURL: s.navidrome.BaseURL, User: user, Password: password, HTTP: s.navidrome.HTTP,
	}
	return login.call(ctx, "ping", url.Values{}, nil) == nil
}

func (s *Server) discordAuthorizeLink(r *http.Request, user string) string {
	return discordAuthorizeURL + "?" + url.Values{
		"client_id":     {s.cfg.Discord.ClientID},
		"response_type": {"code"},
		"redirect_uri":  {s.signinRedirectURI(r)},
		"scope":         {discordScope},
		"state":         {s.userToken(signinStatePrefix, user, signinLifetime)},
	}.Encode()
}

func (s *Server) signinRedirectURI(r *http.Request) string {
	return s.selfURL(r) + signinCallbackPath
}

// userToken vouches for a user who signed in to Navidrome, for lifetime: as the state that ties
// Discord's answer to the sign-in (signinStatePrefix), or for the settings form (settingsPrefix).
func (s *Server) userToken(prefix, user string, lifetime time.Duration) string {
	exp := expiryParam(s.now().Add(lifetime).Unix())
	return exp + "." + base64.RawURLEncoding.EncodeToString([]byte(user)) + "." +
		signature(s.cfg.Secret, prefix+exp+":"+user)
}

// tokenUser returns who a token from userToken is for, or "" when it does not check out.
func (s *Server) tokenUser(prefix, token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || s.linkExpired(parts[0]) {
		return ""
	}
	user, err := base64.RawURLEncoding.DecodeString(parts[1])
	want := signature(s.cfg.Secret, prefix+parts[0]+":"+string(user))
	if err != nil || !hmac.Equal([]byte(parts[2]), []byte(want)) {
		return ""
	}
	return string(user)
}

// handleSigninCallback keeps the tokens for the code Discord sent back.
func (s *Server) handleSigninCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Discord.configured() {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	q := r.URL.Query()
	user := s.tokenUser(signinStatePrefix, q.Get("state"))
	switch {
	case q.Get("error") != "":
		s.serveSigninPage(w, http.StatusForbidden, signinNotice{
			Heading: "Not signed in",
			Message: "Discord said: " + cmp.Or(q.Get("error_description"), q.Get("error")),
		})
	case user == "":
		s.serveSigninPage(w, http.StatusBadRequest, signinNotice{
			Heading: "Sign-in expired",
			Message: "This sign-in took too long, or was not started here. Start again.",
		})
	default:
		s.finishSignin(w, r, user, q.Get("code"))
	}
}

func (s *Server) finishSignin(w http.ResponseWriter, r *http.Request, user, code string) {
	tokens, err := s.exchangeSigninCode(r.Context(), code, s.signinRedirectURI(r))
	if err == nil {
		err = s.users.update(user, func(record *userRecord) { record.Discord = tokens })
	}
	if err != nil {
		log.Printf("discord sign-in for %s: %v", user, err)
		s.serveSigninPage(w, http.StatusBadGateway, signinNotice{
			Heading: "Not signed in",
			Message: "Discord did not finish the sign-in. Start again.",
		})
		return
	}
	s.serveSigninPage(w, http.StatusOK, signinNotice{
		Heading:  "Signed in to Discord",
		Message:  "What you play on Navidrome as " + user + " now shows on your Discord profile.",
		Settings: s.settingsFor(user),
	})
}

// exchangeSigninCode swaps an authorization code for tokens.
func (s *Server) exchangeSigninCode(
	ctx context.Context, code, redirectURI string,
) (discordTokens, error) {
	form := url.Values{
		"client_id":     {s.cfg.Discord.ClientID},
		"client_secret": {s.cfg.Discord.ClientSecret},
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
	}
	body, err := postForm(ctx, s.discordTokenURL, form)
	if err != nil {
		return discordTokens{}, err
	}
	return parseTokens(body, s.now())
}

// discordTokens are a user's OAuth tokens. Access tokens last a week; Discord replaces the refresh
// token each time one is renewed.
type discordTokens struct {
	RefreshToken string `json:"refreshToken"`
	AccessToken  string `json:"accessToken"`
	ExpiresAt    int64  `json:"expiresAt"` // Unix seconds
}

func parseTokens(body []byte, now time.Time) (discordTokens, error) {
	var answer struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.AccessToken == "" ||
		answer.RefreshToken == "" {
		return discordTokens{}, fmt.Errorf("no tokens in Discord's answer")
	}
	return discordTokens{
		RefreshToken: answer.RefreshToken,
		AccessToken:  answer.AccessToken,
		ExpiresAt:    now.Unix() + answer.ExpiresIn,
	}, nil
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
		return nil, &httpStatusError{status: res.StatusCode, body: string(answer)}
	}
	return answer, nil
}

// httpStatusError is an answer with an unexpected HTTP status.
type httpStatusError struct {
	status int
	body   string
}

func (e *httpStatusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.status, e.body) }
