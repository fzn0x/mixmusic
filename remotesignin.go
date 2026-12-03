package main

// The YouTube Music sign-in that a phone, paired with this computer, asks
// for, and the phone's way to ask for it (#901, internal/app's
// remotesignin.go).

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteSignIns is what the sign-in from a computer takes of remote
// control: the ask of a computer and its answer, the computers paired, and
// the sign-in from one.
type remoteSignIns interface {
	SignInAsk() (app.RemoteSignInAsk, bool)
	AnswerSignIn(allow bool)
	Paired() []app.PairedComputer
	YouTubeSignIn(ctx context.Context, id string) (app.AccountsStatus, error)
}

// signInsOf is the app's remote control, as the sign-in from a computer
// takes it; tests stand in for it.
var signInsOf = func(s *shell) remoteSignIns { return s.a.Remote() }

// remoteSignInDialog asks the user whether the computer that asks for this
// one's YouTube Music sign-in may have it: Allow hands it over, and Don't
// allow, Escape or closing refuses it.
func (s *shell) remoteSignInDialog(c *ui.Context) {
	v := &s.remote
	rc := signInsOf(s)
	ask, ok := rc.SignInAsk()
	if !ok {
		v.signInOpen = false
		return
	}
	if !v.signInOpen {
		v.signInOpen = true
	}
	k := &s.lk
	answered := false
	s.dialog(c, &v.signInOpen, dialogOptions{key: "remote-sign-in", title: locales.RemoteSignInTitle(ask.Name), width: 460, alert: true,
		message: locales.RemoteSignInAsks(ask.Name)}, func() {
		ui.Text(c, locales.RemoteSignInAsks(ask.Name)).FontSize(k.bodySize())
		if ask.Account != "" {
			ui.Text(c, locales.AccountSettingsSignedInAs(ask.Account)).FontSize(k.smallSize()).TextColor(k.muted)
		}
	}, func() {
		if s.dialogButton(c, "remote-sign-in-deny", locales.RemoteSignInDeny(), false).AutoFocus().Clicked() {
			v.signInOpen = false
		}
		if s.dialogButton(c, "remote-sign-in-allow", locales.RemoteSignInAllow(), true).Clicked() {
			answered = true
			v.signInOpen = false
			rc.AnswerSignIn(true)
		}
	})
	if !v.signInOpen && !answered {
		// Don't allow, or Escape.
		rc.AnswerSignIn(false)
	}
}

// youtubeComputerSignIn is a phone's way to sign in to YouTube Music: with
// the sign-in of MixMusic on a computer paired with it, which its user
// allows there. busy is set while a sign-in waits.
func (s *shell) youtubeComputerSignIn(c *ui.Context, busy bool) {
	s.found(c, locales.AccountSettingsYouTubeComputerTitle(), locales.AccountSettingsYouTubeComputerDesc(), func() {
		s.hint(c, locales.AccountSettingsYouTubeComputerDesc())
		rc := signInsOf(s)
		paired := false
		for _, pc := range rc.Paired() {
			if !pc.Controlled {
				continue
			}
			paired = true
			id, name := pc.ID, pc.Name
			kind := "youtube-computer:" + id
			label := locales.AccountSettingsYouTubeComputerButton(name)
			if s.signingIn == kind {
				label = locales.AccountSettingsYouTubeComputerWaiting(name)
			}
			if s.button(c, "youtube-computer-"+id, label, true).Disabled(busy).Clicked() {
				s.youtubeCookies.problem, s.youtubePick = "", false
				s.youtubeSignIn(kind, func(ctx context.Context) error {
					_, err := rc.YouTubeSignIn(ctx, id)
					return err
				})
			}
		}
		if !paired {
			s.hint(c, locales.AccountSettingsYouTubeComputerNone())
			if s.button(c, "youtube-computer-pair", locales.RemoteTitle(), false).Clicked() {
				s.navigate(remoteComputersPath)
			}
		}
	})
}
