package main

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The phones the tests hold the window as: an iPhone's 390 by 844 DIPs, and
// an Android phone's 360 by 800.
var testPhones = [][2]int{{390, 844}, {360, 800}}

// tabBarHeight is the height of the phone's bar of tabs, as footTabs draws
// it on the system the tests run on.
func tabBarHeight() float32 {
	if mobile.Current() == mobile.Cupertino {
		return 49
	}
	return 80
}

// tapTab taps tab i of the phone's bar with a finger, in a window w by h
// whose foot an inset of bottom covers, as a phone's home bar does.
func tapTab(s *shell, tt *ui.Tester, w, h int, bottom float32, i int) {
	x := float32(w) * (float32(i) + 0.5) / float32(len(phoneTabs))
	y := float32(h) - bottom - tabBarHeight()/2
	tap(s, tt, x, y)
}

// tap taps the window at (x, y) with a finger, and lets what it started
// end.
func tap(s *shell, tt *ui.Tester, x, y float32) {
	tt.FingerDown(pt(x, y))
	tt.FingerUp(pt(x, y))
	drain(s)
	tt.Frame()
	tt.Advance(time.Second)
}

// tapOn taps what shows or is labeled label.
func tapOn(t *testing.T, s *shell, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q to tap: %q", label, tt.Texts())
	}
	tap(s, tt, r.X+r.W/2, r.Y+r.H/2)
}

// tapBarSong taps the song in the player bar of a phone's layout, which
// opens Now playing.
func tapBarSong(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	cur, ok := s.st.Current()
	if !ok {
		t.Fatal("no song plays")
	}
	tapOn(t, s, tt, ui.Untrack(func() string { return s.nowPlayingWords(cur.Track) }))
}

// TestPhoneLayoutFollowsWidth lays a window narrower than 600 DIPs out as
// a phone's, whatever the device (#889): the tabs, no rail and no top bar,
// and the phone's narrow margins. At 600 and wider it's a computer's again,
// on the same page, as an iPad's window that leaves Slide Over.
func TestPhoneLayoutFollowsWidth(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	wide := designOf(s.set.Layout).gutter
	for _, c := range []struct {
		w, h  int
		phone bool
	}{{390, 844, true}, {360, 800, true}, {599, 900, true}, {600, 900, false}, {1280, 820, false}, {390, 844, true}} {
		tt.Resize(float32(c.w), float32(c.h))
		show(s, tt, "/library")
		_, palette := tt.Find(locales.TopbarPalette())
		switch {
		case s.phone.on != c.phone:
			t.Errorf("%dx%d: the phone's layout %v, want %v", c.w, c.h, s.phone.on, c.phone)
		case s.router.SystemStack != c.phone:
			t.Errorf("%dx%d: the pages as the system's stack %v, want %v", c.w, c.h, s.router.SystemStack, c.phone)
		case palette == c.phone:
			t.Errorf("%dx%d: the top bar shows %v, want %v", c.w, c.h, palette, !c.phone)
		case c.phone && s.lk.gutter != phoneGutter, !c.phone && s.lk.gutter != wide:
			t.Errorf("%dx%d: the pages' margins %v", c.w, c.h, s.lk.gutter)
		case s.router.Path() != "/library":
			t.Errorf("%dx%d: the window went to %q", c.w, c.h, s.router.Path())
		}
		// A tab is labeled as it shows its label.
		texts := slices.Compact(tt.Texts())
		tabs := []string{"home", "search", "library", "more"}
		if has := slices.Contains(texts, "more") && slices.Contains(texts, "home"); has != c.phone {
			t.Errorf("%dx%d: the tabs show %v, want %v: %q", c.w, c.h, has, c.phone, texts)
		} else if c.phone && !slices.Equal(texts[len(texts)-len(tabs):], tabs) {
			t.Errorf("%dx%d: the window ends in %q, want the tabs %q", c.w, c.h, texts[len(texts)-len(tabs):], tabs)
		}
	}
}

