package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/locales"
)

// TestErrorsReadOutOnPhones fails to identify a file: a phone's screen reader
// is told why once, though the sheet's body is made again while the problem
// shows, and once more as the sheet opens on it again. A computer's reads the
// alert itself, and is told nothing more (#1664).
func TestErrorsReadOutOnPhones(t *testing.T) {
	for _, device := range []string{"", "ios", "android"} {
		t.Run(device, func(t *testing.T) {
			if device != "" {
				asDevice(t, device, 412, 915)
			}
			s := newTestShell(t)
			s.followAll(t)
			tt := testerOf(t, s, 412, 915)
			tt.UseScreenReader()
			if err := s.a.SetIdentifyKey(app.IdentifyKey{Service: app.IdentifyAudD, Token: "token-1234"}); err != nil {
				t.Fatal(err)
			}
			s.identifyOpen().Set(true)
			settle(tt)
			if err := s.a.IdentifyStart(settings.IdentifyFile, filepath.Join(t.TempDir(), "gone.wav")); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(10 * time.Second); s.a.IdentifyState().Running; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the take never ended")
				}
			}
			take := s.a.IdentifyState()
			problem := app.IdentifyErrorText(take.Err, take.Source)
			told := func(when string, want int) {
				t.Helper()
				for range 3 {
					s.identifyChanged()
					settle(tt)
				}
				if device == "" {
					want = 0
				}
				got := tt.Announcements()
				if n := len(got) - len(slices.DeleteFunc(slices.Clone(got), func(say string) bool { return say == problem })); n != want {
					t.Errorf("%s, %q is announced %d times, not %d: %q", when, problem, n, want, got)
				}
			}
			if !strings.Contains(strings.Join(tt.Texts(), " "), problem) {
				drain(s)
				settle(tt)
			}
			told("as it shows", 1)
			if !slices.Contains(tt.Alerts(), problem) {
				t.Errorf("%q is no alert", problem)
			}
			s.identifyOpen().Set(false)
			settle(tt)
			told("with the sheet closed", 0)
			s.identifyOpen().Set(true)
			settle(tt)
			told("as the sheet shows it again", 1)
		})
	}
}

// TestPageProblemsReadOut fails to load a page: a screen reader is told why
// as it shows, and not of the button under it, and again as the user comes back
// to the page, on a computer by the alert itself and on a phone by what is
// announced. While it loads, the page holds a status (#1611).
func TestPageProblemsReadOut(t *testing.T) {
	for _, device := range []string{"", "ios", "android"} {
		t.Run(device, func(t *testing.T) {
			if device != "" {
				asDevice(t, device, 412, 915)
			}
			s := newTestShell(t)
			tt := testerOf(t, s, 412, 915)
			tt.UseScreenReader()
			const key = "album:al-gone"
			problem := errorText(errors.New("no network"))
			told := func(when string, want int) {
				t.Helper()
				settle(tt)
				said, alerts := tt.Announcements(), tt.Alerts()
				if device == "" {
					said = alerts
				}
				n := 0
				for _, say := range said {
					if strings.Contains(say, problem) {
						n++
					}
					if strings.Contains(say, locales.WidgetsTryAgain()) {
						t.Errorf("%s, the button is read too: %q", when, say)
					}
				}
				if n != want {
					t.Errorf("%s, the problem is read %d times, not %d: %q", when, n, want, said)
				}
			}
			s.loads[key] = &loaded[media.Album]{}
			show(s, tt, "/album/al-gone")
			if _, ok := tt.AccessByRole(ui.RoleStatus, ""); !ok {
				t.Error("a page that loads holds no status")
			}
			told("while it loads", 0)
			s.loads[key] = &loaded[media.Album]{done: true, err: errors.New("no network")}
			s.touch()
			told("as it fails", 1)
			s.touch()
			told("as the page is made again", 0)
			show(s, tt, "/stats")
			told("on another page", 0)
			show(s, tt, "/album/al-gone")
			told("back on it", 1)
			if device != "" {
				// A computer's alerts are told by their words alone.
				s.loads["album:al-too"] = &loaded[media.Album]{done: true, err: errors.New("no network")}
				show(s, tt, "/album/al-too")
				told("on a page that failed alike", 1)
			}
		})
	}
}

