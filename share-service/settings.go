package main

// After signing in, a user may give their Last.fm username, to show what they play elsewhere too.
// The form carries a token from userToken, so only the user who signed in can change it.

import (
	"log"
	"net/http"
	"strings"
)

const maxLastfmName = 64

// userSettings fill in the settings form, when there are settings to give.
type userSettings struct {
	Token  string
	LastFM string
}

func (s *Server) settingsFor(user string) *userSettings {
	if s.cfg.LastFM.APIKey == "" {
		return nil
	}
	record, _ := s.users.get(user)
	return &userSettings{
		Token: s.userToken(settingsPrefix, user, settingsLifetime), LastFM: record.LastFM,
	}
}

// handleSettings saves the settings form.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	user := s.tokenUser(settingsPrefix, r.PostFormValue("token"))
	lastfm := strings.TrimSpace(r.PostFormValue("lastfm"))
	if _, signedIn := s.users.get(user); r.Method != http.MethodPost || !signedIn ||
		s.cfg.LastFM.APIKey == "" || len(lastfm) > maxLastfmName {
		s.serveSigninPage(w, http.StatusBadRequest, signinNotice{
			Heading: "Not saved",
			Message: "This form took too long. Sign in again to change your settings.",
		})
		return
	}
	if err := s.users.update(user, func(r *userRecord) { r.LastFM = lastfm }); err != nil {
		log.Printf("settings of %s: %v", user, err)
		text(w, http.StatusInternalServerError, "Could not save the settings")
		return
	}
	s.serveSigninPage(w, http.StatusOK, signinNotice{
		Heading: "Saved", Message: savedMessage(lastfm), Settings: s.settingsFor(user),
	})
}

func savedMessage(lastfm string) string {
	if lastfm == "" {
		return "Only what you play on Navidrome shows on Discord."
	}
	return "What you play elsewhere now shows on Discord too, from Last.fm user " + lastfm + "."
}
