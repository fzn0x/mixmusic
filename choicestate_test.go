package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// chosenOf returns the names of what of role shows in tt's window, and of
// those told as chosen.
func chosenOf(tt *ui.Tester, role ui.AccessRole) (all, chosen []string) {
	for _, a := range tt.AccessAll() {
		if a.Role == role {
			all = append(all, a.Name)
			if a.Checked || a.Selected {
				chosen = append(chosen, a.Name)
			}
		}
	}
	return all, chosen
}

// tabRole is what a filter over a page is told as (asTab).
func tabRole() ui.AccessRole {
	if onPhone {
		return ui.RoleButton
	}
	return ui.RoleTab
}

// focusName is the name of what has the focus in tt's window.
func focusName(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// TestChoicesReadAsRadioButtons reads the layouts of Settings › Appearance:
// a radio group whose buttons say which is chosen, and what each does
// (#1598). They are one stop of Tab, the one chosen, and the arrows move
// among them and choose nothing: Space does.
func TestChoicesReadAsRadioButtons(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	tt.Resize(1280, 14000)
	show(s, tt, "/settings/appearance")
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleRadioGroup, locales.AppearanceLayoutTitle()); !ok {
		t.Fatalf("the layouts are no radio group: %q", tt.Texts())
	}
	options := layoutChoices()
	for i, o := range options {
		a, ok := tt.AccessByRole(ui.RoleRadio, o.title)
		if !ok || a.Description != o.description || a.Checked != (settings.Layouts[i] == settings.LayoutBlend) {
			t.Errorf("the layout %s reads %+v (found %v), not as %q", o.title, a, ok, o.description)
		}
	}
	if err := tt.Focus(options[0].title); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := focusName(tt); got != options[1].title || s.set.Layout != settings.LayoutBlend {
		t.Errorf("Down goes to %q, with the layout %s", got, s.set.Layout)
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	for _, o := range options {
		if focusName(tt) == o.title {
			t.Errorf("Tab stops at the layout %s too", o.title)
		}
	}
}

// TestThemesReadAsRadioButtons reads the themes' cards as radio buttons, the
// one worn chosen, with who made each; the choice made by Enter, which the
// user gave to a command too, moves on (#1598).
func TestThemesReadAsRadioButtons(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	s.setPref(func(st *settings.Settings) { st.Shortcuts = map[string]string{"player.mute": "Enter"} })
	tt.Resize(1280, 14000)
	show(s, tt, "/settings/appearance")
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleRadioGroup, locales.AppearanceThemeTitle()); !ok {
		t.Fatal("the themes are no radio group")
	}
	worn, _ := s.activeTheme()
	for _, th := range s.inv.Themes {
		a, ok := tt.AccessByRole(ui.RoleRadio, th.Name)
		if !ok || a.Checked != (th.ID == worn.ID) || !strings.Contains(a.Description, themeBy(th)) {
			t.Errorf("the theme %s reads %+v (found %v)", th.Name, a, ok)
		}
	}
	tabTo(t, tt, worn.Name, "")
	muted := s.p.State().Muted
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	to := focusName(tt)
	if now, _ := s.activeTheme(); now.ID != worn.ID || to == worn.Name {
		t.Errorf("Right goes to %q, and the theme is %s", to, now.Name)
	}
	tt.Key(0, ui.KeyEnter)
	drain(s)
	settle(tt)
	if now, _ := s.activeTheme(); now.Name != to || s.p.State().Muted != muted {
		t.Errorf("Enter on %q wears %s, muted %v", to, now.Name, s.p.State().Muted)
	}
	if _, chosen := chosenOf(tt, ui.RoleRadio); !slices.Contains(chosen, to) || slices.Contains(chosen, worn.Name) {
		t.Errorf("the choices read %q as chosen", chosen)
	}
}

// TestFiltersReadAsTabs reads the filters over a page as tabs, the one that
// shows chosen, under the light headings and the others; the arrows move
// among them, and the button at the Library's end is no tab (#1598).
func TestFiltersReadAsTabs(t *testing.T) {
	for _, layout := range settings.Layouts {
		s, tt := themed(t, "mix", layout)
		show(s, tt, "/library/mixes")
		settle(tt)
		all, chosen := chosenOf(tt, ui.RoleTab)
		if len(all) < 5 || len(chosen) != 1 || chosen[0] != s.lk.words("Mixes") && chosen[0] != "Mixes" {
			t.Errorf("%s: the Library's tabs are %q, with %q chosen", layout, all, chosen)
			continue
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, locales.LibraryEditTabs()); !ok {
			t.Errorf("%s: the button that edits the tabs is no button", layout)
		}
		if err := tt.Focus(chosen[0]); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyRight)
		tt.Frame()
		if got := focusName(tt); got == chosen[0] || got == "" || s.router.Path() != "/library/mixes" {
			t.Errorf("%s: Right goes to %q, and the page is %s", layout, got, s.router.Path())
		}
		next := focusName(tt)
		tt.Key(0, ui.KeyEnter)
		drain(s)
		settle(tt)
		if _, now := chosenOf(tt, ui.RoleTab); len(now) != 1 || now[0] != next {
			t.Errorf("%s: Enter on %q chose %q", layout, next, now)
		}
	}
}

