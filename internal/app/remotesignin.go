package app

// YouTube Music's sign-in from a computer (#901), and Spotify's (#1041).
// Google may refuse a sign-in in a phone's web view, and MyGo reads no
// cookies on phones, so a phone, paired with MixMusic on a computer, asks
// it for its sign-in (remote.Session.SignInTo): the computer asks its user
// (remoteHost.SignIn, SignInAsk), and hands the cookies of its session
// over once allowed, encrypted, to the computer paired alone: YouTube
// Music's, or the sp_dc of its Spotify web session. The phone signs in
// with them as with any session (youtubeSignIn, spotifySignInSPDC), as
// the account the computer uses, and keeps them as it keeps its own.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// RemoteSignInAsk is a computer that asks this one for its sign-in to
// Service (remote.ServiceYouTube, remote.ServiceSpotify): its name, as
// paired, and the account this one is signed in as, "" when it can't
// tell.
type RemoteSignInAsk struct {
	Name, Account, Service string
}

// remoteSignInAsk is the ask the window shows, until answer has the user's.
type remoteSignInAsk struct {
	RemoteSignInAsk
	answer chan bool
}

// SignInAsk returns the computer that asks this one for its YouTube Music
// sign-in, and whether one asks.
func (rc *Remote) SignInAsk() (RemoteSignInAsk, bool) {
	r := &rc.a.remote
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.signInAsk == nil {
		return RemoteSignInAsk{}, false
	}
	return r.signInAsk.RemoteSignInAsk, true
}

// AnswerSignIn answers the computer that asks for this one's YouTube
// Music sign-in: allow hands it over.
func (rc *Remote) AnswerSignIn(allow bool) {
	r := &rc.a.remote
	r.mu.Lock()
	ask := r.signInAsk
	r.mu.Unlock()
	if ask == nil {
		return
	}
	select {
	case ask.answer <- allow:
	default:
	}
}

// SignIn asks this computer's user whether the computer of fp may have its
// sign-in to service, while ctx lasts, and hands it over once allowed: the
// cookies of the YouTube Music session, and the Google account of it that
// MixMusic uses, or those of the Spotify web session, sp_dc. A Spotify
// sign-in by a Client ID has no cookies to hand over: ErrNotSignedIn, as
// signed out. One computer asks at a time.
func (h remoteHost) SignIn(ctx context.Context, fp remote.Fingerprint, service string) (remote.SignIn, error) {
	a := h.a
	ask := &remoteSignInAsk{RemoteSignInAsk{Name: a.pairedName(fp), Service: service}, make(chan bool, 1)}
	switch service {
	case remote.ServiceYouTube:
		if !a.youtube.SignedIn() {
			return remote.SignIn{}, remote.ErrNotSignedIn
		}
		a.mu.Lock()
		if me := a.youtubeMe; me != nil {
			ask.Account = me.Name
		}
		a.mu.Unlock()
	case remote.ServiceSpotify:
		if _, _, _, ok := a.spotify.WebSession(); !ok {
			return remote.SignIn{}, remote.ErrNotSignedIn
		}
		a.mu.Lock()
		if me := a.spotifyMe; me != nil {
			ask.Account = me.Name
		}
		a.mu.Unlock()
	default:
		return remote.SignIn{}, remote.ErrNotSignedIn
	}
	r := &a.remote
	r.mu.Lock()
	if r.signInAsk != nil {
		r.mu.Unlock()
		return remote.SignIn{}, remote.ErrSignInBusy
	}
	r.signInAsk = ask
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.signInAsk == ask {
			r.signInAsk = nil
		}
		r.mu.Unlock()
		a.notifyRemote("")
	}()
	a.notifyRemote("")
	select {
	case allow := <-ask.answer:
		if !allow {
			return remote.SignIn{}, remote.ErrSignInDenied
		}
	case <-ctx.Done():
		return remote.SignIn{}, ctx.Err()
	}
	if service == remote.ServiceSpotify {
		return a.spotifySignInOf()
	}
	cookies := a.youtube.Cookies()
	if len(cookies) == 0 {
		// Signed out while its user was asked.
		return remote.SignIn{}, remote.ErrNotSignedIn
	}
	si := remote.SignIn{AuthUser: a.youtube.AuthUser()}
	for _, c := range cookies {
		rc := remote.Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Secure: c.Secure, HTTPOnly: c.HttpOnly}
		if !c.Expires.IsZero() {
			rc.Expires = c.Expires.Unix()
		}
		si.Cookies = append(si.Cookies, rc)
	}
	return si, nil
}

// spotifySignInOf is the sign-in this computer hands over to Spotify: the
// cookies of its web session, as open.spotify.com sets them.
func (a *App) spotifySignInOf() (remote.SignIn, error) {
	spDC, spKey, spT, ok := a.spotify.WebSession()
	if !ok {
		// Signed out while its user was asked.
		return remote.SignIn{}, remote.ErrNotSignedIn
	}
	var si remote.SignIn
	for _, c := range []struct{ name, value string }{{"sp_dc", spDC}, {"sp_key", spKey}, {"sp_t", spT}} {
		if c.value != "" {
			si.Cookies = append(si.Cookies, remote.Cookie{Name: c.name, Value: c.value, Domain: ".spotify.com", Path: "/", Secure: true, HTTPOnly: true})
		}
	}
	return si, nil
}