// TestPhoneKeepsTheSystemsBar makes the pages again, as the theme changes,
// once those before them have gone: the system's bar is of the pages made
// while no others have it, so with both at once, a phone lost it. The page
// goes on from where it was scrolled. The full-screen lyrics take the bar
// away while they show, and leave no other in its place, also when the
// window is made again as they do.
func TestPhoneKeepsTheSystemsBar(t *testing.T) {
	asDevice(t, "android", 390, 844)
	defer func(names func(*shell) bool, pages func(*shell)) { systemBarNames, showPages = names, pages }(systemBarNames, showPages)
	systemBarNames = func(s *shell) bool { return s.router.SystemStack }
	show, live, most, made := showPages, 0, 0, 0
	showPages = func(s *shell) {
		live, made = live+1, made+1
		most = max(most, live)
		ui.OnCleanup(func() { live-- })
		show(s)
	}
	s, tt := stageOn(t, stageSong, time.Second, false)
	s.toggleStage()
	tt.Resize(390, 844)
	s.navigate("/settings/appearance")
	settle(tt)
	s.hereOf("").scroll.ScrollTo(0, 300)
	settle(tt)
	check := func(after string, times int, bar bool) {
		t.Helper()
		settle(tt)
		if made != times || live != 1 {
			t.Errorf("after %s, the pages were made %d times, %d of them show", after, made, live)
		}
		if s.router.SystemStack != bar {
			t.Errorf("after %s, the system's bar shows: %v", after, !bar)
		}
		if y := s.hereOf("").scroll.Y(); y != 300 {
			t.Errorf("after %s, the page is scrolled to %v", after, y)
		}
		made = 0
	}
	most, made = 0, 0
	for _, theme := range []string{"daylight", "mix"} {
		wear(s, theme, nil)
		check(theme, 1, true)
	}
	if most != 1 {
		t.Errorf("%d views of the pages were made at once", most)
	}
	s.toggleStage()
	check("the lyrics opened", 1, false)
	wear(s, "daylight", nil)
	check("the theme changed under the lyrics", 1, false)
	s.toggleStage()
	check("the lyrics closed", 1, true)
	if _, ok := tt.Find(locales.TopbarBack()); ok {
		t.Error("the window shows a way back of its own under the system's bar")
	}
}

// TestPhonePagesKeepTheirPlace makes the pages again, for another theme and
// for the full-screen lyrics: the page behind the one shown is where it was
// scrolled as the user goes back to it, and at its top as they visit it
// anew. The field the user types in keeps the focus, for the phone's
// keyboard to stay, though its page goes before the new one is made.
func TestPhonePagesKeepTheirPlace(t *testing.T) {
	asDevice(t, "android", 390, 844)
	defer func(names func(*shell) bool) { systemBarNames = names }(systemBarNames)
	systemBarNames = func(s *shell) bool { return s.router.SystemStack }
	s, tt := stageOn(t, stageSong, time.Second, false)
	s.toggleStage()
	tt.Resize(390, 844)
	at := func(when string, want float32) {
		t.Helper()
		settle(tt)
		if y := s.hereOf("").scroll.Y(); y != want {
			t.Errorf("%s, %s is scrolled to %v, want %v", when, s.router.Path(), y, want)
		}
	}
	for name, again := range map[string]func(){
		"another theme": func() { wear(s, "daylight", nil) },
		"the lyrics":    func() { s.toggleStage(); settle(tt); s.toggleStage() },
	} {
		s.navigate("/settings/appearance")
		settle(tt)
		s.hereOf("").scroll.ScrollTo(0, 300)
		settle(tt)
		s.navigate("/stats")
		settle(tt)
		again()
		settle(tt)
		s.router.Back()
		at("back after "+name, 300)
		s.navigate("/stats")
		settle(tt)
		again()
		wear(s, "mix", nil)
		settle(tt)
		s.navigate("/settings/appearance")
		at("anew after "+name, 0)
	}
	s.navigate("/settings")
	settle(tt)
	label := locales.SettingsSearchLabel()
	tt.Click(label)
	settle(tt)
	for i, theme := range []string{"daylight", "mix"} {
		tt.Type([]string{"so", "ng"}[i])
		settle(tt)
		wear(s, theme, nil)
		settle(tt)
		if !tt.Focused(label) {
			t.Errorf("the settings' search lost the focus as the theme became %s", theme)
		}
	}
	if box, ok := tt.AccessByRole(ui.RoleTextField, label); !ok || box.Value != "song" {
		t.Errorf("song typed through two themes, the settings' search is %+v", box)
	}
	s.toggleStage()
	settle(tt)
	if tt.Focused(label) {
		t.Error("the settings' search has the focus under the lyrics")
	}
	s.toggleStage()
	settle(tt)
	if !tt.Focused(label) {
		t.Error("the settings' search lost the focus to the lyrics, which closed")
	}
	s.navigate("/stats")
	settle(tt)
	s.navigate("/settings")
	settle(tt)
	if tt.Focused(label) {
		t.Error("a later visit to the settings gives their search the focus")
	}
}

