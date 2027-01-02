package main

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/locales"
)

// The Spotify Soloist guide (#1630): the four steps that have Spotify tracks
// play in MixMusic through Soloist, in lossless where Spotify offers it,
// opened from Settings › Playback, where the way they play is chosen, and from
// Settings › Accounts. Each step keeps what it did, the key, the download and
// the sign-in, so the guide, left at any step, takes up where it was. The last
// says what Soloist plays, as it reports it (#1951), and changes as it does.

// soloistPairSlow is how long the pairing waits before the guide tells what
// keeps a Spotify app from finding MixMusic: a variable for tests.
var soloistPairSlow = time.Minute

// soloistGuideOpen is whether the guide shows.
func (s *shell) soloistGuideOpen() *ui.Signal[bool] {
	if s.soloistGuideSig == nil {
		s.soloistGuideSig = ui.NewSignal(false)
	}
	return s.soloistGuideSig
}

// openSoloistGuide opens the guide.
func (s *shell) openSoloistGuide() { s.soloistGuideOpen().Set(true) }

// soloistGuideButton is the button, of key, that opens the guide. The guide
// gives the focus back to it as it closes, as made again since.
func (s *shell) soloistGuideButton(key string) {
	b := s.button(key, locales.SoloistGuideOpen(), false)
	b.OnClick(func() {
		s.soloistGuideFrom = badgeFrom{key: key, now: b}
		s.openSoloistGuide()
	})
	if s.soloistGuideFrom.key == key {
		// Made again while the guide it opened shows, as a step done makes
		// the settings under it again.
		s.soloistGuideFrom.now, s.soloistGuideFrom.again = b, true
	}
}

// soloistGuideAccounts is the row of Settings › Accounts that opens the guide,
// where Spotify has Soloist, whether or not Spotify is signed in to.
func (s *shell) soloistGuideAccounts() {
	if !app.SoloistRunsHere() {
		return
	}
	s.group("Spotify Soloist", func() {
		s.row(locales.SoloistGuideTitle(), locales.SoloistGuideAccounts(), func() { s.soloistGuideButton("soloist-guide-accounts") }, "soloist", "lossless")
	})
}

// soloistShown is what the guide shows: made again as it changes, not at each
// touch of the app, so that what screen readers are told of, and the focus,
// stay where they are.
type soloistShown struct {
	st   app.SoloistStatus
	work soloistWork
	// busy, failed and slow are the pairing's.
	busy, slow bool
	failed     string
	mode       settings.SpotifyPlayback
	// open tells that the guide shows: closed, nothing of it is asked.
	open bool
}

// first is the index of the first step not done, 3 once the first three are.
func (n soloistShown) first() int {
	for i, d := range []bool{n.st.Key, n.st.Installed && !n.st.Expired, n.st.SignedIn && !n.busy} {
		if !d {
			return i
		}
	}
	return 3
}

// done counts the steps done.
func (n soloistShown) done() int {
	c := 0
	for _, d := range []bool{n.st.Key, n.st.Installed && !n.st.Expired, n.st.SignedIn && !n.busy} {
		if d {
			c++
		}
	}
	return c
}

