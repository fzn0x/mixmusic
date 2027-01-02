package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/plex/plextest"
	"github.com/fzn0x/mixmusic/locales"
)

// plexShell is a shell on Settings › Accounts, signed in to no music
// server, whose plex.tv is srv's. No test here signs in to a server: that
// would keep the sign-in in this computer's credential store (the app's
// tests do, with a store of their own).
func plexShell(t *testing.T, srv *plextest.Server) (*shell, *ui.Tester) {
	t.Helper()
	s := newTestShellOf(t, func(o *app.Options) { o.PlexTV = srv.URL })
	s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/settings/accounts")
	return s, tt
}

// TestServerPlexCode shows, as the user signs in with Plex, the code
// plex.tv gives in a dialog, with where to type it, until Cancel gives the
// sign-in up, silently (#1925).
func TestServerPlexCode(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	s, tt := plexShell(t, srv)
	if texts := strings.Join(tt.Texts(), " "); !strings.Contains(texts, "Navidrome or another Subsonic server, Jellyfin, or Plex") {
		t.Errorf("the form doesn't name Plex: %q", texts)
	}
	click(t, s, tt, locales.ServerSettingsPlex())
	until(t, s, tt, "the code", func() bool { return tt.HasText(plextest.Code) })
	if !tt.HasText(locales.ServerSettingsPlexCode()) {
		t.Errorf("the dialog doesn't say where to type the code: %q", tt.Texts())
	}
	click(t, s, tt, locales.ShortcutsCancel())
	until(t, s, tt, "the sign-in given up", func() bool { return !tt.HasText(plextest.Code) && s.signingIn == "" })
	drain(s)
	tt.Frame()
	if tt.HasText("context canceled") || len(s.notes) > 0 {
		t.Errorf("a sign-in given up tells of it: %q, %+v", tt.Texts(), s.notes)
	}
}

// TestServerPlexPicker lists the servers of a Plex account of several to
// pick from, once the user typed the code.
func TestServerPlexPicker(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	srv.AddServer("Cabin")
	srv.Link()
	s, tt := plexShell(t, srv)
	click(t, s, tt, locales.ServerSettingsPlex())
	until(t, s, tt, "the servers to pick from", func() bool { return tt.HasText(locales.ServerSettingsPlexPick()) })
	if !tt.HasText(locales.ServerSettingsPlexPickHint()) || !slices.Equal([]string{s.plex.servers[0].Name, s.plex.servers[1].Name}, []string{"Living room", "Cabin"}) {
		t.Errorf("the picker: %q, %+v", tt.Texts(), s.plex.servers)
	}
}

// TestServerPlexFocus keeps the focus on sign in with Plex once its
// dialog closes, by Escape, as a TV's remote or a keyboard reaches it:
// the focus is lost no more.
func TestServerPlexFocus(t *testing.T) {
	srv := plextest.New()
	defer srv.Close()
	s, tt := plexShell(t, srv)
	label := locales.ServerSettingsPlex()
	for i := 0; i < 400 && !tt.Focused(label); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(label) {
		t.Fatalf("Tab never reaches %q", label)
	}
	tt.Key(0, ui.KeyEnter)
	until(t, s, tt, "the code", func() bool { return tt.HasText(plextest.Code) })
	tt.Key(0, ui.KeyEscape)
	until(t, s, tt, "the sign-in given up", func() bool { return !tt.HasText(plextest.Code) && s.signingIn == "" })
	if !tt.Focused(label) {
		t.Errorf("the focus is on %q once the dialog closed", focusedName(tt))
	}
}

// TestServerFormButtonsFit keeps the form's three buttons in a phone's
// window, in English and in the languages of their longest words.
func TestServerFormButtonsFit(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	was := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return was }) })
	for _, locale := range []string{"en", "ca", "de", "ru"} {
		i18n.SetLocaleFunc(func() string { return locale })
		for _, w := range []int{320, 360, 412} {
			s := newTestShell(t)
			s.loads["accounts"] = &loaded[app.AccountsStatus]{done: true, value: app.AccountsStatus{}}
			tt := testerOf(t, s, w, 3200)
			tt.SetLocale(locale)
			show(s, tt, "/settings/accounts")
			for _, label := range []string{locales.ServerSettingsSignIn(), locales.ServerSettingsPlex(), locales.ServerSettingsTest()} {
				r, ok := tt.Find(label)
				if !ok {
					t.Errorf("%s at %d: no %q", locale, w, label)
					continue
				}
				if r.X+r.W > float32(w) {
					t.Errorf("%s at %d: %q ends at %v, past the window", locale, w, label, r.X+r.W)
				}
			}
		}
	}
}
