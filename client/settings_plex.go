package main

// Sign in with Plex (#1925), in Settings › Accounts › Music server: a code
// the user types at plex.tv/link, which a dialog shows while MixMusic waits
// for it, over whatever page shows; then the account's server, the one at
// the address typed, or, of several, one the user picks.

import (
	"context"
	"errors"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// plexSignIn is a sign-in with Plex under way: the code shown, which its
// signal tells the dialog, "" for none, the end of its wait, and the
// servers of the account to pick from; refocus has sign in with Plex take
// the focus back once its dialog closed, with the form still shown.
type plexSignIn struct {
	code    *ui.Signal[string]
	cancel  context.CancelFunc
	servers []app.PlexServer
	refocus bool
}

// plexCode is the code of the sign-in with Plex shown, "" for none.
func (s *shell) plexCode() *ui.Signal[string] {
	if s.plex.code == nil {
		s.plex.code = ui.NewSignal("")
	}
	return s.plex.code
}

// startPlex signs in with Plex: it shows the code plex.tv gives, and
// waits for the user to type it, to sign in to the server at address, or
// the account's own, or to list them.
func (s *shell) startPlex(address string) {
	s.plex.servers = nil
	s.account("server-plex", "", func(ctx context.Context) error {
		code, err := s.svc.Accounts.PlexStart(ctx)
		if err != nil {
			return err
		}
		wait, cancel := context.WithCancel(ctx)
		defer cancel()
		s.update(func() {
			s.plex.cancel = cancel
			s.plexCode().Set(code.Code)
		})
		status, picks, err := s.svc.Accounts.PlexWait(wait, code.ID, address)
		s.update(func() {
			s.plex.cancel = nil
			s.plexCode().Set("")
			// The button takes the focus back where the form still shows:
			// on Accounts, or a search of the settings; not elsewhere, where
			// it would later jump to it.
			tab, on := s.settingsTab()
			back := on && (tab == "accounts" || s.router.Query("q") != "")
			switch {
			case err != nil:
				s.plex.refocus = back
			case len(picks) > 0:
				s.plex.servers = picks
				s.plex.refocus = back
				s.touch()
			default:
				s.tell(notice(locales.ServerSettingsSignedIn(status.Server.Name)))
			}
		})
		if errors.Is(err, context.Canceled) {
			return nil // Cancel, or Escape
		}
		return err
	})
}

// plexCodeDialog shows the code of the sign-in with Plex while MixMusic
// waits for it: Cancel, or Escape, gives the sign-in up.
func (s *shell) plexCodeDialog() {
	open := ui.NewSignal(false)
	code := s.plexCode()
	ui.Watch(code.Get, func(v, _ string) { open.Set(v != "") })
	ui.Watch(open.Get, func(on, was bool) {
		if !on && was && s.plex.cancel != nil {
			s.plex.cancel()
		}
	})
	ui.DynamicOn(code.Get, func(v string) {
		if v == "" {
			return
		}
		k := &s.lk
		about := locales.ServerSettingsPlexCode()
		s.dialog(open, dialogOptions{key: "plex-code", title: "Plex", width: 460, alert: true, message: about + " " + v}, func() {
			ui.Text(about).Style(style.FontSize(k.bodySize()), style.MaxWidth(420))
			ui.Text(v).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable()
		}, func() {
			s.dialogButton("plex-code-cancel", locales.ShortcutsCancel(), false).AutoFocus().OnClick(func() {
				s.closeDialog(open)
			})
		})
	})
}

// plexPicker lists the servers of a Plex account of several, to sign in to
// the one picked.
func (s *shell) plexPicker() {
	if len(s.plex.servers) == 0 {
		return
	}
	// Each by its name, and of two of one name, as a server installed
	// anew that plex.tv still lists, by the start of its ID too.
	names := make([]string, len(s.plex.servers))
	seen := map[string]int{}
	for _, p := range s.plex.servers {
		seen[p.Name]++
	}
	for i, p := range s.plex.servers {
		names[i] = p.Name
		if seen[p.Name] > 1 {
			names[i] = p.Name + " · " + p.ID[:min(6, len(p.ID))]
		}
	}
	chosen := ui.NewSignal(names[0])
	s.row(locales.ServerSettingsPlexPick(), locales.ServerSettingsPlexPickHint(), func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			s.selectOf(chosen, names).Key("server-plex-pick").Style(s.lk.wideField(220)).Label(locales.ServerSettingsPlexPick())
			s.button("server-plex-in", locales.ServerSettingsSignIn(), true).Disabled(func() bool { return s.signingIn != "" }).OnClick(func() {
				id := ""
				for i, name := range names {
					if name == chosen.Peek() {
						id = s.plex.servers[i].ID
						break
					}
				}
				s.account("server-plex", "", func(ctx context.Context) error {
					status, err := s.svc.Accounts.PlexPick(ctx, id)
					if err == nil {
						s.update(func() {
							s.plex.servers = nil
							s.tell(notice(locales.ServerSettingsSignedIn(status.Server.Name)))
						})
					}
					return err
				})
			})
		})
	}, "plex")
}
