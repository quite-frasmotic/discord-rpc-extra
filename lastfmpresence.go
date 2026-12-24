// Discord Rich Presence Plugin - showing what users play elsewhere, from Last.fm
//
// Last.fm cannot tell the plugin when a user starts a track, so it is asked every lastfmCheckEvery
// (every lastfmIdleDelay after a while with nothing playing), and again just after a track's
// estimated end. Players scrobble a play with the time it started, so a track starts when the play
// scrobbled before it ends, or when its own scrobble says. The progress bar counts from there, or
// else from between the check that first saw the track and the one before.
//
// Navidrome's own plays come first: while it shows an activity for the user, Last.fm is left alone,
// and the track it played is not shown again from Last.fm, where Navidrome may scrobble it.
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/navidrome/navidrome/plugins/pdk/go/host"
	"github.com/navidrome/navidrome/plugins/pdk/go/pdk"
	"github.com/navidrome/navidrome/plugins/pdk/go/scrobbler"
)

// Scheduler payloads and IDs for Last.fm checks
const (
	payloadLastfmTick  = "lastfm.tick"  // check every user, when due
	payloadLastfmCheck = "lastfm.check" // check one user now, after their track's end
	lastfmTickID       = "lastfm.tick"
	lastfmEndCheckID   = "lastfm.end." // + username
)

const (
	lastfmCheckEvery           = "10s"
	lastfmCheckDelay     int64 = 10 * 1000 // ms, as lastfmCheckEvery
	lastfmIdleDelay      int64 = 30 * 1000
	lastfmIdleAfter      int64 = 10 * 60 * 1000
	lastfmEndDelay       int64 = 2 * 1000  // after a track's estimated end, when to look for the next
	lastfmScrobbleGrace  int64 = 30 * 1000 // how long before the last check a track may have started
	lastfmStateTTL       int64 = 24 * 60 * 60
	navidromeTrackLinger int64 = 5 * 60 // seconds Last.fm may go on showing a track Navidrome played
)

const lastfmActivityNameDefault = "music on last.fm"

// lastfmListener is a Navidrome user whose Last.fm plays are shown.
type lastfmListener struct {
	name   string // Navidrome username
	lastfm string // Last.fm username
	apiKey string
}

// lastfmState is what the checks know of a user's Last.fm play. Times are Unix milliseconds.
type lastfmState struct {
	TrackKey  string `json:"trackKey,omitempty"`
	Start     int64  `json:"start,omitempty"`
	End       int64  `json:"end,omitempty"`
	Exact     bool   `json:"exact,omitempty"`     // Start was worked out from scrobbles
	SeenAfter int64  `json:"seenAfter,omitempty"` // the track started after this
	SeenAt    int64  `json:"seenAt,omitempty"`    // and by this, when it was first seen
	Showing   bool   `json:"showing,omitempty"`
	CheckedAt int64  `json:"checkedAt,omitempty"`
	PlayingAt int64  `json:"playingAt,omitempty"` // when something was last seen playing
}

// startLastfmChecks checks Last.fm regularly, while any user has a Last.fm username.
func startLastfmChecks() error {
	_ = host.SchedulerCancelSchedule(lastfmTickID)
	if len(lastfmListeners()) == 0 {
		return nil
	}
	_, err := host.SchedulerScheduleRecurring(lastfmCheckEvery, payloadLastfmTick, lastfmTickID)
	if err != nil {
		return fmt.Errorf("failed to schedule Last.fm checks: %w", err)
	}
	return nil
}

func lastfmListeners() []lastfmListener {
	apiKey, _ := pdk.GetConfig(lastfmAPIKeyKey)
	if apiKey == "" {
		return nil
	}
	var listeners []lastfmListener
	for _, entry := range loadUserEntries() {
		if entry.LastFM != "" {
			listeners = append(listeners, lastfmListener{entry.Username, entry.LastFM, apiKey})
		}
	}
	return listeners
}

