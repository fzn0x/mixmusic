package app

// The room's chat (#651), on both sides: what the members of the room this
// computer hosts or is in say, and the reactions that rise on each one's
// page as they come. internal/room keeps the host's chat, bounds what each
// guest says and passes it on; a guest keeps what it was told for as long
// as its stay lasts, a move of the room included, so that its page shows
// it. Nothing of the chat is written to disk: it goes as the room ends, or
// as the guest leaves.

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/locales"
)

// ReactionRises is how long a reaction rises on the room's page.
const ReactionRises = 2 * time.Second

// The bounds of what the chat keeps here: the messages a guest keeps, as
// many as the host does, and the reactions that rise at once, the latest.
const (
	roomChatKept = 200
	maxRising    = 24
)

// chatSpacing is how long after a message a guest sends the next, at
// least: a little more than the host's second, as the network may bring
// two closer together, so that the host refuses none and what the user
// wrote stays in the text field until it may go.
const chatSpacing = 1200 * time.Millisecond

// The errors of the chat: the host muted this computer in it, or this
// computer writes faster than the host takes.
var (
	errChatMuted   = errors.New("The host muted you in the chat")
	errChatTooFast = errors.New("One message a second at most: wait a moment, then send it again")
)

// RoomChat is the chat of the room this computer hosts or is in, for its
// page.
type RoomChat struct {
	// On is set while the room has a chat here: this computer hosts it, or
	// is in one whose host's MixMusic has one.
	On bool
	// Hosts is set while this computer hosts the room, Muted while the
	// host muted this computer in it, and Away while this computer dropped
	// off the room and comes back: it writes nothing meanwhile.
	Hosts, Muted, Away bool
	// Host names the host, as the windows show it.
	Host string
	// Lines are the messages, the oldest first.
	Lines []RoomChatLine
}

// RoomChatLine is a message of the chat, its names as the windows show
// them.
type RoomChatLine struct {
	room.ChatMessage
	// Key names the guest who said it, on the host, as Mute, Remove and
	// Block name it: "" for the host's user, and on a guest.
	Key string
	// Muted is set, on the host, while that guest is muted.
	Muted bool
}

// guestChat is what a guest of a room keeps of its chat: the messages the
// host told, the latest roomChatKept, whether the host's MixMusic has a
// chat, whether it muted this computer, and when this computer last said
// something. a.room.mu guards it.
type guestChat struct {
	lines []room.ChatMessage
	on    bool
	muted bool
	said  time.Time
}

// add keeps those of msgs it doesn't keep yet, by their IDs, as a host
// tells the last messages again to a guest that comes back, and reports
// whether it kept any.
func (c *guestChat) add(msgs []room.ChatMessage) bool {
	added := false
	for _, m := range msgs {
		if slices.ContainsFunc(c.lines, func(o room.ChatMessage) bool { return o.ID == m.ID }) {
			continue
		}
		c.lines = append(c.lines, m)
		added = true
	}
	if len(c.lines) > roomChatKept {
		c.lines = slices.Delete(c.lines, 0, len(c.lines)-roomChatKept)
	}
	return added
}

// Chat returns the chat of the room this computer hosts or is in.
func (rs *Rooms) Chat() RoomChat {
	a := rs.a
	if h := a.hostedRoom(); h != nil {
		muted := map[remote.Fingerprint]bool{}
		for _, k := range h.server.MutedKeys() {
			muted[k] = true
		}
		var lines []RoomChatLine
		for _, m := range h.server.Chat() {
			l := RoomChatLine{ChatMessage: shownChat(m)}
			if !m.Mine && m.Key != (remote.Fingerprint{}) {
				l.Key, l.Muted = m.Key.String(), muted[m.Key]
			}
			lines = append(lines, l)
		}
		return RoomChat{On: true, Hosts: true, Host: shownName(a.roomName()), Lines: lines}
	}
	r := &a.room
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.guest
	if g == nil || g.step != RoomIn && g.step != RoomAway {
		return RoomChat{}
	}
	on := g.chat.on
	if g.session != nil {
		on = g.session.HostChats()
	}
	out := RoomChat{On: on, Muted: g.chat.muted, Away: g.step == RoomAway, Host: shownName(g.name), Lines: make([]RoomChatLine, len(g.chat.lines))}
	for i, m := range g.chat.lines {
		out.Lines[i] = RoomChatLine{ChatMessage: shownChat(m)}
	}
	return out
}

// shownChat is m with its names as the windows show them, and no key.
func shownChat(m room.ChatMessage) room.ChatMessage {
	m.Name, m.Key = shownName(m.Name), remote.Fingerprint{}
	if q := m.Reply; q != nil {
		shown := *q
		shown.Name = shownName(q.Name)
		m.Reply = &shown
	}
	return m
}

// Say says text in the chat of the room this computer hosts or is in, in
// reply to the message reply, or 0.
func (rs *Rooms) Say(text string, reply int64) error {
	if h := rs.a.hostedRoom(); h != nil {
		h.server.Say(text, reply)
		return nil
	}
	s, _, ok := rs.a.inRoom()
	if !ok {
		return errNotInRoom
	}
	if s.Muted() {
		return errChatMuted
	}
	r := &rs.a.room
	r.mu.Lock()
	g := r.guest
	soon := g != nil && time.Since(g.chat.said) < chatSpacing
	if g != nil && !soon {
		g.chat.said = time.Now()
	}
	r.mu.Unlock()
	if soon {
		return errChatTooFast
	}
	return s.Say(text, reply)
}

