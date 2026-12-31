package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// trialShell is a window wearing Aurora, whose registry lists Ocean, a light
// theme it hasn't installed, which tryFetch gives and tryInstall installs.
// fail makes the downloads fail. The window follows the theme tried, which
// the test leaves untried.
func trialShell(t *testing.T, set func(st *settings.Settings)) (s *shell, ocean addons.Theme, fail *bool) {
	t.Helper()
	t.Cleanup(func() {
		trial.theme, trial.getting, trial.installing, trial.told, trial.refocus, trial.failed = nil, "", "", "", "", nil
	})
	s = newTestShell(t)
	t.Cleanup(s.followTrial())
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
	f, i := tryFetch, tryInstall
	t.Cleanup(func() { tryFetch, tryInstall = f, i })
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
		if trial.getting == "" && trial.installing == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the theme to try never came")
		}
	}
	drain(s)
	tt.Frame()
}

// tryOcean shows the marketplace and tries Ocean there.
func tryOcean(t *testing.T, s *shell, tt *ui.Tester) {
	t.Helper()
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	tried(t, s, tt)
}

// TestTryTheme tries Ocean from its card: the window wears it at once, light
// as it is, the settings keep Aurora, and a bar names it on every page, told
// to screen readers and with the focus; Back, or Escape, wears Aurora again
// and gives the focus back to the card.
func TestTryTheme(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	tt := tester(t, s)
	tryOcean(t, s, tt)
	if s.lk.dark || !tt.HasText("Trying Ocean") || !tt.HasText("Back to Aurora") {
		t.Fatalf("trying: dark %v, %q", s.lk.dark, tt.Texts())
	}
	if got := s.svc.Preferences.Get(); got.Theme != "aurora" {
		t.Errorf("trying saved the theme %q", got.Theme)
	}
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

	tryOcean(t, s, tt)
	typeKey(tt, 0, ui.KeyEscape, "")
	drain(s)
	tt.Frame()
	tt.Frame()
	if !s.lk.dark || tt.HasText("Trying Ocean") {
		t.Fatalf("Escape: dark %v, %q", s.lk.dark, tt.Texts())
	}
	if focusedName(tt) != "Try Ocean without installing it" {
		t.Errorf("back, the focus is on %q, not Ocean's card", focusedName(tt))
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
	tryOcean(t, s, tt)
	click(t, s, tt, "install Ocean")
	tried(t, s, tt)
	if got := s.svc.Preferences.Get(); got.Theme != "ocean" {
		t.Errorf("installed, the settings' theme is %q", got.Theme)
	}
	if s.lk.dark || tt.HasText("Trying Ocean") || trial.theme != nil {
		t.Errorf("installed: dark %v, %q", s.lk.dark, tt.Texts())
	}
}

// TestTryThemeFails: a theme the registry couldn't send leaves the look as it
// was, and its card says so, as screen readers are told.
func TestTryThemeFails(t *testing.T) {
	s, _, fail := trialShell(t, nil)
	*fail = true
	tt := tester(t, s)
	tryOcean(t, s, tt)
	if !s.lk.dark || tt.HasText("Trying Ocean") || !tt.HasText("Couldn't get this theme to try") {
		t.Fatalf("a failed try: dark %v, %q", s.lk.dark, tt.Texts())
	}
	if !slices.Contains(tt.Announcements(), "Couldn't get this theme to try") {
		t.Errorf("screen readers weren't told: %q", tt.Announcements())
	}
}

// TestTryThemeFollowingSystem tries Ocean while the themes follow the
// computer, in dark mode, and with a high contrast. The windows take Ocean's
// light mode, which the computer's mode then reads as: the trial keeps the
// mode it began in, so the bar's Back names Midnight, the dark mode's theme,
// even once the window is made again, and Install makes Ocean the dark mode's
// theme, leaving the light one's.
func TestTryThemeFollowingSystem(t *testing.T) {
	source := mygo.ThemeSystem
	wasDark, wasSet := isDark, setAppearance
	t.Cleanup(func() { isDark, setAppearance = wasDark, wasSet })
	setAppearance = func(s mygo.ThemeSource) { source = s }
	// The app's mode, as MyGo tells it: the one set, else the computer's,
	// dark here.
	isDark = func() bool { return source != mygo.ThemeLight }
	s, _, _ := trialShell(t, func(st *settings.Settings) {
		st.FollowSystem, st.DarkTheme, st.LightTheme, st.Contrast = true, "midnight", "daylight", settings.ContrastHigh
	})
	tt := tester(t, s)
	tryOcean(t, s, tt)
	s.restyle() // as the computer's mode, told anew, has it
	s.touch()
	drain(s)
	tt.Frame()
	if s.lk.dark || !s.lk.strong || !tt.HasText("Back to Midnight") {
		t.Fatalf("trying in dark mode: dark %v, strong %v, %q", s.lk.dark, s.lk.strong, tt.Texts())
	}
	click(t, s, tt, "install Ocean")
	tried(t, s, tt)
	got := s.svc.Preferences.Get()
	if !got.FollowSystem || got.DarkTheme != "ocean" || got.LightTheme != "daylight" || s.lk.dark {
		t.Errorf("installed: following %v, dark %q, light %q, dark look %v", got.FollowSystem, got.DarkTheme, got.LightTheme, s.lk.dark)
	}
}

// TestTryThemeEveryWindow: another window, as the mini player, wears the theme
// tried too, and the user's own again on Back.
func TestTryThemeEveryWindow(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	other := newTestShell(t)
	t.Cleanup(other.followTrial())
	other.setPref(func(st *settings.Settings) { st.Theme, st.FollowSystem = "aurora", false })
	other.restyle()
	tt := tester(t, s)
	tryOcean(t, s, tt)
	if other.lk.dark {
		t.Error("the other window doesn't wear Ocean")
	}
	click(t, s, tt, "Back to Aurora")
	drain(s)
	if !other.lk.dark {
		t.Error("the other window wears Ocean still")
	}
}

// TestTryThemeOnce: the window made again while a theme is tried, as for a
// denser look, tells screen readers of it no more, and leaves the focus be.
func TestTryThemeOnce(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	tt := tester(t, s)
	tryOcean(t, s, tt)
	click(t, s, tt, "Search themes") // the user goes on elsewhere
	if focusedName(tt) == "install Ocean" {
		t.Fatal("the focus stayed on install")
	}
	s.layout.Set(s.layout.Peek() + 1)
	drain(s)
	tt.Frame()
	told := 0
	for _, a := range tt.Announcements() {
		if strings.HasPrefix(a, "Trying Ocean") {
			told++
		}
	}
	if told != 1 || !tt.HasText("Trying Ocean") || focusedName(tt) == "install Ocean" {
		t.Errorf("made again: told %d times, the focus on %q, %q", told, focusedName(tt), tt.Texts())
	}
}

// TestTryThemeLate: a theme chosen while the one to try downloads wins, and
// the download, landing after, is let go.
func TestTryThemeLate(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	release, landed := make(chan struct{}), make(chan struct{})
	fetch := tryFetch
	tryFetch = func(sh *shell, id string) (addons.Theme, error) {
		<-release
		return fetch(sh, id)
	}
	was := trialLanded
	t.Cleanup(func() { trialLanded = was })
	trialLanded = func() { close(landed) }
	tt := tester(t, s)
	show(s, tt, "/marketplace/themes")
	click(t, s, tt, "try it")
	s.chooseTheme("daylight")
	close(release)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		drain(s)
		select {
		case <-landed:
		default:
			if time.Now().After(deadline) {
				t.Fatal("the download never landed")
			}
			continue
		}
		break
	}
	tt.Frame()
	if trial.theme != nil || tt.HasText("Trying Ocean") || s.svc.Preferences.Get().Theme != "daylight" {
		t.Errorf("late: trying %v, theme %q, %q", trial.theme != nil, s.svc.Preferences.Get().Theme, tt.Texts())
	}
}

