package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteSlider is the slider labeled label of the remote page tt shows.
func remoteSlider(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleSlider, label)
	if !ok {
		t.Fatalf("no slider %q: %q", label, tt.Texts())
	}
	return a.Bounds
}

// deskPlays plays the first test track on the desktop, whose page the
// laptop shows, and pauses it there, so that it stays where it is seeked.
func deskPlays(t *testing.T, desk *shell, dt *ui.Tester, lap *shell, lt *ui.Tester) {
	t.Helper()
	desk.p.PlayTracks(testTracks, 0)
	desk.settle(t, func(st player.State) bool { return st.Playing })
	desk.p.Pause()
	desk.settle(t, func(st player.State) bool { return !st.Playing })
	untilBoth(t, desk, dt, lap, lt, "the track there", func() bool {
		_, ok := lt.Find(locales.PlayerPlay())
		return ok && lt.HasText("Midnight City")
	})
}

// TestRemoteSlidersKeepMouse drags the remote page's seek bar and volume
// with the mouse, while the other computer tells its state: each follows
// the mouse until it lets go, and the other computer ends where it did
// (#1584).
func TestRemoteSlidersKeepMouse(t *testing.T) {
	desk, dt, lap, lt, deskID := controlledShellsOf(t, nil)
	deskPlays(t, desk, dt, lap, lt)
	// told has the desktop tell another state, which changes what the page
	// shows too.
	shuffle := false
	told := func(what string) {
		t.Helper()
		shuffle = !shuffle
		desk.p.SetShuffle(shuffle)
		untilBoth(t, desk, dt, lap, lt, what, func() bool { return lap.a.Remote().View(deskID).State.Shuffle == shuffle })
		lt.Advance(20 * time.Millisecond)
	}

	bar := remoteSlider(t, lt, locales.PlayerSeek())
	y := bar.Y + bar.H/2
	lt.MoveTo(pt(bar.X+bar.W/4, y))
	lt.PressButton(pt(bar.X+bar.W/4, y), 0, 1)
	for _, f := range []float32{0.35, 0.45, 0.6, 0.5} {
		told("a state as the mouse holds the seek bar")
		lt.MoveTo(pt(bar.X+bar.W*f, y))
		lt.Frame()
	}
	if got := desk.p.State().Position; got > time.Second {
		t.Errorf("held, the seek bar seeked to %v", got)
	}
	lt.ReleaseButton(pt(bar.X+bar.W/2, y), 0)
	want := time.Duration(testTracks[0].DurationMs) * time.Millisecond / 2
	untilBoth(t, desk, dt, lap, lt, "the seek there", func() bool {
		return (desk.p.State().Position - want).Abs() < 2*time.Second
	})
	// Let go, the page shows what changed meanwhile.
	told("a state once let go")

	vol := remoteSlider(t, lt, locales.PlayerVolume())
	y = vol.Y + vol.H/2
	lt.PressButton(pt(vol.X+vol.W/2, y), 0, 1)
	for _, f := range []float32{0.6, 0.7, 0.8, 0.3} {
		told("a state as the mouse holds the volume")
		lt.MoveTo(pt(vol.X+vol.W*f, y))
		lt.Frame()
	}
	lt.ReleaseButton(pt(vol.X+vol.W*0.3, y), 0)
	held := lap.remoteVolSig().Peek()
	if held < 0.2 || held > 0.35 {
		t.Errorf("dragged to 0.3 of the volume, it is at %v", held)
	}
	untilBoth(t, desk, dt, lap, lt, "the volume there", func() bool {
		return math.Abs(desk.p.State().Volume-held) < 0.001
	})
}

// TestRemoteSeekSwipe scrolls the remote page on a phone by a finger that
// goes up from the seek bar at first, which seeks nothing there, and seeks
// by one that goes along it, comes back lower, and lifts (#1584).
func TestRemoteSeekSwipe(t *testing.T) {
	desk, dt, lap, _, deskID := controlledShellsOf(t, nil)
	asDevice(t, "android", 393, 873)
	lt := testerOf(t, lap, 393, 873)
	show(lap, lt, remotePath(deskID))
	deskPlays(t, desk, dt, lap, lt)
	settle(lt)

	bar := remoteSlider(t, lt, locales.PlayerSeek())
	x, y := bar.X+bar.W/2, bar.Y+bar.H/2
	fingerSwipe(lt, x, y, x+6, y-200)
	// A command sent after it, which would come after a seek.
	lap.remoteDo(deskID, remote.Command{Op: remote.OpVolume, Volume: 0.25})
	untilBoth(t, desk, dt, lap, lt, "the volume there", func() bool { return desk.p.State().Volume == 0.25 })
	if got := desk.p.State().Position; got > time.Second {
		t.Errorf("a swipe up from the seek bar seeked to %v", got)
	}

	bar = remoteSlider(t, lt, locales.PlayerSeek())
	x, y = bar.X+bar.W/2, bar.Y+bar.H/2
	lt.FingerDown(pt(x, y))
	for _, p := range [][2]float32{{12, 1}, {30, 3}, {12, 12}, {0, 14}, {-20, 16}, {-bar.W / 4, 18}} {
		lt.FingerMove(pt(x+p[0], y+p[1]))
		lt.Advance(50 * time.Millisecond)
	}
	lt.FingerUp(pt(x-bar.W/4, y+18))
	want := time.Duration(testTracks[0].DurationMs) * time.Millisecond / 4
	untilBoth(t, desk, dt, lap, lt, "the seek there", func() bool {
		return (desk.p.State().Position - want).Abs() < 8*time.Second
	})
}

// TestRemoteHandOverFollows shows what plays here on the remote page, as
// it changes: the button there moves it to the other computer.
func TestRemoteHandOverFollows(t *testing.T) {
	desk, dt, lap, lt, _ := controlledShellsOf(t, nil)
	deskPlays(t, desk, dt, lap, lt)
	line := func(i int) string { return testTracks[i].Title + " · " + names(testTracks[i].Artists) }
	if lt.HasText(line(1)) {
		t.Fatalf("nothing plays here, and the page shows %q", lt.Texts())
	}
	for _, i := range []int{1, 0} {
		lap.p.PlayTracks(testTracks[i:i+1], 0)
		until(t, lap, lt, "what plays here", func() bool { return lt.HasText(line(i)) })
	}
}