// TestStandingProblemsWaitTheirTurn opens pages with a problem that stands, and
// types an address: a screen reader is told of none of them, however often the
// page opens, and of what the test of the connection found, once.
func TestStandingProblemsWaitTheirTurn(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 2800)
	tt.UseScreenReader()
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{Lastfm: app.LastfmAccount{Connected: true, Expired: true, Name: "ann"}}}
	for range 2 {
		show(s, tt, "/settings/accounts")
		settle(tt)
		if !tt.HasText(locales.AccountSettingsLastfmGone()) {
			t.Fatalf("no panel tells that Last.fm refuses: %q", tt.Texts())
		}
		show(s, tt, "/stats")
		settle(tt)
	}
	show(s, tt, "/settings/desktop")
	settle(tt)
	if _, ok := tt.AccessNamed(locales.NetworkTest()); !ok {
		t.Fatal("no Test connection")
	}
	if got := tt.Alerts(); len(got) != 0 {
		t.Errorf("a problem that stands is read out as its page opens: %q", got)
	}
	tt.Announcements()
	ck := sysproxy.Check{Took: 80 * time.Millisecond, Status: 204}
	told := partTester(t, s, func() { s.island(func() { s.proxyTestTold(ck, false) }) }, 200, 200)
	told.UseScreenReader()
	told.Frame()
	for i, want := range [][]string{nil, {proxyTestSaid(ck)}, nil} {
		s.proxyAsked = i == 1
		s.touch()
		told.Frame()
		if got := told.Announcements(); !slices.Equal(got, want) {
			t.Errorf("the test of the connection is told as %q, want %q", got, want)
		}
	}
}

// TestAlertPanelReadOut reads the title and message of the panel of what just
// failed as it appears, and none of its buttons, and a dialog's problem as it's
// met.
func TestAlertPanelReadOut(t *testing.T) {
	s := newTestShell(t)
	on, problem := ui.NewSignal(false), ui.NewSignal("")
	tt := partTester(t, s, func() {
		ui.Show(on.Get, func() {
			s.alertMet("Couldn't sign in", "The browser closed.", func() { s.button("again", "Sign in again", true) })
		})
		s.problemLine(problem)
	}, 640, 400)
	tt.UseScreenReader()
	tt.Frame()
	on.Set(true)
	tt.Frame()
	if got := tt.Alerts(); !slices.Equal(got, []string{"Couldn't sign in The browser closed."}) {
		t.Errorf("the panel reads %q", got)
	}
	for _, want := range []string{"The lyrics are empty.", "The disk is full."} {
		problem.Set(want)
		tt.Frame()
		if got := tt.Alerts(); !slices.Equal(got, []string{want}) {
			t.Errorf("a dialog's problem %q reads %q", want, got)
		}
	}
}

// TestPaletteReadsTheChoice types in the command palette and moves the choice:
// a screen reader hears how many commands were found once the typing pauses,
// stays on the field meanwhile, and follows the arrows to the command they
// reach, with its shortcut (#1611).
func TestPaletteReadsTheChoice(t *testing.T) {
	s := newTestShell(t)
	tt := tester(t, s)
	tt.UseScreenReader()
	tt.Key(ui.Cmd, ui.KeyK)
	settle(tt)
	on := func(when string, role ui.AccessRole, name string) ui.AccessInfo {
		t.Helper()
		tt.Frame()
		for _, a := range tt.AccessAll() {
			if a.Focused {
				if a.Role != role || a.Name != name {
					t.Errorf("%s, a screen reader is on %q (role %d), not %q", when, a.Name, a.Role, name)
				}
				return a
			}
		}
		t.Errorf("%s, a screen reader is on nothing", when)
		return ui.AccessInfo{}
	}
	field := locales.CmdViewPalette()
	on("as the palette opens", ui.RoleTextField, field)
	tt.Announcements()
	tt.Type("queue")
	on("while typing", ui.RoleTextField, field)
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("while typing, %q is announced", got)
	}
	found := s.paletteFound("queue")
	tt.Advance(time.Second)
	if got, want := tt.Announcements(), []string{locales.SettingsMatches(len(found) - 2)}; !slices.Equal(got, want) {
		t.Errorf("once the typing pauses, %q is announced, not %q", got, want)
	}
	at := slices.IndexFunc(found, func(cmd command) bool { return s.shortcutOf(cmd) != "" })
	if at < 0 {
		t.Fatal("no command found has a shortcut")
	}
	for i := 1; i <= at; i++ {
		tt.Key(0, ui.KeyDown)
		on("after Down", ui.RoleListItem, found[i].title)
	}
	a := on("on the command with a shortcut", ui.RoleListItem, found[at].title)
	if !a.Selected || a.KeyShortcuts == "" {
		t.Errorf("the command reads as %+v, want it selected and its shortcut told", a)
	}
	tt.Key(0, ui.KeyUp)
	on("after Up", ui.RoleListItem, found[at-1].title)
	tt.Type("s")
	on("typing again", ui.RoleTextField, field)
	tt.Type("zzz")
	tt.Advance(time.Second)
	if got, want := tt.Announcements(), []string{locales.SettingsMatches(0)}; !slices.Equal(got, want) {
		t.Errorf("with no command found, %q is announced, not %q", got, want)
	}
	tt.Key(0, ui.KeyUp)
	on("Up on the first row", ui.RoleListItem, locales.CmdSearchFor("queueszzz"))

	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("https://music.youtube.com/watch?v=dQw4w9WgXcQ")
	tt.Advance(time.Second)
	if got, want := tt.Announcements(), []string{locales.CmdOpenLink()}; !slices.Equal(got, want) {
		t.Errorf("with a link typed, %q is announced, not %q", got, want)
	}
}
