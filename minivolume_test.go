package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestMiniVolume mutes and unmutes from the mini player's volume button,
// turns the volume with the wheel over it, and sets it with the slider
// that shows above it while the pointer is over either, which goes once
// the pointer left.
func TestMiniVolume(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	mini := newTester(t, s, s.miniView, miniWidth, miniHeight)
	mini.Frame()
	if _, ok := mini.Find("Volume"); ok {
		t.Error("the mini player's volume slider shows before the pointer came")
	}
	// One name both ways, on or off (#1822).
	for _, muted := range []bool{true, false} {
		click(t, s, mini, "Mute")
		s.settle(t, func(st player.State) bool { return st.Muted == muted })
		mini.Frame()
		if turnedOn(mini, "Mute") != muted {
			t.Errorf("muted %v, Mute reads as on: %v", muted, !muted)
		}
	}
	s.settle(t, volumeNear(0.5))

	b, ok := mini.Find("Mute")
	if !ok {
		t.Fatalf("no mute button in the mini player: %q", mini.Texts())
	}
	x, y := b.X+b.W/2, b.Y+b.H/2
	mini.Wheel(pt(x, y), 0, -100, false, 0)
	s.settle(t, volumeNear(0.55))
	mini.Wheel(pt(x, y), 0, 100, false, 0)
	mini.Wheel(pt(x, y), 0, 100, false, 0)
	s.settle(t, volumeNear(0.45))
	mini.Frame()

	// The pointer is over the button: the slider shows above it, and sets
	// the volume where it's pressed.
	r, ok := mini.Find("Volume")
	if !ok || r.Y+r.H > b.Y {
		t.Fatalf("hovering the volume button, the slider is at %+v (%v), the button at %+v", r, ok, b)
	}
	mini.MoveTo(pt(r.X+r.W/2, r.Y+r.H/2))
	mini.Frame()
	at := r.X + r.W*0.85
	mini.Press(pt(at, r.Y+r.H/2), 0)
	mini.Release(pt(at, r.Y+r.H/2))
	s.settle(t, func(st player.State) bool { return st.Volume > 0.75 && st.Volume < 0.95 })
	mini.Frame()
	if _, ok := mini.Find("Volume"); !ok {
		t.Error("the slider went with the pointer over it")
	}

	// Away from both, it goes a moment after.
	mini.MoveTo(pt(4, 4))
	mini.Frame()
	if _, ok := mini.Find("Volume"); !ok {
		t.Error("the slider went at once as the pointer left it")
	}
	mini.Advance(time.Second)
	mini.Frame()
	if _, ok := mini.Find("Volume"); ok {
		t.Error("the slider stays once the pointer left it")
	}
}

// TestMiniVolumeKeys reaches the mini player's volume with Tab: the button
// shows the slider, the next Tab goes into it, where the arrows set the
// volume, and Escape closes it until the focus leaves the button.
func TestMiniVolumeKeys(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	mini := newTester(t, s, s.miniView, miniWidth, miniHeight)
	mini.Frame()
	for range 30 {
		if mini.Focused("Mute") {
			break
		}
		mini.Key(0, ui.KeyTab)
	}
	if !mini.Focused("Mute") {
		t.Fatal("Tab doesn't reach the mini player's volume button")
	}
	mini.Key(0, ui.KeyTab)
	if !mini.Focused("Volume") {
		t.Fatal("Tab from the volume button doesn't go into its slider")
	}
	// MyGo 1.0's sliders step by a twentieth of their range, as the player
	// bar's volume does.
	mini.Key(0, ui.KeyUp)
	s.settle(t, volumeNear(0.55))
	mini.Frame()

	mini.Key(0, ui.KeyEscape)
	mini.Frame()
	if _, ok := mini.Find("Volume"); ok {
		t.Error("Escape doesn't close the volume slider")
	}
	if !mini.Focused("Mute") {
		t.Error("Escape in the volume slider doesn't give the focus back to its button")
	}
	mini.Advance(time.Second)
	mini.Frame()
	if _, ok := mini.Find("Volume"); ok {
		t.Error("the slider closed with Escape came back while its button has the focus")
	}
	mini.Key(ui.Shift, ui.KeyTab)
	mini.Key(0, ui.KeyTab)
	if _, ok := mini.Find("Volume"); !ok {
		t.Error("the slider closed with Escape doesn't come back once the focus left its button and came back")
	}
}

