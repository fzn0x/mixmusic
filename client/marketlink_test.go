package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func TestMarketLinkOf(t *testing.T) {
	theme := func(id string) marketLink { return marketLink{kind: addons.KindTheme, id: id} }
	plugin := func(id string) marketLink { return marketLink{kind: addons.KindPlugin, id: id} }
	for target, want := range map[string]marketLink{
		"/marketplace/themes?theme=paper-mint":                    theme("paper-mint"),
		"/marketplace/plugins?plugin=sleep-timer":                 plugin("sleep-timer"),
		"/marketplace/themes?plugin=sleep-timer&theme=paper-mint": theme("paper-mint"),
		"/marketplace/themes?plugin=sleep-timer":                  {},
		"/marketplace/plugins?theme=paper-mint":                   {},
		"/marketplace/themes?theme=":                              {},
		"/marketplace/themes":                                     {},
		"/marketplace":                                            {},
		"/settings/appearance?theme=paper-mint":                   {},
	} {
		got, ok := marketLinkOf(target)
		if ok != (want.id != "") || ok && got != want {
			t.Errorf("%s names %+v, %v, want %+v", target, got, ok, want)
		}
	}
}

// marketOf is a registry of twenty themes and as many plugins, which reach far
// under the window.
func marketOf() addons.Registry {
	r := addons.Registry{Version: 2}
	for i := range 20 {
		r.Themes = append(r.Themes, addons.Entry{ID: fmt.Sprintf("theme-%d", i), Name: fmt.Sprintf("Theme %d", i), Version: "1.0.0", Author: "A", Description: fmt.Sprintf("Colours number %d.", i)})
		r.Plugins = append(r.Plugins, addons.Entry{ID: fmt.Sprintf("plugin-%d", i), Name: fmt.Sprintf("Plugin %d", i), Version: "1.0.0", Author: "B", API: addons.PluginAPI})
	}
	return r
}

// registryAsks has the window's asks for the registry answer with r, and
// returns how many there were. While r is the zero value, it can't be read.
func registryAsks(t *testing.T, s *shell, r *addons.Registry) *int {
	t.Helper()
	asks := new(int)
	was := startLoad
	startLoad = func(ask func()) {
		if l, ok := s.loads["registry"].(*loaded[addons.Registry]); ok && l.asking {
			*asks++
			if r.Version == 0 { // it can't be read, as fetchAs tells of a refresh
				ui.Current().Post(func() {
					l.asking, l.refreshing = false, false
					s.refreshFailed(errors.New("no network"))
					l.changed()
					s.loadsChanged()
				})
				return
			}
			l.value, l.done, l.asking, l.refreshing = *r, true, false, false
			l.answers++
			ui.Current().Post(func() { l.changed(); s.loadsChanged() })
			return
		}
		was(ask)
	}
	t.Cleanup(func() { startLoad = was })
	return asks
}

// opens has a link of the system open target, as App.HandleURL does.
func opens(s *shell, tt *ui.Tester, target string) {
	s.update(func() { s.open(target) })
	drain(s)
	settle(tt)
}

// toldOf counts the messages the window shows from now on, by their words.
func toldOf(t *testing.T) map[string]int {
	told := map[string]int{}
	was := notesToasts
	notesToasts = func(s *shell) {
		for _, n := range s.notes {
			told[n.Message]++
		}
		was(s)
	}
	t.Cleanup(func() { notesToasts = was })
	return told
}