// TestPagesKeepTheirOwnPlace makes the pages again, on a phone as the
// full-screen lyrics close and on a computer for another theme: only the
// visit scrolled goes on from its place, and only until the user scrolls it
// elsewhere.
func TestPagesKeepTheirOwnPlace(t *testing.T) {
	for _, w := range []int{390, 1280} {
		open := func() (s *shell, tt *ui.Tester, again func()) {
			if w > 600 {
				s = newTestShell(t)
				tt = testerOf(t, s, w, 820)
				theme := 0
				return s, tt, func() {
					theme = 1 - theme
					wear(s, []string{"mix", "daylight"}[theme], nil)
					settle(tt)
				}
			}
			asDevice(t, "android", 390, 844)
			s, tt = stageOn(t, stageSong, time.Second, false)
			s.toggleStage()
			tt.Resize(390, 844)
			return s, tt, func() {
				for range 2 {
					s.toggleStage()
					settle(tt)
				}
			}
		}
		visit := func(s *shell, tt *ui.Tester, path string, y float32) {
			t.Helper()
			s.navigate(path)
			settle(tt)
			s.hereOf("").scroll.ScrollTo(0, y)
			settle(tt)
		}
		// The place shows, as the page scrolled counts for the visit made last.
		box := func(tt *ui.Tester) float32 {
			t.Helper()
			r, ok := tt.Find(locales.SettingsSearchLabel())
			if !ok {
				t.Fatalf("%d wide, no settings: %q", w, tt.Texts())
			}
			return r.Y
		}

		// A section picked shows from where the page is, whatever an older
		// visit to it scrolled to.
		s, tt, again := open()
		visit(s, tt, "/settings/playback", 900)
		visit(s, tt, "/stats", 0)
		visit(s, tt, "/settings", 0)
		top := box(tt)
		again()
		if err := tt.Click(locales.SettingsTabPlayback()); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if y := box(tt); !stillAt(y, top) {
			t.Errorf("%d wide, a section an older visit scrolled shows the search box at %v, not %v", w, y, top)
		}
		// The page of sections stays as one is picked, and its place with it.
		s, tt, again = open()
		visit(s, tt, "/settings", 0)
		if err := tt.Click(locales.SettingsTabPlayback()); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		s.hereOf("").scroll.ScrollTo(0, 100)
		settle(tt)
		again()
		if y := box(tt); !stillAt(y, top-100) {
			t.Errorf("%d wide, a section picked and scrolled, then made again, shows the search box at %v, not %v", w, y, top-100)
		}

		// Two visits to a page keep a place each, whichever shows as the
		// window is made again, once or twice.
		const page = "/settings/appearance"
		place := func(when string, want float32) {
			t.Helper()
			settle(tt)
			if y := top - box(tt); !stillAt(y, want) {
				t.Errorf("%d wide, %s, the page is scrolled to %v, not %v", w, when, y, want)
			}
		}
		for _, times := range []int{0, 1, 2} {
			s, tt, again = open()
			remake := func() {
				for range times {
					again()
				}
			}
			visit(s, tt, page, 150)
			visit(s, tt, "/stats", 0)
			visit(s, tt, page, 300)
			remake()
			place("the second visit made again", 300)
			s.router.Back()
			settle(tt)
			remake()
			s.router.Back()
			place("back at the first visit", 150)
			remake()
			place("the first visit made again", 150)
			s.router.Go(2)
			place("forward at the second visit", 300)
			s.router.Go(-2)
			settle(tt)
			// Another page takes the place of those after it.
			visit(s, tt, "/library", 0)
			remake()
			s.router.Back()
			place("back from another page", 150)
			remake()
			visit(s, tt, page+"?q=zzz", 0)
			visit(s, tt, "/stats", 0)
			visit(s, tt, page, 0)
			place("a third visit", 0)
		}

		// The sections of one page keep a place each.
		for _, y := range []float32{120, 900} {
			for _, after := range []string{"", "made again", "from another page, made again"} {
				s, tt, again = open()
				visit(s, tt, "/settings/playback", 0)
				visit(s, tt, page, y)
				visit(s, tt, "/settings/accounts", 0)
				back := -1
				if after == "from another page, made again" {
					visit(s, tt, "/stats", 0)
					back = -2
				}
				if after != "" {
					again()
				}
				s.router.Go(back)
				place("back at a section "+after, y)
			}
		}

		// A swipe back makes the page before it goes there.
		swipe := func(finish bool) {
			g := s.router.BeginBack()
			for i := range 5 {
				g.Update(float32(i+1) / 6)
				tt.Frame()
			}
			if finish {
				g.Finish()
			} else {
				g.Cancel()
			}
			settle(tt)
		}
		if w < 600 {
			s, tt, again = open()
			visit(s, tt, page, 150)
			visit(s, tt, "/library", 0)
			visit(s, tt, page, 300)
			again()
			swipe(false)
			again()
			place("a swipe back given up, and made again", 300)
			s.router.Back()
			settle(tt)
			again()
			shown := s.hereOf("")
			swipe(false)
			if s.hereOf("") != shown || s.hereOf("/library") != shown {
				t.Error("a swipe back given up has the page shown be the one before it")
			}
			swipe(true)
			place("swiped back to", 150)
			// What a section reads makes it again while its own page shows.
			own := false
			for pg := range s.pages {
				own = own || pg.path == page && !*pg.sections
			}
			if !own {
				t.Error("swiped back to, the section shown isn't held as its page's")
			}

			// A page replaced by the one before it is a page of its own beside
			// it.
			for _, finish := range []bool{false, true} {
				s, tt, again = open()
				visit(s, tt, page, 150)
				visit(s, tt, "/stats", 0)
				s.router.Replace(page)
				settle(tt)
				s.hereOf("").scroll.ScrollTo(0, 300)
				settle(tt)
				again()
				shown := s.hereOf("")
				swipe(finish)
				if finish {
					place("swiped back to the page beside it", 150)
					continue
				}
				if s.hereOf("") != shown {
					t.Error("a swipe back given up has the page beside the one shown take its place")
				}
				shown.scroll.ScrollTo(0, 500)
				settle(tt)
				again()
				place("a swipe back given up beside its like, and made again", 500)
			}
		}

		// A place the page isn't tall enough for any more waits until it is
		// again, and is given up as the user scrolls elsewhere.
		sc := s.hereOf("").scroll
		sc.ScrollTo(0, sc.MaxY())
		settle(tt)
		was := sc.Y()
		text := func(scale float64) {
			s.setPref(func(st *settings.Settings) { st.FontScale = scale })
			s.restyle()
			settle(tt)
			sc = s.hereOf("").scroll
		}
		visit(s, tt, "/stats", 0)
		text(0.9)
		s.router.Back()
		settle(tt)
		sc = s.hereOf("").scroll
		if sc.Y() >= was || sc.Y() != sc.MaxY() {
			t.Errorf("%d wide, left at its end, %v, the page is at %v of %v with smaller text", w, was, sc.Y(), sc.MaxY())
		}
		if text(1); sc.Y() != was {
			t.Errorf("%d wide, the text as large again, the page is at %v, not %v", w, sc.Y(), was)
		}
		text(0.9)
		if w < 600 {
			// However slowly a finger does.
			const step, steps = 0.4, 100
			tt.FingerDown(pt(200, 300))
			for i := range steps {
				tt.FingerMove(pt(200, 300+step*float32(i+1)))
				tt.Frame()
			}
			if y, end := sc.Y(), sc.MaxY(); y > end-step*steps/2 {
				t.Errorf("a finger drags the page slowly from its end, %v, to %v", end, y)
			}
			tt.FingerUp(pt(200, 300+step*steps))
			settle(tt)
		}
		sc.ScrollTo(0, 100)
		settle(tt)
		tt.Resize(float32(w), 760)
		settle(tt)
		if y := sc.Y(); y != 100 {
			t.Errorf("%d wide, scrolled to 100, the page went to %v as the window shrank", w, y)
		}
	}
}

