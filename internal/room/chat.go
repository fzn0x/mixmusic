package room

// The room's chat (#651): its members, the host too, say messages of
// MaxChat characters at most, each of which may answer another, and react
// to what plays with one of Reactions. The host keeps the last chatKept
// messages, in memory alone, for the room's life; tells a guest that joins,
// or comes back, the last chatTold; and passes each message and reaction
// on to its guests whose MixMusic chats (featureChat). A guest says a
// message once each chatEvery at most, and reacts reactionsAtOnce times
// at once at most, then once each chatEvery; the host refuses more, and
// whatever a guest it muted says.

import (
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/fzn0x/mixmusic/internal/remote"
)

func init() {
	features = append(features, featureChat)
	guestAsks["say"] = (*Server).said
	guestAsks["react"] = (*Server).reacted
	hostTells["chat"] = (*Session).chatTold
	hostTells["react"] = (*Session).reactionsTold
	hostTells["muted"] = (*Session).mutedTold
	hostTells["said"] = func(s *Session, m message) {
		s.tell(Event{Kind: ChatRefused, Reason: cleanText(m.Reason, 32)})
	}
}

// featureChat: the side has the room's chat. A host without it tells its
// guests nothing of a chat, and a guest without it is told nothing.
const featureChat = "chat"

// The bounds of the chat.
const (
	// MaxChat bounds a message, in characters.
	MaxChat = 500
	// quoteLength bounds the start of a message a reply quotes.
	quoteLength = 100
	// chatKept bounds the messages the host keeps, and a guest is told at
	// once; chatTold those a guest is told as it joins.
	chatKept = 200
	chatTold = 50
	// chatEvery is how often a guest says a message at most, and reacts
	// once it reacted reactionsAtOnce times at once.
	chatEvery       = time.Second
	reactionsAtOnce = 3
	// maxReactionsDue bounds the reactions that wait to go to a guest: one
	// that reads slower misses the oldest.
	maxReactionsDue = 20
)

// Reactions are the emoji a member reacts with, in the order the windows
// show them: a heart, fire, applause, laughter, surprise and a tear.
var Reactions = []string{"❤️", "🔥", "👏", "😂", "😮", "😢"}

// What the host tells of a message it refused, in said messages, beside
// TooMany: it muted the guest.
const ChatMuted = "muted"

// ChatMessage is a message of the room's chat: its ID, which a reply
// names, who said it, by their name in rooms, whether the host did, and
// whether the computer it is told to did, what they said, when, by the
// host's clock, and the start of the message it answers.
type ChatMessage struct {
	ID    int64      `json:"id"`
	Name  string     `json:"name"`
	Host  bool       `json:"host,omitempty"`
	Mine  bool       `json:"mine,omitempty"`
	Text  string     `json:"text"`
	At    time.Time  `json:"at"`
	Reply *ChatQuote `json:"reply,omitempty"`
	// Key is who said it, on the host alone: a guest is told no one's.
	Key remote.Fingerprint `json:"-"`
}

// ChatQuote is the message a reply answers: its ID, who said it, and its
// start, quoteLength characters at most.
type ChatQuote struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// Reaction is an emoji of Reactions that the member named Name reacted
// with, the host when Host, the computer it is told to when Mine.
type Reaction struct {
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
	Host  bool   `json:"host,omitempty"`
	Mine  bool   `json:"mine,omitempty"`
}

// CleanChat is a message as a member said it: tabs and line breaks as
// spaces, without the other control characters, or the marks that turn
// the way text runs, which would show it as other text, or the spaces
// around it, MaxChat characters at most.
func CleanChat(s string) string { return cleanLine(s, MaxChat) }

func cleanLine(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}

// isReaction reports whether emoji is one of Reactions.
func isReaction(emoji string) bool { return slices.Contains(Reactions, emoji) }

func (m ChatMessage) clean() (ChatMessage, bool) {
	out := ChatMessage{ID: m.ID, Name: CleanName(m.Name), Host: m.Host, Mine: m.Mine, Text: CleanChat(m.Text), At: m.At}
	if q := m.Reply; q != nil {
		out.Reply = &ChatQuote{ID: q.ID, Name: CleanName(q.Name), Text: cleanLine(q.Text, quoteLength)}
	}
	return out, out.Text != "" && out.ID != 0
}

// cleanChat are the messages a host told, chatKept at most, the latest,
// without those of no text.
func cleanChat(msgs []ChatMessage) []ChatMessage {
	if len(msgs) > chatKept {
		msgs = msgs[len(msgs)-chatKept:]
	}
	out := make([]ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		if c, ok := m.clean(); ok {
			out = append(out, c)
		}
	}
	return out
}

