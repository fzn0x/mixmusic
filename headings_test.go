package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// headingsOf are the names of the headings of level in tt's window.
func headingsOf(tt *ui.Tester, level int) []string { return headingsIn(tt.AccessAll(), level) }

// headingsIn are the names of the headings of level among all.
func headingsIn(all []ui.AccessInfo, level int) []string {
	var out []string
	for _, a := range all {
		if a.Role == ui.RoleHeading && a.Level == level {
			out = append(out, a.Name)
		}
	}
	return out
}

// TestPagesHaveHeadings reads the title of a page and its panel's as headings
// of one level, and the page's sections as the next, under the light headings,
// their glow, and the others (#1600, #1824).
func TestPagesHaveHeadings(t *testing.T) {
	for _, c := range []struct {
		theme  string
		layout settings.Layout
	}{{"mix", settings.LayoutBlend}, {"mix", settings.LayoutTiles}, {"mix", settings.LayoutExpressive}, {"terminal", settings.LayoutTiles}} {
		s, tt := themed(t, c.theme, c.layout)
		s.showPanel(panelQueue)
		show(s, tt, "/settings/appearance")
		settle(tt)
		for level, wants := range map[int][]string{
			headTitle:   {locales.SettingsTitle(), locales.PanelUpNext()},
			headSection: {locales.AppearanceLayoutTitle(), locales.AppearanceThemeTitle()},
		} {
			got := headingsOf(tt, level)
			for _, want := range wants {
				if !slices.Contains(got, want) && !slices.Contains(got, s.lk.words(want)) {
					t.Errorf("%s, %s: no heading %q of level %d among %q", c.theme, c.layout, want, level, got)
				}
			}
			if level == headTitle && len(got) != len(wants) {
				t.Errorf("%s, %s: the titles are %q", c.theme, c.layout, got)
			}
		}
	}
}

// TestSongIsTheMainHeading: the song that plays is the only heading of level 1
// (#1824): the player bar's on the pages, with a link to its album and without,
// Now playing's own title there, whose sections are then of level 2, and the
// full-screen player's in place of both. With nothing playing there is none.
func TestSongIsTheMainHeading(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 900)
	s.showPanel(panelQueue)
	show(s, tt, "/library")
	settle(tt)
	if got := headingsOf(tt, headSong); len(got) != 0 {
		t.Errorf("with nothing playing, the main headings are %q", got)
	}
	loose := testTracks[1]
	loose.Album = nil
	related := media.Shelf{Title: "You might also like", Items: []media.Item{{Kind: media.ItemPlaylist, Playlist: &media.Playlist{ID: "pl-r", Title: "Quiet Hours"}}}}
	for _, tr := range []media.Track{testTracks[0], loose} {
		s.loads["related-"+tr.ID] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{related}}
	}
	s.p.PlayTracks([]media.Track{testTracks[0], loose}, 0)
	for i, tr := range []media.Track{testTracks[0], loose} {
		if i > 0 {
			s.p.Next()
		}
		s.settle(t, func(st player.State) bool { c, ok := st.Current(); return ok && st.Playing && c.Track.ID == tr.ID })
		for _, p := range []string{"/library", "/now-playing", "/library"} {
			show(s, tt, p)
			settle(tt)
			if got := headingsOf(tt, headSong); len(got) != 1 || !strings.EqualFold(got[0], tr.Title) {
				t.Errorf("%s plays, on %s: the main headings are %q", tr.Title, p, got)
			}
			titles := headingsOf(tt, headTitle)
			if named := slices.ContainsFunc(titles, func(n string) bool { return strings.EqualFold(n, locales.RailLibrary()) }); named != (p == "/library") {
				t.Errorf("%s plays, on %s: the titles are %q", tr.Title, p, titles)
			}
			if under := slices.ContainsFunc(titles, func(n string) bool { return strings.EqualFold(n, related.Title) }); under != (p == "/now-playing") {
				t.Errorf("%s plays, on %s: what relates to it is among the titles: %v, %q", tr.Title, p, under, titles)
			}
			accessible(t, p, tt)
		}
	}
	openFull(s, tt)
	if got := headingsOf(tt, headSong); !slices.Equal(got, []string{loose.Title}) {
		t.Errorf("in the full-screen player, the main headings are %q", got)
	}
}

// TestBarTitleIsSaidOnce: the player bar's heading isn't around the button of
// the title, whose name screen readers would say after the heading's as the
// focus comes to it, and leaves the button as wide as the names under it.
func TestBarTitleIsSaidOnce(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s := newTestShell(t)
		s.p.PlayTracks(testTracks, 0)
		s.settle(t, func(st player.State) bool { return st.Playing })
		tt := testerOf(t, s, w, 800)
		show(s, tt, "/library")
		settle(tt)
		head, ok := tt.AccessByRole(ui.RoleHeading, testTracks[0].Title)
		if !ok || head.Level != headSong || head.Focusable {
			t.Fatalf("%d wide: the bar has the heading %v, %+v", w, ok, head)
		}
		// In a narrow window, the button says what plays, and opens it.
		name := testTracks[0].Title
		if s.phone.on {
			name = s.nowPlayingWords(testTracks[0])
		}
		button, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || button.ParentID == head.ID {
			t.Errorf("%d wide: the button of the title is there: %v, in its heading: %v", w, ok, button.ParentID == head.ID)
		}
		in, box := button.UnclippedBounds, head.UnclippedBounds
		if box.W <= 0 || in.X < box.X || in.Y < box.Y || in.X+in.W > box.X+box.W || in.Y+in.H > box.Y+box.H {
			t.Errorf("%d wide: the heading at %v isn't around the button at %v", w, box, in)
		}
		if !s.phone.on && in.W != box.W {
			t.Errorf("the button of the title is %v wide in a box of %v", in.W, box.W)
		}
		// The heading behind it takes no click from it.
		tt.ClickAt(ui.Point{X: in.X + in.W/2, Y: in.Y + in.H/2})
		drain(s)
		tt.Frame()
		if !s.phone.on && !strings.HasPrefix(s.router.Path(), "/album/") {
			t.Errorf("a click on the title shows %s, not its album", s.router.Path())
		}
		if s.phone.on && !s.phone.sheet.Peek() {
			t.Error("a click on the phone's bar opens no sheet")
		}
	}
}