// TestLinkOpensTheMarketplaceAtACard opens the marketplace at the theme or the
// plugin a link names, whose card comes into view with the focus, and installs
// nothing (#1624).
func TestLinkOpensTheMarketplaceAtACard(t *testing.T) {
	for _, c := range []struct {
		name, system string
		w, h         int
		layout       settings.Layout
	}{
		{"a computer", "", 1100, 700, ""},
		{"the Glass layout", "", 1100, 700, settings.LayoutGlass},
		{"a phone", "android", 400, 800, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.system != "" {
				asDevice(t, c.system, c.w, c.h)
			}
			s := newTestShell(t)
			if c.layout != "" {
				st := s.svc.Preferences.Get()
				st.Layout = c.layout
				if _, err := s.svc.Preferences.Set(st); err != nil {
					t.Fatal(err)
				}
				s.refresh()
			}
			s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: marketOf()}
			s.p.PlayTracks(testTracks, 0)
			s.settle(t, func(st player.State) bool { return st.Playing })
			tt := testerOf(t, s, c.w, c.h)
			show(s, tt, "/library")
			pause, ok := buttonNamed(tt, locales.PlayerPause())
			if !ok {
				t.Fatalf("no player bar: %q", tt.Texts())
			}
			at := func(path, name string) {
				t.Helper()
				if got := s.router.Path(); got != path {
					t.Errorf("%s: at %s", name, got)
				}
				if got := focusedNow(tt); got.Name != name || got.Role != ui.RoleGroup {
					t.Errorf("the focus is on %q, a %v, not on %s's card", got.Name, got.Role, name)
				}
				// It shows whole, its install over the player bar.
				if card := focusedNow(tt).Bounds; card.Y < 0 || card.Y+card.H > pause.Bounds.Y {
					t.Errorf("%s's card is at %+v, out of view or under the player bar's %+v", name, card, pause.Bounds)
				}
			}
			opens(s, tt, "/marketplace/themes?theme=theme-13")
			at("/marketplace/themes", "Theme 13")
			// What it is, then what it says of itself (#1890).
			if got := focusedNow(tt).Description; !strings.HasPrefix(got, marketAbout(addons.Entry{Author: "A"}, marketNotInstalled)) || !strings.HasSuffix(got, "Colours number 13.") {
				t.Errorf("the card is described as %q", got)
			}
			// From the other tab, and again once the user scrolled off.
			for range 2 {
				opens(s, tt, "/marketplace/plugins?plugin=plugin-17")
				at("/marketplace/plugins", "Plugin 17")
				tt.Scroll(pt(float32(c.w)/2, float32(c.h)/2), 0, 5000)
				settle(tt)
			}
			if s.installingAddon != "" || s.installAsk().Peek() != "" || len(s.actionToasts) > 0 {
				t.Error("the link installs an add-on")
			}
		})
	}
}

// TestLinkToWhatTheMarketplaceMisses asks the registry again for an add-on that
// the one kept doesn't have, and then says so once, on the page.
func TestLinkToWhatTheMarketplaceMisses(t *testing.T) {
	s := newTestShell(t)
	now := marketOf()
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: now}
	asks := registryAsks(t, s, &now)
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/library")
	told := toldOf(t)

	// One published since is there.
	now.Themes = append(now.Themes, addons.Entry{ID: "new", Name: "Brand New", Version: "1.0.0", Author: "A"})
	opens(s, tt, "/marketplace/themes?theme=new")
	if got := focusedNow(tt); got.Name != "Brand New" || *asks != 1 {
		t.Errorf("the focus is on %q, after %d asks", got.Name, *asks)
	}
	if told[locales.MarketplaceNoTheme()] > 0 {
		t.Error("a theme that is there is told as missing")
	}

	opens(s, tt, "/marketplace/themes?theme=gone")
	if *asks != 2 || told[locales.MarketplaceNoTheme()] != 1 {
		t.Errorf("after %d asks, the window shows %q", *asks, tt.Texts())
	}
	opens(s, tt, "/marketplace/plugins?plugin=theme-3")
	if *asks != 3 || told[locales.MarketplaceNoPlugin()] != 1 {
		t.Errorf("after %d asks, the window shows %q", *asks, tt.Texts())
	}
	// Nothing asks or tells again as the page is made again.
	s.touch()
	settle(tt)
	if *asks != 3 || told[locales.MarketplaceNoPlugin()] != 1 {
		t.Errorf("made again, after %d asks, the window shows %q", *asks, tt.Texts())
	}
}

// TestLinkToTheMarketplaceOnceItAnswers goes to the card once the registry, which
// couldn't be read as the link opened the marketplace, is.
func TestLinkToTheMarketplaceOnceItAnswers(t *testing.T) {
	s := newTestShell(t)
	now := marketOf()
	s.loads["registry"] = &loaded[addons.Registry]{done: true, err: errors.New("no network")}
	registryAsks(t, s, &now)
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/library")
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Theme 13"); ok {
		t.Fatal("the registry answers")
	}
	s.forget("registry") // as the page's try again
	drain(s)
	settle(tt)
	if got := focusedNow(tt).Name; got != "Theme 13" {
		t.Errorf("the focus is on %q; the window shows %q", got, tt.Texts())
	}
}

