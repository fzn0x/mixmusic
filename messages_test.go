package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// undoMessage has s tell a message with a button, which counts its clicks.
func undoMessage(s *shell, tt *ui.Tester, message string, undone *int) {
	s.tellAction(actionToast{message, locales.PlayerUndo(), func() { *undone++ }})
	drain(s)
	tt.Frame()
}

// TestGoToLastMessage gives the focus to the button of the newest message that
// has one by the command, from the palette too, whose closing leaves it there:
// the message stays while it has it, and Enter runs it (#1616).
func TestGoToLastMessage(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/library/mixes")
	run := func() {
		s.runCommand("view.lastMessage")
		drain(s)
		tt.Frame()
	}
	run()
	if !tt.HasText(locales.MessagesNone()) {
		t.Errorf("with no message, the command says nothing: %q", tt.Texts())
	}

	first, second := 0, 0
	undoMessage(s, tt, "Removed Strobe", &first)
	undoMessage(s, tt, "Removed Midnight City", &second)
	s.tell(notice("Saved"))
	drain(s)
	tt.Frame()
	run()
	tt.Advance(time.Minute)
	if !tt.HasText("Removed Midnight City") {
		t.Fatal("the message went while its button had the focus")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if first != 0 || second != 1 || tt.HasText("Removed Midnight City") {
		t.Errorf("Enter ran the first message %d times, the second %d", first, second)
	}

	undoMessage(s, tt, "Removed Strobe", &first)
	s.paletteOpen.Set(true)
	tt.Advance(time.Second)
	tt.Type(locales.CmdViewLastMessage())
	tt.Frame()
	tt.Key(0, ui.KeyDown) // past the search of what was typed
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Advance(time.Second)
	if s.paletteOpen.Peek() {
		t.Fatal("the palette stayed open")
	}
	if !tt.Focused(locales.PlayerUndo()) {
		t.Fatal("from the palette, the message's button doesn't have the focus")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if first != 1 {
		t.Errorf("Enter ran the message %d times", first)
	}
}

// TestMessageClearOfNavigationBar shows a message above a phone's navigation
// bar and above its keyboard, and goes with them as they change (#1781).
func TestMessageClearOfNavigationBar(t *testing.T) {
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = true
	s := newTestShell(t)
	tt := testerOf(t, s, 412, 892)
	s.tellKeyed(ui.Toast{ID: "sleep", Title: "Sleep timer on", Timeout: -1})
	drain(s)
	tt.Frame()
	for _, bar := range []float32{0, 24, 48, 300, 48} {
		tt.SetInsets(24, 0, bar, 0)
		tt.Advance(time.Second)
		b, ok := tt.Find("Sleep timer on")
		if foot := 892 - bar; !ok || b.Y+b.H > foot-16 || b.Y+b.H < foot-40 {
			t.Errorf("with %v of the foot covered, the message is at %v", bar, b)
		}
	}
}

// TestGoToLastOfManyMessages gives the focus to the newest message while more
// wait than the window has room for, and those come back as it goes (#1616).
func TestGoToLastOfManyMessages(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/library/mixes")
	var ran []string
	for _, m := range []string{"one", "two", "three", "four", "five"} {
		s.tellAction(actionToast{"Removed " + m, locales.PlayerUndo(), func() { ran = append(ran, m) }})
		drain(s)
		tt.Frame()
	}
	for range 5 {
		s.runCommand("view.lastMessage")
		drain(s)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		drain(s)
		tt.Frame()
	}
	if want := []string{"five", "four", "three", "two", "one"}; !slices.Equal(ran, want) {
		t.Errorf("the command and Enter ran the messages %q, not %q", ran, want)
	}
}

// TestGoToLastMessageOnGlass gives the focus to the newest message's button in
// the Glass layout, whose messages are panes of its own, told anew too, and in
// the layout chosen after it (#1616).
func TestGoToLastMessageOnGlass(t *testing.T) {
	s := glassShell(t, "glass-dark", false)
	tt := tester(t, s)
	show(s, tt, "/library/mixes")
	undone := 0
	last := func(where string) {
		undoMessage(s, tt, "Removed Strobe", &undone)
		s.runCommand("view.lastMessage")
		drain(s)
		tt.Frame()
		if !tt.Focused(locales.PlayerUndo()) {
			t.Fatalf("%s, the command doesn't give the message's button the focus", where)
		}
	}
	last("on glass")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if undone != 1 {
		t.Errorf("Enter ran the message %d times", undone)
	}

	stop := func(done string) ui.Toast {
		return ui.Toast{ID: "export", Title: done, Action: locales.PlayerUndo(), OnAction: func() { undone++ }}
	}
	s.tellKeyed(stop("One song"))
	drain(s)
	tt.Frame()
	s.runCommand("view.lastMessage")
	drain(s)
	tt.Frame()
	s.tellKeyed(stop("Two songs"))
	drain(s)
	tt.Frame()
	if !tt.HasText("Two songs") || !tt.Focused(locales.PlayerUndo()) {
		t.Error("on glass, the message told anew lost its button's focus")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	s.setPref(func(st *settings.Settings) { st.Layout = settings.LayoutBlend })
	s.restyle()
	drain(s)
	tt.Frame()
	last("in the layout after it")
}

// TestGoToMessageToldAnew gives the focus to the message told last, one that
// showed already, above another, too: as a song taken out of the queue twice, and
// a save that ends with a button (#1616).
func TestGoToMessageToldAnew(t *testing.T) {
	var ran []string
	run := func(tag string) func() { return func() { ran = append(ran, tag) } }
	undo := func(m, tag string) func(*shell) {
		return func(s *shell) { s.tellAction(actionToast{m, locales.PlayerUndo(), run(tag)}) }
	}
	keyed := func(m ui.Toast) func(*shell) { return func(s *shell) { s.tellKeyed(m) } }
	for name, tell := range map[string][]func(*shell){
		"the same words": {undo("Removed Strobe", "old"), undo("Removed Sun", "other"), undo("Removed Strobe", "new")},
		"a save": {keyed(ui.Toast{ID: "save-1", Title: "Looking for 3 of 200", Timeout: -1}), undo("Removed Sun", "other"),
			keyed(ui.Toast{ID: "save-1", Title: "Saved", Action: "Add anyway", OnAction: run("new")})},
	} {
		t.Run(name, func(t *testing.T) {
			ran = nil
			s := newTestShell(t)
			tt := tester(t, s)
			show(s, tt, "/library/mixes")
			for _, fn := range tell {
				fn(s)
				drain(s)
				tt.Frame()
			}
			s.runCommand("view.lastMessage")
			drain(s)
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			drain(s)
			tt.Frame()
			if !slices.Equal(ran, []string{"new"}) {
				t.Errorf("the command and Enter ran the messages %q, not the new one", ran)
			}
		})
	}
}

// TestMessageToldAnewKeepsFocus leaves the focus on the button of a message as
// its words change, as on Stop while an export goes on, and as it's told again
// under another (#1616).
func TestMessageToldAnewKeepsFocus(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	show(s, tt, "/library/mixes")
	stopped, other := 0, 0
	progress := func(title string, d time.Duration) {
		s.tellKeyed(ui.Toast{ID: "export-1", Title: title, Timeout: d, Action: locales.ExportStop(), OnAction: func() { stopped++ }})
		drain(s)
		tt.Frame()
	}
	progress("1 of 3", -1)
	s.runCommand("view.lastMessage")
	drain(s)
	tt.Frame()
	undoMessage(s, tt, "Removed Sun", &other)
	for i, d := range []time.Duration{-1, -1, 0} {
		title := "still " + count(i)
		progress(title, d)
		if !tt.HasText(title) || !tt.Focused(locales.ExportStop()) {
			t.Fatalf("%s: the focus left the message's button", title)
		}
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if stopped != 1 || other != 0 {
		t.Errorf("Enter ran the message %d times, the other one %d", stopped, other)
	}
	// One told anew without the focus doesn't take it.
	progress("again", -1)
	progress("and again", -1)
	if tt.Focused(locales.ExportStop()) {
		t.Error("a message told anew took the focus")
	}
}

// TestMessageStaysForReader keeps a message with a button longer while a screen
// reader runs, and one without as long as ever.
func TestMessageStaysForReader(t *testing.T) {
	for _, phone := range []bool{false, true} {
		for _, reader := range []bool{false, true} {
			w, h := 1280, 800
			if phone {
				asDevice(t, "android", 412, 915)
				w, h = 412, 915
			}
			s := newTestShell(t)
			tt := testerOf(t, s, w, h)
			show(s, tt, "/settings/about")
			if reader {
				read(s, tt)
			}
			undone := 0
			undoMessage(s, tt, "Removed Strobe", &undone)
			s.tellKeyed(ui.Toast{ID: "failed", Title: "Couldn't play", Action: "details", Timeout: failureToastTime})
			s.tell(notice("Saved"))
			drain(s)
			tt.Frame()
			tt.Advance(7 * time.Second)
			if tt.HasText("Saved") || !tt.HasText("Removed Strobe") || !tt.HasText("Couldn't play") {
				t.Errorf("phone %v, reader %v: after 7 s the window shows %q", phone, reader, tt.Texts())
			}
			tt.Advance(8 * time.Second)
			if got := [2]bool{tt.HasText("Removed Strobe"), tt.HasText("Couldn't play")}; got != [2]bool{reader, reader} {
				t.Errorf("phone %v, reader %v: after 15 s the messages with a button show %v", phone, reader, got)
			}
			tt.Advance(20 * time.Second)
			if tt.HasText("Removed Strobe") || tt.HasText("Couldn't play") {
				t.Errorf("phone %v, reader %v: the messages stay for good", phone, reader)
			}
			if phone {
				continue // the zoom is a computer's window's
			}
			s.zoomBy(1)
			drain(s)
			tt.Frame()
			tt.Advance(7 * time.Second)
			if !tt.HasText(locales.ZoomMenuReset()) {
				t.Errorf("reader %v: after 7 s the zoom's message is gone", reader)
			}
			tt.Advance(8 * time.Second)
			if got := tt.HasText(locales.ZoomMenuReset()); got != reader {
				t.Errorf("reader %v: after 15 s the zoom's message shows: %v", reader, got)
			}
		}
	}
}