// TestPhoneBarHasNoHeading: a phone's screen reader, which tells no levels,
// would stop at the bar's heading and at its button alike.
func TestPhoneBarHasNoHeading(t *testing.T) {
	asDevice(t, "android", 412, 900)
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 412, 900)
	show(s, tt, "/library")
	settle(tt)
	if got := headingsOf(tt, headSong); len(got) != 0 {
		t.Errorf("the phone's bar has the headings %q", got)
	}
}

// TestShelvesInAShelfAreUnderIt: the shelves that a shelf opened holds are
// parts of it, and the moods in a narrow window's Search parts of Explore.
func TestShelvesInAShelfAreUnderIt(t *testing.T) {
	s, tt := homeOf(t, []media.Shelf{{Title: "Recaps", Source: media.SourceYouTube, Items: moreAlbums("Recap", 3),
		MoreID: "UCrecaps", MorePageType: "MUSIC_PAGE_TYPE_USER_CHANNEL"}})
	s.loads["more:UCrecaps/"] = &loaded[[]media.Shelf]{done: true, value: []media.Shelf{
		{Title: "On repeat", Source: media.SourceYouTube, Items: trackItems(moreTracks("Repeat", 4))},
		{Title: "Albums", Source: media.SourceYouTube, Items: moreAlbums("List", 3)},
	}}
	click(t, s, tt, locales.ShelfMoreLabel("Recaps"))
	hasHeadings(t, s, tt, headSection, "Recaps")
	hasHeadings(t, s, tt, headPart, "On repeat", "Albums")
	accessible(t, "a shelf opened", tt)

	s = newTestShell(t)
	s.set.YouTubeMusicOn = true
	s.save()
	s.loads["moods"] = &loaded[[]youtube.MoodGroup]{done: true, value: []youtube.MoodGroup{{Title: "Genres", Moods: []youtube.Mood{{Title: "Jazz"}}}}}
	tt = testerOf(t, s, 420, 1600)
	show(s, tt, "/search")
	settle(tt)
	hasHeadings(t, s, tt, headSection, locales.ExploreTitle())
	hasHeadings(t, s, tt, headPart, "Genres")
	accessible(t, "/search", tt)
}

// hasHeadings checks that tt's window has a heading of level of each name.
func hasHeadings(t *testing.T, s *shell, tt *ui.Tester, level int, names ...string) {
	t.Helper()
	got := headingsOf(tt, level)
	for _, want := range names {
		if !slices.Contains(got, want) && !slices.Contains(got, s.lk.words(want)) {
			t.Errorf("no heading %q of level %d among %q", want, level, got)
		}
	}
}

// TestLateWidgetIsUnderTheSong: a plugin's widget that comes after Now playing
// was built has the levels of the page's other sections.
func TestLateWidgetIsUnderTheSong(t *testing.T) {
	s := newTestShell(t)
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/now-playing")
	settle(tt)
	installPlugin(t, s, "late", `
export default function activate(api) {
  api.ui.addWidget({ id: "w", title: "late widget", render(view) { view.set({ type: "heading", text: "inside" }) } });
}`, nil)
	runPlugins(t, s, "late")
	until(t, s, tt, "the widget", func() bool { return tt.HasText("inside") })
	hasHeadings(t, s, tt, headTitle, "late widget")
	hasHeadings(t, s, tt, headSection, "inside")
	accessible(t, "/now-playing", tt)
}

// TestWindowPartsAreUnderTheirGroup: the lists of the window's parts, and what
// each hides, are parts of the settings' group that holds them.
func TestWindowPartsAreUnderTheirGroup(t *testing.T) {
	s := newTestShell(t)
	s.set.PlayerBar = []settings.Arranged{{Key: s.barParts()[0].key, Hidden: true}}
	s.save()
	tt := testerOf(t, s, 1280, 900)
	show(s, tt, "/settings/appearance")
	settle(tt)
	got := headingsOf(tt, headPart)
	for i := range got {
		got[i] = strings.ToLower(got[i])
	}
	want := []string{strings.ToLower(locales.ArrangePlayerBar()), strings.ToLower(locales.HomeEditHidden()), strings.ToLower(locales.ArrangeSidebar())}
	if !slices.Equal(got, want) {
		t.Errorf("the parts are %q, not %q", got, want)
	}
	accessible(t, "Settings", tt)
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
	if got := headingsOf(tt, headSection); !slices.Equal(got, names) && !slices.Equal(got, lowered(s, names)) {
		t.Errorf("the shelves' headings are %q", got)
	}
	if built["Eighth"] {
		t.Error("the last shelf is built already: it shows nothing of one that isn't")
	}
	// It is as tall as the others: nothing moves as its buttons come.
	tall := map[float32]bool{}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && a.Level == headSection {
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
	got := headingsOf(tt, headSection)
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