// TestPhonesTellTheFilterChosen: a phone's filters stay buttons that say
// which is selected, in a row that is no stop of its own.
func TestPhonesTellTheFilterChosen(t *testing.T) {
	asDevice(t, "android", 412, 915)
	s := newTestShell(t)
	tt := testerOf(t, s, 412, 915)
	show(s, tt, "/library")
	settle(tt)
	liked := s.lk.words("Liked")
	// With it, the page's own button in the bar along the foot.
	if _, chosen := chosenOf(tt, ui.RoleButton); len(chosen) != 2 || !slices.Contains(chosen, liked) {
		t.Errorf("a phone tells %q as chosen, not %q and the page", chosen, liked)
	}
	if tabs, _ := chosenOf(tt, ui.RoleTab); len(tabs) != 0 {
		t.Errorf("a phone has the tabs %q", tabs)
	}
}

// TestTVRemotePassesTabs: on a TV each filter is a stop of its own, whose
// arrows go on to the page: one stop that takes them would hold the remote
// for good.
func TestTVRemotePassesTabs(t *testing.T) {
	tabs, _ := asTV(t)
	s := newTestShell(t)
	tt := testerOf(t, s, 960, 540)
	show(s, tt, "/library")
	settle(tt)
	_, chosen := chosenOf(tt, ui.RoleButton)
	liked := s.lk.words("Liked")
	if !slices.Contains(chosen, liked) {
		t.Fatalf("the Library's filters have %q chosen, not %q", chosen, liked)
	}
	if err := tt.Focus(liked); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyDown)
	if len(*tabs) != 2 {
		t.Errorf("Right and Down on a filter pressed Tab %d times, not twice", len(*tabs))
	}
	// So is each choice of the settings, and none is chosen in passing.
	show(s, tt, "/settings/appearance")
	settle(tt)
	was, first := s.set.Layout, layoutChoices()[0].title
	if err := tt.Focus(s.lk.words(first)); err != nil {
		t.Fatal(err)
	}
	*tabs = nil
	tt.Key(0, ui.KeyDown)
	if len(*tabs) != 1 || s.set.Layout != was {
		t.Errorf("Down on a layout pressed Tab %d times, and the layout is %s", len(*tabs), s.set.Layout)
	}
}

// TestSidebarTellsTheCurrentPage reads the sidebar's page that shows as the
// current one, and follows it, folded and not (#1598).
func TestSidebarTellsTheCurrentPage(t *testing.T) {
	for _, layout := range settings.Layouts {
		s, tt := themed(t, "mix", layout)
		for _, folded := range []bool{false, true} {
			s.setPref(func(st *settings.Settings) { st.SidebarCollapsed = folded })
			for _, p := range []struct{ path, name string }{{"/", locales.RailHome()}, {"/explore", locales.ExploreTitle()}} {
				show(s, tt, p.path)
				settle(tt)
				if s.railFolded() != folded {
					t.Fatalf("%s: the sidebar is folded: %v, not %v", layout, s.railFolded(), folded)
				}
				var now []string
				for _, a := range tt.AccessAll() {
					if a.Current == ui.CurrentPage {
						now = append(now, a.Name)
					}
				}
				if len(now) != 1 || now[0] != p.name && now[0] != s.lk.words(p.name) {
					t.Errorf("%s, folded %v, at %s: the current pages are %q", layout, folded, p.path, now)
				}
			}
		}
	}
}