// TestTryThemeOnPhone: on a phone, the bar fits a window of 390 pixels, and
// Escape, which the system's Back sends first, goes back a page as ever and
// leaves the theme on.
func TestTryThemeOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s, _, _ := trialShell(t, nil)
	tt := testerOf(t, s, 390, 844)
	tryOcean(t, s, tt)
	for _, label := range []string{"Trying Ocean", "install Ocean", "Back to Aurora"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.X+r.W > 390 {
			t.Errorf("%q at %v, in a window of 390", label, r)
		}
	}
	typeKey(tt, 0, ui.KeyEscape, "")
	drain(s)
	tt.Frame()
	if trial.theme == nil {
		t.Error("Escape ended the trial on a phone")
	}
}

// TestTryThemeSavedLook: the look saved as a theme while one is tried is the
// theme tried, as shown, not the user's.
func TestTryThemeSavedLook(t *testing.T) {
	s, ocean, _ := trialShell(t, nil)
	tt := tester(t, s)
	tryOcean(t, s, tt)
	th, _, _ := s.wornTheme()
	if got, want := strings.ToLower(th.Colors["bg"]), strings.ToLower(ocean.Colors["bg"]); got != want {
		t.Errorf("the look saved has the ground %s, Ocean's is %s", got, want)
	}
}

