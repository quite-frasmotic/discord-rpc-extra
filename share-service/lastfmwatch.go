package main

// Showing what users play elsewhere, from Last.fm. Last.fm cannot say when a user starts a track,
// so it is asked every lastfmCheckEvery (every lastfmIdleDelay after a while with nothing
// playing), and again just after a track's estimated end. Players scrobble a play with the time it
// started, so a track starts when the play scrobbled before it ends, or when its own scrobble says.
// The progress bar counts from there, or else from between the check that first saw the track and
// the one before.
//
// Navidrome's own activity comes first (presence.go), and the track Navidrome played is not shown
// again from Last.fm, where Navidrome may scrobble it.

import (
	"cmp"
	"context"
	"log"
	"strings"
	"sync"
	"time"
)

const (
	lastfmCheckEvery           = 10 * time.Second
	lastfmCheckDelay     int64 = 10 * 1000 // ms, as lastfmCheckEvery
	lastfmIdleDelay      int64 = 30 * 1000
	lastfmIdleAfter      int64 = 10 * 60 * 1000
	lastfmEndDelay       int64 = 2 * 1000  // after a track's estimated end, when to look for the next
	lastfmScrobbleGrace  int64 = 30 * 1000 // how long before the last check a track may have started
	navidromeTrackLinger       = 5 * time.Minute
	defaultLastfmName          = "music on last.fm"
)

// lastfmSettings turn on Last.fm. They come from the environment (main.go).
type lastfmSettings struct {
	APIKey       string
	ActivityName string // a template with {track}, {artist} and {album}, or "" for the default
}

// lastfmWatch is what the checks know.
type lastfmWatch struct {
	mu        sync.Mutex
	states    map[string]lastfmState
	navidrome map[string]navidromePlay
	endChecks map[string]*time.Timer
	lookups   lookupCache
}

// navidromePlay is the track Navidrome last played for a user, which Last.fm may go on showing.
type navidromePlay struct {
	key   string
	until time.Time
}

// lastfmState is what the checks know of a user's Last.fm play. Times are Unix milliseconds.
type lastfmState struct {
	TrackKey  string
	Start     int64
	End       int64
	Exact     bool  // Start was worked out from scrobbles
	SeenAfter int64 // the track started after this
	SeenAt    int64 // and by this, when it was first seen
	Showing   bool
	CheckedAt int64
	PlayingAt int64 // when something was last seen playing
}

// watchLastfm checks Last.fm for each user with a Last.fm username, until ctx ends.
func (s *Server) watchLastfm(ctx context.Context) {
	ticker := time.NewTicker(lastfmCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkLastfm(ctx)
		}
	}
}

// checkLastfm checks each user that is due a check.
func (s *Server) checkLastfm(ctx context.Context) {
	now := s.now().UnixMilli()
	for _, user := range s.users.names() {
		record, _ := s.users.get(user)
		if record.LastFM == "" || now < s.lastfm.state(user).nextCheck() {
			continue
		}
		if err := s.checkLastfmUser(ctx, user, record.LastFM); err != nil {
			log.Printf("last.fm check for %s: %v", user, err)
		}
	}
}

// checkLastfmUser shows what the user plays on Last.fm, unless Navidrome shows what they play.
func (s *Server) checkLastfmUser(ctx context.Context, user, lastfmUser string) error {
	source := s.activitySource(user)
	if source == fromNavidrome {
		return nil
	}
	st := s.lastfm.state(user)
	st.Showing = source == fromLastFM
	recent, err := s.recentTracks(ctx, lastfmUser)
	if err != nil {
		return err
	}
	next, playing := s.followLastfm(ctx, user, st, recent)
	next, err = s.displayLastfm(ctx, user, st, next, playing)
	s.lastfm.save(user, next)
	s.planEndCheck(user, lastfmUser, next)
	return err
}

