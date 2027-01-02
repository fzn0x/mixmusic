package main

import (
	"slices"
	"strings"
	"testing"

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