// serverChat is the host's chat: its last chatKept messages, the oldest
// first, and the guests it muted, by key, with their names. Server.mu
// guards it.
type serverChat struct {
	log   []ChatMessage
	muted map[remote.Fingerprint]string
}

// chats reports whether the other end of c has the room's chat.
func (c *conn) chats() bool { return slices.Contains(c.features, featureChat) }

// connChat is what of the chat waits to go to a connection: messages, and
// reactions, which, as the names of who listens do (tellMembers), take one
// place in its queue however many wait, so that a busy chat drops no guest
// as if it were slow.
type connChat struct {
	mu        sync.Mutex
	msgs      []ChatMessage
	reactions []Reaction
	msgsDue   bool
	reactDue  bool
}

// tellChat queues msgs for c.
func (c *conn) tellChat(msgs ...ChatMessage) {
	ch := &c.chat
	ch.mu.Lock()
	due := ch.msgsDue
	ch.msgs = append(ch.msgs, msgs...)
	if len(ch.msgs) > chatKept {
		ch.msgs = slices.Delete(ch.msgs, 0, len(ch.msgs)-chatKept)
	}
	ch.msgsDue = true
	ch.mu.Unlock()
	if !due {
		c.send(message{Type: "chat"})
	}
}

// tellReaction queues r for c.
func (c *conn) tellReaction(r Reaction) {
	ch := &c.chat
	ch.mu.Lock()
	due := ch.reactDue
	ch.reactions = append(ch.reactions, r)
	if len(ch.reactions) > maxReactionsDue {
		ch.reactions = slices.Delete(ch.reactions, 0, len(ch.reactions)-maxReactionsDue)
	}
	ch.reactDue = true
	ch.mu.Unlock()
	if !due {
		c.send(message{Type: "react"})
	}
}

// fill gives m, a chat or react message about to go to c, what waits of
// the chat.
func (ch *connChat) fill(m *message) {
	ch.mu.Lock()
	defer ch.mu.Unlock()
	switch m.Type {
	case "chat":
		m.Chat, ch.msgs, ch.msgsDue = ch.msgs, nil, false
	case "react":
		m.Reactions, ch.reactions, ch.reactDue = ch.reactions, nil, false
	}
}

// forKey is m as the guest of key is told it: whether it said it, and
// no one's key.
func (m ChatMessage) forKey(key remote.Fingerprint) ChatMessage {
	m.Mine = m.Key == key
	m.Key = remote.Fingerprint{}
	return m
}

// welcomeChat tells c, the connection of a guest let in, the last chatTold
// messages, and whether the host muted it. s.mu is held.
func (s *Server) welcomeChat(c *conn) {
	if !c.chats() {
		return
	}
	_, muted := s.chat.muted[c.key]
	c.send(message{Type: "muted", OK: muted})
	last := s.chat.log[max(len(s.chat.log)-chatTold, 0):]
	msgs := make([]ChatMessage, len(last))
	for i, m := range last {
		msgs[i] = m.forKey(c.key)
	}
	c.tellChat(msgs...)
}

// newChatID is the ID of a new message, at random, of none the host keeps,
// so that a room that moved, whose new host keeps the old one's messages,
// gives none an ID another has. s.mu is held.
func (s *Server) newChatID() int64 {
	for {
		id := rand.Int64N(1<<53-1) + 1
		if !slices.ContainsFunc(s.chat.log, func(m ChatMessage) bool { return m.ID == id }) {
			return id
		}
	}
}

// addChat keeps what the member of key, named name, the host when host,
// said, in reply to the message reply when it is one the host keeps, and
// returns it. s.mu is held.
func (s *Server) addChat(key remote.Fingerprint, name string, host bool, text string, reply int64) ChatMessage {
	m := ChatMessage{ID: s.newChatID(), Name: CleanName(name), Host: host, Text: text, At: time.Now().UTC(), Key: key}
	if i := slices.IndexFunc(s.chat.log, func(o ChatMessage) bool { return o.ID == reply }); reply != 0 && i >= 0 {
		o := s.chat.log[i]
		m.Reply = &ChatQuote{ID: o.ID, Name: o.Name, Text: cleanLine(o.Text, quoteLength)}
	}
	s.chat.log = append(s.chat.log, m)
	if len(s.chat.log) > chatKept {
		s.chat.log = slices.Delete(s.chat.log, 0, len(s.chat.log)-chatKept)
	}
	return m
}

// spread tells the guests here that chat the message m, then the host's
// app. s.mu isn't held.
func (s *Server) spread(m ChatMessage) {
	s.mu.Lock()
	for _, g := range s.guests {
		if c := g.conn; c != nil && c.chats() {
			c.tellChat(m.forKey(c.key))
		}
	}
	s.mu.Unlock()
	if gs := s.Guests; gs != nil && gs.Said != nil {
		gs.Said(s.forHost(m))
	}
}

