package app

// A phone's sign-in to YouTube Music from a computer it controls, paired
// (#901): it asks that computer for its sign-in (remote.Session.SignIn),
// which its user allows there (remotesignin.go), and signs in with it as
// with any session (youtubeSignIn), as the Google account the computer
// uses.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteSignInFor bounds a sign-in from a computer, its user's answer
// there too; tests shorten it.
var remoteSignInFor = 3 * time.Minute

// YouTubeSignIn signs MixMusic in to YouTube Music with the sign-in of the
// computer id, which this one controls, paired, once its user allows it
// there.
func (rc *Remote) YouTubeSignIn(ctx context.Context, id string) (AccountsStatus, error) {
	a := rc.a
	ctx, cancel := context.WithTimeout(ctx, remoteSignInFor)
	defer cancel()
	si, err := rc.signInFrom(ctx, id, remote.ServiceYouTube)
	if err != nil {
		return AccountsStatus{}, err
	}
	var cookies []*http.Cookie
	for _, c := range si.Cookies {
		hc := &http.Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Secure: c.Secure, HttpOnly: c.HTTPOnly}
		if c.Expires > 0 {
			hc.Expires = time.Unix(c.Expires, 0)
		}
		cookies = append(cookies, hc)
	}
	status, err := a.youtubeSignIn(ctx, cookies)
	if err != nil {
		return AccountsStatus{}, err
	}
	// As the computer's account, when it uses another than the session's
	// first.
	if si.AuthUser > 0 && si.AuthUser != a.youtube.AuthUser() {
		if err := a.useYouTubeAccount("", si.AuthUser, ""); err == nil {
			status = a.accountsStatus(ctx)
			notify()
		}
	}
	return status, nil
}

// signInFrom asks the computer id, which this one controls, paired, for its
// sign-in to service, which its user allows or not there.
func (rc *Remote) signInFrom(ctx context.Context, id, service string) (remote.SignIn, error) {
	a := rc.a
	kept, ok := a.paired(id)
	if !ok {
		return remote.SignIn{}, wordedLater(remote.ErrNotPaired.Error(), func() string { return locales.RemoteProblemNotPaired(locales.RemoteThatComputer()) }, remote.ErrNotPaired)
	}
	name := kept.Name
	r := &a.remote
	r.mu.Lock()
	f, found := r.found[id]
	r.mu.Unlock()
	if !found {
		rc.Find()
		return remote.SignIn{}, wordedLater(name+" isn't on the network now", func() string { return remotePageAwayWords(name) }, nil)
	}
	key, err := remote.ParseFingerprint(kept.Key)
	if err != nil {
		return remote.SignIn{}, err
	}
	d, err := a.dialer(true)
	if err != nil {
		return remote.SignIn{}, err
	}
	dialing, stop := context.WithTimeout(ctx, 10*time.Second)
	s, err := d.Connect(dialing, f.found.Addr, key)
	stop()
	if err != nil {
		rc.Find()
		return remote.SignIn{}, remoteSignInError(name, service, err)
	}
	defer s.Close()
	si, err := s.SignInTo(ctx, service)
	if err != nil {
		return remote.SignIn{}, remoteSignInError(name, service, err)
	}
	return si, nil
}

// remoteSignInError says why signing in to service from the computer name
// failed.
func remoteSignInError(name, service string, err error) error {
	switch {
	case errors.Is(err, remote.ErrSignInDenied):
		return wordedLater(name+" didn't allow the sign-in", func() string { return locales.RemoteProblemSignInDenied(name) }, err)
	case errors.Is(err, remote.ErrNotSignedIn) && service == remote.ServiceSpotify:
		return wordedLater("MixMusic on "+name+" isn't signed in to Spotify with a web session", func() string { return locales.RemoteProblemSpotifyNotSignedIn(name) }, err)
	case errors.Is(err, remote.ErrNotSignedIn):
		return wordedLater("MixMusic on "+name+" isn't signed in to YouTube Music", func() string { return locales.RemoteProblemNotSignedIn(name) }, err)
	case errors.Is(err, remote.ErrSignInLate), errors.Is(err, context.DeadlineExceeded):
		return wordedLater("nobody allowed the sign-in on "+name+" in time", func() string { return locales.RemoteProblemSignInLate(name) }, err)
	case errors.Is(err, remote.ErrSignInBusy):
		return wordedLater(name+" asks its user about another sign-in", func() string { return locales.RemoteProblemSignInBusy(name) }, err)
	}
	return wordedLater(err.Error(), func() string { return remoteProblem(name, err) }, err)
}

// remotePageAwayWords says that a paired computer isn't on the network,
// naming this device on a phone or a tablet and this computer elsewhere.
func remotePageAwayWords(name string) string {
	if onPhone {
		return locales.RemotePageAwayDevice(name)
	}
	return locales.RemotePageAway(name)
}
