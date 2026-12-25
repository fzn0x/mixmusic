package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// headingsOf are the names of the headings of level in tt's window.
func headingsOf(tt *ui.Tester, level int) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && a.Level == level {
			out = append(out, a.Name)
		}
	}
	return out
}

// TestPagesHaveHeadings reads the title of a page as its main heading, once,
// and its sections as the next level, under the light headings, their glow,
// and the others (#1600).
func TestPagesHaveHeadings(t *testing.T) {
	for _, c := range []struct {
		theme  string
		layout settings.Layout
	}{{"mix", settings.LayoutBlend}, {"mix", settings.LayoutTiles}, {"mix", settings.LayoutExpressive}, {"terminal", settings.LayoutTiles}} {
		s, tt := themed(t, c.theme, c.layout)
		s.showPanel(panelQueue)
		show(s, tt, "/settings/appearance")
		settle(tt)
		title := s.lk.words(locales.SettingsTitle())
		if got := headingsOf(tt, 1); len(got) != 1 || got[0] != title && got[0] != locales.SettingsTitle() {
			t.Errorf("%s, %s: the main headings are %q, not %q", c.theme, c.layout, got, title)
		}
		got := headingsOf(tt, 2)
		for _, want := range []string{locales.AppearanceLayoutTitle(), locales.AppearanceThemeTitle(), locales.PanelUpNext()} {
			if !slices.Contains(got, want) && !slices.Contains(got, s.lk.words(want)) {
				t.Errorf("%s, %s: no heading %q among %q", c.theme, c.layout, want, got)
			}
		}
	}
}

// TestFarShelvesHaveHeadings: a shelf too far to be built yet has its
// heading, for screen readers to go to.
func TestFarShelvesHaveHeadings(t *testing.T) {
	s := newTestShell(t)
	names := []string{"First", "Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth"}
	built := map[string]bool{}
	tt := newTester(t, s, func() {
		s.inPage(s.newPage("/"), func() {
			s.pageScroll(func() {
				for _, name := range names {
					s.shelf(name, name, func() {
						built[name] = true
						ui.Box().Style(style.Width(100), style.Height(300))
					})
				}
			})
		})
	}, 1280, 600)
	settle(tt)
	if got := headingsOf(tt, 2); !slices.Equal(got, names) && !slices.Equal(got, lowered(s, names)) {
		t.Errorf("the shelves' headings are %q", got)
	}
	if built["Eighth"] {
		t.Error("the last shelf is built already: it shows nothing of one that isn't")
	}
	// It is as tall as the others: nothing moves as its buttons come.
	tall := map[float32]bool{}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && a.Level == 2 {
			tall[a.UnclippedBounds.H] = true
		}
	}
	if len(tall) != 1 {
		t.Errorf("the headings are %v tall, not all alike", tall)
	}
}

// TestHeadingStaysAsShelfBuilds: a screen reader that goes to the heading of a
// shelf far away scrolls to it, which builds the shelf. The heading is the one
// it went to, not another in its place.
func TestHeadingStaysAsShelfBuilds(t *testing.T) {
	s := newTestShell(t)
	var heads []ui.Element
	built := false
	tt := newTester(t, s, func() {
		s.inPage(s.newPage("/"), func() {
			s.pageScroll(func() {
				ui.Box().Style(style.Height(4000), style.NoShrink(true))
				// Not among the first of the page, which build at once.
				s.nearRooms.of = map[string]*nearRoom{"/ far": {}}
				s.nearBuilds("far", ui.Column(), 300, func(func() bool) {
					heads = append(heads, s.sectionHead("Far", nil))
				}, func() {
					built = true
					ui.Box().Style(style.Height(250))
				})
			})
		})
	}, 1280, 600)
	settle(tt)
	if built {
		t.Fatal("the shelf is built from afar")
	}
	if !reveal(tt, s.lk.words("Far")) {
		t.Fatal("the page doesn't scroll to the shelf")
	}
	settle(tt)
	if !built || len(heads) != 1 || !heads[0].Valid() {
		t.Errorf("the shelf is built: %v, and its heading was made %d times", built, len(heads))
	}
}

// TestPhonesHearShelvesBuilt: a phone's reader goes to a heading without
// scrolling to it, so that it is told of a shelf's once the shelf is made.
func TestPhonesHearShelvesBuilt(t *testing.T) {
	asDevice(t, "ios", 412, 600)
	s := newTestShell(t)
	names := []string{"First", "Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth"}
	built := map[string]bool{}
	tt := newTester(t, s, func() {
		s.inPage(s.newPage("/"), func() {
			s.pageScroll(func() {
				for _, name := range names {
					s.shelf(name, name, func() {
						built[name] = true
						ui.OnCleanup(func() { built[name] = false })
						ui.Box().Style(style.Width(100), style.Height(300))
					})
				}
			})
		})
	}, 412, 600)
	settle(tt)
	got := headingsOf(tt, 2)
	if len(got) == 0 || len(got) == len(names) {
		t.Fatalf("a phone hears the headings %q", got)
	}
	for _, name := range names {
		if told := slices.Contains(got, s.lk.words(name)); told != built[name] {
			t.Errorf("%s is built: %v, and its heading told: %v", name, built[name], told)
		}
	}
}

// lowered are names as the layout's titles write them.
func lowered(s *shell, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = s.lk.words(n)
	}
	return out
}

// TestWindowHasLandmarks reads the window's parts as regions with names on a
// computer, and none on a phone, whose screen reader would stop at each as at
// a thing of its own (#1600).
func TestWindowHasLandmarks(t *testing.T) {
	regions := func(tt *ui.Tester) map[ui.AccessRole]string {
		out := map[ui.AccessRole]string{}
		for _, a := range tt.AccessAll() {
			switch a.Role {
			case ui.RoleMain, ui.RoleNavigation, ui.RoleSearch, ui.RoleRegion, ui.RoleComplementary:
				if was, ok := out[a.Role]; ok {
					t.Errorf("two parts of role %v: %q and %q", a.Role, was, a.Name)
				}
				out[a.Role] = a.Name
			}
		}
		return out
	}
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 800)
	show(s, tt, "/library")
	got := regions(tt)
	for role, want := range map[ui.AccessRole]string{ui.RoleNavigation: "Sidebar", ui.RoleSearch: "Search", ui.RoleRegion: "Player bar", ui.RoleComplementary: locales.PanelUpNext()} {
		if got[role] != want {
			t.Errorf("the part of role %v is %q, not %q", role, got[role], want)
		}
	}
	if _, ok := got[ui.RoleMain]; !ok {
		t.Error("the page is no main part")
	}
	s.showPanel(panelLyrics)
	drain(s)
	tt.Frame()
	if name := regions(tt)[ui.RoleComplementary]; name != s.lyricsTitle() {
		t.Errorf("with the lyrics open, the panel is %q", name)
	}

	asDevice(t, "android", 412, 915)
	s = newTestShell(t)
	tt = testerOf(t, s, 412, 915)
	show(s, tt, "/library")
	if got := regions(tt); len(got) != 0 {
		t.Errorf("a phone has the regions %v", got)
	}
}
