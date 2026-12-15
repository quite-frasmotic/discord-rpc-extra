package main

// Display names: with DISPLAY_NAMES on, previews and notices call users by their Navidrome name
// rather than their username. Names come from Navidrome's own API, which lists every user only to
// an admin, so NAVIDROME_USER must be one; a user without a name keeps their username.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

const namesTTL = 10 * time.Minute

type displayNames struct {
	mu      sync.Mutex
	fetched time.Time
	names   map[string]string // username to name
}

// displayName is what to call user in previews and notices: their name if DISPLAY_NAMES is on
// and Navidrome has one, else their username.
func (s *Server) displayName(ctx context.Context, user string) string {
	if !s.cfg.DisplayNames {
		return user
	}
	if name := s.names.lookup(ctx, s.navidrome, user, s.now()); name != "" {
		return name
	}
	return user
}

// lookup finds user's name, fetching the names again when they are older than namesTTL. A failed
// fetch keeps the names known before, and is not retried until namesTTL has passed.
func (d *displayNames) lookup(ctx context.Context, nd *subsonicClient, user string, now time.Time) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now.Sub(d.fetched) >= namesTTL {
		d.fetched = now
		if names, err := nd.userNames(ctx); err != nil {
			log.Printf("[names] %v", err)
		} else {
			d.names = names
		}
	}
	return d.names[user]
}

// userNames logs in to Navidrome's own API and maps each user's username to their name.
func (c *subsonicClient) userNames(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	token, err := c.login(ctx)
	if err != nil {
		return nil, err
	}
	var users []struct {
		UserName string `json:"userName"`
		Name     string `json:"name"`
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", c.BaseURL+"/api/user", nil)
	req.Header.Set("X-ND-Authorization", "Bearer "+token)
	if err := c.doJSON(req, &users); err != nil {
		return nil, fmt.Errorf("listing users (is NAVIDROME_USER an admin?): %w", err)
	}
	names := make(map[string]string, len(users))
	for _, u := range users {
		names[u.UserName] = u.Name
	}
	return names, nil
}

// login gets a token for Navidrome's own API.
func (c *subsonicClient) login(ctx context.Context) (string, error) {
	body, _ := json.Marshal(map[string]string{"username": c.User, "password": c.Password})
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("login: invalid Navidrome URL")
	}
	req.Header.Set("Content-Type", "application/json")
	var answer struct {
		Token string `json:"token"`
	}
	if err := c.doJSON(req, &answer); err != nil {
		return "", fmt.Errorf("login: %w", err)
	}
	return answer.Token, nil
}

// doJSON sends req and decodes a successful answer into out.
func (c *subsonicClient) doJSON(req *http.Request, out any) error {
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