// forHost is m as the host's app shows it: whether its user said it.
func (s *Server) forHost(m ChatMessage) ChatMessage {
	m.Mine = m.Key == s.Identity.Fingerprint()
	return m
}

// spreadReaction tells the guests here that chat the reaction of the
// member of key, then the host's app. s.mu isn't held.
func (s *Server) spreadReaction(key remote.Fingerprint, r Reaction) {
	s.mu.Lock()
	for _, g := range s.guests {
		if c := g.conn; c != nil && c.chats() {
			r.Mine = c.key == key
			c.tellReaction(r)
		}
	}
	s.mu.Unlock()
	if gs := s.Guests; gs != nil && gs.Reacted != nil {
		r.Mine = key == s.Identity.Fingerprint()
		gs.Reacted(r)
	}
}

// said takes in what the guest of c says in the chat: kept and told to
// all, unless the host muted it, or it says too much.
func (s *Server) said(c *conn, m message) {
	text := CleanChat(m.Text)
	if text == "" {
		return
	}
	s.mu.Lock()
	g := s.guestOf(c)
	if g == nil {
		s.mu.Unlock()
		return
	}
	reason := ""
	if _, muted := s.chat.muted[c.key]; muted {
		reason = ChatMuted
	} else if !s.takes(c, func(l *limits) *bucket { return &l.chat }, 1, chatEvery) {
		reason = TooMany
	}
	var msg ChatMessage
	if reason == "" {
		msg = s.addChat(c.key, g.Name, false, text, m.Reply)
	}
	s.mu.Unlock()
	if reason != "" {
		c.send(message{Type: "said", Reason: reason})
		return
	}
	s.spread(msg)
}

// reacted takes in a reaction of the guest of c: told to all, unless the
// host muted it, or it reacts too often, which go unsaid.
func (s *Server) reacted(c *conn, m message) {
	if !isReaction(m.Emoji) {
		return
	}
	s.mu.Lock()
	g := s.guestOf(c)
	_, muted := s.chat.muted[c.key]
	ok := g != nil && !muted && s.takes(c, func(l *limits) *bucket { return &l.reactions }, reactionsAtOnce, chatEvery)
	var r Reaction
	if ok {
		r = Reaction{Name: g.Name, Emoji: m.Emoji}
	}
	s.mu.Unlock()
	if ok {
		s.spreadReaction(c.key, r)
	}
}

// Say says text in the chat, as the host, in reply to the message reply,
// or 0, and reports whether it said anything: text of nothing but spaces
// says nothing.
func (s *Server) Say(text string, reply int64) bool {
	text = CleanChat(text)
	if text == "" {
		return false
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	msg := s.addChat(s.Identity.Fingerprint(), s.Name, true, text, reply)
	s.mu.Unlock()
	s.spread(msg)
	return true
}

// React reacts with emoji, one of Reactions, as the host, and reports
// whether it is one.
func (s *Server) React(emoji string) bool {
	if !isReaction(emoji) {
		return false
	}
	s.spreadReaction(s.Identity.Fingerprint(), Reaction{Name: CleanName(s.Name), Emoji: emoji, Host: true})
	return true
}

// Chat returns the messages of the chat, the oldest first, with who said
// each, by key, and whether the host did.
func (s *Server) Chat() []ChatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ChatMessage, len(s.chat.log))
	for i, m := range s.chat.log {
		out[i] = s.forHost(m)
	}
	return out
}

// KeepChat has the chat start with msgs, as a guest kept those of the
// room that moved here (move.go): the host's user said those that are
// Mine. It keeps the last chatKept, whose keys are unknown but the user's.
func (s *Server) KeepChat(msgs []ChatMessage) {
	msgs = cleanChat(msgs)
	me := s.Identity.Fingerprint()
	for i := range msgs {
		if msgs[i].Mine {
			msgs[i].Key = me
		}
		msgs[i].Mine = false
	}
	s.mu.Lock()
	s.chat.log = append(msgs, s.chat.log...)
	if len(s.chat.log) > chatKept {
		s.chat.log = slices.Delete(s.chat.log, 0, len(s.chat.log)-chatKept)
	}
	s.mu.Unlock()
}

// Mute keeps the guest of key from saying anything in the chat, or
// reacting, until Unmute, as long as the room lasts: it is told so.
func (s *Server) Mute(key remote.Fingerprint) { s.mute(key, true) }

// Unmute lets the guest of key speak in the chat again.
func (s *Server) Unmute(key remote.Fingerprint) { s.mute(key, false) }