// TestLinkToTheMarketplaceForgotten shows the marketplace as ever once the user
// left what a link opened it at.
func TestLinkToTheMarketplaceForgotten(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: marketOf()}
	tt := testerOf(t, s, 1100, 700)
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	if got := focusedNow(tt).Name; got != "Theme 13" {
		t.Fatalf("the focus is on %q", got)
	}
	// A page made again keeps it there.
	s.touch()
	settle(tt)
	if got := focusedNow(tt).Name; got != "Theme 13" {
		t.Errorf("made again, the focus is on %q", got)
	}
	// Nor does it take the focus back.
	tt.Key(0, ui.KeyTab)
	on := focusedNow(tt).Name
	s.touch()
	settle(tt)
	if got := focusedNow(tt).Name; got != on || got == "Theme 13" {
		t.Errorf("made again, the focus went from %q to %q", on, got)
	}
	forgotten := func(how string) {
		t.Helper()
		drain(s)
		settle(tt)
		show(s, tt, "/marketplace/themes")
		// Every theme's card is a group of its name (#1890): the link's is
		// the one with the focus.
		if focusedNow(tt).Name == "Theme 13" || s.marketAt().Peek().id != "" {
			t.Errorf("left by %s, the marketplace still shows the link's theme", how)
		}
	}
	show(s, tt, "/library")
	forgotten("another page")
	// The router keeps none of the pages a phone's tab leaves, nor one replaced.
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	s.update(func() { s.router.Reset("/library") })
	forgotten("a tab")
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	s.update(func() { s.router.Replace("/library") })
	forgotten("a page in its place")
}

// TestLinkPastMarketplacesKept opens links over marketplaces the router keeps
// under the page: only the one that shows asks for the link's add-on, tells of
// it and goes to it.
func TestLinkPastMarketplacesKept(t *testing.T) {
	s := newTestShell(t)
	now := marketOf()
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: now}
	asks := registryAsks(t, s, &now)
	told := toldOf(t)
	tt := testerOf(t, s, 1100, 700)
	at := func(name string) {
		t.Helper()
		if got := focusedNow(tt); got.Name != name || got.Bounds.Y < 0 || got.Bounds.Y > 700 {
			t.Errorf("the focus is on %q at %+v, not on %s's card", got.Name, got.Bounds, name)
		}
	}
	show(s, tt, "/marketplace/themes")
	show(s, tt, "/library")
	now.Themes = append(now.Themes, addons.Entry{ID: "new", Name: "Brand New", Version: "1.0.0", Author: "A"})
	opens(s, tt, "/marketplace/themes?theme=new")
	at("Brand New")
	show(s, tt, "/library")
	opens(s, tt, "/marketplace/themes?theme=theme-3")
	at("Theme 3")
	// In place, twice.
	for range 2 {
		opens(s, tt, "/marketplace/themes?theme=theme-13")
		at("Theme 13")
		tt.Scroll(pt(550, 350), 0, -9000)
		settle(tt)
	}
	if *asks != 1 || len(told) > 0 {
		t.Errorf("after %d asks, the window told %v", *asks, told)
	}
}

// TestLinkMissesOnceTheRegistryAnswers tells of a missing add-on only once the
// registry, asked again, answered: not as the page is made again before, nor
// after it couldn't be read, when the card waits for it to be.
func TestLinkMissesOnceTheRegistryAnswers(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: marketOf()}
	var now addons.Registry
	asks := registryAsks(t, s, &now)
	told := toldOf(t)
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/library")
	// The app tells of a change as the link brings it to the front.
	s.update(func() { s.open("/marketplace/themes?theme=new") })
	s.update(s.touch)
	drain(s)
	settle(tt)
	refused := locales.RefreshFailed("no network")
	if *asks != 1 || told[locales.MarketplaceNoTheme()] > 0 || told[refused] != 1 {
		t.Errorf("after %d asks nothing answered, the window told %v", *asks, told)
	}
	// The same link again asks again, and tells of it again.
	opens(s, tt, "/marketplace/themes?theme=new")
	if *asks != 2 || told[locales.MarketplaceNoTheme()] > 0 || told[refused] != 2 {
		t.Errorf("after %d asks nothing answered, the window told %v", *asks, told)
	}
	now = marketOf()
	now.Themes = append(now.Themes, addons.Entry{ID: "new", Name: "Brand New", Version: "1.0.0", Author: "A"})
	s.update(s.refreshPage)
	drain(s)
	settle(tt)
	if got := focusedNow(tt).Name; got != "Brand New" || told[locales.MarketplaceNoTheme()] > 0 {
		t.Errorf("once it answered, the focus is on %q, and the window told %v", got, told)
	}
}

