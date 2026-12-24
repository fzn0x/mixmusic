package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSliderHeldStillKeepsItsDrag holds the crossfade's slider still past
// the rest a slider's save waits for, then drags on: the save waits for the
// release, as the rows it makes again would take the slider, and the drag,
// from under the hand. The release saves where the slider was let go.
func TestSliderHeldStillKeepsItsDrag(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	var slider ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Name == locales.CrossfadeTitle() && a.Max > 0 {
			slider = a
		}
	}
	b := slider.Bounds
	if b.W == 0 {
		t.Fatalf("no crossfade slider: %q", tt.Texts())
	}
	y := b.Y + b.H/2
	tt.PressButton(ui.Point{X: b.X + 2, Y: y}, 0, 1)
	tt.Frame()
	tt.MoveTo(ui.Point{X: b.X + b.W*0.3, Y: y})
	tt.Frame()
	first := s.set.CrossfadeSecs()
	if first <= 0 || first >= settings.MaxCrossfade {
		t.Fatalf("the first move set %v", first)
	}
	// Held still past the rest: nothing saves yet.
	for range 10 {
		tt.Advance(50 * time.Millisecond)
	}
	drain(s)
	if got := s.svc.Preferences.Get().CrossfadeSecs(); got != 0 {
		t.Errorf("saved %v while the slider was held", got)
	}
	end := ui.Point{X: b.X + b.W - 2, Y: y}
	tt.MoveTo(end)
	tt.Frame()
	if got := s.set.CrossfadeSecs(); got != settings.MaxCrossfade {
		t.Errorf("the drag after the rest set %v, not %v", got, float64(settings.MaxCrossfade))
	}
	tt.ReleaseButton(end, 0)
	tt.Frame()
	drain(s)
	if got := s.svc.Preferences.Get().CrossfadeSecs(); got != settings.MaxCrossfade {
		t.Errorf("the release saved %v, not %v", got, float64(settings.MaxCrossfade))
	}
}

// TestSliderHeldSavesAtLast saves what a held slider set once it was held
// for slideHoldMost, as one whose release never comes would keep every
// save of the settings waiting.
func TestSliderHeldSavesAtLast(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	var b ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == locales.CrossfadeTitle() && a.Max > 0 {
			b = a.Bounds
		}
	}
	y := b.Y + b.H/2
	tt.PressButton(ui.Point{X: b.X + 2, Y: y}, 0, 1)
	tt.Frame()
	tt.MoveTo(ui.Point{X: b.X + b.W*0.3, Y: y})
	tt.Frame()
	moved := s.set.CrossfadeSecs()
	tt.Advance(slideHoldMost - time.Second)
	drain(s)
	if got := s.svc.Preferences.Get().CrossfadeSecs(); got != 0 {
		t.Fatalf("saved %v before the longest wait", got)
	}
	tt.Advance(2 * time.Second)
	drain(s)
	if got := s.svc.Preferences.Get().CrossfadeSecs(); got != moved {
		t.Errorf("held past the longest wait, the settings saved %v, not %v", got, moved)
	}
}

// TestSliderHeldTouchesAtLast makes the rows again once a slider was held
// for slideHoldMost, as one whose release never comes would keep every
// change made elsewhere from the pages.
func TestSliderHeldTouchesAtLast(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	var b ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == locales.CrossfadeTitle() && a.Max > 0 {
			b = a.Bounds
		}
	}
	y := b.Y + b.H/2
	tt.PressButton(ui.Point{X: b.X + 2, Y: y}, 0, 1)
	tt.Frame()
	was := s.viewVer.Peek()
	s.touchFreed()
	tt.Advance(slideHoldMost - time.Second)
	if got := s.viewVer.Peek(); got != was {
		t.Fatalf("the rows were made again under the hand: %d, not %d", got, was)
	}
	tt.Advance(2 * time.Second)
	if s.viewVer.Peek() == was {
		t.Error("held past the longest wait, the rows were not made again")
	}
}