func (s *Server) mute(key remote.Fingerprint, on bool) {
	s.mu.Lock()
	g := s.guests[key]
	_, was := s.chat.muted[key]
	switch {
	case on && !was:
		if s.chat.muted == nil {
			s.chat.muted = map[remote.Fingerprint]string{}
		}
		name := Unnamed
		if g != nil {
			name = g.Name
		}
		s.chat.muted[key] = name
	case !on && was:
		delete(s.chat.muted, key)
	default:
		s.mu.Unlock()
		return
	}
	if g != nil && g.conn != nil && g.conn.chats() {
		g.conn.send(message{Type: "muted", OK: on})
	}
	s.mu.Unlock()
	s.changed(false)
}

// MutedKeys returns the keys of the guests muted in the chat.
func (s *Server) MutedKeys() []remote.Fingerprint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]remote.Fingerprint, 0, len(s.chat.muted))
	for k := range s.chat.muted {
		out = append(out, k)
	}
	slices.SortFunc(out, compareKeys)
	return out
}

// mutedMembers are the guests muted, by key, with their names, for a
// move: those the room keeps first, MaxGuests at most, so that the
// message of a move stays within the protocol's MiB. s.mu is held.
func (s *Server) mutedMembers() []Member {
	var out []Member
	for k, name := range s.chat.muted {
		out = append(out, Member{Key: k, Name: name})
	}
	slices.SortFunc(out, func(a, b Member) int {
		if ka, kb := s.guests[a.Key] != nil, s.guests[b.Key] != nil; ka != kb {
			if ka {
				return -1
			}
			return 1
		}
		return compareKeys(a.Key, b.Key)
	})
	return out[:min(len(out), MaxGuests)]
}

// seatMuted keeps muted the guests the room this one moved from muted.
// s.mu is held.
func (s *Server) seatMuted(muted []Member) {
	for _, m := range muted {
		if s.chat.muted == nil {
			s.chat.muted = map[remote.Fingerprint]string{}
		}
		s.chat.muted[m.Key] = m.Name
	}
}

// What changed in a session of the chat.
const (
	// ChatTold: the host told messages of the chat (Chat): the last ones
	// as the guest joins or comes back, then each as it is said.
	ChatTold EventKind = 71
	// Reacted: members reacted (Reactions).
	Reacted EventKind = 72
	// ChatMutedChanged: the host muted this guest in the chat, or let it
	// speak again (Session.Muted).
	ChatMutedChanged EventKind = 73
	// ChatRefused: the host refused a message of this guest (Reason):
	// ChatMuted, or TooMany.
	ChatRefused EventKind = 74
)

// HostChats reports whether the host's MixMusic has the room's chat.
func (s *Session) HostChats() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.hostFeatures, featureChat)
}

// Chat returns the last messages of the chat the host told, chatKept at
// most, the oldest first: those it told before the caller watched the
// session too, as the last ones as the guest joins.
func (s *Session) Chat() []ChatMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asks.chat)
}

// Muted reports whether the host muted this guest in the chat.
func (s *Session) Muted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asks.muted
}

// Say says text in the chat, in reply to the message reply, or 0: the host
// tells it to all, or refuses it (ChatRefused).
func (s *Session) Say(text string, reply int64) error {
	text = CleanChat(text)
	if text == "" {
		return nil
	}
	return s.f.Send(message{Type: "say", Text: text, Reply: reply}, s.timing.silence())
}

// React reacts with emoji, one of Reactions.
func (s *Session) React(emoji string) error {
	if !isReaction(emoji) {
		return nil
	}
	return s.f.Send(message{Type: "react", Emoji: emoji}, s.timing.silence())
}

func (s *Session) chatTold(m message) {
	msgs := cleanChat(m.Chat)
	if len(msgs) == 0 {
		return
	}
	s.mu.Lock()
	s.asks.chat = append(s.asks.chat, msgs...)
	if len(s.asks.chat) > chatKept {
		s.asks.chat = slices.Delete(s.asks.chat, 0, len(s.asks.chat)-chatKept)
	}
	s.mu.Unlock()
	s.tell(Event{Kind: ChatTold, Chat: msgs})
}

func (s *Session) reactionsTold(m message) {
	rs := m.Reactions
	if len(rs) > maxReactionsDue {
		rs = rs[len(rs)-maxReactionsDue:]
	}
	var out []Reaction
	for _, r := range rs {
		if isReaction(r.Emoji) {
			out = append(out, Reaction{Name: CleanName(r.Name), Emoji: r.Emoji, Host: r.Host, Mine: r.Mine})
		}
	}
	if len(out) > 0 {
		s.tell(Event{Kind: Reacted, Reactions: out})
	}
}

func (s *Session) mutedTold(m message) {
	s.mu.Lock()
	changed := s.asks.muted != m.OK
	s.asks.muted = m.OK
	s.mu.Unlock()
	if changed {
		s.tell(Event{Kind: ChatMutedChanged})
	}
}