// React reacts with emoji, one of room.Reactions, in the room this
// computer hosts or is in.
func (rs *Rooms) React(emoji string) error {
	if h := rs.a.hostedRoom(); h != nil {
		h.server.React(emoji)
		return nil
	}
	s, _, ok := rs.a.inRoom()
	if !ok {
		return errNotInRoom
	}
	if s.Muted() {
		return errChatMuted
	}
	return s.React(emoji)
}

// Mute keeps the guest of key from saying anything in the chat of the
// room this computer hosts, or reacting, until Unmute.
func (rs *Rooms) Mute(key string) {
	if h, fp, ok := rs.member(key); ok {
		h.server.Mute(fp)
	}
}

// Unmute lets the guest of key speak in the chat again.
func (rs *Rooms) Unmute(key string) {
	if h, fp, ok := rs.member(key); ok {
		h.server.Unmute(fp)
	}
}

// markMuted marks those of ms the host muted in the chat of h.
func markMuted(h *hostedRoom, ms []RoomMember) []RoomMember {
	muted := h.server.MutedKeys()
	for i := range ms {
		ms[i].Muted = slices.ContainsFunc(muted, func(k remote.Fingerprint) bool { return k.String() == ms[i].Key })
	}
	return ms
}

// chatSaid tells the windows of a message of the chat of the room this
// computer hosts, and chatReacted of a reaction.
func (a *App) chatSaid(room.ChatMessage)   { a.notifyRooms("") }
func (a *App) chatReacted(r room.Reaction) { a.rise([]room.Reaction{r}) }

// watchChat keeps what the host of the room of g tells of its chat in the
// session s, and has the reactions rise, until the session ends: what it
// told before too, as the last messages as the guest joined.
func (a *App) watchChat(g *guestRoom, s *room.Session) {
	heard := func(e room.Event) {
		switch e.Kind {
		case room.ChatTold:
			a.setGuest(g, func() { g.chat.add(e.Chat) })
		case room.Reacted:
			a.rise(e.Reactions)
		case room.ChatMutedChanged:
			muted := s.Muted()
			changed, host := false, ""
			a.setGuest(g, func() { changed, g.chat.muted, host = g.chat.muted != muted, muted, g.name })
			switch {
			case changed && muted:
				a.notifyRooms(locales.RoomChatMutedYou(shownName(host)))
			case changed:
				a.notifyRooms(locales.RoomChatUnmutedYou(shownName(host)))
			}
		case room.ChatRefused:
			host := ""
			a.setGuest(g, func() { host = g.name })
			a.notifyRooms(chatRefusal(host, e.Reason))
		}
	}
	// What it tells meanwhile waits for the room, so that it is kept after
	// what it told before: its messages in their order, and a mute for good.
	a.setGuest(g, func() {
		s.Watch(heard)
		g.chat.on, g.chat.muted = s.HostChats(), s.Muted()
		g.chat.add(s.Chat())
	})
}

// chatRefusal tells why host refused a message of this computer.
func chatRefusal(host, reason string) string {
	if reason == room.ChatMuted {
		return locales.RoomChatMutedYou(shownName(host))
	}
	return locales.RoomErrorChatTooFast()
}

// RoomReaction is a reaction that rises on the room's page: its number,
// who reacted, whether it was this computer, the emoji, and when it came.
type RoomReaction struct {
	ID    int64
	Name  string
	Mine  bool
	Emoji string
	At    time.Time
}

// roomReactions are the reactions that rise now.
type roomReactions struct {
	mu     sync.Mutex
	next   int64
	rising []RoomReaction
}

// rise has the reactions rs rise on the room's page, ReactionRises long,
// maxRising at once, the latest, and the windows show them, then show them
// gone.
func (a *App) rise(rs []room.Reaction) {
	q := &a.room.reactions
	now := time.Now()
	q.mu.Lock()
	q.rising = slices.DeleteFunc(q.rising, func(r RoomReaction) bool { return now.Sub(r.At) >= ReactionRises })
	for _, r := range rs {
		q.next++
		q.rising = append(q.rising, RoomReaction{ID: q.next, Name: shownName(r.Name), Mine: r.Mine, Emoji: r.Emoji, At: now})
	}
	if len(q.rising) > maxRising {
		q.rising = slices.Delete(q.rising, 0, len(q.rising)-maxRising)
	}
	q.mu.Unlock()
	a.notifyRooms("")
	time.AfterFunc(ReactionRises+50*time.Millisecond, func() { a.notifyRooms("") })
}

// Reactions returns the reactions that rise now, the oldest first.
func (rs *Rooms) Reactions() []RoomReaction {
	q := &rs.a.room.reactions
	now := time.Now()
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []RoomReaction
	for _, r := range q.rising {
		if now.Sub(r.At) < ReactionRises {
			out = append(out, r)
		}
	}
	return out
}
