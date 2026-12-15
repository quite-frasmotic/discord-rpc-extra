package main

// Listen along notices: with LISTEN_WEBHOOK_URL set, a Discord webhook is told when someone joins a
// listen along, and when they react to a song or send the host a message. LISTEN_WEBHOOK_MENTIONS
// maps Navidrome users to Discord user IDs, so the host is mentioned.
//
//	POST /listen/<user>/joined?exp=&sig=   {"visitor": "<hex>", "name": "..."}  when the audio starts
//	POST /listen/<user>/react?exp=&sig=    {"visitor": ..., "name": ..., "kind": "fire", "text": ...}
//
// The visitor is the page's random ID, and the name whatever they typed: nobody is signed in, so a
// name is only what they say it is. Each visitor is announced once per joinedGap, and may react
// once per reactGap.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	joinedGap  = time.Minute // a visitor is announced again after this
	reactGap   = time.Second // between one visitor's reactions
	nameMax    = 32          // characters of a listener's name
	messageMax = 50          // characters of a message
)

var (
	visitorRE   = regexp.MustCompile(`^[0-9a-f]{16,64}$`)
	discordIDRE = regexp.MustCompile(`^[0-9]{15,21}$`)
)

// reactions are what listeners can send, and how the channel hears of them. %s is who.
var reactions = map[string]string{
	"fire": "🔥 %s thinks this is fire",
	"love": "❤️ %s loves this",
	"what": "❓ %s wants to know what this is",
	"skip": "⏭️ %s would skip this",
}

// notices limits how often each visitor is heard from.
type notices struct {
	mu   sync.Mutex
	last map[string]time.Time // user + "\x00" + visitor
}

// allow says whether visitor, listening along with user, may be heard from now (gap after they
// last were), and counts it.
func (n *notices) allow(user, visitor string, gap time.Duration, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.last == nil {
		n.last = map[string]time.Time{}
	}
	for k, at := range n.last {
		if now.Sub(at) >= gap {
			delete(n.last, k)
		}
	}
	key := user + "\x00" + visitor
	if _, ok := n.last[key]; ok {
		return false
	}
	n.last[key] = now
	return true
}

// listenerNote is what the page sends.
type listenerNote struct {
	Visitor string `json:"visitor"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}

// handleNotice takes a join (react false) or a reaction from a listener's page.
func (s *Server) handleNotice(w http.ResponseWriter, r *http.Request, user string, react bool) {
	if r.Method != http.MethodPost {
		text(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if s.cfg.ListenWebhook == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var note listenerNote
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&note); err != nil || !visitorRE.MatchString(note.Visitor) {
		text(w, http.StatusBadRequest, "Bad request")
		return
	}
	who := "Someone"
	if name := oneLine(note.Name, nameMax); name != "" {
		who = "**" + discordEscape(name) + "**"
	}
	var line string
	if react {
		message := oneLine(note.Text, messageMax)
		switch format, ok := reactions[note.Kind]; {
		case ok:
			line = fmt.Sprintf(format, who)
		case note.Kind == "say" && message != "":
			line = fmt.Sprintf("💬 %s: %s", who, discordEscape(message))
		default:
			text(w, http.StatusBadRequest, "Bad request")
			return
		}
		if !s.reacted.allow(user, note.Visitor, reactGap, s.now()) {
			text(w, http.StatusTooManyRequests, "Too many")
			return
		}
	} else {
		line = fmt.Sprintf("🎧 %s joined %s", who, s.whoseListenAlong(r.Context(), user))
		if !s.joined.allow(user, note.Visitor, joinedGap, s.now()) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)

	e, err := s.current(r.Context(), user)
	if err != nil {
		log.Printf("[listen %s] notice: %v", user, err)
	}
	// The song: "joined ...: Artist - Title", "thinks this is fire (Artist - Title)".
	if e != nil && note.Kind != "say" {
		switch song := joinNonEmpty(" - ", e.Artist, e.Title); {
		case song != "" && react:
			line += " (" + discordEscape(song) + ")"
		case song != "":
			line += ": " + discordEscape(song)
		}
	}
	go s.notifyWebhook(user, line)
}

// whoseListenAlong names user's listen along in a join notice: "your listen along" when they are
// mentioned in it.
func (s *Server) whoseListenAlong(ctx context.Context, user string) string {
	if s.cfg.Mentions[user] != "" {
		return "your listen along"
	}
	return discordEscape(s.displayName(ctx, user)) + "'s listen along"
}

// oneLine tidies what a listener typed: one line, without control characters, at most max
// characters.
func oneLine(s string, max int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if runes := []rune(s); len(runes) > max {
		s = strings.TrimSpace(string(runes[:max]))
	}
	return s
}

// notifyWebhook posts message to the listen along webhook, mentioning user's Discord account if
// LISTEN_WEBHOOK_MENTIONS names it. Nobody else can be mentioned.
func (s *Server) notifyWebhook(user, message string) {
	mentions := map[string]any{"parse": []string{}}
	if id := s.cfg.Mentions[user]; id != "" {
		message = "<@" + id + "> " + message
		mentions["users"] = []string{id}
	}
	body, _ := json.Marshal(map[string]any{"content": message, "allowed_mentions": mentions})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", s.cfg.ListenWebhook, bytes.NewReader(body))
	if err != nil {
		log.Printf("[listen %s] webhook: %v", user, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("[listen %s] webhook: %v", user, err)
		return
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		log.Printf("[listen %s] webhook: HTTP %d", user, res.StatusCode)
	}
}

// parseMentions reads LISTEN_WEBHOOK_MENTIONS: "navidromeuser=discordid,other=id".
func parseMentions(s string) (map[string]string, error) {
	m := map[string]string{}
	for _, pair := range strings.Split(s, ",") {
		if pair = strings.TrimSpace(pair); pair == "" {
			continue
		}
		user, id, ok := strings.Cut(pair, "=")
		user, id = strings.TrimSpace(user), strings.TrimSpace(id)
		if !ok || user == "" || !discordIDRE.MatchString(id) {
			return nil, fmt.Errorf("%q is not navidromeuser=discorduserid", pair)
		}
		m[user] = id
	}
	return m, nil
}

// discordEscape keeps names, messages and song titles from being read as Discord markdown or
// mentions.
var discordEscape = strings.NewReplacer(
	`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`", `~`, `\~`, `|`, `\|`, `>`, `\>`, `<`, `\<`, `#`, `\#`,
	`[`, `\[`, `]`, `\]`, `@`, "@​",
).Replace