// TestTryThemeOverColorFile: a theme tried shows in its own colours, over
// the colour file's the user wears, and the file's come back on Back.
func TestTryThemeOverColorFile(t *testing.T) {
	s, _, _ := trialShell(t, func(st *settings.Settings) { st.ColorSource = settings.ColorsFile })
	s.colorFile = app.ColorFileStatus{Colors: testColors(t, "pywal-3.8.json")}
	s.restyle()
	fileGround := s.lk.bg
	tt := tester(t, s)
	tryOcean(t, s, tt)
	if s.lk.bg == fileGround || s.lk.dark {
		t.Errorf("trying: the ground is the file's, %v, or dark %v", s.lk.bg, s.lk.dark)
	}
	click(t, s, tt, "Back to Aurora")
	drain(s)
	if s.lk.bg != fileGround {
		t.Errorf("back: the ground %v, not the file's %v", s.lk.bg, fileGround)
	}
}

// TestTryThemeAcrossTheHours tries Ocean while the themes go by the hours, in
// the light ones; the dark ones' hour comes meanwhile. The bar's Back names the
// dark mode's theme then, and Install makes Ocean the dark mode's theme, which
// stays on.
func TestTryThemeAcrossTheHours(t *testing.T) {
	at := time.Date(2027, 1, 1, 17, 55, 0, 0, time.Local)
	wasClock, wasAfter, wasSet := themeClock, themeAfter, setAppearance
	t.Cleanup(func() { themeClock, themeAfter, setAppearance = wasClock, wasAfter, wasSet })
	themeClock = func() time.Time { return at }
	themeAfter = func(time.Duration, func()) *time.Timer { return time.NewTimer(time.Hour) }
	setAppearance = func(mygo.ThemeSource) {}
	s, _, _ := trialShell(t, func(st *settings.Settings) {
		st.FollowSystem, st.LightTheme, st.DarkTheme = true, "daylight", "midnight"
		st.ThemeHours = settings.ThemeHours{On: true, Dark: "18:00", Light: "06:00"}
	})
	t.Cleanup(s.closeThemeHours)
	tt := tester(t, s)
	tryOcean(t, s, tt)
	if !tt.HasText("Back to Daylight") {
		t.Fatalf("in the light hours: %q", tt.Texts())
	}
	at = time.Date(2027, 1, 1, 18, 5, 0, 0, time.Local)
	s.themeHourTick()
	drain(s)
	tt.Frame()
	if !tt.HasText("Back to Midnight") || s.lk.dark {
		t.Fatalf("in the dark hours: dark %v, %q", s.lk.dark, tt.Texts())
	}
	click(t, s, tt, "install Ocean")
	tried(t, s, tt)
	got := s.svc.Preferences.Get()
	if got.DarkTheme != "ocean" || got.LightTheme != "daylight" || s.lk.dark || trial.theme != nil {
		t.Errorf("installed: dark %q, light %q, dark look %v", got.DarkTheme, got.LightTheme, s.lk.dark)
	}
}

