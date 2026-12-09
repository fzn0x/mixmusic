package room

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// fakeChat is what a host's app is told of its room's chat.
type fakeChat struct {
	mu        sync.Mutex
	said      []ChatMessage
	reactions []Reaction
}

func (f *fakeChat) saidNow() []ChatMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ChatMessage(nil), f.said...)
}

func (f *fakeChat) reactionsNow() []Reaction {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Reaction(nil), f.reactions...)
}

// newChatRoom is a room whose host's app is told of its chat in f.
func newChatRoom(t *testing.T) (*testRoom, *fakeChat) {
	t.Helper()
	f := &fakeChat{}
	r := newTestRoomWith(t, func(s *Server) {
		s.Guests = &Guests{
			Said: func(m ChatMessage) {
				f.mu.Lock()
				f.said = append(f.said, m)
				f.mu.Unlock()
			},
			Reacted: func(r Reaction) {
				f.mu.Lock()
				f.reactions = append(f.reactions, r)
				f.mu.Unlock()
			},
		}
	})
	return r, f
}

// told waits for the next messages of the chat on ch.
func told(t *testing.T, ch <-chan Event) []ChatMessage {
	t.Helper()
	return next(t, ch, ChatTold).Chat
}

// TestChatToAll tells what a guest says to every member, the host's app
// too, each told whether it said it, and what the host says to its
// guests, as the host's.
func TestChatToAll(t *testing.T) {
	r, f := newChatRoom(t)
	ana := newGuest(t, "Ana")
	sa, sb := r.join(ana), r.join(newGuest(t, "Bo"))
	if !sa.HostChats() {
		t.Fatal("the host doesn't chat")
	}
	ca, cb := events(sa), events(sb)
	if err := sa.Say("  Hello\troom  ", 0); err != nil {
		t.Fatal(err)
	}
	a, b := told(t, ca), told(t, cb)
	if len(a) != 1 || a[0].Text != "Hello room" || a[0].Name != "Ana" || !a[0].Mine || a[0].Host || a[0].ID == 0 {
		t.Fatalf("Ana was told %+v", a)
	}
	if len(b) != 1 || b[0].Mine || b[0].ID != a[0].ID || b[0].At.IsZero() || b[0].Key != (remote.Fingerprint{}) {
		t.Fatalf("Bo was told %+v", b)
	}
	waitFor(t, "the host's app told", func() bool { return len(f.saidNow()) == 1 })
	if got := f.saidNow()[0]; got.Text != "Hello room" || got.Mine || got.Key != ana.Identity.Fingerprint() {
		t.Fatalf("the host's app was told %+v", got)
	}
	if !r.server.Say("Welcome, both", 0) {
		t.Fatal("the host said nothing")
	}
	if got := told(t, cb); len(got) != 1 || !got[0].Host || got[0].Name != "Desk" || got[0].Mine {
		t.Fatalf("Bo was told %+v of the host", got)
	}
	kept := r.server.Chat()
	if len(kept) != 2 || kept[0].Mine || !kept[1].Mine || kept[0].Key != ana.Identity.Fingerprint() {
		t.Fatalf("the host keeps %+v", kept)
	}
	if r.server.Say(" \x07 ", 0) {
		t.Fatal("the host said nothing but a control character")
	}
}

// TestChatLateJoiner tells a guest that joins late the last chatTold
// messages, the oldest first.
func TestChatLateJoiner(t *testing.T) {
	r, _ := newChatRoom(t)
	for i := range chatTold + 10 {
		r.server.Say(fmt.Sprintf("message %d", i), 0)
	}
	g := newGuest(t, "Ana")
	ch := make(chan Event, 256)
	s := r.joinWatching(g, ch)
	got := told(t, ch)
	if len(got) != chatTold || got[0].Text != "message 10" || got[len(got)-1].Text != fmt.Sprintf("message %d", chatTold+9) {
		t.Fatalf("a late joiner was told %d messages, from %q", len(got), got[0].Text)
	}
	if s.Muted() {
		t.Fatal("a guest joins muted")
	}
	// The session keeps them, for whoever watches it later.
	if kept := s.Chat(); len(kept) != chatTold || kept[0].ID != got[0].ID {
		t.Fatalf("the session keeps %d messages", len(kept))
	}
}

// joinWatching knocks with the code and joins, with ch told the session's
// events from the start, as the host tells the chat once the guest is in.
func (r *testRoom) joinWatching(g *Guest, ch chan Event) *Session {
	r.t.Helper()
	s, err := g.Knock(context.Background(), r.addr, nil, []byte("ABC123"), false)
	if err != nil {
		r.t.Fatalf("%s knocking: %v", g.Name, err)
	}
	s.Watch(func(e Event) {
		select {
		case ch <- e:
		default:
		}
	})
	if err := s.Join(context.Background()); err != nil {
		r.t.Fatalf("%s joining: %v", g.Name, err)
	}
	r.t.Cleanup(s.Close)
	return s
}