// TestPhoneTabsTold reads the phone's bar as screen readers get it, on Home
// and once Library is chosen: the tab chosen, and no other, is told. On a
// phone they are buttons, one of them selected, in no list that would be a
// stop without a name: MyGo never told Android which of its tabs is,
// up to its beta.17 (egoist/mygo#4616). In a computer's narrow window they are a list's tabs.
func TestPhoneTabsTold(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		tt := testerOf(t, s, 360, 800)
		show(s, tt, "/")
		role := ui.RoleTab
		if phone {
			role = ui.RoleButton
		}
		for _, chosen := range []int{0, 2} {
			tapTab(s, tt, 360, 800, 0, chosen)
			for i, tab := range phoneTabs {
				name := s.lk.words(tab.label())
				told := 0
				for _, a := range tt.AccessAll() {
					if a.Name != name || a.Bounds.Y < 800-tabBarHeight() {
						continue
					}
					told++
					if a.Role != role || a.Selected != (i == chosen) {
						t.Errorf("phone %v, tab %d chosen: %q has role %d, selected %v", phone, chosen, name, a.Role, a.Selected)
					}
				}
				if told != 1 {
					t.Errorf("phone %v: %q is read %d times", phone, name, told)
				}
			}
			for _, a := range tt.AccessAll() {
				if phone && a.Role == ui.RoleTabList {
					t.Errorf("a phone's bar is a list of tabs, named %q", a.Name)
				}
			}
		}
	}
}