// TestTryThemeChosenWhileInstalling: a theme chosen while the one tried
// installs ends the trial at once, and stays: the theme tried, once
// installed, is offered with use it, not worn.
func TestTryThemeChosenWhileInstalling(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	release := make(chan struct{})
	install := tryInstall
	tryInstall = func(sh *shell, id string) (addons.Inventory, error) {
		<-release
		return install(sh, id)
	}
	tt := tester(t, s)
	tryOcean(t, s, tt)
	click(t, s, tt, "install Ocean")
	drain(s)
	s.chooseTheme("midnight")
	drain(s)
	tt.Frame()
	if trial.theme != nil || !s.lk.dark || tt.HasText("Trying Ocean") {
		t.Fatalf("chosen while installing: trying %v, dark %v", trial.theme != nil, s.lk.dark)
	}
	close(release)
	for deadline := time.Now().Add(5 * time.Second); !slices.ContainsFunc(s.inv.Themes, func(th addons.Theme) bool { return th.ID == "ocean" }); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("Ocean never installed")
		}
		drain(s)
	}
	drain(s)
	tt.Frame()
	if got := s.svc.Preferences.Get(); got.Theme != "midnight" || !s.lk.dark || !tt.HasText("Installed Ocean") {
		t.Errorf("installed after: theme %q, dark %v, %q", got.Theme, s.lk.dark, tt.Texts())
	}
}

// TestTryThemeSettingsEnd: a theme of a mode chosen in Settings, or Follow
// the computer turned off, ends the trial.
func TestTryThemeSettingsEnd(t *testing.T) {
	t.Run("a mode's theme", func(t *testing.T) {
		s, _, _ := trialShell(t, func(st *settings.Settings) {
			st.FollowSystem, st.LightTheme, st.DarkTheme = true, "daylight", "aurora"
		})
		tt := tester(t, s)
		tryOcean(t, s, tt)
		tt.Resize(1280, 14000) // Settings › Appearance whole
		show(s, tt, "/settings/appearance")
		settle(tt)
		click(t, s, tt, "Theme in light mode")
		settle(tt)
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		drain(s)
		tt.Frame()
		if light := s.svc.Preferences.Get().LightTheme; trial.theme != nil || tt.HasText("Trying Ocean") || light == "daylight" {
			t.Errorf("chosen: trying %v, light %q", trial.theme != nil, light)
		}
	})
	t.Run("Follow", func(t *testing.T) {
		s, _, _ := trialShell(t, func(st *settings.Settings) { st.FollowSystem = true })
		tt := tester(t, s)
		tryOcean(t, s, tt)
		tt.Resize(1280, 14000) // Settings › Appearance whole
		show(s, tt, "/settings/appearance")
		settle(tt)
		clickRole(t, s, tt, ui.RoleSwitch, "Follow the computer")
		drain(s)
		tt.Frame()
		if trial.theme != nil || tt.HasText("Trying Ocean") || s.svc.Preferences.Get().FollowSystem {
			t.Errorf("Follow off: trying %v", trial.theme != nil)
		}
	})
}

// TestTryThemeBackElsewhere: Back on another page than the Marketplace leaves
// the focus where it is, and the card takes none later.
func TestTryThemeBackElsewhere(t *testing.T) {
	s, _, _ := trialShell(t, nil)
	tt := tester(t, s)
	tryOcean(t, s, tt)
	show(s, tt, "/settings/appearance")
	click(t, s, tt, "Back to Aurora")
	drain(s)
	show(s, tt, "/marketplace/themes")
	if focusedName(tt) == "Try Ocean without installing it" {
		t.Error("the card took the focus on a later visit")
	}
}