// TestChatOnceASecond refuses a guest's second message within a second,
// and takes the next after it.
func TestChatOnceASecond(t *testing.T) {
	r, f := newChatRoom(t)
	s := r.join(newGuest(t, "Ana"))
	ch := events(s)
	s.Say("one", 0)
	s.Say("two", 0)
	if e := next(t, ch, ChatRefused); e.Reason != TooMany {
		t.Fatalf("refused for %q", e.Reason)
	}
	time.Sleep(chatEvery)
	s.Say("three", 0)
	waitFor(t, "the third message", func() bool { return len(f.saidNow()) == 2 })
	if got := f.saidNow(); got[0].Text != "one" || got[1].Text != "three" {
		t.Fatalf("the host took %+v", got)
	}
}

// TestChatMute keeps a muted guest from writing or reacting, tells it so,
// as it comes back too, and lets it again once unmuted.
func TestChatMute(t *testing.T) {
	r, f := newChatRoom(t)
	ana := newGuest(t, "Ana")
	s := r.join(ana)
	ch := events(s)
	r.server.Mute(ana.Identity.Fingerprint())
	next(t, ch, ChatMutedChanged)
	if !s.Muted() {
		t.Fatal("the guest isn't told it's muted")
	}
	if got := r.server.MutedKeys(); len(got) != 1 || got[0] != ana.Identity.Fingerprint() {
		t.Fatalf("muted %v", got)
	}
	s.Say("let me speak", 0)
	if e := next(t, ch, ChatRefused); e.Reason != ChatMuted {
		t.Fatalf("refused for %q", e.Reason)
	}
	s.React(Reactions[0])
	// It comes back muted.
	s.Close()
	back, err := ana.Rejoin(context.Background(), r.addr, r.key)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(back.Close)
	waitFor(t, "muted as it came back", back.Muted)
	bch := events(back)
	r.server.Unmute(ana.Identity.Fingerprint())
	next(t, bch, ChatMutedChanged)
	if back.Muted() {
		t.Fatal("the guest is still muted")
	}
	back.Say("thanks", 0)
	waitFor(t, "the message once unmuted", func() bool { return len(f.saidNow()) == 1 })
	if len(f.reactionsNow()) != 0 || f.saidNow()[0].Text != "thanks" {
		t.Fatalf("the host took %+v and %+v", f.saidNow(), f.reactionsNow())
	}
}

// TestChatReply quotes the start of the message a reply answers, and no
// message the host doesn't keep.
func TestChatReply(t *testing.T) {
	r, _ := newChatRoom(t)
	s := r.join(newGuest(t, "Ana"))
	ch := events(s)
	long := strings.Repeat("é", quoteLength+20)
	r.server.Say(long, 0)
	first := told(t, ch)[0]
	s.Say("so true", first.ID)
	got := told(t, ch)[0]
	if q := got.Reply; q == nil || q.ID != first.ID || q.Name != "Desk" || q.Text != strings.Repeat("é", quoteLength) {
		t.Fatalf("the reply quotes %+v", got.Reply)
	}
	time.Sleep(chatEvery)
	s.Say("to nothing", 12345)
	if got := told(t, ch)[0]; got.Reply != nil || got.Text != "to nothing" {
		t.Fatalf("a reply to no message: %+v", got)
	}
}

// TestReactions tells a guest's reaction to all, refuses what isn't one,
// and takes reactionsAtOnce at once.
func TestReactions(t *testing.T) {
	r, f := newChatRoom(t)
	sa, sb := r.join(newGuest(t, "Ana")), r.join(newGuest(t, "Bo"))
	cb := events(sb)
	if err := sa.f.Send(message{Type: "react", Emoji: "💩"}, time.Second); err != nil {
		t.Fatal(err)
	}
	for range reactionsAtOnce + 2 {
		sa.React(Reactions[1])
	}
	var got []Reaction
	for len(got) < reactionsAtOnce {
		got = append(got, next(t, cb, Reacted).Reactions...)
	}
	if got[0].Emoji != Reactions[1] || got[0].Name != "Ana" || got[0].Mine {
		t.Fatalf("Bo was told %+v", got)
	}
	waitFor(t, "the host's app told", func() bool { return len(f.reactionsNow()) == reactionsAtOnce })
	time.Sleep(200 * time.Millisecond)
	if n := len(f.reactionsNow()); n != reactionsAtOnce {
		t.Fatalf("the host took %d reactions at once", n)
	}
	r.server.React(Reactions[0])
	if got := next(t, cb, Reacted).Reactions; len(got) != 1 || !got[0].Host || got[0].Name != "Desk" {
		t.Fatalf("Bo was told %+v of the host", got)
	}
	if r.server.React("x") {
		t.Fatal("the host reacted with what isn't a reaction")
	}
}