// TestPhoneTabs goes from tab to tab of the phone's bar with a finger. A
// tab starts the history afresh, with no way back to another; a page it
// opens has a way back, in the window's own bar where the system shows
// none, and keeps its tab lit. More lists the pages the bar has no room
// for, and Search shows the search box.
func TestPhoneTabs(t *testing.T) {
	for _, size := range testPhones {
		w, h := size[0], size[1]
		s := newTestShell(t)
		tt := testerOf(t, s, w, h)
		show(s, tt, "/")
		if s.phone.tab.Peek() != 0 {
			t.Fatalf("%dx%d: Home shows tab %d", w, h, s.phone.tab.Peek())
		}
		tapTab(s, tt, w, h, 0, 1)
		if s.router.Path() != "/search" || s.phone.tab.Peek() != 1 || s.router.CanGoBack() {
			t.Fatalf("%dx%d: Search's tab went to %q, tab %d, back %v", w, h, s.router.Path(), s.phone.tab.Peek(), s.router.CanGoBack())
		}
		if _, ok := tt.Find(locales.TopbarSearch()); !ok {
			t.Errorf("%dx%d: no search box on Search's tab: %q", w, h, tt.Texts())
		}
		if _, ok := tt.Find(locales.TopbarBack()); ok {
			t.Errorf("%dx%d: a way back on a tab's first page", w, h)
		}
		tapTab(s, tt, w, h, 0, 3)
		if s.router.Path() != morePath || s.phone.tab.Peek() != 3 {
			t.Fatalf("%dx%d: More's tab went to %q, tab %d", w, h, s.router.Path(), s.phone.tab.Peek())
		}
		for _, page := range []string{"explore", "podcasts", "stats", "marketplace", "settings"} {
			if _, ok := tt.Find(page); !ok {
				t.Errorf("%dx%d: More has no %s: %q", w, h, page, tt.Texts())
			}
		}
		tapOn(t, s, tt, "settings")
		if s.router.Path() != "/settings" || s.phone.tab.Peek() != 3 {
			t.Fatalf("%dx%d: More's settings went to %q, tab %d", w, h, s.router.Path(), s.phone.tab.Peek())
		}
		tapOn(t, s, tt, locales.TopbarBack())
		if s.router.Path() != morePath {
			t.Fatalf("%dx%d: back from the settings went to %q", w, h, s.router.Path())
		}
		tapOn(t, s, tt, "stats")
		tapTab(s, tt, w, h, 0, 2)
		if s.router.Path() != "/library" || s.phone.tab.Peek() != 2 || s.router.CanGoBack() {
			t.Errorf("%dx%d: Library's tab went to %q, tab %d, back %v", w, h, s.router.Path(), s.phone.tab.Peek(), s.router.CanGoBack())
		}
	}
}

// TestPhoneTabsChangeAlike goes from each tab of the phone's bar to each
// other, from its first page and from one opened there, and to Home from
// the pages of other tabs that Home opens: halfway, the page coming is in
// its place, as wide as the window, and still fading in, where Home's slid
// over the others (#1241). A page opened from Home slides in.
func TestPhoneTabsChangeAlike(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	heads := make([]string, len(phoneTabs))
	for i, tab := range phoneTabs {
		heads[i] = tab.label()
	}
	at := func(i int) (ui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			// The page itself, which its heading names, as wide as the
			// window, not a part of it of the same name.
			if a.Role == ui.RoleGroup && a.Name == heads[i] && a.Bounds.W == 390 {
				return a.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	const half = 60 * time.Millisecond
	change := func(from, to int, opened string) {
		t.Helper()
		s.toTab(phoneTabs[from].path)
		if opened != "" {
			s.navigate(opened)
		}
		drain(s)
		settle(tt)
		s.toTab(phoneTabs[to].path)
		tt.Frame()
		tt.Advance(half)
		mid, ok := at(to)
		if !ok {
			t.Errorf("%s to %s, %q opened: halfway, the page isn't in its place", heads[from], heads[to], opened)
		}
		fading := tt.Image()
		settle(tt)
		if end, _ := at(to); mid.X != end.X {
			t.Errorf("%s to %s, %q opened: halfway, the page is at %v, not at %v", heads[from], heads[to], opened, mid.X, end.X)
		}
		if slices.Equal(fading.Pix, tt.Image().Pix) {
			t.Errorf("%s to %s, %q opened: the page doesn't fade in", heads[from], heads[to], opened)
		}
		if s.router.CanGoBack() {
			t.Errorf("%s to %s, %q opened: there is a way back", heads[from], heads[to], opened)
		}
	}
	for from := range phoneTabs {
		for to := range phoneTabs {
			if from != to {
				change(from, to, "")
				change(from, to, "/album/al-x")
			}
		}
	}
	for _, opened := range []string{"/library/liked", "/settings/accounts", "/library"} {
		change(0, 0, opened)
	}
	pullAlbum(s, 3)
	s.toTab("/")
	drain(s)
	settle(tt)
	s.navigate("/album/al-x")
	tt.Frame()
	tt.Advance(half)
	mid, _ := tt.Find("Lantern 1")
	settle(tt)
	if end, ok := tt.Find("Lantern 1"); !ok || mid.X <= end.X {
		t.Errorf("an album opened from Home doesn't slide in: its first track is at %v halfway, then at %v", mid.X, end.X)
	}
}

// TestPhoneMorePages lists in More the rail's pages the phone's bar has no
// room for, with the podcasts, and no Explore while YouTube Music is off,
// as the rail does.
func TestPhoneMorePages(t *testing.T) {
	s := newTestShell(t)
	ids := func() (out []string) {
		for _, n := range s.morePages() {
			out = append(out, n.id)
		}
		return out
	}
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = true })
	if got, want := ids(), []string{"explore", "podcasts", "stats", "marketplace", "remote", "settings"}; !slices.Equal(got, want) {
		t.Errorf("More lists %q, want %q", got, want)
	}
	s.setPref(func(st *settings.Settings) { st.YouTubeMusicOn = false })
	if got, want := ids(), []string{"podcasts", "stats", "marketplace", "remote", "settings"}; !slices.Equal(got, want) {
		t.Errorf("without YouTube Music, More lists %q, want %q", got, want)
	}
}