// TestArrowsAfterAClick: a filter or a choice that a click gave the focus,
// which shows no ring, leaves the arrows, Home, End and Space to the window:
// they seek, turn the volume, scroll and pause. Tab still takes the group as
// one stop, whose arrows move in it.
func TestArrowsAfterAClick(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	tt.Resize(1000, 600)
	s.p.PlayTracks(testTracks, 0)
	s.p.SetVolume(0.5)
	s.settle(t, func(st player.State) bool { return st.Playing && st.Volume == 0.5 })
	mixes := s.lk.words("Mixes")
	show(s, tt, "/library")
	settle(tt)
	click(t, s, tt, mixes)
	settle(tt)
	at := s.p.State().Position
	tt.Key(0, ui.KeyRight)
	s.settle(t, func(st player.State) bool { return st.Position >= at+10*time.Second })
	tt.Frame()
	if got := focusName(tt); got != mixes {
		t.Errorf("Right after a click on %q moves the focus to %q", mixes, got)
	}
	spacePlays(t, s, tt, "Right after a click on a filter")
	if p := s.router.Path(); p != "/library/mixes" {
		t.Errorf("Space after a click on a filter opened %s", p)
	}

	// Tab leaves the filters, Shift+Tab comes back, and Right then moves.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleTab, focusName(tt)); ok {
		t.Errorf("Tab after a click on a filter stops at the filter %q", focusName(tt))
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if got := focusName(tt); got != mixes {
		t.Errorf("Shift+Tab goes back to %q, not %q", got, mixes)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if got := focusName(tt); got == mixes {
		t.Error("Right after Tab doesn't move among the filters")
	}

	show(s, tt, "/settings/appearance")
	settle(tt)
	tab := s.lk.words(locales.SettingsTabAppearance())
	click(t, s, tt, tab)
	settle(tt)
	top := func() float32 {
		a, ok := tt.AccessByRole(ui.RoleTab, tab)
		if !ok {
			t.Fatalf("no tab %q", tab)
		}
		return a.UnclippedBounds.Y
	}
	was := top()
	tt.Key(0, ui.KeyEnd)
	settle(tt)
	if top() >= was || focusName(tt) != tab {
		t.Errorf("End after a click on a filter takes the page from %v to %v, and the focus to %q", was, top(), focusName(tt))
	}

	tt.Resize(1280, 14000)
	settle(tt)
	click(t, s, tt, layoutChoices()[1].title)
	settle(tt)
	layout, volume := s.set.Layout, s.p.State().Volume
	tt.Key(0, ui.KeyDown)
	s.settle(t, func(st player.State) bool { return st.Volume < volume })
	tt.Frame()
	spacePlays(t, s, tt, "Down after a click on a layout")
	if s.set.Layout != layout {
		t.Errorf("Space after a click on a layout wears %s", s.set.Layout)
	}
}

// TestSwitchesReadWhatIsUnderThem: a switch of the settings reads the
// sentence under its row's name, whatever its own name is, and one beside
// another control doesn't read that control's; the first start's boxes read
// theirs (#1598).
func TestSwitchesReadWhatIsUnderThem(t *testing.T) {
	s, tt := themed(t, "mix", settings.LayoutBlend)
	tt.Resize(1280, 20000)
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{
		YouTube:      app.YouTubeAccount{SignedIn: true},
		Lastfm:       app.LastfmAccount{Connected: true, Name: "ann"},
		ListenBrainz: app.ListenBrainzAccount{Connected: true, Name: "ann"},
		Librefm:      app.LibrefmAccount{Connected: true, Name: "ann"},
	}}
	s.loads["channels"] = &loaded[[]app.YouTubeChannel]{done: true}
	s.inv.Plugins = append(s.inv.Plugins, addons.Plugin{ID: "hello", Name: "Hello", Version: "1.0.0", Author: "ann", Description: "Greets."})
	s.setPref(func(st *settings.Settings) { st.DiscordPresence, st.Automix = true, true })
	// Those of rows that say nothing under their names.
	bare := []string{locales.CrossfadeAutomix(), locales.CrossfadeMatchKeys(), locales.DesktopSettingsLogin(),
		"White text on tiles", // an option of the theme worn
	}
	told := 0
	for _, tab := range settingsTabs {
		show(s, tt, settingsPath(tab, ""))
		settle(tt)
		for _, a := range tt.AccessAll() {
			if a.Role != ui.RoleSwitch {
				continue
			}
			if a.Description == "" != slices.Contains(bare, a.Name) {
				t.Errorf("%s: the switch %q reads %q", tab, a.Name, a.Description)
			}
			told++
		}
	}
	if told < 60 {
		t.Errorf("only %d switches show", told)
	}
	show(s, tt, welcomePath)
	settle(tt)
	for _, m := range s.musicServices() {
		if a, ok := tt.AccessByRole(ui.RoleCheckBox, m.name); !ok || a.Description != m.description {
			t.Errorf("the first start's %s reads %q (found %v), not %q", m.name, a.Description, ok, m.description)
		}
	}
}
