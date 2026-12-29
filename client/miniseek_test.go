package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// TestMiniSeek seeks from the mini player's progress: a click, with the
// time under the pointer above it, and its arrow keys.
func TestMiniSeek(t *testing.T) {
	s := playing(t)
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	r, ok := tt.Find("Seek")
	if !ok || r.Y+r.H != 132 || r.W != 420 {
		t.Fatalf("the progress is at %+v (%v), not along the foot", r, ok)
	}
	if a, _ := tt.AccessNamed("Seek"); a.Role != ui.RoleSlider || a.Value != "0:00 of 3:31" {
		t.Errorf("screen readers see the progress as %+v", a)
	}
	tt.MoveTo(pt(r.X+r.W/4, r.Y+r.H/2))
	tt.Frame()
	if !tt.HasText("0:52") {
		t.Errorf("hovering a quarter of the progress doesn't show its time: %q", tt.Texts())
	}
	tt.ClickAt(pt(r.X+r.W/2, r.Y+r.H/2))
	drain(s)
	s.settle(t, func(st player.State) bool { return st.Position > 100*time.Second && st.Position < 110*time.Second })
	tt.MoveTo(pt(4, 4))
	tt.Frame()
	if tt.HasText("0:52") {
		t.Errorf("the time stays once the pointer left the progress: %q", tt.Texts())
	}
	tabTo(t, tt, "Seek", "")
	was := s.p.State().Position
	tt.Key(0, ui.KeyRight)
	s.settle(t, func(st player.State) bool { return st.Position > was })
}

// TestMiniSeekFinger drags the seek line of an iPad's mini player by a
// finger that comes back past where it landed, a little lower: the line
// follows it, and seeks as it lifts (#1584).
func TestMiniSeekFinger(t *testing.T) {
	asDevice(t, "ios", 820, 1180)
	s := playing(t)
	tt, _ := miniAt(t, s, 100, 100, 420, 132)
	a, ok := tt.AccessByRole(ui.RoleSlider, locales.PlayerSeek())
	if !ok || a.Bounds.W != 420 || a.Bounds.Y+a.Bounds.H != 132 {
		t.Fatalf("the progress is at %+v (%v), not along the foot", a.Bounds, ok)
	}
	x, y := a.Bounds.X+a.Bounds.W/2, a.Bounds.Y+2
	tt.FingerDown(pt(x, y))
	for _, p := range [][2]float32{{12, 1}, {24, 2}, {12, 6}, {4, 7}, {0, 9}, {-4, 12}, {-60, 12}, {-105, 12}} {
		tt.FingerMove(pt(x+p[0], y+p[1]))
		tt.Advance(50 * time.Millisecond)
	}
	tt.FingerUp(pt(x-105, y+12))
	drain(s)
	want := time.Duration(testTracks[0].DurationMs) * time.Millisecond / 4
	s.settle(t, func(st player.State) bool { return (st.Position - want).Abs() < 3*time.Second })
	if s.seeking {
		t.Error("let go, the line still holds the seek")
	}
}

// TestMiniSeekLive shows no progress for a live stream, which doesn't
// seek.
func TestMiniSeekLive(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks([]media.Track{liveRadio}, 0)
	s.settle(t, func(st player.State) bool { return st.Live && st.Playing })
	tt := newTester(t, s, s.miniView, 420, 132)
	tt.Frame()
	if _, ok := tt.Find("Seek"); ok {
		t.Error("a live stream seeks in the mini player")
	}
}
