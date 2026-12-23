package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestSegmentFloodKeepsCorners keeps the chosen segment's flood within the
// track's rounded corners: in Mochi, of round corners, its square corner
// stood out of them.
func TestSegmentFloodKeepsCorners(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	r, ok := tt.Find("best")
	if !ok {
		t.Fatalf("no segment best: %q", tt.Texts())
	}
	c, want := tt.Image().RGBAAt(int(r.X)+1, int(r.Y)+1), nrgba(s.lk.accent)
	if c.R == want.R && c.G == want.G && c.B == want.B {
		t.Errorf("the chosen segment floods its corner out of the track's: %v", c)
	}
}

// TestSegmentLabelsWhole keeps a segment's label whole: in Mochi's face,
// "best" laid out a hair wider than the box measured for it, and its
// segment showed "be…". The ink of the label in its segment, on the
// settings, is that of the label drawn whole, as text that can't be cut.
func TestSegmentLabelsWhole(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	k := &s.lk
	ink := func(img *image.RGBA, r ui.Rect) int {
		n := 0
		want := nrgba(k.accentText)
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				c := img.RGBAAt(x, y)
				d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
				if d(c.R, want.R)+d(c.G, want.G)+d(c.B, want.B) < 120 {
					n++
				}
			}
		}
		return n
	}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/playback")
	r, ok := tt.Find("best")
	if !ok {
		t.Fatalf("no segment best: %q", tt.Texts())
	}
	inSegment := ink(tt.Image(), r)
	whole := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(&k.theme)
		ui.Row().Style(style.Padding(20)).Children(func() {
			// TODO(mygo 1.0): .Background(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Background(k.accent), style.Padding(0, 40, 0, 40), style.Height(34), style.Align(style.Center), style.Justify(style.Center)).Label("best").Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.accentText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("best").Style(style.FontSize(k.smallSize()), style.TextColor(k.accentText))
			})
		})
	}, 400, 120)
	whole.Frame()
	rw, _ := whole.Find("best")
	want := ink(whole.Image(), rw)
	if inSegment < want*9/10 {
		t.Errorf("the segment cuts its label: %d pixels of ink, of %d", inSegment, want)
	}
}

// TestSegmentsOnPhones lays segmented controls out 360 wide, as a phone's
// screen is (#1117): the Spotify sign-in method's labels, 313 DIPs side by
// side, wrap in segments that share the row, rather than the track run
// past the screen's edge, or clip the second. And in Mochi's face, whose
// "best" lays out a hair wider than the box measured for it, a label that
// fits keeps its one line, as wide a window's does.
func TestSegmentsOnPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Layout = settings.LayoutBlend
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	tt := testerOf(t, s, 360, 9000)
	show(s, tt, settingsPath("accounts", ""))
	desc, ok := tt.Find(locales.AccountSettingsSpotifyMethodWebDesc())
	method, ok2 := tt.AccessByRole(ui.RoleRadioGroup, locales.AccountSettingsSpotifyMethodTitle())
	web, ok3 := tt.AccessByRole(ui.RoleRadio, locales.AccountSettingsSpotifyMethodWeb())
	id, ok4 := tt.AccessByRole(ui.RoleRadio, locales.AccountSettingsSpotifyMethodClientID())
	if !ok || !ok2 || !ok3 || !ok4 {
		t.Fatalf("no sign-in method's segments: %q", tt.Texts())
	}
	m := method.Bounds
	if m.X+m.W > desc.X+desc.W+0.5 || m.H <= 34 {
		t.Errorf("the sign-in method is at %v, in a row ending at %v: its labels don't wrap", m, desc.X+desc.W)
	}
	if web.Bounds.X+web.Bounds.W > id.Bounds.X+0.5 || id.Bounds.W < web.Bounds.W/2 {
		t.Errorf("the sign-in method's segments are at %v and %v", web.Bounds, id.Bounds)
	}

	tall := map[int]float32{}
	for _, w := range []int{1280, 360} {
		s := newTestShell(t)
		wear(s, "mochi", nil)
		tt := testerOf(t, s, w, 9000)
		show(s, tt, "/settings/playback")
		best, ok := tt.AccessByRole(ui.RoleRadio, "best")
		if !ok {
			t.Fatalf("%d wide: no segment best: %q", w, tt.Texts())
		}
		tall[w] = best.Bounds.H
	}
	if tall[360] != tall[1280] {
		t.Errorf("best's segment is %v tall 360 wide, and %v in a wide window", tall[360], tall[1280])
	}
}
