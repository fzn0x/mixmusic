package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/player"
)

// TestOrientationsOf holds a phone's screen upright and lets a tablet's
// turn (#895), by the screen's smaller side, either way the screen is held.
func TestOrientationsOf(t *testing.T) {
	upright, free := mygo.OrientationPortrait, mygo.OrientationAny
	for _, c := range []struct {
		name string
		w, h int
		want mygo.Orientation
	}{
		{"a small iPhone", 375, 667, upright},
		{"a large iPhone, on its side", 956, 440, upright},
		{"an Android phone", 412, 915, upright},
		{"a phone's widest", 599, 1000, upright},
		{"a tablet's narrowest", 600, 960, free},
		{"a foldable, open", 841, 701, free},
		{"an iPad mini", 744, 1133, free},
		{"an Android tablet, on its side", 1280, 800, free},
	} {
		if got := orientationsOf(c.w, c.h, false); got != c.want {
			t.Errorf("%s, %d by %d: the screen may turn %v, want %v", c.name, c.w, c.h, got, c.want)
		}
		// The lyrics stage turns any screen (#916).
		if got := orientationsOf(c.w, c.h, true); got != free {
			t.Errorf("%s, %d by %d, with the lyrics stage: the screen may turn %v", c.name, c.w, c.h, got)
		}
	}
}

// screenTurns is a shell on a device whose screen is screen's, which
// records how MixMusic asks its screen to turn: ready tells whether MyGo
// can tell the screen's size yet.
func screenTurns(t *testing.T, phone bool, screen *[2]int, ready *bool) (*shell, *[]mygo.Orientation) {
	t.Helper()
	var asked []mygo.Orientation
	wasScreen, wasSet, wasPhone := screenSize, setOrientations, onPhone
	screenSize = func() (int, int, bool) { return screen[0], screen[1], *ready }
	setOrientations = func(o mygo.Orientation) { asked = append(asked, o) }
	onPhone = phone
	t.Cleanup(func() { screenSize, setOrientations, onPhone = wasScreen, wasSet, wasPhone })
	return newTestShell(t), &asked
}

// TestPhoneHeldUpright holds a phone's screen upright as its window first
// shows (#895), and asks once: the keyboard, which makes the window
// shorter, asks again of the screen but not of the system. A foldable
// opened turns any way, and closed is upright again. Before MyGo can tell
// the screen's size, the window asks nothing, and asks once it can.
func TestPhoneHeldUpright(t *testing.T) {
	screen, ready := [2]int{390, 844}, false
	s, asked := screenTurns(t, true, &screen, &ready)
	tt := testerOf(t, s, 390, 844)
	tt.Frame()
	if len(*asked) != 0 {
		t.Fatalf("before MyGo told the screen's size, MixMusic asked %v", *asked)
	}
	ready = true
	tt.Frame()
	tt.Frame()
	upright, free := mygo.OrientationPortrait, mygo.OrientationAny
	if want := []mygo.Orientation{upright}; !slices.Equal(*asked, want) {
		t.Fatalf("a phone's screen was asked %v, want %v", *asked, want)
	}
	tt.Resize(390, 500)
	tt.Frame()
	if want := []mygo.Orientation{upright}; !slices.Equal(*asked, want) {
		t.Errorf("with the keyboard up, the screen was asked %v, want %v", *asked, want)
	}
	screen = [2]int{841, 701}
	tt.Resize(841, 701)
	tt.Frame()
	if want := []mygo.Orientation{upright, free}; !slices.Equal(*asked, want) {
		t.Errorf("a foldable opened was asked %v, want %v", *asked, want)
	}
	screen = [2]int{390, 844}
	tt.Resize(390, 844)
	tt.Frame()
	if want := []mygo.Orientation{upright, free, upright}; !slices.Equal(*asked, want) {
		t.Errorf("a foldable closed again was asked %v, want %v", *asked, want)
	}
}

// TestTabletAndComputerTurnFreely asks nothing of a tablet's screen, which
// turns any way as the system's own, held either way, nor of a computer's,
// nor of a TV's, whose smaller side is a phone's (#1013).
func TestTabletAndComputerTurnFreely(t *testing.T) {
	t.Run("tablet", func(t *testing.T) {
		screen, ready := [2]int{800, 1280}, true
		s, asked := screenTurns(t, true, &screen, &ready)
		tt := testerOf(t, s, 800, 1280)
		screen = [2]int{1280, 800}
		tt.Resize(1280, 800)
		tt.Frame()
		if len(*asked) != 0 {
			t.Errorf("a tablet's screen was asked %v", *asked)
		}
	})
	t.Run("computer", func(t *testing.T) {
		screen, ready := [2]int{390, 844}, true
		s, asked := screenTurns(t, false, &screen, &ready)
		tt := testerOf(t, s, 390, 844)
		tt.Frame()
		if len(*asked) != 0 {
			t.Errorf("a computer's screen was asked %v", *asked)
		}
	})
	t.Run("tv", func(t *testing.T) {
		was := television
		television = func() bool { return true }
		t.Cleanup(func() { television = was })
		screen, ready := [2]int{960, 540}, true
		s, asked := screenTurns(t, true, &screen, &ready)
		tt := testerOf(t, s, 960, 540)
		tt.Frame()
		if len(*asked) != 0 {
			t.Errorf("a TV's screen was asked %v", *asked)
		}
	})
}

// TestLyricsStageTurnsThePhone lets a phone's screen turn every way while
// the lyrics stage shows (#916), which stays as the phone turns on its side
// and its window lays out two panes beneath; closed, the phone is upright
// again. A tablet, which turns freely, is asked nothing more.
func TestLyricsStageTurnsThePhone(t *testing.T) {
	upright, free := mygo.OrientationPortrait, mygo.OrientationAny
	screen, ready := [2]int{390, 844}, true
	s, asked := screenTurns(t, true, &screen, &ready)
	s.p.PlayTracks(testTracks[:1], 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 390, 844)
	tt.Frame()
	s.toggleStage()
	tt.Frame()
	if want := []mygo.Orientation{upright, free}; !slices.Equal(*asked, want) {
		t.Fatalf("with the lyrics stage, the screen was asked %v, want %v", *asked, want)
	}
	screen = [2]int{844, 390}
	tt.Resize(844, 390)
	tt.Frame()
	if !s.stageOpen().Peek() || s.phone.on {
		t.Errorf("on its side: the stage open %v, the phone's layout %v", s.stageOpen().Peek(), s.phone.on)
	}
	if want := []mygo.Orientation{upright, free}; !slices.Equal(*asked, want) {
		t.Errorf("turned on its side, the screen was asked %v, want %v", *asked, want)
	}
	s.toggleStage()
	tt.Frame()
	if want := []mygo.Orientation{upright, free, upright}; !slices.Equal(*asked, want) {
		t.Errorf("the stage closed, the screen was asked %v, want %v", *asked, want)
	}

	t.Run("tablet", func(t *testing.T) {
		screen, ready := [2]int{820, 1180}, true
		s, asked := screenTurns(t, true, &screen, &ready)
		s.p.PlayTracks(testTracks[:1], 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		tt := testerOf(t, s, 820, 1180)
		tt.Frame()
		s.toggleStage()
		tt.Frame()
		s.toggleStage()
		tt.Frame()
		if len(*asked) != 0 {
			t.Errorf("a tablet, which turns freely, was asked %v", *asked)
		}
	})
}