// TestPhoneHeadsUnderTheSystemBar names a phone's page once, in the
// system's bar, and not again as the page's heading under it (#1032). Its
// pivots stay, and a page without pivots shows no head at all. A narrow
// window without the system's bar keeps its heading.
func TestPhoneHeadsUnderTheSystemBar(t *testing.T) {
	asDevice(t, "android", 360, 800)
	s := newTestShell(t)
	tt := testerOf(t, s, 360, 800)
	// texts counts the texts shown: the title shows elsewhere too, as in
	// the page's own tabs.
	texts := func() map[string]int {
		n := map[string]int{}
		for _, text := range tt.Texts() {
			n[text]++
		}
		return n
	}
	bar := func(on bool) {
		systemBarNames = func(*shell) bool { return on }
	}
	defer func(was func(*shell) bool) { systemBarNames = was }(systemBarNames)
	for _, page := range []struct{ path, title string }{
		{"/settings", locales.SettingsTitle()},
		{welcomePath, locales.WelcomeTitle()},
	} {
		bar(false)
		show(s, tt, page.path)
		head := s.lk.words(page.title)
		before := texts()
		if before[head] == 0 {
			t.Fatalf("without the system's bar, %s has no heading %q: %q", page.path, head, tt.Texts())
		}
		// A page is in the system's stack, or not, as it's made.
		bar(true)
		show(s, tt, "/")
		show(s, tt, page.path)
		after := texts()
		if after[head] != before[head]-1 {
			t.Errorf("under the system's bar, %s shows %q %d times, %d without it", page.path, head, after[head], before[head])
		}
		for text, n := range before {
			// The window's own way back goes too: the system's bar has one.
			if text != head && text != locales.TopbarBack() && after[text] < n {
				t.Errorf("under the system's bar, %q went with %s's heading", text, page.path)
			}
		}
	}
}

// TestPhoneSafeArea keeps the phone's page under its status bar and the
// tabs above its home bar, as an iPhone's 47 and 34 DIPs and an Android
// phone's 24 cover them.
func TestPhoneSafeArea(t *testing.T) {
	for _, c := range []struct {
		w, h        int
		top, bottom float32
	}{{390, 844, 47, 34}, {360, 800, 24, 0}} {
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, c.h)
		tt.SetInsets(c.top, 0, c.bottom, 0)
		show(s, tt, "/search")
		box, ok := tt.Find(locales.TopbarSearch())
		if !ok || box.Y < c.top {
			t.Errorf("%dx%d: the search box at %v, under the status bar's %v", c.w, c.h, box, c.top)
		}
		home, ok := tt.Find("home")
		if !ok || home.Y+home.H > float32(c.h)-c.bottom || home.Y < float32(c.h)-c.bottom-tabBarHeight() {
			t.Errorf("%dx%d: Home's tab at %v, not in the bar above the home bar's %v", c.w, c.h, home, c.bottom)
		}
		play, ok := tt.Find(locales.PlayerPlay())
		if !ok || play.Y+play.H > float32(c.h)-c.bottom-tabBarHeight() {
			t.Errorf("%dx%d: the play button at %v, not above the tabs", c.w, c.h, play)
		}
		// What floats over the page, as the bar of the tracks picked,
		// keeps above the player bar and the tabs, not the home bar too.
		if least := phoneBar + tabBarHeight(); s.phone.foot < least || s.phone.foot > least+16 {
			t.Errorf("%dx%d: the foot is %v tall, want the bars' %v", c.w, c.h, s.phone.foot, least)
		}
		tapTab(s, tt, c.w, c.h, c.bottom, 0)
		if s.router.Path() != "/" {
			t.Errorf("%dx%d: Home's tab above the home bar went to %q", c.w, c.h, s.router.Path())
		}
	}
}