// followLastfm updates the state with what the user plays now, and returns that track.
func (s *Server) followLastfm(
	ctx context.Context, user string, st lastfmState, recent []lastfmTrack,
) (lastfmState, lastfmTrack) {
	now := s.now().UnixMilli()
	playing, ok := nowPlaying(recent)
	if !ok || playing.key() == s.lastfm.navidromeTrack(user, s.now()) {
		return st.nothingPlaying(now), lastfmTrack{}
	}
	if playing.key() != st.TrackKey {
		st = st.newTrack(playing.key(), now)
	}
	if !st.Exact {
		st.Start, st.Exact = s.estimateStart(ctx, st, lastScrobble(recent))
	}
	st.End = 0
	if duration := s.trackDuration(ctx, playing); duration > 0 {
		st.End = st.Start + duration.Milliseconds()
	}
	st.CheckedAt, st.PlayingAt = now, now
	return st, playing
}

// estimateStart works out when the track started from the latest scrobble: the track's own, or
// the play before it, which ended as it started. Without either, it is halfway between the checks.
func (s *Server) estimateStart(
	ctx context.Context, st lastfmState, last lastfmTrack,
) (int64, bool) {
	if last.key() == st.TrackKey && st.couldStartAt(last.PlayedAt) {
		return last.PlayedAt, true
	}
	if last.PlayedAt > 0 {
		lastEnd := last.PlayedAt + s.trackDuration(ctx, last).Milliseconds()
		if lastEnd > last.PlayedAt && st.couldStartAt(lastEnd) {
			return lastEnd, true
		}
	}
	return (st.SeenAfter + st.SeenAt) / 2, false
}

// trackDuration returns how long the track is, from the library or else Last.fm, or 0.
func (s *Server) trackDuration(ctx context.Context, t lastfmTrack) time.Duration {
	if song, ok := s.findInLibrary(ctx, t); ok && song.Duration > 0 {
		return time.Duration(song.Duration * float64(time.Second))
	}
	return s.lastfmDuration(ctx, t)
}

// displayLastfm shows the track playing when it is new or has moved, and takes it down when it is
// over.
func (s *Server) displayLastfm(
	ctx context.Context, user string, prev, next lastfmState, playing lastfmTrack,
) (lastfmState, error) {
	wanted := next.TrackKey != "" && !next.over()
	switch {
	case wanted && (!prev.Showing || next.moved(prev)):
		err := s.showActivity(user, s.lastfmActivity(ctx, user, playing, next), fromLastFM)
		next.Showing = err == nil
		return next, err
	case !wanted && prev.Showing:
		next.Showing = false
		return next, s.clearActivity(user, fromLastFM)
	}
	return next, nil
}

// planEndCheck checks again just after the track's estimated end, when that is before the next
// regular check.
func (s *Server) planEndCheck(user, lastfmUser string, st lastfmState) {
	wait := st.End + lastfmEndDelay - st.CheckedAt
	if !st.Showing || st.End == 0 || wait <= 0 || wait > lastfmCheckDelay {
		return
	}
	s.lastfm.mu.Lock()
	defer s.lastfm.mu.Unlock()
	if s.lastfm.endChecks == nil {
		s.lastfm.endChecks = map[string]*time.Timer{}
	}
	if timer := s.lastfm.endChecks[user]; timer != nil {
		timer.Stop()
	}
	s.lastfm.endChecks[user] = time.AfterFunc(time.Duration(wait)*time.Millisecond, func() {
		if err := s.checkLastfmUser(context.Background(), user, lastfmUser); err != nil {
			log.Printf("last.fm check for %s: %v", user, err)
		}
	})
}

// ============================================================================
// The activity
// ============================================================================