// miniBorder is how much of the mini player's window the frameless
// window's borders take on Windows, at its sides and its foot, in DIPs:
// opened at 420 × 132, it shows 404 × 124, and 324 × 104 at its least.
const miniBorder = 8

// TestMiniVolumeFits keeps the mini player's controls, its volume button
// too, apart and in the window at its least size, at every zoom: the
// window's buttons on the title's row, the panels' on the artists', and
// the transport under them, and the volume's slider in the window above
// its button. At the size it opens at, the artwork still takes the
// window's height. Each holds without borders, and with Windows'
// (miniBorder).
func TestMiniVolumeFits(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	defer func() { s.setPref(func(st *settings.Settings) { st.Zoom = 1 }) }()
	for _, border := range []int{0, miniBorder} {
		for _, z := range settings.ZoomSteps {
			s.setPref(func(st *settings.Settings) { st.Zoom = z })
			w, h := int(miniMinWidth*z+0.5)-2*border, int(miniMinHeight*z+0.5)-border
			mini := newTester(t, s, s.miniView, float32(w), float32(h))
			mini.Frame()
			inside := func(r ui.Rect) bool {
				return r.X >= 0 && r.Y >= 0 && r.X+r.W <= float32(w)+0.01 && r.Y+r.H <= float32(h)+0.01
			}
			row := func(labels ...string) (top, bottom float32) {
				var before ui.Rect
				top = float32(h)
				for i, label := range labels {
					r, ok := mini.Find(label)
					if !ok || !inside(r) {
						t.Errorf("at %s in %dx%d, %s is at %+v (%v), out of the window", percent(z), w, h, label, r, ok)
					}
					if i > 0 && r.X < before.X+before.W-0.01 {
						t.Errorf("at %s in %dx%d, %s at %+v runs into what's before it, at %+v", percent(z), w, h, label, r, before)
					}
					before = r
					top, bottom = min(top, r.Y), max(bottom, r.Y+r.H)
				}
				return top, bottom
			}
			_, windowFoot := row("Open MixMusic", "Close the mini player")
			panelsTop, panelsFoot := row("Queue", "Lyrics", "Output device")
			transportTop, _ := row("Previous", "Pause", "Next", "Repeat: off", "Like", "Dislike", "Mute")
			if panelsTop < windowFoot-0.01 || transportTop < panelsFoot-0.01 {
				t.Errorf("at %s in %dx%d, the rows run into each other: the window's buttons end at %v, the panels' go from %v to %v, the transport starts at %v",
					percent(z), w, h, windowFoot, panelsTop, panelsFoot, transportTop)
			}
			b, _ := mini.Find("Mute")
			mini.MoveTo(pt(b.X+b.W/2, b.Y+b.H/2))
			mini.Frame()
			if r, ok := mini.Find("Volume"); !ok || !inside(r) || r.Y+r.H > b.Y {
				t.Errorf("at %s in %dx%d, the volume slider is at %+v (%v), its button at %+v", percent(z), w, h, r, ok, b)
			}
		}
		s.setPref(func(st *settings.Settings) { st.Zoom = 1 })
		w, h := miniWidth-2*border, miniHeight-border
		mini := newTester(t, s, s.miniView, float32(w), float32(h))
		mini.Frame()
		// The transport starts 12 DIPs after the artwork.
		if r, _ := mini.Find("Shuffle"); r.X < float32(h)+12 {
			t.Errorf("in %dx%d, the artwork gives up its room: the transport starts at %v", w, h, r.X)
		}
	}
}