// TestPhoneSearchKey has the search's key, Mod+F, put the focus in the
// search box: on a phone, whose box shows on the search's page alone, it
// goes there first.
func TestPhoneSearchKey(t *testing.T) {
	for _, c := range []struct {
		w, h int
		path string
	}{{390, 844, "/search"}, {1280, 820, "/library"}} {
		s := newTestShell(t)
		tt := testerOf(t, s, c.w, c.h)
		show(s, tt, "/library")
		s.focusSearch()
		drain(s)
		tt.Frame()
		tt.Frame()
		if s.router.Path() != c.path || !tt.Focused(locales.TopbarSearch()) {
			t.Errorf("%dx%d: the search's key went to %q, the box focused %v", c.w, c.h, s.router.Path(), tt.Focused(locales.TopbarSearch()))
		}
	}
}

// TestPhoneSearchClears empties the phone's search box with its X, which
// shows while the box has text, and leaves the keyboard and the recent
// searches open; a computer's box, and a TV's, has none (#1588).
func TestPhoneSearchClears(t *testing.T) {
	asDevice(t, "android", 390, 844)
	open := func(w, h int) (*shell, *ui.Tester) {
		s := newTestShell(t)
		s.loads["suggest:"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"boards of canada"}}}
		s.loads["suggest:daft"] = &loaded[media.Suggestions]{done: true, value: media.Suggestions{Searches: []string{"daft punk"}}}
		tt := testerOf(t, s, w, h)
		show(s, tt, "/search")
		s.focusSearch()
		drain(s)
		tt.Frame()
		return s, tt
	}
	clears := func(tt *ui.Tester) bool { _, ok := tt.Find(locales.TopbarSearchClear()); return ok }

	s, tt := open(390, 844)
	if clears(tt) {
		t.Error("the empty box offers to clear it")
	}
	tt.Type("daft")
	tt.Advance(time.Second)
	if !clears(tt) || !tt.HasText("daft punk") {
		t.Fatalf("the box with text has no X, or suggests nothing: %q", tt.Texts())
	}
	tapOn(t, s, tt, locales.TopbarSearchClear())
	tt.Frame()
	if s.query != "" || s.searchText().Peek() != "" || clears(tt) {
		t.Errorf("the X leaves %q in the box, and shows still: %v", s.query, clears(tt))
	}
	if !tt.Focused(locales.TopbarSearch()) || !tt.HasText("boards of canada") || tt.HasText("daft punk") {
		t.Errorf("the box cleared is focused %v, with %q", tt.Focused(locales.TopbarSearch()), tt.Texts())
	}
	// Cleared before the typing paused, it doesn't suggest for what is gone.
	tt.Type("daft")
	tapOn(t, s, tt, locales.TopbarSearchClear())
	tt.Advance(time.Second)
	if tt.HasText("daft punk") || !tt.HasText("boards of canada") {
		t.Errorf("the box cleared at once suggests %q", tt.Texts())
	}
	// The search key searches nothing then, not the first recent search.
	tt.Key(0, ui.KeyEnter)
	drain(s)
	tt.Frame()
	if got := s.searchText().Peek(); got != "" {
		t.Errorf("the search key in the box cleared searches %q", got)
	}
	// A phone's keyboard composes the word typed, and may take one typed
	// back to compose it again: the box holds it, and the X clears it.
	for _, before := range []string{"", "daft "} {
		s, tt = open(390, 844)
		if before != "" {
			tt.Type(before)
		}
		tt.Compose("punk", 4)
		if !clears(tt) {
			t.Fatalf("the box with %q and a word composed has no X", before)
		}
		tapOn(t, s, tt, locales.TopbarSearchClear())
		tt.Frame()
		if s.searchIn.Composing() || s.searchText().Peek() != "" || clears(tt) {
			t.Errorf("the X leaves %q, composing %v, and shows still: %v", s.searchText().Peek(), s.searchIn.Composing(), clears(tt))
		}
		if !tt.Focused(locales.TopbarSearch()) || !tt.HasText("boards of canada") {
			t.Errorf("the box cleared as a word was composed is focused %v, with %q", tt.Focused(locales.TopbarSearch()), tt.Texts())
		}
	}
	tt.Type("m83")
	if s.query != "m83" {
		t.Errorf("typing on makes %q", s.query)
	}
	// The X takes no room from the text: Identify gives it its own.
	for _, w := range []int{320, 390, 600, 673} {
		s, tt = open(w, 844)
		_, identify := tt.Find(locales.CmdIdentify())
		was := s.searchBox.Bounds().W
		tt.Type("daft")
		settle(tt)
		if now := s.searchBox.Bounds().W; !identify || !clears(tt) || now < was {
			t.Errorf("%d wide: the text has %v with the X, %v without; Identify shows without: %v", w, now, was, identify)
		}
		if _, ok := tt.Find(locales.CmdIdentify()); ok {
			t.Errorf("%d wide: Identify shows beside the X", w)
		}
	}

	was := television
	television = func() bool { return true }
	t.Cleanup(func() { television = was })
	_, tt = open(390, 844)
	tt.Type("daft")
	if clears(tt) {
		t.Error("a TV's box has an X")
	}
	television = was
	// A tablet, laid out as a computer, has it.
	if _, tt = open(1280, 820); clears(tt) {
		t.Error("a tablet's empty box offers to clear it")
	}
	tt.Type("daft")
	if !clears(tt) {
		t.Error("a tablet's box has no X")
	}
	deviceOS, onPhone = "windows", false
	_, tt = open(1280, 820)
	tt.Type("daft")
	if clears(tt) {
		t.Error("a computer's box has an X")
	}
}