// checkLastfm checks each user that is due a check.
func checkLastfm() {
	now := time.Now().UnixMilli()
	for _, l := range lastfmListeners() {
		if now < loadLastfmState(l.name).nextCheck() {
			continue
		}
		if err := l.check(); err != nil {
			pdk.Log(pdk.LogWarn, fmt.Sprintf("Last.fm check for user %s: %v", l.name, err))
		}
	}
}

// checkLastfmUser checks one user now.
func checkLastfmUser(username string) error {
	for _, l := range lastfmListeners() {
		if l.name == username {
			return l.check()
		}
	}
	return nil
}

// check shows what the user plays on Last.fm, unless Navidrome shows what they play there.
func (l lastfmListener) check() error {
	st := loadLastfmState(l.name)
	shown := activityShown(l.name)
	if shown && !st.Showing {
		return nil
	}
	st.Showing = shown
	recent, err := recentTracks(l.apiKey, l.lastfm)
	if err != nil {
		return err
	}
	next, playing := l.follow(st, recent, time.Now().UnixMilli())
	next, err = l.display(st, next, playing)
	saveLastfmState(l.name, next)
	l.scheduleEndCheck(next)
	return err
}

// follow updates the state with what the user plays now, and returns that track.
func (l lastfmListener) follow(
	st lastfmState, recent []lastfmTrack, now int64,
) (lastfmState, lastfmTrack) {
	playing, ok := nowPlaying(recent)
	if !ok || playing.key() == navidromeTrack(l.name) {
		return st.nothingPlaying(now), lastfmTrack{}
	}
	if playing.key() != st.TrackKey {
		st = st.newTrack(playing.key(), now)
	}
	if !st.Exact {
		st.Start, st.Exact = l.estimateStart(st, lastScrobble(recent))
	}
	st.End = 0
	if duration := l.duration(playing); duration > 0 {
		st.End = st.Start + duration
	}
	st.CheckedAt, st.PlayingAt = now, now
	return st, playing
}

// estimateStart works out when the track started from the latest scrobble: the track's own, or
// the play before it, which ended as it started. Without either, it is halfway between the checks.
func (l lastfmListener) estimateStart(st lastfmState, last lastfmTrack) (int64, bool) {
	if last.key() == st.TrackKey && st.couldStartAt(last.PlayedAt) {
		return last.PlayedAt, true
	}
	if last.PlayedAt > 0 {
		lastEnd := last.PlayedAt + l.duration(last)
		if lastEnd > last.PlayedAt && st.couldStartAt(lastEnd) {
			return lastEnd, true
		}
	}
	return (st.SeenAfter + st.SeenAt) / 2, false
}

// duration returns how long the track is, in milliseconds, or 0 when not known.
func (l lastfmListener) duration(t lastfmTrack) int64 {
	if song, ok := findInLibrary(l.name, t); ok && song.Duration > 0 {
		return int64(song.Duration * 1000)
	}
	return lastfmDuration(l.apiKey, t)
}

// display shows the track playing when it is new or has moved, and takes it down when it is over.
func (l lastfmListener) display(prev, next lastfmState, playing lastfmTrack) (lastfmState, error) {
	wanted := next.TrackKey != "" && !next.over()
	switch {
	case wanted && (!prev.Showing || next.moved(prev)):
		err := l.show(next, playing)
		next.Showing = err == nil
		return next, err
	case !wanted && prev.Showing:
		next.Showing = false
		return next, clearActivity(l.name)
	}
	return next, nil
}

func (l lastfmListener) show(st lastfmState, t lastfmTrack) error {
	user, err := findUser(l.name)
	if err != nil {
		return err
	}
	return showActivity(user, l.activity(user.app, t, st))
}

