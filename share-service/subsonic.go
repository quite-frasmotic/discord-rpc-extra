package main

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// subsonicClient calls Navidrome's Subsonic API with salted-MD5 token authentication, so the
// password itself is never sent. Adapted from navilinks (internal/subsonic).
type subsonicClient struct {
	BaseURL  string // internal URL, e.g. http://navidrome:4533
	User     string
	Password string
	Timeout  time.Duration
	HTTP     *http.Client
}

func (c *subsonicClient) query(params url.Values) url.Values {
	salt := make([]byte, 8)
	rand.Read(salt)
	s := hex.EncodeToString(salt)
	token := md5.Sum([]byte(c.Password + s))

	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	q.Set("u", c.User)
	q.Set("t", hex.EncodeToString(token[:]))
	q.Set("s", s)
	q.Set("v", "1.16.1")
	q.Set("c", "discord-rpc-sharing")
	q.Set("f", "json")
	return q
}

// open requests an API method and returns the raw response; the caller closes its body.
// rangeHeader, if set, is sent as the Range header.
func (c *subsonicClient) open(ctx context.Context, method string, params url.Values, rangeHeader string) (*http.Response, error) {
	u := fmt.Sprintf("%s/rest/%s?%s", c.BaseURL, method, c.query(params).Encode())
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid Navidrome URL", method)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		// Drop the URL from the error: it carries the authentication token, and errors are logged.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	return res, nil
}

// call runs an API method and decodes the "subsonic-response" object into out (may be nil).
func (c *subsonicClient) call(ctx context.Context, method string, params url.Values, out any) error {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := c.open(ctx, method, params, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s: HTTP %d", method, res.StatusCode)
	}

	var envelope struct {
		Response json.RawMessage `json:"subsonic-response"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	var status struct {
		Status string `json:"status"`
		Error  struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if envelope.Response == nil || json.Unmarshal(envelope.Response, &status) != nil || status.Status != "ok" {
		msg := status.Error.Message
		if msg == "" {
			msg = "unknown error"
		}
		return fmt.Errorf("%s: %s", method, msg)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(envelope.Response, out)
}
