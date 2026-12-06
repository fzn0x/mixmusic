package main

// The YouTube Music (#901) and Spotify (#1041) sign-ins that a phone,
// paired with this computer, asks for, and the phone's way to ask for them
// (internal/app's remotesignin.go).

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/remote"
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
	SpotifySignIn(ctx context.Context, id string) (app.AccountsStatus, error)
}

// signInsOf is the app's remote control, as the sign-in from a computer
// takes it; tests stand in for it.
var signInsOf = func(s *shell) remoteSignIns { return s.a.Remote() }

// remoteSignInDialog asks the user whether the computer that asks for this
// one's YouTube Music or Spotify sign-in may have it: Allow hands it over,
// and Don't allow, Escape or closing refuses it.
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
	title, asks := locales.RemoteSignInTitle(ask.Name), locales.RemoteSignInAsks(ask.Name)
	if ask.Service == remote.ServiceSpotify {
		title, asks = locales.RemoteSignInSpotifyTitle(ask.Name), locales.RemoteSignInSpotifyAsks(ask.Name)
	}
	s.dialog(c, &v.signInOpen, dialogOptions{key: "remote-sign-in", title: title, width: 460, alert: true,
		message: asks}, func() {
		ui.Text(c, asks).FontSize(k.bodySize())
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
	s.computerSignIn(c, "youtube-computer", locales.AccountSettingsYouTubeComputerDesc(), busy, func(kind string, do func(context.Context) error) {
		s.youtubeCookies.problem, s.youtubePick = "", false
		s.youtubeSignIn(kind, do)
	}, signInsOf(s).YouTubeSignIn)
}

// spotifyComputerSignIn is a phone's way to sign in to Spotify: with the web
// session of MixMusic on a computer paired with it, which its user allows
// there (#1041). A phone's own sign-in window never got the session, as
// MyGo reads no web view's cookies on phones. busy is set while a sign-in
// waits.
func (s *shell) spotifyComputerSignIn(c *ui.Context, busy bool) {
	s.computerSignIn(c, "spotify-computer", locales.AccountSettingsSpotifyComputerDesc(), busy, func(kind string, do func(context.Context) error) {
		s.spotifyCookies.problem, s.spotifyWebProblem = "", ""
		s.spotifySignIn(kind, &s.spotifyWebProblem, do)
	}, signInsOf(s).SpotifySignIn)
}

// computerSignIn lists, under desc, the computers paired with this phone,
// with a button each that signs it in with that computer's sign-in, as
// start runs it, which signIn asks for: or how to pair one. prefix keys
// the buttons, and names the sign-in that waits.
func (s *shell) computerSignIn(c *ui.Context, prefix, desc string, busy bool, start func(kind string, do func(context.Context) error),
	signIn func(ctx context.Context, id string) (app.AccountsStatus, error)) {
	s.found(c, locales.AccountSettingsYouTubeComputerTitle(), desc, func() {
		s.hint(c, desc)
		paired := false
		for _, pc := range signInsOf(s).Paired() {
			if !pc.Controlled {
				continue
			}
			paired = true
			id, name := pc.ID, pc.Name
			kind := prefix + ":" + id
			label := locales.AccountSettingsYouTubeComputerButton(name)
			if s.signingIn == kind {
				label = locales.AccountSettingsYouTubeComputerWaiting(name)
			}
			if s.button(c, prefix+"-"+id, label, true).Disabled(busy).Clicked() {
				start(kind, func(ctx context.Context) error {
					_, err := signIn(ctx, id)
					return err
				})
			}
		}
		if !paired {
			s.hint(c, locales.AccountSettingsYouTubeComputerNone())
			if s.button(c, prefix+"-pair", locales.RemoteTitle(), false).Clicked() {
				s.navigate(remoteComputersPath)
			}
		}
	})
}
