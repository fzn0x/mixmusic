package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// qualitySegments shows a segmented control of three short labels, the one of
// index at chosen, in a window w wide.
func qualitySegments(t *testing.T, s *shell, at, w int) *ui.Tester {
	t.Helper()
	tt := partTester(t, s, func() {
		ui.Current().SetTheme(&s.lk.theme)
		ui.Row().Style(style.Padding(20)).Children(func() {
			s.segmented("quality", "Quality", ui.NewSignal(at), nil, "follow playback", "best", "data saver")
		})
	}, float32(w), 200)
	tt.Frame()
	return tt
}

// chosenSegment shows qualitySegments, with the one of index at chosen, and
// tells where its segment, of label, is in the window.
func chosenSegment(t *testing.T, s *shell, at int, label string) (*ui.Tester, ui.Rect) {
	t.Helper()
	tt := qualitySegments(t, s, at, 1280)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no segment %s: %q", label, tt.Texts())
	}
	c, want := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y)+2), nrgba(s.lk.accentRaw)
	if c.R != want.R || c.G != want.G || c.B != want.B {
		t.Fatalf("no chosen segment is drawn at %v: %v there, not %v", r, c, want)
	}
	return tt, r
}

// TestSegmentFloodKeepsCorners keeps the chosen segment's flood within the
// track's rounded corners: in Mochi, of round corners, its square corner
// stood out of them.
func TestSegmentFloodKeepsCorners(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	tt, r := chosenSegment(t, s, 0, "follow playback")
	c, want := tt.Image().RGBAAt(int(r.X)+1, int(r.Y)+1), nrgba(s.lk.accentRaw)
	if c.R == want.R && c.G == want.G && c.B == want.B {
		t.Errorf("the chosen segment floods its corner out of the track's: %v", c)
	}
}

// TestSegmentLabelsWhole keeps a segment's label whole: in Mochi's face,
// "best" laid out a hair wider than the box measured for it, and its
// segment showed "be…". The ink of the label in its segment is that of the
// label drawn whole, as text that can't be cut.
func TestSegmentLabelsWhole(t *testing.T) {
	s := newTestShell(t)
	wear(s, "mochi", nil)
	k := &s.lk
	ink := func(img *image.RGBA, r ui.Rect) int {
		n := 0
		want := nrgba(k.accentTextRaw)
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
	tt, r := chosenSegment(t, s, 1, "best")
	inSegment := ink(tt.Image(), r)
	whole := partTester(t, s, func() {
		c := ui.Current()
		c.SetTheme(&k.theme)
		ui.Row().Style(style.Padding(20)).Children(func() {
			ui.Box().Style(style.Background(k.accent), style.Padding(0, 40, 0, 40), style.Height(34), style.Align(style.Center), style.Justify(style.Center)).Label("best").Children(func() {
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

// TestSegmentsOnPhones lays segmented controls out 320 wide, as a small
// phone's screen is (#1117): the Spotify sign-in method's, 289 DIPs side by
// side, wrap in segments that share the row, rather than the track run
// past the screen's edge, or clip the second. And in Quicksand, chosen as
// the typeface, whose "best" lays out a hair wider than the box measured
// for it, a label that fits keeps its one line, as wide a window's does.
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
	tt := testerOf(t, s, 320, 9000)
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
		s.setPref(func(st *settings.Settings) { st.TextFont = faceRound })
		wear(s, "mochi", nil)
		if s.lk.body != faceRound {
			t.Fatalf("%d wide: the text is in %q", w, s.lk.body)
		}
		tt := qualitySegments(t, s, 1, w)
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
