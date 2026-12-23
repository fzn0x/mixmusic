package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// arrangedShell is a test shell of the layout, playing, whose window is w
// wide and 900 tall, with the settings change makes of its own.
func arrangedShell(t *testing.T, layout settings.Layout, w int, change func(st *settings.Settings)) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShell(t)
	st := s.svc.Preferences.Get()
	st.FollowSystem, st.Theme, st.Layout, st.Panel, st.SidebarCollapsed = false, "mix", layout, "none", false
	if change != nil {
		change(&st)
	}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.panel.Set(st.Panel)
	if s.panel.Peek() == "none" {
		s.panel.Set("")
	}
	tt := testerOf(t, s, w, 900)
	s.p.PlayTracks(testTracks, 1)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt.Frame()
	return s, tt
}

// rearrange puts the settings change makes in the window, as the file
// the user edits would.
func rearrange(t *testing.T, s *shell, tt *ui.Tester, change func(st *settings.Settings)) {
	t.Helper()
	st := s.svc.Preferences.Get()
	change(&st)
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	drain(s)
	tt.Frame()
	tt.Frame()
}

// barLabels are the player bar's buttons, by the labels they have where
// the test's player shows them.
func barLabels() map[string]string {
	return map[string]string{
		barLyrics: locales.EpisodeLyrics(), barQueue: locales.PlayerQueue(), barVolume: locales.VolumeMute(),
		barMini: locales.PlayerMiniPlayer(),
	}
}

// TestPlayerBarArrangement puts the buttons at the end of the player bar
// in the user's order, hides one, and has Like and Dislike hide by the
// title, with the window wide enough for them all.
func TestPlayerBarArrangement(t *testing.T) {
	labels := barLabels()
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
	inOrder(t, tt, "as they come", labels[barLyrics], labels[barQueue], labels[barVolume], labels[barMini])

	rearrange(t, s, tt, func(st *settings.Settings) {
		st.PlayerBar = []settings.Arranged{{Key: barMini}, {Key: barVolume}, {Key: barLyrics}, {Key: barQueue, Hidden: true}}
	})
	inOrder(t, tt, "arranged", labels[barMini], labels[barVolume], labels[barLyrics])
	if _, ok := tt.Find(labels[barQueue]); ok {
		t.Errorf("the queue button shows hidden: %q", tt.Texts())
	}

	// A button of a later version shows beside its default neighbour.
	rearrange(t, s, tt, func(st *settings.Settings) {
		st.PlayerBar = []settings.Arranged{{Key: barLyrics}, {Key: barMini}, {Key: barVolume}, {Key: barQueue}}
	})
	inOrder(t, tt, "the arrangement names no sleep", labels[barLyrics], labels[barMini], labels[barVolume], labels[barQueue])

	like, dislike := locales.PlayerLike(), locales.PlayerDislike()
	for _, l := range []string{like, dislike} {
		if _, ok := tt.Find(l); !ok {
			t.Fatalf("no %q by the title: %q", l, tt.Texts())
		}
	}
	rearrange(t, s, tt, func(st *settings.Settings) {
		st.PlayerBar = []settings.Arranged{{Key: barLike, Hidden: true}, {Key: barDislike, Hidden: true}}
	})
	for _, l := range []string{like, dislike} {
		if r, ok := tt.Find(l); ok {
			t.Errorf("%q shows hidden at %+v", l, r)
		}
	}
	inOrder(t, tt, "the rest as they come", labels[barLyrics], labels[barQueue], labels[barVolume])
}

