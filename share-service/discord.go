package main

// Discord's API for the activities: each user's access token, renewed from the tokens the
// sign-in kept (signin.go), and their headless session.
//
// References:
//   - Presence and headless sessions (community): https://docs.discord.food/resources/presence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	discordAPIURL = "https://discord.com/api/v10"

	// tokenRenewMargin is how long before it expires an access token is renewed.
	tokenRenewMargin = 24 * time.Hour
)

var (
	errNotSignedIn = errors.New("not signed in to Discord")
	errSignInAgain = errors.New("the Discord sign-in no longer works: sign in again")
)

// accessToken returns a working access token for the user, renewing it when it is due.
func (s *Server) accessToken(ctx context.Context, user string) (string, error) {
	record, ok := s.users.get(user)
	if !ok {
		return "", errNotSignedIn
	}
	tokens := record.Discord
	if s.now().Add(tokenRenewMargin).Unix() < tokens.ExpiresAt {
		return tokens.AccessToken, nil
	}
	renewed, err := s.renewTokens(ctx, tokens.RefreshToken)
	if err != nil {
		return "", err
	}
	err = s.users.update(user, func(record *userRecord) { record.Discord = renewed })
	if err != nil {
		return "", fmt.Errorf("failed to keep the renewed Discord sign-in: %w", err)
	}
	return renewed.AccessToken, nil
}

func (s *Server) renewTokens(ctx context.Context, refreshToken string) (discordTokens, error) {
	body, err := postForm(ctx, s.discordTokenURL, url.Values{
		"client_id":     {s.cfg.Discord.ClientID},
		"client_secret": {s.cfg.Discord.ClientSecret},
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
	})
	var status *httpStatusError
	if errors.As(err, &status) && (status.status == 400 || status.status == 401) {
		return discordTokens{}, errSignInAgain
	}
	if err != nil {
		return discordTokens{}, fmt.Errorf("failed to renew the Discord sign-in: %w", err)
	}
	return parseTokens(body, s.now())
}

// postSession posts the activity to the session, or starts a new one when Discord turns that
// session down. It returns the session's new token, or "" when Discord is not ready yet.
func (s *Server) postSession(
	ctx context.Context, accessToken, session string, act activity,
) (string, error) {
	request := map[string]any{"activities": []activity{act}}
	if session != "" {
		request["token"] = session
	}
	status, body, err := s.discordPost(ctx, accessToken, "/users/@me/headless-sessions", request)
	if err == nil && status >= 400 && session != "" {
		delete(request, "token")
		status, body, err = s.discordPost(ctx, accessToken, "/users/@me/headless-sessions", request)
	}
	switch {
	case err != nil:
		return "", fmt.Errorf("failed to post activity: %w", err)
	case status == http.StatusAccepted:
		return "", nil
	case status >= 300:
		return "", fmt.Errorf("failed to post activity: HTTP %d: %s", status, body)
	}
	return parseSessionToken(body)
}

// parseSessionToken reads the session's token from Discord's answer: it changes with every post.
func parseSessionToken(body []byte) (string, error) {
	var answer struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Token == "" {
		return "", fmt.Errorf("no session token in Discord's answer")
	}
	return answer.Token, nil
}

// deleteSession ends the session, which takes its activity off the user's profile.
func (s *Server) deleteSession(ctx context.Context, accessToken, session string) error {
	request := map[string]string{"token": session}
	status, _, err := s.discordPost(ctx, accessToken, "/users/@me/headless-sessions/delete", request)
	if err != nil {
		return fmt.Errorf("failed to clear activity: %w", err)
	}
	if status >= 300 {
		return fmt.Errorf("failed to clear activity: HTTP %d", status)
	}
	return nil
}

func (s *Server) discordPost(
	ctx context.Context, accessToken, path string, payload any,
) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.discordAPIURL+path,
		bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	return res.StatusCode, body, err
}
