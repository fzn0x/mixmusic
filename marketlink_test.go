package main

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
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
// returns how many there were.
func registryAsks(t *testing.T, s *shell, r *addons.Registry) *int {
	t.Helper()
	asks := new(int)
	was := startLoad
	startLoad = func(ask func()) {
		if l, ok := s.loads["registry"].(*loaded[addons.Registry]); ok && l.asking {
			*asks++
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
	s.open(target)
	drain(s)
	settle(tt)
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
			s.loads["registry"] = &loaded[addons.Registry]{done: true, value: marketOf()}
			tt := testerOf(t, s, c.w, c.h)
			show(s, tt, "/library")
			at := func(path, name string) {
				t.Helper()
				if got := s.router.Path(); got != path {
					t.Errorf("%s: at %s", name, got)
				}
				if got := focusedNow(tt); got.Name != name || got.Role != ui.RoleGroup {
					t.Errorf("the focus is on %q, a %v, not on %s's card", got.Name, got.Role, name)
				}
				// Its install shows whole, over the player bar too.
				r, ok := tt.Find(name)
				if card := focusedNow(tt).Bounds; !ok || r.Y < 0 || card.Y < 0 || card.Y+card.H > float32(c.h) {
					t.Errorf("%s's card is at %+v, out of view", name, card)
				}
			}
			opens(s, tt, "/marketplace/themes?theme=theme-13")
			at("/marketplace/themes", "Theme 13")
			if got := focusedNow(tt).Description; got != "Colours number 13." {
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
	s.loads["registry"] = &loaded[addons.Registry]{done: true, value: now}
	asks := registryAsks(t, s, &now)
	tt := testerOf(t, s, 1100, 700)
	show(s, tt, "/library")
	told := map[string]int{}
	was := notesToasts
	notesToasts = func(s *shell) {
		for _, n := range s.notes {
			told[n.Message]++
		}
		was(s)
	}
	t.Cleanup(func() { notesToasts = was })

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
	s.loads["registry"] = &loaded[addons.Registry]{done: true, value: marketOf()}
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
	show(s, tt, "/library")
	tt.Advance(time.Second)
	show(s, tt, "/marketplace/themes")
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Theme 13"); ok || s.marketAt().Peek().id != "" {
		t.Error("the marketplace still shows the link's theme")
	}
}