// TestLinkAsTheLoadsGo tells of a missing add-on though what the window loaded
// is forgotten before the registry answers, as when an account is signed out.
func TestLinkAsTheLoadsGo(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 3, value: marketOf()}
	var held []func()
	type ask struct {
		of *loaded[addons.Registry]
		n  int
	}
	asked := map[ask]bool{}
	was := startLoad
	startLoad = func(load func()) {
		// While the registry is asked, the other pages' loads start too.
		l, ok := s.loads["registry"].(*loaded[addons.Registry])
		if !ok || !l.asking || asked[ask{l, l.asks}] {
			was(load)
			return
		}
		asked[ask{l, l.asks}] = true
		held = append(held, func() {
			l.value, l.done, l.asking, l.refreshing = marketOf(), true, false, false
			l.answers++
			l.changed()
			s.loadsChanged()
		})
	}
	t.Cleanup(func() { startLoad = was })
	told := toldOf(t)
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/library")
	opens(s, tt, "/marketplace/themes?theme=gone")
	s.update(s.forgetLoads)
	drain(s)
	settle(tt)
	for len(held) > 0 {
		if told[locales.MarketplaceNoTheme()] > 0 {
			t.Fatal("told before the registry answered")
		}
		answer := held[0]
		held = held[1:]
		s.update(answer)
		drain(s)
		settle(tt)
	}
	if told[locales.MarketplaceNoTheme()] != 1 {
		t.Errorf("the window told %v", told)
	}
}

// TestLinkUnderTheFullPlayer shows the card of a link opened over the
// marketplace that a computer's full-screen player, or the command palette,
// covers.
func TestLinkUnderTheFullPlayer(t *testing.T) {
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: marketOf()}
	s.p.PlayTracks(testTracks, 0)
	s.settle(t, func(st player.State) bool { return st.Playing })
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/marketplace/themes")
	s.update(s.openFullPlayer)
	drain(s)
	settle(tt)
	if !s.full.open {
		t.Fatal("the full-screen player doesn't open")
	}
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	settle(tt)
	if got := focusedNow(tt).Name; got != "Theme 13" || s.full.open {
		t.Errorf("under the player, open: %v, the focus is on %q", s.full.open, got)
	}
	s.update(func() { s.paletteOpen.Set(true) })
	drain(s)
	settle(tt)
	opens(s, tt, "/marketplace/themes?theme=theme-4")
	settle(tt)
	if got := focusedNow(tt).Name; got != "Theme 4" || s.paletteOpen.Peek() {
		t.Errorf("under the palette, open: %v, the focus is on %q", s.paletteOpen.Peek(), got)
	}
}

// TestLinkUnderTheNowPlayingSheet shows the card of a link opened over the
// marketplace that the now playing sheet, or the full-screen lyrics, cover: no
// other page shows, for them to close.
func TestLinkUnderTheNowPlayingSheet(t *testing.T) {
	asDevice(t, "android", 400, 800)
	s := newTestShell(t)
	s.loads["registry"] = &loaded[addons.Registry]{done: true, answers: 1, value: marketOf()}
	s.p.PlayTracks(testTracks, 0)
	tt := testerOf(t, s, 400, 800)
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	s.openNowSheet()
	settle(tt)
	opens(s, tt, "/marketplace/themes?theme=theme-4")
	if got := focusedNow(tt).Name; got != "Theme 4" || s.phone.sheetSig().Peek() {
		t.Errorf("under the sheet, open: %v, the focus is on %q", s.phone.sheetSig().Peek(), got)
	}
	s.toggleStage()
	settle(tt)
	opens(s, tt, "/marketplace/themes?theme=theme-13")
	if got := focusedNow(tt).Name; got != "Theme 13" || s.stageOpen().Peek() {
		t.Errorf("under the lyrics, open: %v, the focus is on %q", s.stageOpen().Peek(), got)
	}
}
