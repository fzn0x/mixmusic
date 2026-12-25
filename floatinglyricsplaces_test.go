package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestFloatingLyricsCommands shows or hides the floating lyrics, and locks
// or unlocks them, from the command palette, whose commands are those the
// global shortcuts of the same IDs run, named alike.
func TestFloatingLyricsCommands(t *testing.T) {
	s := newTestShell(t)
	run := func(id string) {
		t.Helper()
		for _, cmd := range s.commands() {
			if cmd.id == id {
				cmd.run()
				return
			}
		}
		t.Fatalf("no command %s", id)
	}
	run("view.floatingLyrics")
	run("view.floatingLyricsLock")
	if got := s.svc.Preferences.Get(); !got.FloatingLyrics || !got.FloatingLyricsLocked {
		t.Errorf("the commands left them on %v, locked %v", got.FloatingLyrics, got.FloatingLyricsLocked)
	}
	titles := map[string]string{}
	for _, cmd := range s.commands() {
		titles[cmd.id] = cmd.title
	}
	for _, gc := range app.GlobalCommands {
		if id := gc.ID; slices.Contains([]string{"view.floatingLyrics", "view.floatingLyricsLock"}, id) && globalCommandTitle(gc) != titles[id] {
			t.Errorf("the global shortcut of %s is %q, the command %q", id, globalCommandTitle(gc), titles[id])
		}
	}
}

// TestFloatingLyricsElsewhere shows and locks the floating lyrics from the
// mini player's menu, checked as they are, and shows and hides them from
// the button of the lyrics panel.
func TestFloatingLyricsElsewhere(t *testing.T) {
	s := newTestShell(t)
	s.loads["lyrics:"+testTracks[0].ID] = &loaded[lyrics.Lyrics]{done: true, value: floatingSong}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	mini := newTester(t, s, s.miniView, 420, 132)
	mini.Frame()
	mini.RightClickAt(pt(10, 10))
	if menu := mini.Menu(); !slices.Contains(menu, "Floating lyrics") || !slices.Contains(menu, "Lock floating lyrics") {
		t.Fatalf("the mini player's menu holds %q", menu)
	}
	if err := mini.ChooseMenuItem("Floating lyrics"); err != nil {
		t.Fatal(err)
	}
	drain(s)
	if !s.svc.Preferences.Get().FloatingLyrics {
		t.Fatal("the mini player's menu didn't show them")
	}

	tt := testerOf(t, s, 1280, 800)
	s.showPanel("lyrics")
	drain(s)
	tt.Frame()
	if info, ok := tt.AccessNamed("Floating lyrics"); !ok || !info.Checked {
		t.Fatalf("the lyrics panel's button isn't checked: %+v, %v", info, ok)
	}
	click(t, s, tt, "Floating lyrics")
	if s.svc.Preferences.Get().FloatingLyrics {
		t.Error("the lyrics panel's button didn't hide them")
	}
	// The button follows its own click, and what else shows them, while the
	// same song plays.
	if turnedOn(tt, "Floating lyrics") {
		t.Error("the button reads as on once its click hid them")
	}
	s.toggleFloatingLyrics()
	drain(s)
	tt.Frame()
	if !turnedOn(tt, "Floating lyrics") {
		t.Error("the button reads as off once a shortcut showed them")
	}
}
