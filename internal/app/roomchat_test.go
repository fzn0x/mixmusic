package app

import (
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
)

// chatText are the words of the lines of a room's chat, in their order.
func chatText(ch RoomChat) []string {
	var out []string
	for _, l := range ch.Lines {
		out = append(out, l.Text)
	}
	return out
}

// untilChat waits for the chat of a's room to show what ok wants.
func untilChat(t *testing.T, a *App, what string, ok func(RoomChat) bool) RoomChat {
	t.Helper()
	var ch RoomChat
	until(t, what, func() bool { ch = a.Rooms().Chat(); return ok(ch) })
	return ch
}

// TestRoomChat has a guest and its host write to each other and react,
// and the host mute the guest, which it is told, and unmute it.
func TestRoomChat(t *testing.T) {
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	lapNotes := roomNotes(t, lap.App)
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	untilChat(t, lap.App, "the chat on", func(ch RoomChat) bool { return ch.On && !ch.Hosts && ch.Host == "Desk" })
	if err := lap.Rooms().Say("Hi from the sofa", 0); err != nil {
		t.Fatal(err)
	}
	// The next waits, as the host takes one a second.
	if err := lap.Rooms().Say("Again", 0); !errors.Is(err, errChatTooFast) {
		t.Fatalf("a second message at once: %v", err)
	}
	lapKey := lap.opts.Remote.Identity.Fingerprint().String()
	got := untilChat(t, desk.App, "the guest's message on the host", func(ch RoomChat) bool { return len(ch.Lines) == 1 })
	if l := got.Lines[0]; l.Text != "Hi from the sofa" || l.Name != "Lap" || l.Mine || l.Key != lapKey || !got.Hosts {
		t.Fatalf("the host shows %+v", got)
	}
	if err := desk.Rooms().Say("Welcome", got.Lines[0].ID); err != nil {
		t.Fatal(err)
	}
	mine := untilChat(t, lap.App, "both messages on the guest", func(ch RoomChat) bool { return len(ch.Lines) == 2 })
	if a, b := mine.Lines[0], mine.Lines[1]; !a.Mine || !b.Host || b.Reply == nil || b.Reply.Text != "Hi from the sofa" || b.Key != "" {
		t.Fatalf("the guest shows %+v", mine.Lines)
	}
	if err := desk.Rooms().React(room.Reactions[0]); err != nil {
		t.Fatal(err)
	}
	until(t, "the reaction rising on the guest", func() bool {
		rs := lap.Rooms().Reactions()
		return len(rs) == 1 && rs[0].Emoji == room.Reactions[0] && rs[0].Name == "Desk" && !rs[0].Mine
	})
	if rs := desk.Rooms().Reactions(); len(rs) != 1 || !rs[0].Mine {
		t.Fatalf("the host shows its own reaction as %+v", rs)
	}

	desk.Rooms().Mute(lapKey)
	toldNote(t, lapNotes, "Desk muted you in the chat")
	untilChat(t, lap.App, "muted", func(ch RoomChat) bool { return ch.Muted })
	if h, _ := desk.Rooms().Hosted(); len(h.Guests) != 1 || !h.Guests[0].Muted {
		t.Fatalf("the host's guests %+v", h.Guests)
	}
	if ch := desk.Rooms().Chat(); !ch.Lines[0].Muted {
		t.Fatal("the host's chat doesn't show the guest muted")
	}
	if err := lap.Rooms().Say("let me", 0); !errors.Is(err, errChatMuted) || RoomErrorText(err) != "The host muted you in the chat" {
		t.Fatalf("a muted guest said: %v", err)
	}
	desk.Rooms().Unmute(lapKey)
	toldNote(t, lapNotes, "Desk lets you write in the chat again")
	untilChat(t, lap.App, "unmuted", func(ch RoomChat) bool { return !ch.Muted })

	// Leaving, the guest keeps nothing of the chat.
	lap.Rooms().Leave()
	if ch := lap.Rooms().Chat(); ch.On || len(ch.Lines) != 0 {
		t.Fatalf("the chat stays after leaving: %+v", ch)
	}
	// Ending the room, the host keeps nothing either.
	desk.Rooms().End()
	if ch := desk.Rooms().Chat(); ch.On || len(ch.Lines) != 0 {
		t.Fatalf("the chat stays after the room ended: %+v", ch)
	}
}

