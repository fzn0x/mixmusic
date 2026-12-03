package app

// YouTube Music's sign-in from a computer (#901). Google may refuse a
// sign-in in a phone's web view, and MyGo reads no cookies on phones, so a
// phone, paired with MixMusic on a computer, asks it for its sign-in
// (remote.Session.SignIn): the computer asks its user (remoteHost.SignIn,
// SignInAsk), and hands the cookies of its YouTube Music session over
// once allowed, encrypted, to the computer paired alone. The phone signs
// in with them as with any session (youtubeSignIn), as the Google account
// the computer uses, and keeps them as it keeps its own.

import (
	"context"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// RemoteSignInAsk is a computer that asks this one for its YouTube Music
// sign-in: its name, as paired, and the account this one is signed in as,
// "" when it can't tell.
type RemoteSignInAsk struct {
	Name, Account string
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
// YouTube Music sign-in, while ctx lasts, and hands it over once allowed:
// the cookies of the session, and the Google account of it that MixMusic
// uses. One computer asks at a time.
func (h remoteHost) SignIn(ctx context.Context, fp remote.Fingerprint) (remote.SignIn, error) {
	a := h.a
	if !a.youtube.SignedIn() {
		return remote.SignIn{}, remote.ErrNotSignedIn
	}
	ask := &remoteSignInAsk{RemoteSignInAsk{Name: a.pairedName(fp)}, make(chan bool, 1)}
	a.mu.Lock()
	if me := a.youtubeMe; me != nil {
		ask.Account = me.Name
	}
	a.mu.Unlock()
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
