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

// soloistGuideButton is the button, of key, that opens the guide.
func (s *shell) soloistGuideButton(key string) {
	s.button(key, locales.SoloistGuideOpen(), false).OnClick(s.openSoloistGuide)
}

// soloistGuide shows the guide over the window while soloistGuideOpen is set.
func (s *shell) soloistGuide() {
	open := s.soloistGuideOpen()
	k := &s.lk
	s.dialog(open, dialogOptions{key: "soloist-guide", title: locales.SoloistGuideTitle(), width: 560}, func() {
		ui.Text(locales.SoloistGuideIntro()).Style(style.FontSize(k.bodySize()))
		// Made again as the app tells of Soloist, and as the way Spotify
		// tracks play changes, for the pairing's way back.
		type shown struct {
			ver  int
			mode settings.SpotifyPlayback
		}
		ui.DynamicOn(func() shown { return shown{s.viewVer.Get(), s.prefs.Get().SpotifyPlayback} }, func(n shown) {
			st := soloistStatus(s)
			if !st.Supported {
				ui.Text(locales.SoloistNoBuild()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				return
			}
			got := st.Installed && !st.Expired
			ui.Column().Style(style.Gap(18)).Children(func() {
				s.soloistStep(1, locales.SoloistGuideKey(), st.Key, func() { s.soloistKeyForm(st, "soloist-guide-key") })
				s.soloistStep(2, locales.SoloistGuideDownload(), got, func() { s.soloistGetStep(st) })
				s.soloistStep(3, locales.SoloistGuidePair(), st.SignedIn && !s.soloistPair.busy, func() { s.soloistPairStep(st.Key && got, n.mode) })
				s.soloistStep(4, locales.SoloistGuideLossless(), false, s.soloistLosslessStep)
			})
		})
	}, func() {
		s.dialogButton("soloist-guide-close", locales.TrackInfoClose(), true).OnClick(func() { s.closeDialog(open) })
	})
}

// soloistStep is step n of the guide, named name: done, or what it takes.
func (s *shell) soloistStep(n int, name string, done bool, body func()) {
	k := &s.lk
	ui.Column().Style(style.Gap(6)).Children(func() {
		heading(ui.Text(locales.SoloistGuideStep(n, name)).Style(style.FontSize(k.bodySize()), style.FontWeight(600)), headSection)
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
	if w.gets {
		ui.Text(locales.DownloadsMarkProgress(w.percent)).Style(style.FontSize(k.smallSize())).Role(ui.RoleStatus)
	} else {
		ui.Row().Children(func() {
			s.button("soloist-guide-install", locales.SoloistInstall(), true).Disabled(func() bool { return w.busy }).OnClick(s.getSoloist)
		})
	}
	failed := w.failed
	if failed == "" && st.Err != nil {
		failed = app.ErrorWords(st.Err)
	}
	if failed != "" {
		s.alertText(failed).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger))
	}
}

// soloistPairStep is the guide's pairing: its steps and the button that starts
// it, once there is a key and Soloist, ready; after soloistPairSlow with no
// Spotify app, what keeps one from finding MixMusic; and once it failed, while
// Spotify tracks play through Soloist, mode, the way back to playing them from
// YouTube Music.
func (s *shell) soloistPairStep(ready bool, mode settings.SpotifyPlayback) {
	k, p := &s.lk, &s.soloistPair
	s.soloistPairLines()
	if p.busy && time.Since(p.at) >= soloistPairSlow {
		ui.Text(locales.SoloistPairSlow()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
		s.soloistPairButton("soloist-guide-pair", ready)
		if p.failed != "" && !p.busy && mode == settings.SpotifyPlaybackSoloist {
			s.button("soloist-guide-back", locales.SoloistPairBack(), false).OnClick(func() {
				// Of the settings as they are, not of the settings page's draft:
				// the guide opens over any page.
				if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyPlayback = settings.SpotifyPlaybackMatch }); err != nil {
					s.tell(noticeOf(err))
					return
				}
				// The settings as the pages show them, at once.
				s.refresh()
				s.touch()
			})
		}
	})
}

// soloistLosslessStep is the guide's last step: how to turn lossless on for
// Soloist in a Spotify app, what Soloist plays as it reports it, and which
// plans have lossless.
func (s *shell) soloistLosslessStep() {
	k := &s.lk
	ui.Text(locales.SoloistLosslessSteps()).Style(style.FontSize(k.smallSize()))
	ui.DynamicOn(func() string { return soloistHears(s.qualityPlaying()) }, func(line string) {
		ui.Text(line).Style(style.FontSize(k.smallSize()), style.FontWeight(600)).Role(ui.RoleStatus)
	})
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
