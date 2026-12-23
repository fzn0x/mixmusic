package main

// The YouTube Music (#901) and Spotify (#1041) sign-ins that a phone,
// paired with this computer, asks for, and the phone's way to ask for them
// (internal/app's remotesignin.go).

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/style"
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
// and Don't allow, Escape or closing refuses it. It follows remoteVer.
func (s *shell) remoteSignInDialog() {
	rc := signInsOf(s)
	open := ui.NewSignal(false)
	// Which ask shows, "" for none.
	which := ui.NewMemo(func() string {
		s.remoteVer().Get()
		ask, ok := rc.SignInAsk()
		if !ok {
			return ""
		}
		return fmt.Sprint(ask.Name, "\x00", ask.Service, "\x00", ask.Account)
	})
	shown, answered := "", false
	ui.Watch(which.Get, func(v, _ string) {
		shown, answered = v, false
		open.Set(v != "")
	})
	ui.Watch(open.Get, func(on, was bool) {
		// Don't allow, or Escape.
		if !on && was && shown != "" && !answered {
			rc.AnswerSignIn(false)
		}
	})
	ui.DynamicOn(which.Get, func(v string) {
		ask, ok := rc.SignInAsk()
		if v == "" || !ok {
			return
		}
		k := &s.lk
		title, asks := locales.RemoteSignInTitle(ask.Name), locales.RemoteSignInAsks(ask.Name)
		if ask.Service == remote.ServiceSpotify {
			title, asks = locales.RemoteSignInSpotifyTitle(ask.Name), locales.RemoteSignInSpotifyAsks(ask.Name)
		}
		s.dialog(open, dialogOptions{key: "remote-sign-in", title: title, width: 460, alert: true,
			message: asks}, func() {
			ui.Text(asks).Style(style.FontSize(k.bodySize()))
			if ask.Account != "" {
				ui.Text(locales.AccountSettingsSignedInAs(ask.Account)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			}
		}, func() {
			s.dialogButton("remote-sign-in-deny", locales.RemoteSignInDeny(), false).AutoFocus().OnClick(func() {
				s.closeDialog(open)
			})
			s.dialogButton("remote-sign-in-allow", locales.RemoteSignInAllow(), true).OnClick(func() {
				answered = true
				rc.AnswerSignIn(true)
				s.closeDialog(open)
			})
		})
	})
}

// youtubeComputerSignIn is a phone's way to sign in to YouTube Music: with
// the sign-in of MixMusic on a computer paired with it, which its user
// allows there. busy is set while a sign-in waits.
func (s *shell) youtubeComputerSignIn(busy bool) {
	s.computerSignIn("youtube-computer", locales.AccountSettingsYouTubeComputerDesc(), busy, func(kind string, do func(context.Context) error) {
		s.youtubeCookies.problem, s.youtubePick = "", false
		s.youtubeSignIn(kind, do)
	}, signInsOf(s).YouTubeSignIn)
}

// spotifyComputerSignIn is a phone's way to sign in to Spotify: with the web
// session of MixMusic on a computer paired with it, which its user allows
// there (#1041), under the phone's own sign-in window (#1251). busy is set
// while a sign-in waits.
func (s *shell) spotifyComputerSignIn(busy bool) {
	s.computerSignIn("spotify-computer", locales.AccountSettingsSpotifyComputerDesc(), busy, func(kind string, do func(context.Context) error) {
		s.spotifyCookies.problem, s.spotifyWebProblem = "", ""
		s.spotifySignIn(kind, &s.spotifyWebProblem, do)
	}, signInsOf(s).SpotifySignIn)
}

// computerSignIn lists, under desc, the computers paired with this phone,
// with a button each that signs it in with that computer's sign-in, as
// start runs it, which signIn asks for: or how to pair one. prefix keys
// the buttons, and names the sign-in that waits.
func (s *shell) computerSignIn(prefix, desc string, busy bool, start func(kind string, do func(context.Context) error),
	signIn func(ctx context.Context, id string) (app.AccountsStatus, error)) {
	s.found(locales.AccountSettingsYouTubeComputerTitle(), desc, func() {
		s.hint(desc)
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
			s.button(prefix+"-"+id, label, true).Disabled(busy).OnClick(func() {
				start(kind, func(ctx context.Context) error {
					_, err := signIn(ctx, id)
					return err
				})
			})
		}
		if !paired {
			s.hint(locales.AccountSettingsYouTubeComputerNone())
			s.button(prefix+"-pair", locales.RemoteTitle(), false).OnClick(func() {
				s.navigate(remoteComputersPath)
			})
		}
	})
}
