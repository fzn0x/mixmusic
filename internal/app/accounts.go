package app

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// loginTimeout is how long signing in waits for the user in the browser.
const loginTimeout = 5 * time.Minute

// tokenSecret is the key of the Spotify token in the system's credential
// store.
const tokenSecret = "spotify-token"

// tokenStore keeps the Spotify token in the system's credential store:
// sealed for the Windows user where the Credential Manager isn't
// available, or in a file readable by the user alone where there is no
// store (secretStore).
type tokenStore = jsonSecret[spotify.Token]

// SpotifyAccount is the state of the Spotify account.
type SpotifyAccount struct {
	// Configured is set once the user entered a Client ID.
	Configured bool             `json:"configured"`
	SignedIn   bool             `json:"signedIn"`
	Profile    *spotify.Profile `json:"profile"`
	// RedirectURI is what the user registers in the developer dashboard.
	RedirectURI string `json:"redirectUri"`
	// Error tells why the profile could not be read, if it could not, and
	// Fault is that error, which the windows say in their language.
	Error string `json:"error,omitempty"`
	Fault error  `json:"-"`
	// Streaming is set when the sign-in lets Spotify play in MixMusic;
	// sign-ins of MixMusic 0.4.0 and before do not.
	Streaming bool `json:"streaming"`
	// WebSession is set when signed in via a Spotify web session (sp_dc).
	WebSession bool `json:"webSession,omitempty"`
}

// AccountsStatus is the state of the user's accounts.
type AccountsStatus struct {
	Spotify SpotifyAccount `json:"spotify"`
	YouTube YouTubeAccount `json:"youtube"`
	Lastfm  LastfmAccount  `json:"lastfm"`
	// ListenBrainz is the connection to ListenBrainz, or to the user's own
	// server of its API.
	ListenBrainz ListenBrainzAccount `json:"listenbrainz"`
	// Librefm is the connection to Libre.fm, or to another GNU FM server.
	Librefm LibrefmAccount `json:"librefm"`
	// Server is the sign-in to the user's own music server.
	Server ServerAccount `json:"server"`
}

// Accounts signs the user in and out of their music services.
type Accounts struct{ a *App }

// profileRetry is how long a profile that could not be read waits before
// it is read again. Every window asks for the accounts' state again once a
// reading tells it, so a profile read again at once would be read again
// and again, as when Spotify refuses the sign-in, and the windows told
// again and again (#50).
const profileRetry = time.Minute

// profileErrors is why the profiles read in the background could not be
// read, and when they were.
type profileErrors struct {
	spotify, youtube error
	at               time.Time
}

// waits reports whether a profile that could not be read, for err, waits
// before it is read again.
func (e profileErrors) waits(err error) bool {
	return err != nil && time.Since(e.at) < profileRetry
}

// Status returns the state of the user's accounts at once, without asking
// the services: whether the user is signed in, and the profiles read
// before. The main window waits for it before it shows anything, so the
// profiles not read yet are read in the background, and AccountsChanged
// brings them to every window. A profile that could not be read comes with
// why, and is read again after profileRetry.
func (s *Accounts) Status(ctx context.Context) AccountsStatus {
	return s.a.knownAccountsStatus()
}

// knownAccountsStatus is the state of the accounts as MixMusic knows it,
// without asking the services; it has the profiles it lacks read in the
// background.
func (a *App) knownAccountsStatus() AccountsStatus {
	a.mu.Lock()
	spotifyMe, youtubeMe, errs := a.spotifyMe, a.youtubeMe, a.profileErrs
	a.mu.Unlock()
	status := AccountsStatus{
		Spotify: a.spotifyAccount(),
		YouTube: YouTubeAccount{SignedIn: a.youtube.SignedIn(), Account: youtubeMe},
		Lastfm:  a.lastfmAccount(),
	}
	status.Spotify.Profile = spotifyMe
	if status.YouTube.SignedIn {
		status.YouTube.Premium, status.YouTube.AuthUser = a.youtube.Premium(), a.youtube.AuthUser()
		status.YouTube.Sessions = a.youtubeSessionList()
	}
	status.ListenBrainz = a.listenbrainzAccount()
	status.Librefm = a.librefmAccount()
	status.Server = a.serverAccount()
	read := false
	if status.Spotify.SignedIn && spotifyMe == nil {
		status.Spotify.Error, status.Spotify.Fault = errorString(errs.spotify), errs.spotify
		read = !errs.waits(errs.spotify)
	}
	if status.YouTube.SignedIn && youtubeMe == nil {
		status.YouTube.Error, status.YouTube.Fault = errorString(errs.youtube), errs.youtube
		read = read || !errs.waits(errs.youtube)
	}
	if read {
		a.readProfiles()
	}
	return status
}

// readProfiles reads the profiles of the accounts in the background, one
// reading at a time, and tells every window the accounts' state once read.
func (a *App) readProfiles() {
	if !a.readingProfiles.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.readingProfiles.Store(false)
		// Reading the status reads the profiles, and keeps them; it says
		// why of those it could not read.
		status := a.accountsStatus(context.Background())
		a.mu.Lock()
		a.profileErrs = profileErrors{spotify: status.Spotify.Fault, youtube: status.YouTube.Fault, at: time.Now()}
		a.mu.Unlock()
		notify()
	}()
}