// soloistGuide shows the guide over the window while soloistGuideOpen is set.
func (s *shell) soloistGuide() {
	open := s.soloistGuideOpen()
	k := &s.lk
	c := ui.Current()
	// now is what the guide shows: nothing while it is closed, when Soloist's
	// status, which reads the system's credential store, isn't asked at each
	// touch of the app. The download's percent isn't of it: its line follows
	// it alone (soloistGetStep).
	now := func() soloistShown {
		if !open.Get() {
			return soloistShown{}
		}
		s.viewVer.Get()
		p, w := &s.soloistPair, s.soloistWork
		w.percent = 0
		return soloistShown{st: soloistStatus(s), work: w, busy: p.busy, failed: p.failed,
			slow: p.busy && time.Since(p.at) >= soloistPairSlow, mode: s.prefs.Get().SpotifyPlayback, open: true}
	}
	// focusStep gives the focus to the heading of the first step not done, once
	// the guide is made again: one that takes no focus of its own, as Tab
	// passes over it (stepHeading).
	focusStep := func() {
		c.Post(func() {
			if h := s.soloistGuideHeads[now().first()]; open.Peek() && h.Valid() {
				h.TabStop(false).Focus(ui.FocusOptions{})
			}
		})
	}
	ui.Watch(open.Get, func(on, was bool) {
		if on || !was {
			return
		}
		// MyGo gives the focus back to the button that had it, but not to one
		// made again since, as the settings are once a step is done.
		from := s.soloistGuideFrom
		s.soloistGuideFrom = badgeFrom{}
		if from.again {
			c.Post(func() {
				if from.now.Valid() && !open.Peek() {
					from.now.Focus(ui.FocusOptions{PreventScroll: true})
				}
			})
		}
	})
	// A step done takes its controls away, and the focus with them: it goes
	// to the first step left. Signed in, it is told, and whether Spotify
	// tracks play through Soloist.
	ui.Watch(func() soloistShown { return now() }, func(n, was soloistShown) {
		if !n.open || !was.open {
			return
		}
		if n.done() <= was.done() {
			if n.busy != was.busy {
				// The wait began or ended: its button, connect or cancel, keeps
				// the focus, whatever else the guide made again.
				c.Post(func() {
					if b := s.soloistGuidePair; open.Peek() && b.Valid() {
						b.Focus(ui.FocusOptions{})
					}
				})
			}
			return
		}
		if n.st.SignedIn && !n.busy && (!was.st.SignedIn || was.busy) {
			if n.mode == settings.SpotifyPlaybackSoloist {
				c.Announce(locales.SoloistSignedIn())
			} else {
				c.Announce(locales.SoloistGuideChoose())
			}
		}
		focusStep()
	})
	s.dialog(open, dialogOptions{key: "soloist-guide", title: locales.SoloistGuideTitle(), width: 560}, func() {
		ui.Text(locales.SoloistGuideIntro()).Style(style.FontSize(k.bodySize()))
		ui.DynamicOn(now, func(n soloistShown) {
			st := n.st
			if !st.Supported {
				ui.Text(locales.SoloistNoBuild()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				return
			}
			if n.mode != settings.SpotifyPlaybackSoloist {
				// Opened from Settings › Accounts while Spotify tracks play
				// another way: its steps done, they still would.
				ui.Column().Style(style.Gap(6), style.Margin(8, 0, 0, 0)).Children(func() {
					ui.Text(locales.SoloistGuideChoose()).Style(style.FontSize(k.smallSize()))
					ui.Row().Children(func() {
						// It goes with the line: the focus goes to the first step left.
						s.button("soloist-guide-use", locales.SoloistGuideUse(), false).OnClick(func() {
							s.spotifyPlayback(settings.SpotifyPlaybackSoloist)
							focusStep()
						})
					})
				})
			}
			got := st.Installed && !st.Expired
			ui.Column().Style(style.Gap(18)).Children(func() {
				s.soloistStep(1, locales.SoloistGuideKey(), st.Key, func() { s.soloistKeyForm(st, "soloist-guide-key") })
				s.soloistStep(2, locales.SoloistGuideDownload(), got, func() { s.soloistGetStep(st) })
				s.soloistStep(3, locales.SoloistGuidePair(), st.SignedIn && !n.busy, func() { s.soloistPairStep(st.Key && got, n) })
				s.soloistStep(4, locales.SoloistGuideLossless(), false, s.soloistLosslessStep)
			})
		})
	}, func() {
		s.dialogButton("soloist-guide-close", locales.TrackInfoClose(), true).OnClick(func() { s.closeDialog(open) })
	})
}

// spotifyPlayback has Spotify tracks play as mode, in the settings as they are,
// not in the settings page's draft: the guide opens over any page.
func (s *shell) spotifyPlayback(mode settings.SpotifyPlayback) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyPlayback = mode }); err != nil {
		s.tell(noticeOf(err))
		return
	}
	// The settings as the pages show them, at once.
	s.refresh()
	s.touch()
}