// TestRoomChatMoves keeps the chat as the room moves to a guest: the new
// host shows it, the old host and the other guest keep it, once each, and
// the guest muted stays muted.
func TestRoomChatMoves(t *testing.T) {
	n := roomtest.New()
	desk := newRoomApp(t, n, "Desk")
	lap := newRoomApp(t, n, "Lap")
	tab := newRoomApp(t, n, "Tab")
	dp := desk.GoPlayer()
	dp.PlayTracks(tracksOf("a", "b"), 0)
	waitPlayer(t, dp, "a playing", func(s player.State) bool { return s.Playing })
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	hosted, _ := desk.Rooms().Hosted()
	if err := tab.Rooms().OpenLink(hosted.Link); err != nil {
		t.Fatal(err)
	}
	untilGuest(t, tab.App, "the preview", func(v GuestView) bool { return v.Step == RoomPreview })
	tab.Rooms().Join()
	untilGuest(t, tab.App, "the room", func(v GuestView) bool { return v.Step == RoomIn && v.HasState })
	desk.Rooms().Say("one", 0)
	lap.Rooms().Say("two", 0)
	for _, g := range []*roomApp{lap, tab} {
		untilChat(t, g.App, g.opts.Remote.Name+" told both", func(ch RoomChat) bool { return len(ch.Lines) == 2 })
	}
	tabKey := tab.opts.Remote.Identity.Fingerprint().String()
	desk.Rooms().Mute(tabKey)
	untilChat(t, tab.App, "Tab muted", func(ch RoomChat) bool { return ch.Muted })

	lapKey := lap.opts.Remote.Identity.Fingerprint().String()
	if err := desk.Rooms().MakeHost(lapKey); err != nil {
		t.Fatal(err)
	}
	answerHost(t, lap, true)
	until(t, "Lap hosting", func() bool { _, ok := lap.Rooms().Hosted(); return ok })
	ch := untilChat(t, lap.App, "the chat on the new host", func(ch RoomChat) bool { return ch.Hosts && len(ch.Lines) == 2 })
	if !ch.Lines[1].Mine || ch.Lines[0].Mine || ch.Lines[0].Text != "one" {
		t.Fatalf("the new host shows %+v", ch.Lines)
	}
	for _, g := range []*roomApp{desk, tab} {
		untilGuest(t, g.App, g.opts.Remote.Name+" in Lap's room", func(v GuestView) bool { return v.Step == RoomIn && v.Host == "Lap" })
	}
	lap.Rooms().Say("three", 0)
	for _, g := range []*roomApp{desk, tab} {
		got := untilChat(t, g.App, g.opts.Remote.Name+" told the new host's message", func(ch RoomChat) bool { return len(ch.Lines) >= 3 })
		if text := chatText(got); len(text) != 3 || text[0] != "one" || text[1] != "two" || text[2] != "three" {
			t.Fatalf("%s shows %q", g.opts.Remote.Name, text)
		}
	}
	if !tab.Rooms().Chat().Muted {
		t.Fatal("Tab isn't muted after the move")
	}
	if h, _ := lap.Rooms().Hosted(); !slicesMuted(h.Guests, tabKey) {
		t.Fatalf("the new host's guests %+v", h.Guests)
	}
}

// slicesMuted reports whether the guest of key is among ms, muted.
func slicesMuted(ms []RoomMember, key string) bool {
	for _, m := range ms {
		if m.Key == key {
			return m.Muted
		}
	}
	return false
}