// TestPhonePlayerBar shows in the phone's player bar the title and the
// artists of what plays, which open the now playing sheet, with play and
// next; and, with nothing to play, what to do, and play dimmed.
func TestPhonePlayerBar(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return testPlayer{a: a} },
		player.Saved{Tracks: []media.Track{testTracks[0], testTracks[1]}})
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/")
	for _, text := range []string{"Midnight City", "M83"} {
		if !tt.HasText(text) {
			t.Errorf("the player bar has no %q: %q", text, tt.Texts())
		}
	}
	for _, label := range []string{locales.PlayerPlay(), locales.PlayerNext(), locales.PlayerLike()} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the player bar has no %q", label)
		}
	}
	tapBarSong(t, s, tt)
	if !s.phone.sheet.Peek() || s.router.Path() != "/" {
		t.Errorf("the player bar opened the now playing sheet %v, and went to %q", s.phone.sheet.Peek(), s.router.Path())
	}

	s = newTestShell(t)
	tt = testerOf(t, s, 390, 844)
	show(s, tt, "/")
	if !tt.HasText(s.lk.words(locales.PlayerPickSomething())) {
		t.Errorf("an empty player bar says nothing: %q", tt.Texts())
	}
	if slices.ContainsFunc(tt.AccessAll(), func(a ui.AccessInfo) bool { return a.Description == locales.PlayerOpenNowPlaying() }) {
		t.Error("an empty player bar opens now playing")
	}
}

// TestPhoneBarsFollowTheTheme draws a phone's status bar in light icons
// over a dark theme, and dark ones over a light theme. A computer has no
// such bar to style.
func TestPhoneBarsFollowTheTheme(t *testing.T) {
	var got []mygo.BarStyle
	defer func(was func(mygo.BarStyle)) { setBarStyle = was }(setBarStyle)
	setBarStyle = func(style mygo.BarStyle) { got = append(got, style) }
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{true, false} {
		onPhone = phone
		s := newTestShell(t)
		for theme, want := range map[string]mygo.BarStyle{"daylight": mygo.BarStyleDark, "mix": mygo.BarStyleLight} {
			got = nil
			s.setPref(func(st *settings.Settings) { st.FollowSystem, st.Theme = false, theme })
			s.restyle()
			switch {
			case !phone && len(got) > 0:
				t.Errorf("a computer styled the status bar %v", got)
			case phone && (len(got) == 0 || got[len(got)-1] != want):
				t.Errorf("%s: the status bar %v, want %v", theme, got, want)
			}
		}
	}
}

// TestFootTabsTakeKeys: a keyboard's Tab reaches the tabs at a phone's foot,
// and Enter opens the page of the one that has the focus. In a computer's
// narrow window they are one stop of Tab, which the arrows move along, as
// every row of tabs there is (#1598).
func TestFootTabsTakeKeys(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := libraryShell(t)
		tt := testerOf(t, s, 390, 844)
		show(s, tt, "/")
		name := func(i int) string { return s.lk.words(phoneTabs[i].label()) }
		press := func(mods ui.Modifiers, k ui.Key) string {
			tt.Key(mods, k)
			tt.Frame()
			return focusedName(tt)
		}
		for i := 0; i < 200 && focusedName(tt) != name(0); i++ {
			press(0, ui.KeyTab)
		}
		if got := focusedName(tt); got != name(0) {
			t.Fatalf("on a phone %v: Tab never reaches %q, but %q", phone, name(0), got)
		}
		next := ui.KeyRight
		if phone {
			next = ui.KeyTab
		} else if got := press(0, ui.KeyTab); slices.ContainsFunc(phoneTabs, func(p phoneTab) bool { return s.lk.words(p.label()) == got }) {
			t.Errorf("Tab stops at %q too", got)
		} else if got := press(ui.Shift, ui.KeyTab); got != name(0) {
			t.Errorf("Shift+Tab goes back to %q, not %q", got, name(0))
		}
		if got := press(0, next); got != name(1) {
			t.Errorf("on a phone %v: past %q comes %q, not %q", phone, name(0), got, name(1))
		}
		tt.Key(0, ui.KeyEnter)
		drain(s)
		tt.Frame()
		if got := s.router.Path(); got != phoneTabs[1].path {
			t.Errorf("on a phone %v: Enter on %q shows %q, not %q", phone, name(1), got, phoneTabs[1].path)
		}
	}
}
