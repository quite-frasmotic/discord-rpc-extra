// Discord Rich Presence Plugin - Discord sign-in
//
// Each user signs in once at the share service's /discord/signin page, which gives them a refresh
// token to paste into the plugin's settings. Access tokens last a week, and Discord replaces the
// refresh token each time one is renewed, so the latest tokens live in the KV store, keyed by
// username. They are stored with a hash of the pasted sign-in, so that signing in again takes over.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
)

const (
	discordAPI = "https://discord.com/api/v10"

	// tokenRenewMargin is how long before it expires an access token is renewed, in seconds.
	tokenRenewMargin int64 = 24 * 60 * 60
)

var errSignInAgain = errors.New(
	"the Discord sign-in no longer works: sign in again at the share service")

// discordApp is the Discord application activities are shown through.
type discordApp struct {
	clientID     string
	clientSecret string
}

// discordUser is a Navidrome user who has signed in to Discord.
type discordUser struct {
	app    discordApp
	name   string
	signIn string // the refresh token pasted into the settings
}

type discordTokens struct {
	SignInHash   string `json:"signInHash"`
	RefreshToken string `json:"refreshToken"`
	AccessToken  string `json:"accessToken"`
	ExpiresAt    int64  `json:"expiresAt"` // Unix seconds
}

// accessToken returns a working access token for the user, renewing it when it is due.
func (u discordUser) accessToken() (string, error) {
	tokens := u.storedTokens()
	if tokens.ExpiresAt-tokenRenewMargin > time.Now().Unix() {
		return tokens.AccessToken, nil
	}
	renewed, err := u.app.renewTokens(tokens.RefreshToken)
	if err != nil {
		return "", err
	}
	renewed.SignInHash = hashKey(u.signIn)
	if err := saveTokens(u.name, renewed); err != nil {
		return "", fmt.Errorf("failed to store Discord tokens: %w", err)
	}
	return renewed.AccessToken, nil
}

// storedTokens returns the user's latest tokens, or the pasted sign-in when there are none for it.
func (u discordUser) storedTokens() discordTokens {
	signInHash := hashKey(u.signIn)
	raw, exists, err := host.KVStoreGet(tokensKey(u.name))
	var tokens discordTokens
	if err == nil && exists && json.Unmarshal(raw, &tokens) == nil && tokens.SignInHash == signInHash {
		return tokens
	}
	return discordTokens{SignInHash: signInHash, RefreshToken: u.signIn}
}

func saveTokens(username string, tokens discordTokens) error {
	raw, err := json.Marshal(tokens)
	if err != nil {
		return err
	}
	return host.KVStoreSet(tokensKey(username), raw)
}

func tokensKey(username string) string { return "discord.tokens." + username }

// renewTokens swaps a refresh token for a new access token and refresh token.
func (a discordApp) renewTokens(refreshToken string) (discordTokens, error) {
	form := url.Values{
		"client_id":     {a.clientID},
		"client_secret": {a.clientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	}
	resp, err := host.HTTPSend(host.HTTPRequest{
		Method:  "POST",
		URL:     discordAPI + "/oauth2/token",
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
		Body:    []byte(form.Encode()),
	})
	if err != nil {
		return discordTokens{}, fmt.Errorf("failed to renew Discord sign-in: %w", err)
	}
	if resp.StatusCode == 400 || resp.StatusCode == 401 {
		return discordTokens{}, errSignInAgain
	}
	if resp.StatusCode != 200 {
		return discordTokens{}, fmt.Errorf("failed to renew Discord sign-in: HTTP %d", resp.StatusCode)
	}
	return parseTokens(resp.Body)
}

func parseTokens(body []byte) (discordTokens, error) {
	var answer struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.AccessToken == "" {
		return discordTokens{}, fmt.Errorf("no access token in Discord's answer")
	}
	return discordTokens{
		RefreshToken: answer.RefreshToken,
		AccessToken:  answer.AccessToken,
		ExpiresAt:    time.Now().Unix() + answer.ExpiresIn,
	}, nil
}
