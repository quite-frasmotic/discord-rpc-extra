package main

// Each signed-in user's activity, shown through a Discord headless session (discord.go). A session
// ends after 20 minutes, so it is posted again every keepAliveDelay while a track plays, each post
// handing back the session token for the next. An activity comes from Navidrome (presenceapi.go)
// or from Last.fm, and Navidrome's comes first.

import (
	"context"
	"log"
	"sync"
	"time"
)

const (
	keepAliveDelay = 15 * time.Minute // between posts of a session, which lasts 20 minutes
	notReadyDelay  = 5 * time.Second  // before trying again when Discord answers 202
	discordTimeout = 15 * time.Second
)

// Where an activity comes from
const (
	fromNavidrome = "navidrome"
	fromLastFM    = "lastfm"
)

// presenceState holds every user's activity.
type presenceState struct {
	mu    sync.Mutex
	users map[string]*userPresence
}

// userPresence is one user's activity and session. Its lock is held while Discord is asked, so
// that a user's changes reach Discord in order.
type userPresence struct {
	mu       sync.Mutex
	activity *activity
	source   string
	session  string
	timer    *time.Timer
}

func (p *presenceState) user(name string) *userPresence {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.users == nil {
		p.users = map[string]*userPresence{}
	}
	u := p.users[name]
	if u == nil {
		u = &userPresence{}
		p.users[name] = u
	}
	return u
}

// showActivity shows an activity for the user, and keeps it up until clearActivity. Navidrome's
// activity is not replaced by one from elsewhere.
func (s *Server) showActivity(user string, act activity, source string) error {
	u := s.presence.user(user)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.activity != nil && u.source == fromNavidrome && source != fromNavidrome {
		return nil
	}
	act = withinLimits(act)
	u.activity, u.source = &act, source
	return s.postActivity(user, u)
}

// clearActivity takes the user's activity down, if it comes from source.
func (s *Server) clearActivity(user, source string) error {
	u := s.presence.user(user)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.activity == nil || u.source != source {
		return nil
	}
	return s.endSession(user, u)
}

// activitySource tells where the user's activity comes from, or "" when there is none.
func (s *Server) activitySource(user string) string {
	u := s.presence.user(user)
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.activity == nil {
		return ""
	}
	return u.source
}

// postActivity posts the user's activity to their session, and plans the next post.
func (s *Server) postActivity(user string, u *userPresence) error {
	ctx, cancel := context.WithTimeout(context.Background(), discordTimeout)
	defer cancel()
	accessToken, err := s.accessToken(ctx, user)
	if err != nil {
		return err
	}
	session, err := s.postSession(ctx, accessToken, u.session, *u.activity)
	if err != nil {
		return err
	}
	if session == "" {
		log.Printf("discord is not ready for %s yet, trying again", user)
		s.planKeepAlive(user, u, s.notReadyDelay)
		return nil
	}
	u.session = session
	s.planKeepAlive(user, u, s.keepAliveDelay)
	return nil
}

func (s *Server) planKeepAlive(user string, u *userPresence, delay time.Duration) {
	if u.timer != nil {
		u.timer.Stop()
	}
	u.timer = time.AfterFunc(delay, func() { s.keepAlive(user) })
}

// keepAlive posts the user's activity again, unless it has been cleared or its track is over.
func (s *Server) keepAlive(user string) {
	u := s.presence.user(user)
	u.mu.Lock()
	defer u.mu.Unlock()
	var err error
	switch {
	case u.activity == nil:
	case u.activity.trackOver(s.now()):
		err = s.endSession(user, u)
	default:
		err = s.postActivity(user, u)
	}
	if err != nil {
		log.Printf("activity of %s: %v", user, err)
	}
}

// endSession forgets the user's activity and ends their session.
func (s *Server) endSession(user string, u *userPresence) error {
	if u.timer != nil {
		u.timer.Stop()
	}
	u.activity = nil
	session := u.session
	u.session = ""
	if session == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), discordTimeout)
	defer cancel()
	accessToken, err := s.accessToken(ctx, user)
	if err != nil {
		return err
	}
	return s.deleteSession(ctx, accessToken, session)
}