// TestSidebarArrangement puts the sidebar's pages in the user's order,
// hides all but Settings, Your mixes and the card of what plays, and
// counts only the pages shown in its height check.
func TestSidebarArrangement(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, nil)
	word := func(label string) string { return s.lk.words(label) }
	pages := []string{word(locales.RailHome()), word(locales.RailSearch()), word(locales.RailLibrary()), word(locales.RailStats()), word(locales.RailMarketplace()), word(locales.RailSettings())}
	order := func() []string {
		return byTop(tt, pages, func(l string) string { return l })
	}
	if got := order(); len(got) != len(pages) || got[0] != pages[0] {
		t.Fatalf("the sidebar lists %q, want %q", got, pages)
	}
	if _, ok := tt.Find(locales.RailNewMix()); !ok {
		t.Fatal("no Your mixes")
	}

	rearrange(t, s, tt, func(st *settings.Settings) {
		st.SidebarPages = []settings.Arranged{{Key: "library"}, {Key: "home"}, {Key: "stats", Hidden: true}, {Key: "settings", Hidden: true}, {Key: "mixes", Hidden: true}}
	})
	want := []string{pages[2], pages[0], pages[1], pages[4], pages[5]}
	if got := order(); !slices.Equal(got, want) {
		t.Errorf("arranged, the sidebar lists %q, want %q", got, want)
	}
	if _, ok := tt.Find(locales.RailNewMix()); ok {
		t.Error("Your mixes shows hidden")
	}

	// The card of what plays has room in a tall window, until hidden.
	tt.Resize(1700, 1100)
	tt.Frame()
	card := func() bool {
		r, ok := tt.Find(locales.RailOpenNowPlaying())
		return ok && r.X < s.railWidth() && r.Y < 1100-s.lk.barRoom()
	}
	if !card() {
		t.Fatalf("no card of what plays in a tall window: %q", tt.Texts())
	}
	rearrange(t, s, tt, func(st *settings.Settings) {
		st.SidebarPages = []settings.Arranged{{Key: "live", Hidden: true}}
	})
	if card() {
		t.Error("the card of what plays shows hidden")
	}
}

// TestSwapSides puts the sidebar at the end of the window and the panel at
// its start, in every layout design, the sidebar folded or not, with the
// bar of the tracks selected between them.
func TestSwapSides(t *testing.T) {
	const w = 1700
	for _, layout := range settings.Layouts {
		for _, folded := range []bool{false, true} {
			s, tt := arrangedShell(t, layout, w, func(st *settings.Settings) { st.Panel, st.SidebarCollapsed = "queue", folded })
			home := s.lk.words(locales.RailHome())
			up := s.lk.words(locales.PanelUpNext())
			a, b := placeOf(t, tt, home), placeOf(t, tt, up)
			if a.X > w/2 || b.X < w/2 {
				t.Fatalf("%s, folded %v: the sidebar is at %+v and the panel at %+v, not as they come", layout, folded, a, b)
			}
			rearrange(t, s, tt, func(st *settings.Settings) { st.SwapSides = true })
			a, b = placeOf(t, tt, home), placeOf(t, tt, up)
			if a.X < w/2 || b.X > w/2 {
				t.Errorf("%s, folded %v: swapped, the sidebar is at %+v and the panel at %+v", layout, folded, a, b)
			}
			// The player bar doesn't follow.
			lyrics := placeOf(t, tt, locales.EpisodeLyrics())
			if lyrics.X < w/2 {
				t.Errorf("%s, folded %v: the player bar's buttons are at %+v", layout, folded, lyrics)
			}
		}
	}
}

// TestSwapSidesRightToLeft swaps the sides where the language reads right
// to left, whose sidebar is at the right as it comes: it goes to the left.
func TestSwapSidesRightToLeft(t *testing.T) {
	const w = 1700
	s, tt := arrangedShell(t, settings.LayoutTiles, w, func(st *settings.Settings) { st.Panel = "queue" })
	tt.SetDirection(ui.RightToLeft)
	tt.Frame()
	home := s.lk.words(locales.RailHome())
	if r := placeOf(t, tt, home); r.X < w/2 {
		t.Fatalf("right to left, the sidebar is at %+v", r)
	}
	rearrange(t, s, tt, func(st *settings.Settings) { st.SwapSides = true })
	if r := placeOf(t, tt, home); r.X > w/2 {
		t.Errorf("right to left and swapped, the sidebar is at %+v", r)
	}
	if r := placeOf(t, tt, s.lk.words(locales.PanelUpNext())); r.X < w/2 {
		t.Errorf("right to left and swapped, the panel is at %+v", r)
	}
}

