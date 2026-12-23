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

// tabBarHeight is the height of the phone's bar of tabs, as MyGo draws it
// on the system the tests run on.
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
			if text != head && after[text] < n {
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
	tapOn(t, s, tt, locales.PlayerOpenNowPlaying())
	if !s.phone.sheet.Peek() || s.router.Path() != "/" {
		t.Errorf("the player bar opened the now playing sheet %v, and went to %q", s.phone.sheet.Peek(), s.router.Path())
	}

	s = newTestShell(t)
	tt = testerOf(t, s, 390, 844)
	show(s, tt, "/")
	if !tt.HasText(s.lk.words(locales.PlayerPickSomething())) {
		t.Errorf("an empty player bar says nothing: %q", tt.Texts())
	}
	if _, ok := tt.Find(locales.PlayerOpenNowPlaying()); ok {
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