// scheduleEndCheck checks again just after the track's estimated end, when that is before the next
// regular check.
func (l lastfmListener) scheduleEndCheck(st lastfmState) {
	wait := st.End + lastfmEndDelay - st.CheckedAt
	if !st.Showing || st.End == 0 || wait <= 0 || wait > lastfmCheckDelay {
		return
	}
	seconds := int32((wait + 999) / 1000)
	_, err := host.SchedulerScheduleOneTime(seconds, payloadLastfmCheck, lastfmEndCheckID+l.name)
	if err != nil {
		pdk.Log(pdk.LogWarn, fmt.Sprintf("failed to schedule a Last.fm check: %v", err))
	}
}

// ============================================================================
// The activity
// ============================================================================

// activity describes the Last.fm play, linking to the user's own copy when their library has it.
func (l lastfmListener) activity(app discordApp, t lastfmTrack, st lastfmState) activity {
	act := activity{
		Application:       app.clientID,
		Platform:          activityPlatform,
		Name:              lastfmActivityName(t),
		Type:              activityTypeListening,
		Details:           t.Title,
		DetailsURL:        t.URL,
		State:             t.Artist,
		StateURL:          lastfmArtistURL(t.URL),
		StatusDisplayType: resolveStatusDisplayType(),
		Timestamps:        activityTimestamps{Start: st.Start, End: st.End},
		Assets:            activityAssets{LargeImage: t.Image, LargeText: t.Album, LargeURL: t.URL},
	}
	if song, ok := findInLibrary(l.name, t); ok {
		act = linkToLibrary(act, l.name, song.trackInfo(), st.CheckedAt/1000)
	}
	return act
}

// linkToLibrary links the activity to the user's copy of the track, as a Navidrome play does.
// Listen along follows Navidrome's plays only, so it has no button.
func linkToLibrary(act activity, username string, track scrobbler.TrackInfo, now int64) activity {
	if link, artistLink := resolveLinks(username, track, now); link != "" {
		act.DetailsURL, act.StateURL, act.Assets.LargeURL = link, artistLink, link
	}
	if image := getImageURL(username, track); image != "" {
		act.Assets.LargeImage = image
	}
	act.Buttons = playButtons(username, now, track.ID)
	return act
}

func lastfmActivityName(t lastfmTrack) string {
	template, _ := pdk.GetConfig(lastfmActivityNameKey)
	if strings.TrimSpace(template) == "" {
		template = lastfmActivityNameDefault
	}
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

// ============================================================================
// Navidrome's plays
// ============================================================================

// noteNavidromePlay lets the track Navidrome plays for the user take over from Last.fm.
func noteNavidromePlay(username string, track scrobbler.TrackInfo) {
	if !hasLastfm(username) {
		return
	}
	ttl := int64(track.Duration) + navidromeTrackLinger
	_ = host.CacheSetString(navidromeTrackKey(username), trackKey(track.Artist, track.Title), ttl)
	_ = host.CacheRemove(lastfmStateKey(username))
}

func hasLastfm(username string) bool {
	for _, entry := range loadUserEntries() {
		if entry.Username == username && entry.LastFM != "" {
			return true
		}
	}
	return false
}

func navidromeTrack(username string) string {
	key, _, _ := host.CacheGetString(navidromeTrackKey(username))
	return key
}

// ============================================================================
// Reading Last.fm's answer
// ============================================================================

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
	return lastfmState{TrackKey: key, SeenAfter: seenAfter, SeenAt: now, Showing: st.Showing}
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

func lastfmStateKey(username string) string    { return "lastfm.state." + username }
func navidromeTrackKey(username string) string { return "lastfm.navidrome." + username }

func loadLastfmState(username string) lastfmState {
	var st lastfmState
	if raw, ok, err := host.CacheGetString(lastfmStateKey(username)); err == nil && ok {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	return st
}

func saveLastfmState(username string, st lastfmState) {
	raw, _ := json.Marshal(st)
	_ = host.CacheSetString(lastfmStateKey(username), string(raw), lastfmStateTTL)
}