// TestSwapSidesOnMac leaves the window's buttons room over the top bar
// when the sidebar is at the end, and still has the bar drag the window.
func TestSwapSidesOnMac(t *testing.T) {
	_, tt := arrangedShell(t, settings.LayoutTiles, 1500, func(st *settings.Settings) { st.SwapSides = true })
	tt.SetTitleBar(macTitleBar)
	tt.Frame()
	for _, label := range []string{locales.TopbarBack(), locales.TopbarForward()} {
		r := placeOf(t, tt, label)
		if r.X < macTitleBar.Left {
			t.Errorf("%q is at %+v, under the window's buttons %+v", label, r, macTitleBar)
		}
	}
	name := placeOf(t, tt, "mixmusic")
	if name.X < 1500/2 || name.X+name.W > 1500 {
		t.Errorf("the name is at %+v, not in the sidebar at the end", name)
	}
}

// edgeMid is the middle of the edge labelled label.
func edgeMid(t *testing.T, tt *ui.Tester, label string) (x, y float32) {
	t.Helper()
	r := placeOf(t, tt, label)
	return r.X + r.W/2, r.Y + r.H/2
}

// dragEdge drags the edge labelled label by dx.
func dragEdge(t *testing.T, s *shell, tt *ui.Tester, label string, dx float32) {
	t.Helper()
	x, y := edgeMid(t, tt, label)
	tt.Press(pt(x, y), 0)
	for step := float32(1); step <= 6; step++ {
		tt.MoveTo(pt(x+dx*step/6, y))
		tt.Frame()
	}
	tt.Release(pt(x+dx, y))
	drain(s)
	tt.Frame()
}

// TestResizeEdges drags the sidebar's edge and the panel's, within their
// limits, keeps the widths in settings.json, and has a double click put
// them back at the layout's.
func TestResizeEdges(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, func(st *settings.Settings) { st.Panel = "queue" })
	side, panel := locales.ArrangeResizeSidebar(), locales.ArrangeResizePanel()
	if got := s.railWidth(); got != s.lk.rail {
		t.Fatalf("the sidebar is %v wide, not its layout's %v", got, s.lk.rail)
	}
	dragEdge(t, s, tt, side, 40)
	if got, want := s.railWidth(), s.lk.rail+40; got != want || s.svc.Preferences.Get().SidebarWidth != int(want) {
		t.Errorf("dragged 40 wider, the sidebar is %v wide and settings.json keeps %d, want %v", got, s.svc.Preferences.Get().SidebarWidth, want)
	}
	dragEdge(t, s, tt, side, 900)
	if got := s.railWidth(); got != settings.MaxSidebarWidth {
		t.Errorf("dragged past the limit, the sidebar is %v wide", got)
	}
	dragEdge(t, s, tt, side, -900)
	if got := s.railWidth(); got != settings.MinSidebarWidth {
		t.Errorf("dragged back past the limit, the sidebar is %v wide", got)
	}

	// The panel's edge widens it as it moves toward the sidebar.
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != 340 {
		t.Fatalf("the panel is %v wide", got)
	}
	dragEdge(t, s, tt, panel, -60)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != 400 || s.svc.Preferences.Get().PanelWidth != 400 {
		t.Errorf("dragged 60 wider, the panel is %v wide and settings.json keeps %d", got, s.svc.Preferences.Get().PanelWidth)
	}
	dragEdge(t, s, tt, panel, -900)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != settings.MaxPanelWidth {
		t.Errorf("dragged past the limit, the panel is %v wide", got)
	}
	dragEdge(t, s, tt, panel, 900)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != settings.MinPanelWidth {
		t.Errorf("dragged back past the limit, the panel is %v wide", got)
	}

	for _, label := range []string{side, panel} {
		x, y := edgeMid(t, tt, label)
		tt.ClickAt(pt(x, y))
		tt.ClickAt(pt(x, y))
		drain(s)
		tt.Frame()
	}
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if st := s.svc.Preferences.Get(); st.SidebarWidth != 0 || st.PanelWidth != 0 || s.railWidth() != s.lk.rail || s.panelWidth() != 340 {
		// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
		t.Errorf("a double click left the sidebar at %v (%d) and the panel at %v (%d)", s.railWidth(), st.SidebarWidth, s.panelWidth(), st.PanelWidth)
	}
}

