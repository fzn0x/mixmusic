package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
)

// feels records the haptics played, as a phone would play them.
func feels(t *testing.T, phone bool) *[]string {
	t.Helper()
	var played []string
	wasFeel, wasPhone := feel, onPhone
	feel = func(kind string) { played = append(played, kind) }
	onPhone = phone
	t.Cleanup(func() { feel, onPhone = wasFeel, wasPhone })
	return &played
}

// TestHaptics ticks under the finger on a phone (#910): as a track is
// liked and no longer, as a row of the queue moves, and as the sleep timer
// is set, from its menu, the track's menu or a command.
func TestHaptics(t *testing.T) {
	played := feels(t, true)
	s := newTestShell(t)
	s.setLiked(testTracks[0], true)
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(testTracks[0].ID) })
	s.setLiked(testTracks[0], false)
	eventually(t, s, "the unlike", func() bool { return !s.a.IsLiked(testTracks[0].ID) })
	open := ui.NewSignal(true)
	s.startSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 15}, open)
	for _, cmd := range s.sleepCommands() {
		if cmd.id == "player.sleep30" {
			cmd.run()
		}
	}
	drain(s)
	want := []string{feelLight, feelSelection, feelSuccess, feelSuccess}
	if !slices.Equal(*played, want) {
		t.Errorf("played %q, want %q", *played, want)
	}
}

// TestNoHapticsOnComputers plays nothing on a computer.
func TestNoHapticsOnComputers(t *testing.T) {
	played := feels(t, false)
	s := newTestShell(t)
	s.setLiked(testTracks[0], true)
	// The library writes the like beside the main thread: it lands before
	// the test's folder goes.
	eventually(t, s, "the like", func() bool { return s.a.IsLiked(testTracks[0].ID) })
	open := ui.NewSignal(true)
	s.startSleep(player.SleepTimer{Mode: player.SleepQueue}, open)
	drain(s)
	if len(*played) != 0 {
		t.Errorf("a computer played %q", *played)
	}
}

// TestQueueDragTicks ticks as a row of the queue drops in its new place,
// on a tablet's wide window.
func TestQueueDragTicks(t *testing.T) {
	played := feels(t, true)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := tester(t, s)
	from, ok := tt.Find(testTracks[4].Title)
	to, ok2 := tt.Find(testTracks[1].Title)
	if !ok || !ok2 {
		t.Fatalf("the queue doesn't list the tracks: %q", tt.Texts())
	}
	tt.Press(pt(from.X+4, from.Y+4), 0)
	for step := float32(1); step <= 8; step++ {
		tt.MoveTo(pt(from.X+4, from.Y+4+(to.Y-from.Y)*step/8))
		tt.Frame()
	}
	tt.Release(pt(to.X+4, to.Y+4))
	tt.Frame()
	s.settle(t, func(st player.State) bool { return st.Queue[1].Track.ID == testTracks[4].ID })
	if !slices.Equal(*played, []string{feelSelection}) {
		t.Errorf("the drop played %q", *played)
	}
}
