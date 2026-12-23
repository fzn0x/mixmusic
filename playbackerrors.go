package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// The details of the tracks that couldn't play (#351): the toast that
// tells of one has Details, which shows them in a dialog, with Copy, and
// Settings › About lists the last few, until MixMusic closes. The text of
// the details is failurereport.go's.

// failureView is the dialog of a failure's details: whether it shows, and
// the failure's ID, as the player keeps it.
type failureView struct {
	open bool
	id   int
}

// failureToastTime is how long the toast of a failure shows, for its
// Details to be reached: as long as MyGo shows a toast with an action.
const failureToastTime = 8 * time.Second

// failureToast tells of a track that couldn't play, as the player's
// notice n does, with Details, which Tab reaches. When the playback
// settings change why, as for a track YouTube plays only to signed-in
// viewers whose words tell what to change (#577), it offers Settings ›
// Playback in its place: a toast has one action, and the details stay in
// Settings › About. Of one that failed at the proxy MixMusic connects
// through, it offers the proxy's settings (#660). Of a track the user's account may play once, as one
// YouTube asks to sign in to play while Play audio as your account is
// off (#644), it offers Play as your account, which plays it so.
func (s *shell) failureToast(n player.Notice) { c := ui.Current(); c.AddToast(s.failureToastOf(n)) }

// failureToastOf is the toast of the failure the notice n tells of.
func (s *shell) failureToastOf(n player.Notice) ui.Toast {
	id := n.Failure
	t := ui.Toast{ID: n.Message, Title: n.Message, Type: "error", Timeout: failureToastTime,
		Action: "details", OnAction: func() { s.showFailure(id) }}
	switch {
	case n.Proxy:
		t.Action, t.OnAction = locales.ShellToastProxySettings(), s.openProxySettings
	case n.AsAccount:
		t.Action, t.OnAction = locales.ShellToastAsAccount(), func() { s.playAsAccount(id) }
	case n.Settings:
		t.Action, t.OnAction = locales.ShellToastSettings(), func() { s.navigate("/settings/playback") }
	}
	return t
}

// showFailure shows the details of the failure id.
func (s *shell) showFailure(id int) { s.failure = failureView{open: true, id: id} }

// failureDialog shows the details of the failure the window shows, over
// it, with Copy, which has the focus as it opens.
func (s *shell) failureDialog() {
	if !s.failure.open {
		return
	}
	f, ok := s.p.FailureOf(s.failure.id)
	if !ok {
		s.failure.open = false
		return
	}
	s.dialog(&s.failure.open, dialogOptions{key: "failure", title: locales.FailureTitle(), width: 560}, func() {
		s.failureDetails(f).AutoFocus()
	}, func() {
		// TODO(mygo 1.0): this handler changes s.failure.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("failure-close", locales.FailureClose(), false).OnClick(func() {
			s.failure.open = false
		})
	})
}

// failureDetails shows the details of a track that couldn't play: the
// track, where it comes from and when it failed, what was tried, in turn,
// and why each try failed, and Copy, which puts them on the clipboard as
// text for an issue, and which it returns. It shows them wherever it's
// built, as in the dialog of the toast's Details.
func (s *shell) failureDetails(f player.Failure) ui.Element {
	c := ui.Current()
	k := &s.lk
	pr := s.privacy()
	var copied ui.Element
	ui.Column().Key("failure-view-"+strconv.Itoa(f.ID)).Style(style.Gap(16), style.MaxWidth(720)).Children(func() {
		ui.Column().Style(style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pr.clean(failureTrackSaid(f.Track))).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Selectable()
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.FailureFromWhen(sentenceStart(failureFromSaid(f.Track, pr)), failureWhen(f.At, c.Now()))).
				Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
			if r := f.Recording; r.ID != "" {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(failurePlayedAsSaid(r, pr)).
					Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Selectable()
			}
		})
		ui.Column().Style(style.Gap(6)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.FailureTried()).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())))
			for i, st := range f.Steps {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailureStepNumbered(i+1, failureStepSaid(st, pr))).Style(style.FontSize(k.smallSize())).Selectable()
			}
			if f.Stopped {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailureStopped()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if isBotFailure(f) {
			ui.Column().Style(style.Gap(6)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.FailureBotTryTitle()).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())))
				for _, tip := range botTips(f) {
					ui.Row().Style(style.Gap(6), style.Align(style.Start)).Children(func() {
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("•").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(tip).Style(style.FontSize(k.smallSize()), style.Grow(1), style.MinWidth(0)).Selectable()
					})
				}
			})
		}
		copied = s.button("failure-copy-"+strconv.Itoa(f.ID), locales.OverlayCopy(), false).Label(locales.FailureCopyLabel())
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		copied.OnClick(func() {
			copyText(failureReport(f, s.svc.System.Info(), pr))
			s.notes = append(s.notes, notice(locales.FailureCopied()))
		})
	})
	return copied
}