// spotifyAccount is the state of the Spotify account, without its profile.
func (a *App) spotifyAccount() SpotifyAccount {
	return SpotifyAccount{
		Configured:  a.auth.ClientID() != "",
		SignedIn:    a.spotify.SignedIn(),
		RedirectURI: spotify.RedirectURI,
		Streaming:   a.spotify.Granted("streaming"),
		WebSession:  a.spotify.IsWebSession(),
	}
}

// accountsStatus is the state of the accounts with their profiles, which it
// asks the services for when it has not read them yet.
func (a *App) accountsStatus(ctx context.Context) AccountsStatus {
	sp := a.spotifyAccount()
	if sp.SignedIn {
		me, err := a.spotifyProfile(ctx)
		if err != nil {
			sp.Error, sp.Fault = err.Error(), err
		} else {
			sp.Profile = &me
		}
	}
	return AccountsStatus{Spotify: sp, YouTube: a.youtubeAccount(ctx), Lastfm: a.lastfmAccount(), ListenBrainz: a.listenbrainzAccount(),
		Librefm: a.librefmAccount(), Server: a.serverAccount()}
}

// spotifyProfile returns the signed-in Spotify user, asking Spotify once.
func (a *App) spotifyProfile(ctx context.Context) (spotify.Profile, error) {
	a.mu.Lock()
	me := a.spotifyMe
	a.mu.Unlock()
	if me != nil {
		return *me, nil
	}
	p, err := a.spotify.Me(ctx)
	if err != nil {
		if errors.Is(err, spotify.ErrSignInExpired) {
			a.signOutSpotify()
		}
		return spotify.Profile{}, err
	}
	a.mu.Lock()
	a.spotifyMe = &p
	a.mu.Unlock()
	return p, nil
}

// spotifyUserID returns the ID of the signed-in Spotify user, or "".
func (a *App) spotifyUserID(ctx context.Context) string {
	if !a.spotify.SignedIn() {
		return ""
	}
	me, err := a.spotifyProfile(ctx)
	if err != nil {
		return ""
	}
	return me.ID
}

// SpotifyLogin signs the user in to Spotify in their browser, or on a
// phone in a window of MixMusic's own (spotifyphone.go), with the Client ID
// of Settings › Accounts.
func (s *Accounts) SpotifyLogin(ctx context.Context) (AccountsStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	in := &spotifySignIn{cancel: cancel}
	defer in.close()
	t, err := s.a.auth.Login(ctx, in.open)
	if err != nil {
		if in.closedEarly.Load() {
			return AccountsStatus{}, worded("the Spotify sign-in page closed before signing in",
				locales.AccountSettingsSpotifyWindowClosedDevice(), nil)
		}
		return AccountsStatus{}, err
	}
	s.a.spotify.SetToken(t)
	s.a.mu.Lock()
	s.a.spotifyMe, s.a.profileErrs.spotify = nil, nil
	s.a.mu.Unlock()
	// MixMusic's own device connects again, with the new sign-in.
	s.a.here.close()
	if err := s.a.tokens.Save(t); err != nil {
		return AccountsStatus{}, err
	}
	// A phone's window of Spotify's sign-in leaves Spotify's session in its
	// web view's cookies, which MixMusic, signed in, has no use for.
	forgetPhoneSpotifyWindow()
	if w := mygo.CallerWindow(ctx); w != nil {
		w.Show() // back from the browser
	}
	return s.a.spotifySignedIn(ctx)
}

// spotifySignedIn reads the profile of a new Spotify sign-in, and returns
// the accounts' state. Spotify gives a token, then may refuse what it is
// for, as it does every app whose owner has no Premium: the sign-in then
// stays, for the accounts to say why and offer to sign out, and signing in
// fails with the refusal, rather than telling the user they signed in.
func (a *App) spotifySignedIn(ctx context.Context) (AccountsStatus, error) {
	a.followSpotifySession()
	status := a.accountsStatus(ctx)
	var err error
	if status.Spotify.Error != "" {
		err = status.Spotify.Fault
		// The accounts say so at once, rather than read the profile again.
		a.mu.Lock()
		a.profileErrs.spotify, a.profileErrs.at = status.Spotify.Fault, time.Now()
		a.mu.Unlock()
	}
	notify()
	return status, err
}

// SpotifyLogout signs the user out of Spotify.
func (s *Accounts) SpotifyLogout() error {
	return s.a.signOutSpotify()
}

func (a *App) signOutSpotify() error {
	wasWeb := a.spotify.IsWebSession()
	a.spotify.SetToken(spotify.Token{})
	a.here.close()
	a.mu.Lock()
	a.spotifyMe, a.profileErrs.spotify = nil, nil
	a.mu.Unlock()
	err := a.tokens.Clear()
	a.forgetWebSessionTold()
	a.followSpotifySession()
	// A phone's window of a Client ID's sign-in leaves Spotify's session in
	// its web views' cookies too, as one signed in before 0.5.15 does: the
	// next sign-in in the window would take it, not ask (#1251).
	if wasWeb || onPhone {
		clearSpotifyWindowCookies()
	}
	notify()
	return err
}

// errorString is err's text, or "" for no error.
func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