// TestResizeEdgesSwapped drags the edges of the sides swapped, which
// widen as they move away from their side of the window.
func TestResizeEdgesSwapped(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, func(st *settings.Settings) { st.Panel, st.SwapSides = "queue", true })
	dragEdge(t, s, tt, locales.ArrangeResizeSidebar(), -30)
	if got, want := s.railWidth(), s.lk.rail+30; got != want {
		t.Errorf("the sidebar at the end, dragged 30 toward the main pane, is %v wide, want %v", got, want)
	}
	dragEdge(t, s, tt, locales.ArrangeResizePanel(), 50)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != 390 {
		t.Errorf("the panel at the start, dragged 50 toward the main pane, is %v wide", got)
	}
}

// TestResizeEdgesKeys moves a focused edge by 16 DIPs with the arrow keys,
// to the limits with Home and End.
func TestResizeEdgesKeys(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1700, func(st *settings.Settings) { st.Panel = "queue" })
	press := func(key ui.Key) {
		tt.Key(0, key)
		drain(s)
		tt.Frame()
		tt.Frame()
	}
	side := locales.ArrangeResizeSidebar()
	click(t, s, tt, side)
	if info, _ := tt.AccessNamed(side); !info.Focused {
		t.Fatal("a click doesn't focus the sidebar's edge")
	}
	press(ui.KeyRight)
	if got, want := s.railWidth(), s.lk.rail+16; got != want {
		t.Errorf("Right: the sidebar is %v wide, want %v", got, want)
	}
	press(ui.KeyLeft)
	press(ui.KeyLeft)
	if got, want := s.railWidth(), s.lk.rail-16; got != want {
		t.Errorf("Left twice: the sidebar is %v wide, want %v", got, want)
	}
	press(ui.KeyEnd)
	if got := s.railWidth(); got != settings.MaxSidebarWidth {
		t.Errorf("End: the sidebar is %v wide", got)
	}
	press(ui.KeyHome)
	if got := s.railWidth(); got != settings.MinSidebarWidth {
		t.Errorf("Home: the sidebar is %v wide", got)
	}
	if got := s.svc.Preferences.Get().SidebarWidth; got != settings.MinSidebarWidth {
		t.Errorf("settings.json keeps %d", got)
	}

	panel := locales.ArrangeResizePanel()
	click(t, s, tt, panel)
	// Toward the main pane is left, for a panel at the end.
	press(ui.KeyLeft)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != 356 {
		t.Errorf("Left: the panel is %v wide", got)
	}
	press(ui.KeyEnd)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != settings.MaxPanelWidth {
		t.Errorf("End: the panel is %v wide", got)
	}
}

// TestWidthsGiveWay gives up the width added to the sidebar and the panel
// as the window narrows, so that the main pane keeps 560, and keeps what
// the user chose for when it widens.
func TestWidthsGiveWay(t *testing.T) {
	s, tt := arrangedShell(t, settings.LayoutTiles, 1400, func(st *settings.Settings) {
		st.Panel, st.SidebarWidth, st.PanelWidth = "queue", 300, 480
	})
	pane := func(w int) float32 {
		var got float32
		tt = partTester(t, s, func() {
			s.view()
			got = s.paneWidth()
		}, float32(w), 900)
		tt.Frame()
		return got
	}
	for _, w := range []int{1400, 1280, 1190, 1150} {
		if got := pane(w); got < paneLeast {
			t.Errorf("in a window %d wide, the main pane is %v wide", w, got)
		}
	}
	if st := s.svc.Preferences.Get(); st.SidebarWidth != 300 || st.PanelWidth != 480 {
		t.Errorf("the widths chosen became %d and %d", st.SidebarWidth, st.PanelWidth)
	}
	// Under 1100 the panel is 300 at most, and the sidebar folds.
	pane(1000)
	// TODO(mygo 1.0): panelWidth reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	if got := s.panelWidth(); got != 300 {
		t.Errorf("in a window 1000 wide, the panel is %v wide", got)
	}
	if got := s.railWidth(); got != foldedRail {
		t.Errorf("in a window 1000 wide, the sidebar is %v wide", got)
	}
}
