package app

// Signing in to Spotify on a phone (#899): the system's browser would take
// the user out of MixMusic, which the phone may suspend meanwhile, and its
// way back, Spotify's redirect to MixMusic's loopback address, would land
// in the browser. So a phone opens Spotify's sign-in page in a window of
// MixMusic's own, which catches the redirect as it starts and hands it to
// the listener of spotify.Auth.Login: the window never loads that page,
// whose plain HTTP a phone's web view may refuse.

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// spotifySignInWindow opens url, Spotify's sign-in page, in a window of
// MixMusic's own: back hears each navigation the page starts, which it
// cancels when back returns true, and closed hears the window closing. It
// returns what closes the window, or why it can't open one. Tests open
// none.
var spotifySignInWindow = func(url string, back func(next string) bool, closed func()) (closeWindow func(), err error) {
	if err := needWebView(webViewSpotifySignIn); err != nil {
		return nil, err
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  locales.AccountSettingsSpotifyWindowTitle(),
		Width:  480,
		Height: 720,
		URL:    url,
	})
	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		if back(e.URL) {
			e.PreventDefault()
		}
	})
	win.OnClosed(closed)
	return win.Close, nil
}

// spotifySignIn is how SpotifyLogin opens Spotify's sign-in page, and what
// ends it: on a computer, the browser; on a phone, a window of MixMusic's
// own (spotifySignInWindow), whose closing before Spotify sends the user
// back cancels the sign-in, with closedEarly set.
type spotifySignIn struct {
	cancel      context.CancelFunc
	closeWindow func()
	handed      atomic.Bool
	closedEarly atomic.Bool
}

// open opens Spotify's sign-in page at url.
func (in *spotifySignIn) open(url string) error {
	if !onPhone {
		return mygo.Shell.OpenExternal(url)
	}
	closeWindow, err := spotifySignInWindow(url, in.back, func() {
		if !in.handed.Load() {
			in.closedEarly.Store(true)
			in.cancel()
		}
	})
	in.closeWindow = closeWindow
	return err
}

// back takes the navigation to next: Spotify's way back to MixMusic, which
// it hands to the listener once, beside the UI thread, and cancels.
func (in *spotifySignIn) back(next string) bool {
	if !strings.HasPrefix(next, spotify.RedirectURI) {
		return false
	}
	if in.handed.CompareAndSwap(false, true) {
		go handBack(next)
	}
	return true
}

// close closes the window, if it opened one.
func (in *spotifySignIn) close() {
	if in.closeWindow != nil {
		in.closeWindow()
	}
}

// loopback asks MixMusic's own listener, never through a proxy.
var loopback = &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 10 * time.Second}

// handBack gives Spotify's way back, the address of the listener with the
// sign-in's code, to the listener.
func handBack(url string) {
	resp, err := loopback.Get(url)
	if err != nil {
		log.Printf("mixmusic: handing Spotify's sign-in back: %v", err)
		return
	}
	resp.Body.Close()
}
