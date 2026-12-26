package main

import (
	"context"
	"errors"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/locales"
)

// Spotify Soloist in Settings › Playback › Tools (#1628): Spotify's own player,
// which MixMusic downloads from Spotify once the listener asks for it, and the
// key it needs, which each listener makes at Spotify.

// soloistKeyField is the key of the field of the listener's key, and of its
// draft.
const soloistKeyField = "soloist-key"

// soloistWork is what goes on with Soloist: something is busy with it, an
// install if gets is set or a removal, how far the download came, and why the
// last one failed.
type soloistWork struct {
	busy, gets bool
	percent    int
	failed     string
}

// installSoloist, removeSoloist and soloistStatus are the app's: variables for
// tests.
var (
	installSoloist = func(s *shell, ctx context.Context, progress func(done, total int64)) error {
		return s.a.InstallSoloist(ctx, progress)
	}
	removeSoloist = func(s *shell) error { return s.a.RemoveSoloist() }
	soloistStatus = func(s *shell) app.SoloistStatus { return s.a.SoloistStatus() }
)

// soloistSettings are the rows of Soloist and of its key.
func (s *shell) soloistSettings() {
	const name = "Spotify Soloist"
	st := soloistStatus(s)
	if !st.Supported {
		s.row(name, locales.SoloistNoBuild(), func() {})
		return
	}
	about := func() {
		inlineMessage(locales.SoloistAbout(mark(0, name), mark(1, locales.SoloistTerms())),
			func(text string) { s.linkOf(text, soloist.PageURL) },
			func(text string) { s.linkOf(text, soloist.TermsURL) })
	}
	if st.Installed {
		about = func() {
			say := locales.SoloistInstalled
			if st.Expired {
				say = locales.SoloistExpired
			}
			ui.Text(say(st.Version, dateIn(st.Expires.Local(), "yMMMd")))
		}
	}
	s.rowWith(name, about, func() { s.soloistButtons(st) }, "lossless", "premium")
	if st.Installed || st.Key {
		s.soloistKey(st)
	}
}

// soloistButtons install Soloist, or the newest in place of one past its days,
// and remove it, and tell how that goes.
func (s *shell) soloistButtons(st app.SoloistStatus) {
	k, w := &s.lk, &s.soloistWork
	ui.Column().Style(style.Gap(8), style.Align(style.End), style.MaxWidth(320)).Children(func() {
		switch {
		case w.gets:
			ui.Text(locales.DownloadsMarkProgress(w.percent)).Style(style.FontSize(k.smallSize())).Role(ui.RoleStatus)
		default:
			ui.Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.End)).Children(func() {
				if !st.Installed || st.Expired {
					s.button("soloist-install", locales.SoloistInstall(), false).Disabled(func() bool { return w.busy }).OnClick(s.getSoloist)
				}
				if st.Installed {
					s.button("soloist-remove", locales.ComputerSettingsRemove(), false).Disabled(func() bool { return w.busy }).OnClick(s.dropSoloist)
				}
			})
		}
		failed := w.failed
		if failed == "" && st.Err != nil {
			failed = app.ErrorWords(st.Err)
		}
		if failed != "" {
			s.errorAlert(ui.Text(failed), is(failed)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
		}
	})
}

// getSoloist downloads Soloist beside the main thread, unless something goes on
// with it.
func (s *shell) getSoloist() {
	s.workOnSoloist(true, func(w *soloistWork) error {
		last := -1
		return installSoloist(s, context.Background(), func(got, total int64) {
			if total <= 0 {
				return
			}
			if p := int(got * 100 / total); p != last {
				last = p
				s.update(func() { w.percent = p; s.touch() })
			}
		})
	}, func(err error) string { return locales.SoloistFailed(app.ErrorWords(err)) })
}

// dropSoloist removes Soloist, beside the main thread, as it may take a moment
// to end.
func (s *shell) dropSoloist() {
	s.workOnSoloist(false, func(*soloistWork) error { return removeSoloist(s) }, app.ErrorWords)
}

// workOnSoloist does do, which gets Soloist or removes it, beside the main
// thread, and has the row tell why it failed, as say words it.
func (s *shell) workOnSoloist(gets bool, do func(w *soloistWork) error, say func(error) string) {
	w := &s.soloistWork
	if w.busy {
		return
	}
	*w = soloistWork{busy: true, gets: gets}
	s.touch()
	go func() {
		err := do(w)
		s.update(func() {
			*w = soloistWork{}
			if err != nil {
				w.failed = say(err)
			}
			s.touch()
		})
	}()
}

// soloistKey is the row of the key kept, or the form that adds one.
func (s *shell) soloistKey(st app.SoloistStatus) {
	title := locales.SoloistKey()
	if st.Key {
		s.row(title, locales.SoloistKeyKept(st.KeyHint, secretWhere()), func() {
			s.button("soloist-key-remove", locales.ComputerSettingsRemove(), false).OnClick(func() {
				go func() {
					err := s.a.ClearSoloistKey()
					s.update(func() {
						if err != nil {
							s.tell(noticeOf(err))
						}
						s.touch()
					})
				}()
			})
		})
		return
	}
	key := s.textDraft(soloistKeyField)
	save := func() {
		switch err := s.a.SetSoloistKey(key.text.Peek()); {
		case errors.Is(err, soloist.ErrNoKey):
		case errors.Is(err, soloist.ErrBadKey):
			s.tell(noticeOf(errors.New(locales.SoloistKeyBad())))
		case err != nil:
			s.tell(noticeOf(err))
		default:
			// It stays no longer than this.
			key.text.Set("")
			s.touch()
		}
	}
	s.rowWith(title, func() {
		inlineMessage(locales.SoloistKeySteps(mark(0, locales.AccountSettingsSpotifyDashboard())), func(text string) { s.linkOf(text, soloist.KeyURL) })
		if st.KeyErr != nil {
			why := app.ErrorWords(st.KeyErr)
			s.errorAlert(ui.Text(why), is(why)).Style(style.TextColor(s.lk.danger))
		}
	}, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
			s.keyboard(ui.TextInput(key.text).OnSubmit(save), fieldCode).Password(true).Key(soloistKeyField).Style(style.Width(260)).Label(title)
			s.button("soloist-key-save", locales.IdentifySettingsSave(), false).OnClick(save).
				Disabled(func() bool { return strings.TrimSpace(key.text.Get()) == "" })
		})
	}, "token")
}
