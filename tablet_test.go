package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// The layouts a window takes by its width.
const (
	phoneLayout = iota
	twoPanesLayout
	computerLayout
)

// testTablets are the windows of tablets #892 lays out: each iPad's and an
// Android tablet's in portrait and in landscape, and the widths of an
// iPad's Split View, with the layout each takes.
var testTablets = []struct {
	name   string
	w, h   int
	layout int
}{
	{"iPad mini", 744, 1133, twoPanesLayout},
	{"iPad mini, landscape", 1133, 744, computerLayout},
	{"iPad 11 inch", 820, 1180, twoPanesLayout},
	{"iPad 11 inch, landscape", 1180, 820, computerLayout},
	{"iPad Pro 13 inch", 1024, 1366, computerLayout},
	{"iPad Pro 13 inch, landscape", 1366, 1024, computerLayout},
	{"Android tablet", 800, 1280, twoPanesLayout},
	{"Android tablet, landscape", 1280, 800, computerLayout},
	{"Split View, 320", 320, 1024, phoneLayout},
	{"Split View, 375", 375, 1024, phoneLayout},
	{"Split View, 507", 507, 1024, phoneLayout},
	{"Split View, 694", 694, 1024, twoPanesLayout},
	{"two panes' first width", 600, 960, twoPanesLayout},
	{"two panes' last width", 939, 1000, twoPanesLayout},
	{"the computer's first width", 940, 1000, computerLayout},
}

// tabletShell is a shell on a tablet, whose queue holds three tracks, the
// first current, and whose side panel the user set to the queue.
func tabletShell(t *testing.T, w, h int) (*shell, *ui.Tester) {
	t.Helper()
	was := onPhone
	onPhone = true
	t.Cleanup(func() { onPhone = was })
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1], testTracks[2]}})
	s.showPanel(panelQueue)
	tt := testerOf(t, s, w, h)
	show(s, tt, "/library")
	return s, tt
}

// TestTabletLayoutFollowsWidth lays each tablet's window out by its width
// (#892): the phone's below 600, two panes up to 940, with the rail folded
// to its icons and no side panel, and the computer's from 940, with the
// side panel the user chose. The page stays as the window turns, and the
// player bar's buttons all show inside it.
func TestTabletLayoutFollowsWidth(t *testing.T) {
	s, tt := tabletShell(t, 390, 844)
	upNext := s.lk.words(locales.PanelUpNext())
	for _, c := range testTablets {
		tt.Resize(float32(c.w), float32(c.h))
		show(s, tt, "/library")
		layout := computerLayout
		switch {
		case s.phone.on:
			layout = phoneLayout
		case s.twoPanes:
			layout = twoPanesLayout
		}
		if layout != c.layout {
			t.Errorf("%s, %dx%d: layout %d, want %d", c.name, c.w, c.h, layout, c.layout)
			continue
		}
		if s.router.Path() != "/library" {
			t.Errorf("%s: the window went to %q", c.name, s.router.Path())
		}
		_, panel := tt.Find(upNext)
		if want := c.layout == computerLayout; panel != want {
			t.Errorf("%s: the side panel shows %v, want %v", c.name, panel, want)
		}
		if c.layout == twoPanesLayout && inWindow(s, s.railWidth) != 76 {
			t.Errorf("%s: the rail is %v wide, not folded to its icons", c.name, inWindow(s, s.railWidth))
		}
		if c.layout == phoneLayout {
			continue
		}
		for _, label := range []string{locales.PlayerPrevious(), locales.PlayerNext(), s.lyricsTitle(), locales.PlayerQueue()} {
			r, ok := tt.Find(label)
			if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > float32(c.w) || r.Y+r.H > float32(c.h) {
				t.Errorf("%s: the player bar's %q at %+v, shown %v, isn't inside the window", c.name, label, r, ok)
			}
		}
		// Two panes leave them to the sheet, for what plays to show.
		for _, label := range []string{locales.PlayerShuffle(), locales.PlayerRepeatOff(), locales.PlayerDislike()} {
			if _, ok := tt.Find(label); ok == (c.layout == twoPanesLayout) {
				t.Errorf("%s: the player bar shows %q %v", c.name, label, ok)
			}
		}
		if s.set.Panel != panelQueue {
			t.Errorf("%s: the side panel chosen became %q", c.name, s.set.Panel)
		}
	}
}