// isBotFailure reports whether f ended on a YouTube bot check, ignoring
// trailing skipped or failed account steps from asking as the account (#1415).
func isBotFailure(f player.Failure) bool {
	for i := len(f.Steps) - 1; i >= 0; i-- {
		st := f.Steps[i]
		if strings.Contains(strings.ToLower(st.Why), "not a bot") {
			return true
		}
		if strings.HasPrefix(st.Why, "not asked: ") || st.What == "as your account" || st.What == "as your account, tried again" {
			continue
		}
		return false
	}
	return false
}

// botTips lists what to try after a YouTube bot check (#1415). Phones,
// tablets and TVs have no yt-dlp or Play audio as your account. When an
// account step shows the user is already signed in or already has the
// switch on, those redundant tips are omitted.
func botTips(f player.Failure) []string {
	if onPhone {
		return []string{locales.FailureBotNetwork()}
	}
	showSignIn, showAsAccount := true, true
	for _, st := range f.Steps {
		if st.What != "as your account" && st.What != "as your account, tried again" {
			continue
		}
		showSignIn = strings.Contains(st.Why, "isn't signed in") || strings.Contains(st.Why, "ended the session")
		showAsAccount = st.Why == "not asked: Play audio as your account is off"
	}
	var tips []string
	if showSignIn {
		tips = append(tips, locales.FailureBotSignIn())
	}
	if showAsAccount {
		tips = append(tips, locales.FailureBotAsAccount())
	}
	return append(tips, locales.FailureBotUpdateYTDLP(), locales.FailureBotNetwork())
}

// privacy is what the details of failures leave out: the names of the
// accounts the user signed in to, and their home folder.
func (s *shell) privacy() privacy {
	home, _ := os.UserHomeDir()
	return privacyOf(s.accounts(), home)
}

func init() { addSettings("about", 25, (*shell).playbackErrorSettings) }

// playbackErrorSettings list the tracks that couldn't play since MixMusic
// started, the latest first, each with its details: Settings › About ›
// Recent playback errors.
func (s *shell) playbackErrorSettings() {
	c := ui.Current()
	failures := s.p.Failures()
	s.group(locales.PlaybackErrorsGroup(), func() {
		if len(failures) == 0 {
			s.hint(locales.PlaybackErrorsNone())
			return
		}
		pr := s.privacy()
		for _, f := range failures {
			title := pr.clean(failureTrackSaid(f.Track))
			line := failureWhen(f.At, c.Now())
			if n := len(f.Steps); n > 0 {
				line += " · " + pr.clean(failureWhy(f.Steps[n-1]))
			}
			s.row(title, line, func() {
				s.button("failure-details-"+strconv.Itoa(f.ID), locales.PlaybackErrorsDetails(), false).Label(locales.PlaybackErrorsDetailsOf(title)).OnClick(func() {
					s.showFailure(f.ID)
				})
			}, "playback errors failed couldn't play details copy report")
		}
	})
}
