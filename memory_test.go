package main

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/colorfile"
)

// TestArtworkTrim lets go, as the system runs short of memory (#907), of
// the images the last frame didn't show, and keeps those it did, and
// those that load.
func TestArtworkTrim(t *testing.T) {
	const shown, before, loading = "https://i.ytimg.com/vi/a/hq.jpg", "https://i.ytimg.com/vi/b/hq.jpg", "https://i.ytimg.com/vi/c/hq.jpg"
	a := newTestArt(&scriptedArt{})
	for _, u := range []string{before, shown} {
		a.get(nil, u, 64)
		a.settle(t)
	}
	// The last frame shows one image, and asks for another, which loads.
	a.startFrame()
	if a.get(nil, shown, 64) == nil {
		t.Fatal("the image shown isn't there")
	}
	a.get(nil, loading, 64)
	want := a.bytes - a.entry(before).size
	a.trim()
	if a.entry(before) != nil {
		t.Error("an image the last frame didn't show stays")
	}
	if a.entry(shown) == nil || a.entry(shown).bmp == nil {
		t.Error("the image the last frame showed went")
	}
	if e := a.entry(loading); e == nil || !e.loading {
		t.Error("the image that loads went")
	}
	if a.bytes != want {
		t.Errorf("the images keep %d bytes, want %d", a.bytes, want)
	}
	a.settle(t)
}

// TestMovingCoversTrim lets go of the GIFs the last frame didn't build, as
// the system runs short of memory, but those that decode.
func TestMovingCoversTrim(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	m := &movingCovers{now: func() time.Time { return at }, m: map[string]*gifCover{
		"before":   {built: at.Add(-time.Second)},
		"shown":    {built: at.Add(time.Millisecond)},
		"decoding": {loading: true, built: at.Add(-time.Second)},
	}}
	m.frameAt = at
	m.trim()
	if _, ok := m.m["before"]; ok {
		t.Error("a GIF the last frame didn't build stays")
	}
	for _, kept := range []string{"shown", "decoding"} {
		if _, ok := m.m[kept]; !ok {
			t.Errorf("the GIF %s went", kept)
		}
	}
}

// TestMemoryWarning has the window let go of what it can make again as the
// system says it runs short of memory (#907).
func TestMemoryWarning(t *testing.T) {
	var warn func()
	was := onMemoryWarning
	onMemoryWarning = func(fn func()) func() { warn = fn; return func() {} }
	t.Cleanup(func() { onMemoryWarning = was })
	s := newTestShell(t)
	s.watchMemory()
	if warn == nil {
		t.Fatal("the window doesn't listen for the system's warning")
	}
	at := time.Now()
	s.moving.m = map[string]*gifCover{"before": {built: at.Add(-time.Minute)}}
	s.moving.frameAt = at
	warn()
	s.drain()
	if len(s.moving.m) != 0 {
		t.Errorf("after the warning, the GIFs %v stay", s.moving.m)
	}
}

// TestPhoneEffects draws no blur, nor glow, on a phone (#907), whatever the
// theme asks.
func TestPhoneEffects(t *testing.T) {
	fx := phoneEffects(effects{blur: 24, glow: 6, aurora: true, scanlines: true})
	if fx.blur != 0 || fx.glow != 0 || !fx.aurora || !fx.scanlines {
		t.Errorf("a phone's effects %+v", fx)
	}
}

// TestPhoneLookHasNoBlur draws Glasshouse's and Aurora's dialogs without
// blur, and Terminal's titles without glow, on a phone (#907); a computer
// keeps them.
func TestPhoneLookHasNoBlur(t *testing.T) {
	s := newTestShell(t)
	lookOf := func(theme string) look {
		set := s.set
		set.FollowSystem, set.Theme, set.Accent = false, theme, ""
		return newLook(set, s.inv.Themes, true, "", colorfile.Colors{})
	}
	if lookOf("glasshouse").fx.blur == 0 || lookOf("terminal").fx.glow == 0 {
		t.Fatal("a computer's look has no blur or glow to leave out")
	}
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, theme := range []string{"glasshouse", "aurora", "terminal"} {
		if fx := lookOf(theme).fx; fx.blur != 0 || fx.glow != 0 {
			t.Errorf("%s on a phone: blur %v, glow %v", theme, fx.blur, fx.glow)
		}
	}
}