// soloistStep is step n of the guide, named name: done, or what it takes. Its
// heading takes the focus once the step before it is done.
func (s *shell) soloistStep(n int, name string, done bool, body func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(6)).Children(func() {
		s.soloistGuideHeads[n-1] = heading(ui.Text(locales.SoloistGuideStep(n, name)).Style(style.FontSize(k.bodySize()), style.FontWeight(600)), headSection)
		if done {
			ui.Text(locales.SoloistGuideDone()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		body()
	})
}

// soloistGetStep is the guide's download: what Soloist is, and the button that
// installs it, or the newest in place of one past its days, with its progress.
func (s *shell) soloistGetStep(st app.SoloistStatus) {
	k, w := &s.lk, &s.soloistWork
	inlineMessage(locales.SoloistAbout(mark(0, "Spotify Soloist"), mark(1, locales.SoloistTerms())),
		func(text string) { s.linkOf(text, soloist.PageURL) },
		func(text string) { s.linkOf(text, soloist.TermsURL) })
	if st.Expired {
		ui.Text(locales.SoloistExpired(st.Version, dateIn(st.Expires.Local(), "yMMMd"))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	// One row, the button's or the progress's, in the same place: the focus
	// goes from the button to the progress and back. The progress is one node,
	// whose words change, for a screen reader to be told each.
	ui.Row().Children(func() {
		if w.gets {
			ui.Text(func() string {
				s.viewVer.Get()
				return locales.DownloadsMarkProgress(w.percent)
			}).Style(style.FontSize(k.smallSize())).Role(ui.RoleStatus).TabStop(false)
			return
		}
		s.button("soloist-guide-install", locales.SoloistInstall(), true).Disabled(func() bool { return w.busy }).OnClick(s.getSoloist)
	})
	failed := w.failed
	if failed == "" && st.Err != nil {
		failed = app.ErrorWords(st.Err)
	}
	if failed != "" {
		s.alertText(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
}

// soloistPairStep is the guide's pairing, as n shows it: its steps and the
// button that starts it, once there is a key and Soloist, ready; after
// soloistPairSlow with no Spotify app, what keeps one from finding MixMusic;
// and once it failed, while Spotify tracks play through Soloist, the way back
// to playing them from YouTube Music.
func (s *shell) soloistPairStep(ready bool, n soloistShown) {
	k := &s.lk
	// In a column of their own: the lines that come and go, the wait's and the
	// failure's, move nothing after them, and the focus stays on the button.
	ui.Column().Style(style.Gap(6)).Children(func() {
		s.soloistPairLines()
		if n.slow {
			ui.Text(locales.SoloistPairSlow()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	})
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.soloistGuidePair = s.soloistPairButton("soloist-guide-pair", ready)
		if n.failed != "" && !n.busy && n.mode == settings.SpotifyPlaybackSoloist {
			s.button("soloist-guide-back", locales.SoloistPairBack(), false).OnClick(func() { s.spotifyPlayback(settings.SpotifyPlaybackMatch) })
		}
	})
}

// soloistLosslessStep is the guide's last step: how to turn lossless on for
// Soloist in a Spotify app, what Soloist plays as it reports it, and which
// plans have lossless.
func (s *shell) soloistLosslessStep() {
	k := &s.lk
	ui.Text(locales.SoloistLosslessSteps()).Style(style.FontSize(k.smallSize()))
	// One node, whose words change: a screen reader is told each.
	ui.Text(func() string { return soloistHears(s.qualityPlaying()) }).Style(style.FontSize(k.smallSize()), style.FontWeight(600)).Role(ui.RoleStatus)
	ui.Text(locales.SoloistLosslessPlans()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
}

// soloistHears tells what Soloist plays, as it reports it, of q, the quality of
// what plays: a tier only Soloist tells of Spotify's audio.
func soloistHears(q app.AudioQuality) string {
	switch {
	case q.From != app.FromSpotify || q.Tier == "":
		return locales.SoloistHearsNothing()
	case q.Lossless():
		return locales.SoloistHearsLossless(q.Long())
	}
	return locales.SoloistHearsLossy(q.Long())
}
