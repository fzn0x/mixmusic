package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// trialShell is a window wearing Aurora, whose registry lists Ocean, a light
// theme it hasn't installed, which tryFetch gives and tryInstall installs.
// fetches counts the downloads asked for; fail makes them fail.
func trialShell(t *testing.T, set func(st *settings.Settings)) (s *shell, ocean addons.Theme, fail *bool) {
	t.Helper()
	s = newTestShell(t)
	st := s.svc.Preferences.Get()
	st.Theme, st.FollowSystem = "aurora", false
	if set != nil {
		set(&st)
	}
	if _, err := s.svc.Preferences.Set(st); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	for _, th := range s.inv.Themes {
		if th.ID == "daylight" {
			ocean = th
		}
	}
	if ocean.ID == "" {
		t.Fatal("no Daylight to make Ocean of")
	}
	ocean.ID, ocean.Name, ocean.Builtin = "ocean", "Ocean", false
	s.loads["registry"] = &loaded[addons.Registry]{done: true, value: addons.Registry{
		Themes: []addons.Entry{{ID: "ocean", Name: "Ocean", Version: "1.0.0", Author: "A"}},
	}}
	fail = new(bool)
	defer func(f func(*shell, string) (addons.Theme, error), i func(*shell, string) (addons.Inventory, error)) {
		t.Cleanup(func() { tryFetch, tryInstall = f, i })
	}(tryFetch, tryInstall)
	tryFetch = func(_ *shell, id string) (addons.Theme, error) {
		if *fail || id != "ocean" {
			return addons.Theme{}, errors.New("no network")
		}
		return ocean, nil
	}
	tryInstall = func(s *shell, id string) (addons.Inventory, error) {
		inv := s.svc.Addons.List()
		inv.Themes = append(slices.Clip(inv.Themes), ocean)
		return inv, nil
	}
	return s, ocean, fail
}

// tried waits for the download, or the install, asked for to end, and draws
// the window as it is then.
func tried(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		drain(s)
		if s.trial.getting == "" && !s.trial.installing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the theme to try never came")
		}
	}
	drain(s)
	tt.Frame()
}

// TestTryTheme tries Ocean from its card: the window wears it at once, light
// as it is, the settings keep Aurora, and a bar names it on every page; Back,
// or Escape, wears Aurora again.
func TestTryTheme(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	tt := tester(t, s)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	if s.lk.dark || !tt.HasText("Trying Ocean") || !tt.HasText("Back to Aurora") {
		t.Fatalf("trying: dark %v, %q", s.lk.dark, tt.Texts())
	}
	if got := s.svc.Preferences.Get(); got.Theme != "aurora" {
		t.Errorf("trying saved the theme %q", got.Theme)
	}
	// Screen readers are told, and the bar has the focus.
	if said := tt.Announcements(); !slices.Contains(said, "Trying Ocean: install it, or go back to Aurora") || focusedName(tt) != "install Ocean" {
		t.Errorf("told %q, the focus on %q", said, focusedName(tt))
	}
	if tt.HasText("try it") {
		t.Error("Ocean's card offers to try it while it is tried")
	}
	show(s, tt, "/settings/appearance")
	if !tt.HasText("Trying Ocean") || s.lk.dark {
		t.Fatalf("another page: the bar or Ocean went: dark %v, %q", s.lk.dark, tt.Texts())
	}
	click(t, s, tt, "Back to Aurora")
	drain(s)
	tt.Frame()
	if !s.lk.dark || tt.HasText("Trying Ocean") {
		t.Fatalf("back: dark %v, %q", s.lk.dark, tt.Texts())
	}

	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	typeKey(tt, 0, ui.KeyEscape, "")
	drain(s)
	tt.Frame()
	if !s.lk.dark || tt.HasText("Trying Ocean") {
		t.Fatalf("Escape: dark %v, %q", s.lk.dark, tt.Texts())
	}
	if got := s.svc.Preferences.Get(); got.Theme != "aurora" {
		t.Errorf("trying and going back saved the theme %q", got.Theme)
	}
}

// TestTryThemeInstall installs the theme tried from the bar: it stays on, as
// the settings' theme, and the bar goes.
func TestTryThemeInstall(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	tt := tester(t, s)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	click(t, s, tt, "install Ocean")
	tried(t, s, tt)
	if got := s.svc.Preferences.Get(); got.Theme != "ocean" {
		t.Errorf("installed, the settings' theme is %q", got.Theme)
	}
	if s.lk.dark || tt.HasText("Trying Ocean") || s.trial.theme != nil {
		t.Errorf("installed: dark %v, %q", s.lk.dark, tt.Texts())
	}
}

// TestTryThemeFails: a theme the registry couldn't send leaves the look as it
// was, and its card says so.
func TestTryThemeFails(t *testing.T) {
	s, _, fail := trialShell(t, nil)
	*fail = true
	tt := tester(t, s)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	if !s.lk.dark || tt.HasText("Trying Ocean") || !tt.HasText("Couldn't get this theme to try") {
		t.Fatalf("a failed try: dark %v, %q", s.lk.dark, tt.Texts())
	}
}

// TestTryThemeFollowingSystem tries Ocean while the themes follow the
// computer, in dark mode, and with a high contrast: Ocean shows, strengthened,
// and Back wears the dark mode's theme again; the settings stay as they were.
func TestTryThemeFollowingSystem(t *testing.T) {
	was := isDark
	isDark = func() bool { return true }
	t.Cleanup(func() { isDark = was })
	s, _, _ := trialShell(t, func(st *settings.Settings) {
		st.FollowSystem, st.DarkTheme, st.LightTheme, st.Contrast = true, "midnight", "daylight", settings.ContrastHigh
	})
	tt := tester(t, s)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	if s.lk.dark || !tt.HasText("Trying Ocean") || !s.lk.strong {
		t.Fatalf("trying in dark mode: dark %v, strong %v, %q", s.lk.dark, s.lk.strong, tt.Texts())
	}
	click(t, s, tt, "Back to Midnight")
	drain(s)
	tt.Frame()
	got := s.svc.Preferences.Get()
	if !s.lk.dark || !got.FollowSystem || got.DarkTheme != "midnight" || got.Theme != "aurora" {
		t.Errorf("back: dark %v, settings %v %q %q", s.lk.dark, got.FollowSystem, got.DarkTheme, got.Theme)
	}
}

// TestTryThemeOnPhone: on a phone, the bar fits a window of 390 pixels.
func TestTryThemeOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, _, _ := trialShell(t, nil)
	tt := testerOf(t, s, 390, 844)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
	for _, label := range []string{"Trying Ocean", "install Ocean", "Back to Aurora"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 390 {
			t.Errorf("%q at %v, in a window of 390", label, r)
		}
	}
}
