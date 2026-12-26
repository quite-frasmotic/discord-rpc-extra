package main

// The plugin reports each user's playback here: POST /presence/<user>, its body signed with the
// shared secret (presenceSignature), which the plugin computes the same. Playing shows the track,
// and anything else takes Navidrome's activity down.

import (
	"cmp"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	presencePath       = "/presence/"
	presenceTimeHeader = "X-Presence-Time"
	presenceSigHeader  = "X-Presence-Signature"
	presenceMaxSkew    = 5 * time.Minute
	presenceMaxBody    = 64 << 10
	defaultActivity    = "Navidrome"
)

// playbackReport is what the plugin reports of a user's playback.
type playbackReport struct {
	State        string        `json:"state"` // playing, paused, stopped or expired
	PositionMs   int64         `json:"positionMs"`
	PlaybackRate float64       `json:"playbackRate"`
	Timestamp    int64         `json:"timestamp"` // Unix seconds the position was at
	ActivityName string        `json:"activityName"`
	Track        reportedTrack `json:"track"`
}

type reportedTrack struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"` // seconds
}

// presenceSignature signs a report of user's playback, sent at time (Unix seconds).
func presenceSignature(secret, user, time string, body []byte) string {
	return signature(secret, "presence:"+user+":"+time+":"+string(body))
}

func (s *Server) handlePresence(w http.ResponseWriter, r *http.Request, rest string) {
	user, err := url.PathUnescape(rest)
	if err != nil || !s.cfg.Discord.configured() || r.Method != http.MethodPost {
		text(w, http.StatusNotFound, "Not found")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, presenceMaxBody))
	var report playbackReport
	switch {
	case err != nil || !s.presenceSigned(r, user, body):
		text(w, http.StatusForbidden, "Invalid signature")
	case json.Unmarshal(body, &report) != nil:
		text(w, http.StatusBadRequest, "Invalid report")
	default:
		s.applyReport(w, user, report)
	}
}

func (s *Server) presenceSigned(r *http.Request, user string, body []byte) bool {
	sent := r.Header.Get(presenceTimeHeader)
	at, err := strconv.ParseInt(sent, 10, 64)
	if err != nil || s.now().Sub(time.Unix(at, 0)).Abs() > presenceMaxSkew {
		return false
	}
	want := presenceSignature(s.cfg.Secret, user, sent, body)
	return hmac.Equal([]byte(r.Header.Get(presenceSigHeader)), []byte(want))
}

func (s *Server) applyReport(w http.ResponseWriter, user string, report playbackReport) {
	if _, ok := s.users.get(user); !ok {
		text(w, http.StatusAccepted, "Not signed in to Discord")
		return
	}
	var err error
	if report.State == "playing" {
		s.lastfm.noteNavidromePlay(user, report.Track, s.now())
		err = s.showActivity(user, s.navidromeActivity(user, report), fromNavidrome)
	} else {
		err = s.clearActivity(user, fromNavidrome)
	}
	switch {
	case errors.Is(err, errSignInAgain):
		log.Printf("activity of %s: %v", user, err)
		text(w, http.StatusConflict, err.Error())
	case err != nil:
		log.Printf("activity of %s: %v", user, err)
		text(w, http.StatusBadGateway, "Discord did not take the activity")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// navidromeActivity describes the track the user plays on Navidrome.
func (s *Server) navidromeActivity(user string, report playbackReport) activity {
	act := s.songActivity(user, report.Track)
	act.Name = cmp.Or(report.ActivityName, defaultActivity)
	act.Timestamps = report.timestamps()
	if s.cfg.Presence.ListenButton {
		act.Buttons = addButton(act.Buttons, listenButtonLabel,
			s.listenLink(user, s.now().Add(linkTTL).Unix()))
	}
	return act
}

// timestamps place the track in wall-clock time, at the playback rate.
func (r playbackReport) timestamps() activityTimestamps {
	rate := r.PlaybackRate
	if rate <= 0 {
		rate = 1
	}
	elapsed := int64(float64(r.PositionMs) / rate)
	duration := int64(r.Track.Duration * 1000 / rate)
	start := r.Timestamp*1000 - elapsed
	return activityTimestamps{Start: start, End: start + duration}
}