// TestCleanChat keeps a message's words: tabs and line breaks as spaces,
// without the other control characters or the marks that turn the way
// text runs, MaxChat characters at most.
func TestCleanChat(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"  hi\nthere\r\n", "hi there"},
		{"a\x00b\x1bc\x7fd\u0085e", "abcde"},
		{"‮evil‬ ⁦x⁩", "evil x"},
		{"bad \xff byte", "bad  byte"},
		{"👨‍👩‍👧 family", "👨‍👩‍👧 family"},
		{strings.Repeat("ü", MaxChat+5), strings.Repeat("ü", MaxChat)},
	} {
		if got := CleanChat(tc.in); got != tc.want {
			t.Errorf("CleanChat(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestChatToldCleaned cleans what a host tells of its chat: a message of
// no text, or of no ID, goes, and its names and words are cleaned.
func TestChatToldCleaned(t *testing.T) {
	got := cleanChat([]ChatMessage{
		{ID: 1, Name: "‮Ana", Text: "hi\x07", Reply: &ChatQuote{ID: 9, Name: "", Text: strings.Repeat("a", 300)}},
		{ID: 2, Name: "Bo", Text: " \x07 "},
		{ID: 0, Name: "Cy", Text: "no ID"},
	})
	if len(got) != 1 || got[0].Name != "Ana" || got[0].Text != "hi" || got[0].Reply.Name != Unnamed || len(got[0].Reply.Text) != quoteLength {
		t.Fatalf("cleaned %+v", got)
	}
}

// TestChatWaitsAsOne keeps the messages of the chat that wait to go to a
// guest in one place of its queue, however many, as a busy room would
// otherwise drop it as slow.
func TestChatWaitsAsOne(t *testing.T) {
	c := &conn{out: make(chan message, outQueue), gone: make(chan struct{})}
	for i := range chatKept + 30 {
		c.tellChat(ChatMessage{ID: int64(i + 1), Text: "x"})
		c.tellReaction(Reaction{Emoji: Reactions[0]})
	}
	if n := len(c.out); n != 2 {
		t.Fatalf("%d places of the queue taken", n)
	}
	m := <-c.out
	c.chat.fill(&m)
	if len(m.Chat) != chatKept || m.Chat[0].ID != 31 {
		t.Fatalf("%d messages went, from %d", len(m.Chat), m.Chat[0].ID)
	}
	m = <-c.out
	c.chat.fill(&m)
	if len(m.Reactions) != maxReactionsDue {
		t.Fatalf("%d reactions went", len(m.Reactions))
	}
	c.tellChat(ChatMessage{ID: 500})
	if len(c.out) != 1 {
		t.Fatal("a message after those went takes no place")
	}
}

// TestKeepChat starts a room that moved here with the chat its new host
// kept as a guest: its user's own messages are the host's, and a guest
// that joins is told them.
func TestKeepChat(t *testing.T) {
	r, _ := newChatRoom(t)
	r.server.KeepChat([]ChatMessage{{ID: 7, Name: "Ana", Text: "before"}, {ID: 8, Name: "Desk", Text: "mine", Mine: true}})
	kept := r.server.Chat()
	if len(kept) != 2 || kept[0].Mine || !kept[1].Mine {
		t.Fatalf("kept %+v", kept)
	}
	ch := make(chan Event, 64)
	r.joinWatching(newGuest(t, "Bo"), ch)
	if got := told(t, ch); len(got) != 2 || got[0].ID != 7 || got[1].Mine {
		t.Fatalf("Bo was told %+v", got)
	}
}

// TestMutedMove passes the keys muted on to the room a move goes to, those
// of the guests here first, in a message the protocol takes.
func TestMutedMove(t *testing.T) {
	r, _ := newChatRoom(t)
	ana := newGuest(t, "Ana")
	sa := r.join(ana)
	r.server.Mute(ana.Identity.Fingerprint())
	for range MaxGuests + 5 {
		id, _ := remote.NewIdentity()
		r.server.Mute(id.Fingerprint())
	}
	r.server.mu.Lock()
	muted := r.server.mutedMembers()
	r.server.mu.Unlock()
	if len(muted) != MaxGuests || muted[0].Key != ana.Identity.Fingerprint() || muted[0].Name != "Ana" {
		t.Fatalf("%d muted pass on, the first %+v", len(muted), muted[0])
	}
	long := strings.Repeat("\U0001F600", MaxName)
	all := make([]Seat, maxBlocked)
	for i := range all {
		id, _ := remote.NewIdentity()
		all[i] = Seat{Key: id.Fingerprint().String(), Name: long}
	}
	data, err := json.Marshal(message{Type: "host", Seats: all[:MaxGuests+1], Blocked: all, Muted: all[:MaxGuests]})
	if err != nil || len(data) > remote.MaxMessage {
		t.Fatalf("the host message takes %d bytes: %v", len(data), err)
	}
	ch := events(sa)
	bo := newGuest(t, "Bo")
	r.join(bo)
	opened := hostAsApp(t, ana, sa)
	if err := r.server.MakeHost(ana.Identity.Fingerprint(), func(Move, error) {}); err != nil {
		t.Fatal(err)
	}
	if e := next(t, ch, HostAsked); len(e.Seats.Muted) != MaxGuests || e.Seats.Muted[0].Key != ana.Identity.Fingerprint() {
		t.Fatalf("asked to host with %d muted", len(e.Seats.Muted))
	}
	srv := <-opened
	// The new room takes its seats, the mutes among them, as Serve starts,
	// on a goroutine of its own, before it lets anyone in.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		got := srv.MutedKeys()
		if len(got) == MaxGuests {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the new room mutes %d", len(got))
		}
	}
}
