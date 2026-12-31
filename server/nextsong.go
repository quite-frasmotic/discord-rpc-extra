package main

// The host's next song, which the listen along page loads ahead so it can play it the moment the
// current one ends. Only the plugin can read the host's saved play queue, so it tells the service:
//
//	POST /listen/<user>/next?current=&next=&exp=&sig=   next follows current ("" for nothing)
//
// signed with "next:<user>:<current>:<next>:<exp>". While the host plays current, next can be
// streamed through their listen along link too.

import (
	"context"
	"crypto/hmac"
	"log"
	"net/http"
	"time"
)

type queuedSong struct{ current, next string }

func nextSignature(secret, user, current, next, exp string) string {
	return signature(secret, "next:"+user+":"+current+":"+next+":"+exp)
}

func (s *Server) handleNextNotice(w http.ResponseWriter, r *http.Request, user string) {
	if r.Method != http.MethodPost {
		text(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	q := r.URL.Query()
	current, next, exp := q.Get("current"), q.Get("next"), q.Get("exp")
	if !hmac.Equal([]byte(q.Get("sig")), []byte(nextSignature(s.cfg.Secret, user, current, next, exp))) || s.linkExpired(exp) {
		text(w, http.StatusForbidden, "Invalid notice")
		return
	}
	if !trackIDRE.MatchString(current) || (next != "" && !trackIDRE.MatchString(next)) {
		text(w, http.StatusBadRequest, "Invalid track")
		return
	}
	s.setQueued(user, queuedSong{current, next})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setQueued(user string, song queuedSong) {
	l := &s.listen
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.queued == nil {
		l.queued = map[string]queuedSong{}
	}
	if song.next == "" {
		delete(l.queued, user)
	} else {
		l.queued[user] = song
	}
}

// nextSong returns the song after playing in the user's queue, or "" when the plugin did not say.
func (s *Server) nextSong(user, playing string) string {
	s.listen.mu.Lock()
	defer s.listen.mu.Unlock()
	if q := s.listen.queued[user]; q.current == playing {
		return q.next
	}
	return ""
}

// nextInfo describes the user's next song, or nil.
func (s *Server) nextInfo(ctx context.Context, user, playing string) *songInfo {
	id := s.nextSong(user, playing)
	if id == "" {
		return nil
	}
	info, err := s.lookupSong(ctx, id)
	if err != nil {
		log.Printf("[listen %s] next: %v", user, err)
		return nil
	}
	return &info
}

// available reports whether a listen link may fetch the song: one the user played within maxAge
// (or is playing), or the one queued after it.
func (s *Server) available(ctx context.Context, user, id string, maxAge time.Duration) (seenSong, bool) {
	if song, ok := s.recent(ctx, user, id, maxAge); ok {
		return song, true
	}
	e, err := s.current(ctx, user)
	if err != nil || e == nil || id == "" || s.nextSong(user, e.ID) != id {
		return seenSong{}, false
	}
	info, err := s.lookupSong(ctx, id)
	if err != nil {
		log.Printf("[listen %s] next: %v", user, err)
		return seenSong{}, false
	}
	return seenSong{info.CoverArt, filename(info), s.now()}, true
}