// TestTabletPanelsAsSheets opens the lyrics and the queue in two panes as
// the now playing sheet's pages, which the player bar's buttons and their
// commands toggle, keeping the side panel the user chose for a wider
// window. A window that widens with the sheet on one shows it in the side
// panel; one that narrows again shows neither.
func TestTabletPanelsAsSheets(t *testing.T) {
	s, tt := tabletShell(t, 820, 1180)
	s.showPanel(panelLyrics)
	upNext := s.lk.words(locales.PanelUpNext())
	click(t, s, tt, locales.PlayerQueue())
	settle(tt)
	if !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetQueue {
		t.Fatalf("the queue button: sheet %v at page %d", s.phone.sheet.Peek(), s.phone.pages.Peek())
	}
	if _, ok := tt.Find(locales.PanelClose(locales.NowPlayingTitle())); !ok {
		t.Errorf("the sheet doesn't show: %q", tt.Texts())
	}
	if s.set.Panel != panelLyrics || s.panel.Peek() != panelLyrics {
		t.Errorf("the side panel chosen became %q, %q", s.set.Panel, s.panel)
	}
	if !s.panelOpen(panelQueue) || s.panelOpen(panelLyrics) {
		t.Error("the queue button isn't lit alone while the sheet shows the queue")
	}
	// As the commands of the palette and Mod+J do.
	s.togglePanel(panelQueue)
	settle(tt)
	if s.phone.sheet.Peek() {
		t.Error("toggling the queue again left the sheet open")
	}
	click(t, s, tt, s.lyricsTitle())
	settle(tt)
	if !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetLyrics {
		t.Fatalf("the lyrics button: sheet %v at page %d", s.phone.sheet.Peek(), s.phone.pages.Peek())
	}
	s.togglePanel(panelQueue)
	settle(tt)
	if !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetQueue {
		t.Fatalf("the queue from the lyrics: sheet %v at page %d", s.phone.sheet.Peek(), s.phone.pages.Peek())
	}

	// Turned to landscape, as the sheet showed the queue.
	tt.Resize(1180, 820)
	show(s, tt, "/library")
	if _, ok := tt.Find(upNext); s.phone.sheet.Peek() || s.panel.Peek() != panelQueue || !ok {
		t.Errorf("widened: sheet %v, side panel %q, shows the queue %v", s.phone.sheet.Peek(), s.panel, ok)
	}
	tt.Resize(820, 1180)
	show(s, tt, "/library")
	if _, ok := tt.Find(upNext); s.phone.sheet.Peek() || ok || s.set.Panel != panelQueue {
		t.Errorf("narrowed: sheet %v, shows the queue %v, side panel chosen %q", s.phone.sheet.Peek(), ok, s.set.Panel)
	}

	// Find in the lyrics opens the sheet at them, with their box.
	s.findInLyrics()
	settle(tt)
	if !s.phone.sheet.Peek() || s.phone.pages.Peek() != sheetLyrics || !s.lyricsFindOf("sheet").open.Peek() {
		t.Errorf("find in the lyrics: sheet %v at page %d, its box open %v", s.phone.sheet.Peek(), s.phone.pages.Peek(), s.lyricsFindOf("sheet").open.Peek())
	}
}

// TestTabletSheetSpeedAndSleep sets the speed and the sleep timer from
// the now playing sheet, which no player bar of two panes or of a phone
// has room for.
func TestTabletSheetSpeedAndSleep(t *testing.T) {
	for _, size := range [][2]int{{820, 1180}, {390, 844}} {
		s, tt := tabletShell(t, size[0], size[1])
		if s.twoPanes {
			if _, ok := tt.Find(locales.SpeedTitle()); ok {
				t.Errorf("%v: the player bar of two panes shows the speed", size)
			}
		}
		s.openNowSheet()
		tt.Frame()
		settle(tt)
		click(t, s, tt, locales.SleepTimerTitle())
		settle(tt)
		if !tt.HasText(locales.SleepEndOfTrack()) {
			t.Errorf("%v: the sheet's sleep timer opened no menu: %q", size, tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		settle(tt)
		if _, ok := tt.Find(locales.SpeedTitle()); !ok {
			t.Errorf("%v: the sheet shows no speed: %q", size, tt.Texts())
		}
	}
}

// TestTabletTurnKeepsPlace turns a tablet with a long playlist scrolled
// down, from portrait to landscape and back, and to Split View's phone
// width and back: the window stays on the playlist, where it was.
func TestTabletTurnKeepsPlace(t *testing.T) {
	s, tt := tabletShell(t, 820, 1180)
	p := longPlaylist(s, "PLturn", "Turned", 80)
	show(s, tt, playlistPath(p.ID))
	row := func(i int) string { return fmt.Sprintf("%s %d", testTracks[i%len(testTracks)].Title, i) }
	tt.Wheel(pt(400, 600), 0, 2400, false, 0)
	settle(tt)
	seen := -1
	for i := range 80 {
		// The head is 137 DIPs shorter at a phone's width: a row in the
		// middle of the window stays in view.
		if r, ok := tt.Find(row(i)); ok && r.Y > 300 && r.Y+r.H < 900 {
			seen = i
			break
		}
	}
	if seen < 10 {
		t.Fatalf("the playlist didn't scroll: row %d in view: %q", seen, tt.Texts())
	}
	for _, size := range [][2]int{{1180, 820}, {820, 1180}, {507, 1024}, {820, 1180}} {
		tt.Resize(float32(size[0]), float32(size[1]))
		drain(s)
		tt.Frame()
		settle(tt)
		if s.router.Path() != playlistPath(p.ID) {
			t.Fatalf("%v: the window went to %q", size, s.router.Path())
		}
		r, ok := tt.Find(row(seen))
		if !ok || r.Y+r.H < 0 || r.Y > float32(size[1]) {
			t.Errorf("%v: the row in view before, %q, is at %+v, shown %v", size, row(seen), r, ok)
		}
	}
}
