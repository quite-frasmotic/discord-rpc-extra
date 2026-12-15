package main

// The HTTP API, for Apple Shortcuts. It is off unless API_KEY is set, and every request needs
// "Authorization: Bearer <API_KEY>" or "X-API-Key: <API_KEY>".
//
//	GET or POST /api/listen?user=<Navidrome username>
//
// answers with a listen along link for that user, and
//
//	GET or POST /api/song?user=<Navidrome username>
//
// with a link to the song page of what they are playing. Both are valid for 24 hours like the ones
// in Discord. The user can also come as JSON ({"user": "..."}), a form field or a plain-text body.

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	maxAPIBody = 8192
)

var errBodyTooLarge = errors.New("Body too large")

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if s.cfg.APIKey == "" {
		apiJSON(w, http.StatusNotFound, apiError("API disabled: set API_KEY"))
		return
	}
	if !s.authorized(r) {
		apiJSON(w, http.StatusUnauthorized, apiError("Unauthorized"))
		return
	}
	handlers := map[string]func(http.ResponseWriter, *http.Request){
		"/api/listen": s.handleListenLink,
		"/api/song":   s.handleSongLink,
	}
	handler := handlers[r.URL.EscapedPath()]
	if handler == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		apiJSON(w, http.StatusNotFound, apiError("Not found"))
		return
	}
	handler(w, r)
}

// authorized checks the API key in constant time.
func (s *Server) authorized(r *http.Request) bool {
	key := r.Header.Get("X-API-Key")
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		key = strings.TrimSpace(auth[len("Bearer "):])
	}
	return subtle.ConstantTimeCompare([]byte(key), []byte(s.cfg.APIKey)) == 1
}

// apiUser reads whose link to make, or answers with what is wrong.
func apiUser(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	user, err := apiParam(r, "user")
	if errors.Is(err, errBodyTooLarge) {
		apiJSON(w, http.StatusRequestEntityTooLarge, apiError(err.Error()))
		return "", false
	}
	if err != nil {
		apiJSON(w, http.StatusBadRequest, apiError(err.Error()))
		return "", false
	}
	user = strings.TrimSpace(user)
	if user == "" || len(user) > 128 || strings.ContainsFunc(user, unicode.IsControl) {
		apiJSON(w, http.StatusBadRequest, apiError("Say whose "+what+" to make: ?user=<Navidrome username>"))
		return "", false
	}
	return user, true
}

// handleSongLink makes a signed link to the song page of what the user is playing now.
func (s *Server) handleSongLink(w http.ResponseWriter, r *http.Request) {
	user, ok := apiUser(w, r, "song link")
	if !ok {
		return
	}
	song, err := s.current(r.Context(), user)
	if err != nil {
		log.Printf("[api] %v", err)
		apiJSON(w, http.StatusBadGateway, apiError("Navidrome is not answering"))
		return
	}
	if song == nil {
		apiJSON(w, http.StatusNotFound, apiError(user+" is not playing anything"))
		return
	}
	expires := s.now().Add(linkTTL).Unix()
	link := s.selfURL(r) + "/id/" + s.songQuery(song.ID, user, expires)
	if s.cfg.EmbedMode == "video" {
		s.videos.start(song.ID, "API link") // the link's preview, ready by the time it is posted
		if s.cfg.NotifyPreviewReady {
			go s.announcePreview(user, link, song.songInfo)
		}
	}
	apiJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"url":     link,
		"expires": time.Unix(expires, 0).UTC().Format(time.RFC3339),
		"playing": map[string]string{"title": song.Title, "artist": song.Artist},
		"message": "🎵 " + song.Artist + " — " + song.Title + ": " + link,
	})
}

// handleListenLink makes a signed listen along link. Its message names the song playing now, if any.
func (s *Server) handleListenLink(w http.ResponseWriter, r *http.Request) {
	user, ok := apiUser(w, r, "listen along link")
	if !ok {
		return
	}

	expires := s.now().Add(linkTTL).Unix()
	exp := expiryParam(expires)
	link := s.selfURL(r) + "/listen/" + url.PathEscape(user) + "?exp=" + exp + "&sig=" + listenSignature(s.cfg.Secret, user, exp)
	res := map[string]any{
		"ok":      true,
		"url":     link,
		"expires": time.Unix(expires, 0).UTC().Format(time.RFC3339),
		"playing": nil,
		"message": "🎧 Listen along: " + link,
	}
	if song, err := s.current(r.Context(), user); err != nil {
		log.Printf("[api] %v", err) // the link works anyway
	} else if song != nil {
		res["playing"] = map[string]string{"title": song.Title, "artist": song.Artist}
		res["message"] = "🎧 Listen along to " + song.Artist + " — " + song.Title + ": " + link
	}
	apiJSON(w, http.StatusOK, res)
}

// apiParam reads a parameter from the query string, or else from a JSON, form or plain-text body.
// A bare value sent as a form (as curl -d does) counts as plain text.
func apiParam(r *http.Request, name string) (string, error) {
	if q := r.URL.Query(); q.Has(name) {
		return q.Get(name), nil
	}
	if r.Method != http.MethodPost {
		return "", nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxAPIBody+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxAPIBody {
		return "", errBodyTooLarge
	}
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	text := strings.TrimSpace(string(body))
	switch {
	case strings.Contains(contentType, "json") || strings.HasPrefix(text, "{"):
		var fields map[string]any
		if err := json.Unmarshal(body, &fields); err != nil {
			return "", errors.New("Invalid JSON")
		}
		if v, ok := fields[name]; ok && v != nil {
			return fmt.Sprint(v), nil
		}
		return "", nil
	case strings.Contains(contentType, "x-www-form-urlencoded") && strings.Contains(text, "="):
		form, _ := url.ParseQuery(text)
		return form.Get(name), nil
	default:
		return text, nil
	}
}

// selfURL is this service's public address: SERVICE_URL, or else the address the request came to.
func (s *Server) selfURL(r *http.Request) string {
	if s.cfg.ServiceURL != "" {
		return s.cfg.ServiceURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto == "https" || proto == "http" {
		scheme = proto
	}
	host := r.Host
	if forwarded, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Host"), ","); strings.TrimSpace(forwarded) != "" {
		host = strings.TrimSpace(forwarded)
	}
	return scheme + "://" + host
}

func apiError(message string) map[string]any {
	return map[string]any{"ok": false, "message": message}
}

func apiJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false) // keep the & in links readable
	enc.Encode(v)
}