// lastfmActivity describes the play, linking to the library's copy when there is one.
func (s *Server) lastfmActivity(
	ctx context.Context, user string, t lastfmTrack, st lastfmState,
) activity {
	act := activity{
		Application:       s.cfg.Discord.ClientID,
		Platform:          activityPlatform,
		Type:              activityTypeListening,
		Details:           t.Title,
		DetailsURL:        t.URL,
		State:             t.Artist,
		StateURL:          lastfmArtistURL(t.URL),
		StatusDisplayType: s.cfg.Presence.statusDisplayType(),
		Assets:            activityAssets{LargeImage: t.Image, LargeText: t.Album, LargeURL: t.URL},
	}
	if song, ok := s.findInLibrary(ctx, t); ok {
		act = s.songActivity(user, song.track())
	}
	act.Name = s.lastfmActivityName(t)
	act.Timestamps = activityTimestamps{Start: st.Start, End: st.End}
	return act
}

func (s *Server) lastfmActivityName(t lastfmTrack) string {
	template := cmp.Or(s.cfg.LastFM.ActivityName, defaultLastfmName)
	return strings.NewReplacer("{track}", t.Title, "{artist}", t.Artist, "{album}", t.Album).
		Replace(template)
}

// lastfmArtistURL returns the artist's page from a track's: .../music/Artist/_/Title.
func lastfmArtistURL(trackURL string) string {
	if i := strings.Index(trackURL, "/_/"); i > 0 {
		return trackURL[:i]
	}
	return ""
}

func nowPlaying(recent []lastfmTrack) (lastfmTrack, bool) {
	for _, t := range recent {
		if t.NowPlaying {
			return t, true
		}
	}
	return lastfmTrack{}, false
}

// lastScrobble returns the latest play scrobbled, or an empty track when there is none.
func lastScrobble(recent []lastfmTrack) lastfmTrack {
	for _, t := range recent {
		if t.PlayedAt > 0 {
			return t
		}
	}
	return lastfmTrack{}
}

// ============================================================================
// The state
// ============================================================================

// noteNavidromePlay remembers the track Navidrome plays for the user, for as long as Last.fm may
// go on showing it.
func (w *lastfmWatch) noteNavidromePlay(user string, track reportedTrack, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.navidrome == nil {
		w.navidrome = map[string]navidromePlay{}
	}
	length := time.Duration(track.Duration * float64(time.Second))
	w.navidrome[user] = navidromePlay{
		key: trackKey(track.Artist, track.Title), until: now.Add(length + navidromeTrackLinger),
	}
}

func (w *lastfmWatch) navidromeTrack(user string, now time.Time) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if play := w.navidrome[user]; now.Before(play.until) {
		return play.key
	}
	return ""
}

func (w *lastfmWatch) state(user string) lastfmState {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.states[user]
}

func (w *lastfmWatch) save(user string, st lastfmState) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.states == nil {
		w.states = map[string]lastfmState{}
	}
	w.states[user] = st
}

// nextCheck is when the user is due a check: every tick, unless nothing has played for a while.
func (st lastfmState) nextCheck() int64 {
	if st.CheckedAt-st.PlayingAt > lastfmIdleAfter {
		return st.CheckedAt + lastfmIdleDelay
	}
	return 0
}

func (st lastfmState) nothingPlaying(now int64) lastfmState {
	return lastfmState{Showing: st.Showing, CheckedAt: now, PlayingAt: st.PlayingAt}
}

// newTrack starts following a track first seen now, which started after the last check.
func (st lastfmState) newTrack(key string, now int64) lastfmState {
	seenAfter := st.CheckedAt
	if now-seenAfter > lastfmIdleDelay+lastfmCheckDelay {
		seenAfter = now - lastfmCheckDelay
	}
	return lastfmState{
		TrackKey: key, SeenAfter: seenAfter, SeenAt: now, Showing: st.Showing,
		PlayingAt: st.PlayingAt,
	}
}

func (st lastfmState) couldStartAt(t int64) bool {
	return t >= st.SeenAfter-lastfmScrobbleGrace && t <= st.SeenAt
}

// over tells whether the track should have ended a check ago, when Last.fm still shows it.
func (st lastfmState) over() bool {
	return st.End != 0 && st.CheckedAt > st.End+lastfmCheckDelay
}

func (st lastfmState) moved(prev lastfmState) bool {
	return st.TrackKey != prev.TrackKey || st.Start != prev.Start || st.End != prev.End
}
