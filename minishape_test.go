package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestMiniShapeOf tells the shape of a player by its size, at 100%: a strip
// up to 80 high, a card from 200 high when no more than 1.3 times as wide
// as high, a bar else, and the nearer shape for a size between them
// (#608).
func TestMiniShapeOf(t *testing.T) {
	for _, c := range []struct {
		w, h float32
		want string
	}{
		{420, 132, settings.MiniBar},
		{340, 112, settings.MiniBar},
		{600, 180, settings.MiniBar},
		{324, 104, settings.MiniBar},
		{200, 56, settings.MiniStrip},
		{900, 80, settings.MiniStrip},
		{420, 90, settings.MiniStrip},
		{420, 100, settings.MiniBar},
		{200, 200, settings.MiniCard},
		{280, 436, settings.MiniCard},
		{260, 200, settings.MiniCard},
		{261, 200, settings.MiniBar},
		{299, 230, settings.MiniCard},
		{500, 200, settings.MiniBar},
		{600, 400, settings.MiniBar},
		{250, 190, settings.MiniCard},
		{420, 190, settings.MiniBar},
		{420, 185, settings.MiniBar},
	} {
		if got := miniShapeOf(c.w, c.h); got != c.want {
			t.Errorf("a player %vx%v is a %s, not a %s", c.w, c.h, got, c.want)
		}
	}
}

// TestMiniSnap sizes each shape to its limits, and every size it opens at
// fits it.
func TestMiniSnap(t *testing.T) {
	for _, c := range []struct {
		shape        string
		w, h         float32
		wantW, wantH float32
	}{
		{settings.MiniStrip, 100, 20, 200, 56},
		{settings.MiniStrip, 500, 120, 500, 80},
		{settings.MiniBar, 100, 20, 340, 112},
		{settings.MiniBar, 500, 400, 500, 180},
		{settings.MiniCard, 100, 20, 200, 200},
		{settings.MiniCard, 500, 220, 500, 385},
		{settings.MiniCard, 260, 300, 260, 300},
		{"", 100, 20, 340, 112},
	} {
		if w, h := miniSnap(c.shape, c.w, c.h); w != c.wantW || h != c.wantH {
			t.Errorf("a %s of %vx%v snaps to %vx%v, not %vx%v", c.shape, c.w, c.h, w, h, c.wantW, c.wantH)
		}
	}
	for _, shape := range settings.MiniShapes {
		w, h := miniShapeSize(shape)
		if !miniFits(shape, w, h) {
			t.Errorf("the %s opens at %vx%v, which doesn't fit it", shape, w, h)
		}
		if got := miniShapeOf(w, h); got != shape {
			t.Errorf("the %s opens at %vx%v, which is a %s", shape, w, h, got)
		}
		if sw, sh := miniSnap(shape, w, h); sw != w || sh != h {
			t.Errorf("the %s at its opening size snaps to %vx%v", shape, sw, sh)
		}
	}
}

// TestMiniFits fits the least size Windows' borders leave of each shape,
// and not a size of another.
func TestMiniFits(t *testing.T) {
	for _, c := range []struct {
		shape string
		w, h  float32
		want  bool
	}{
		{settings.MiniBar, 324, 104, true},
		{settings.MiniBar, 300, 132, false},
		{settings.MiniBar, 420, 190, false},
		{settings.MiniStrip, 184, 48, true},
		{settings.MiniStrip, 400, 81, false},
		{settings.MiniCard, 200, 200, true},
		{settings.MiniCard, 300, 200, false},
		{settings.MiniCard, 260, 200, true},
	} {
		if got := miniFits(c.shape, c.w, c.h); got != c.want {
			t.Errorf("%vx%v fits the %s: %v, want %v", c.w, c.h, c.shape, got, c.want)
		}
	}
}
