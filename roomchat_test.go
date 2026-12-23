package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
)

// TestRoomChatPage has a guest write in the chat from the room's page,
// which the host's page shows; the host react beside its song, which
// rises on its page and comes to the guest, and mute the guest from its
// message's menu, which the guest's page tells; hide chat hides the chat,
// and show chat shows it again.
func TestRoomChatPage(t *testing.T) {
	n := roomtest.New()
	desk := newRoomShell(t, n, "Desk")
	lap := newRoomShell(t, n, "Lap")
	dt, lt := tester(t, desk), tester(t, lap)
	quietRooms(t, desk)
	if err := desk.a.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinByLink(t, desk, dt, lap, lt)
	show(lap, lt, roomsPath)
	untilBoth(t, desk, dt, lap, lt, "the chat on the guest's page", func() bool {
		return lt.HasText("Chat") && lt.HasText("No messages yet: say hello to the room.")
	})
	click(t, lap, lt, "Message the room")
	lt.Type("Hello from Lap")
	drain(lap)
	lt.Frame()
	lt.Key(0, ui.KeyEnter)
	drain(lap)
	lt.Frame()
	show(desk, dt, roomsPath)
	untilBoth(t, desk, dt, lap, lt, "the message on both pages", func() bool {
		return dt.HasText("Hello from Lap") && lt.HasText("Hello from Lap") && lap.rooms.chat.draft.Peek() == ""
	})

	// A reaction beside the song that plays rises on the host's page, and
	// comes to the guest.
	playOn(t, desk, dt)
	until(t, desk, dt, "the reactions beside the song", func() bool {
		_, ok := dt.Find("React with " + room.Reactions[1])
		return ok
	})
	if dt.HasText("Desk") {
		t.Fatal("the host's page names the host before it reacts")
	}
	click(t, desk, dt, "React with "+room.Reactions[1])
	untilBoth(t, desk, dt, lap, lt, "the reaction rising", func() bool {
		rs := lap.a.Rooms().Reactions()
		return dt.HasText("Desk") && len(rs) == 1 && rs[0].Emoji == room.Reactions[1] && rs[0].Name == "Desk"
	})

	// The host mutes the guest from its message's menu.
	click(t, desk, dt, "More for Lap's message")
	if got := dt.Menu(); len(got) < 5 || got[0] != "Reply" || got[2] != "Mute Lap in the chat" || got[3] != "Remove Lap" {
		t.Fatalf("the message's menu is %q", got)
	}
	if err := dt.ChooseMenuItem("Mute Lap in the chat"); err != nil {
		t.Fatal(err)
	}
	drain(desk)
	untilBoth(t, desk, dt, lap, lt, "the guest muted", func() bool {
		return lt.HasText("Desk muted you in the chat") && dt.HasText("Lap · muted")
	})
	if _, ok := lt.Find("Message the room"); ok {
		t.Error("a muted guest has the text field")
	}
	click(t, desk, dt, "Unmute Lap in the chat")
	untilBoth(t, desk, dt, lap, lt, "the guest unmuted", func() bool {
		_, ok := lt.Find("Message the room")
		return ok && !dt.HasText("Lap · muted")
	})

	// Hiding the chat hides it, and its reactions, until shown again.
	click(t, lap, lt, "hide chat")
	until(t, lap, lt, "the chat hidden", func() bool {
		return lt.HasText("The chat and the reactions are hidden.") && !lt.HasText("Hello from Lap") && !lap.set.RoomChat
	})
	if _, ok := lt.Find("React with " + room.Reactions[1]); ok {
		t.Error("the reactions show with the chat hidden")
	}
	if lap.svc.Preferences.Get().RoomChat {
		t.Error("hiding the chat isn't kept")
	}
	click(t, lap, lt, "show chat")
	until(t, lap, lt, "the chat shown", func() bool { return lt.HasText("Hello from Lap") && lap.svc.Preferences.Get().RoomChat })
}

// playOn has s play a song, which the room's page shows.
func playOn(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	s.p.PlayTracks(testTracks[:1], 0)
	until(t, s, tt, "the song playing", func() bool { _, ok := s.st.Current(); return ok })
}

// TestRoomShowChatRow keeps Show chat, in Settings › Desktop.
func TestRoomShowChatRow(t *testing.T) {
	n := roomtest.New()
	s := newRoomShell(t, n, "Desk")
	tt := tester(t, s)
	show(s, tt, "/settings/desktop")
	if !tt.HasText("Show chat") {
		t.Fatalf("Settings › Desktop doesn't show Show chat: %q", tt.Texts())
	}
	toggle(t, s, tt, "Show chat", "The chat of the room you host or join, and the emoji reactions that rise over the song that plays. Off, you only listen.")
	if s.svc.Preferences.Get().RoomChat {
		t.Fatal("Show chat stays on")
	}
}
