package main

import (
	"context"
	"errors"
	"strings"
	"time"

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

// soloistPairing is the wait for a Spotify app to sign Soloist in: busy while
// it goes on, which stop ends, n counting the waits, and why the last failed.
type soloistPairing struct {
	busy   bool
	stop   context.CancelFunc
	n      int
	failed string
	// at is when the wait began.
	at time.Time
}

// soloistPairWait is how long MixMusic waits for a Spotify app to sign
// Soloist in.
const soloistPairWait = 10 * time.Minute

// soloistPairTwice is how soon after connect a press of the same button is
// the second of a double click, which cancels nothing: a variable for tests.
var soloistPairTwice = 500 * time.Millisecond

// installSoloist, removeSoloist, soloistStatus and pairSoloist are the app's:
// variables for tests.
var (
	installSoloist = func(s *shell, ctx context.Context, progress func(done, total int64)) error {
		return s.a.InstallSoloist(ctx, progress)
	}
	removeSoloist = func(s *shell) error { return s.a.RemoveSoloist() }
	soloistStatus = func(s *shell) app.SoloistStatus { return s.a.SoloistStatus() }
	pairSoloist   = func(s *shell, ctx context.Context) error { return s.a.PairSoloist(ctx) }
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
	if st.Installed && !st.Expired && st.Key {
		s.soloistAccount(st)
	}
}

// soloistAccount is the row of the Spotify account Soloist plays for: signed
// in, or the steps that sign it in once, from a Spotify app on the same
// network, with the button that starts Soloist for the app to find it.
func (s *shell) soloistAccount(st app.SoloistStatus) {
	p := &s.soloistPair
	title := locales.SoloistAccount()
	if st.SignedIn && !p.busy {
		s.row(title, locales.SoloistSignedIn(), func() {}, "pair", "sign in")
		return
	}
	if !s.findable(title, "", "pair", "sign in") {
		return
	}
	k := &s.lk
	s.show(func() {
		s.settingRow(func(text ui.Element) {
			text.Children(func() {
				ui.Text(title).Style(style.FontSize(k.bodySize()))
				s.soloistPairLines()
			})
		}, func() { s.soloistPairButton("soloist-pair", true) })
	})
}

// soloistPairLines are the steps that sign Soloist in, a line each, for them
// to read in turn, what goes on, and why the last wait failed: the account
// row's, and the guide's (soloistguide.go).
func (s *shell) soloistPairLines() {
	k, p := &s.lk, &s.soloistPair
	for _, line := range []string{locales.SoloistPairIntro(), locales.SoloistPairOpen(), locales.SoloistPairDevices(), locales.SoloistPairChoose()} {
		ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	if p.busy {
		ui.Text(locales.SoloistPairing()).Style(style.FontSize(k.smallSize())).Role(ui.RoleStatus)
	}
	if p.failed != "" {
		s.alertText(p.failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
}

// soloistPairButton is the button, of key, that starts the wait, once ready,
// and cancels it, which it returns: one button, of one key, for the focus to stay on it. Its
// stop is the wait's it was made for: the wait may end before the next frame
// makes it again.
func (s *shell) soloistPairButton(key string, ready bool) ui.Element {
	p := &s.soloistPair
	if p.busy {
		stop, at := p.stop, p.at
		return s.button(key, locales.SoloistPairCancel(), false).OnClick(func() {
			if stop != nil && time.Since(at) >= soloistPairTwice {
				stop()
			}
		})
	}
	return s.button(key, locales.SoloistConnect(), false).Disabled(func() bool { return !ready }).OnClick(s.pairSoloist)
}

// pairSoloist starts Soloist and waits, beside the main thread, for a Spotify
// app to sign it in, until the listener stops it.
func (s *shell) pairSoloist() {
	p := &s.soloistPair
	if p.busy {
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), soloistPairWait)
	n := p.n + 1
	*p = soloistPairing{busy: true, stop: stop, n: n, at: time.Now()}
	s.touch()
	// The guide tells, then, what keeps a Spotify app from finding MixMusic.
	slow := time.AfterFunc(soloistPairSlow, func() {
		s.update(func() {
			if p.n == n && p.busy {
				s.touch()
			}
		})
	})
	go func() {
		defer slow.Stop()
		err := pairSoloist(s, ctx)
		stop()
		s.update(func() {
			if p.n != n {
				return
			}
			*p = soloistPairing{n: n}
			switch {
			case err == nil, errors.Is(err, context.Canceled):
			case errors.Is(err, context.DeadlineExceeded):
				// No Spotify app chose MixMusic: it isn't found, as on a
				// guest Wi-Fi, which the guide tells of meanwhile.
				p.failed = locales.SoloistPairTimedOut()
			default:
				p.failed = upperFirst(app.ErrorWords(err))
			}
			s.touch()
		})
	}()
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
			s.alertText(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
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
	s.rowWith(title, func() {
		inlineMessage(locales.SoloistKeySteps(mark(0, locales.AccountSettingsSpotifyDashboard())), func(text string) { s.linkOf(text, soloist.KeyURL) })
		if st.KeyErr != nil {
			s.alertText(app.ErrorWords(st.KeyErr)).Style(style.TextColor(s.lk.danger))
		}
	}, func() { s.soloistKeyField(soloistKeyField) }, "token")
}

// soloistKeyForm is the guide's key: how to make one, why the last was
// refused, and the field it goes in, of key.
func (s *shell) soloistKeyForm(st app.SoloistStatus, key string) {
	k := &s.lk
	inlineMessage(locales.SoloistKeySteps(mark(0, locales.AccountSettingsSpotifyDashboard())), func(text string) { s.linkOf(text, soloist.KeyURL) })
	if st.KeyErr != nil {
		s.alertText(app.ErrorWords(st.KeyErr)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
	s.soloistKeyField(key)
}

// soloistKeyField is the field of the listener's key, of key, and the button
// that keeps it. Its draft is one, whichever field shows it.
func (s *shell) soloistKeyField(fieldKey string) {
	title := locales.SoloistKey()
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
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
		s.keyboard(ui.TextInput(key.text).OnSubmit(save), fieldCode).Password(true).Key(fieldKey).Style(style.Width(260)).Label(title)
		s.button(fieldKey+"-save", locales.IdentifySettingsSave(), false).OnClick(save).
			Disabled(func() bool { return strings.TrimSpace(key.text.Get()) == "" })
	})
}
