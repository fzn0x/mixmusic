package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// fakeSpotifyWindow is spotifySignInWindow without a window: it reads the
// sign-in's state from Spotify's page address, goes to another of Spotify's
// pages, which loads, then to Spotify's way back to MixMusic, which must
// not; or, with closeFirst, the user closes it first. Closed is set once
// MixMusic closes it.
func fakeSpotifyWindow(t *testing.T, closeFirst bool, closed *atomic.Bool) func(string, func(string) bool, func()) (func(), error) {
	return func(raw string, back func(string) bool, onClosed func()) (func(), error) {
		u, err := url.Parse(raw)
		if err != nil {
			t.Error(err)
		}
		q := u.Query()
		go func() {
			if back("https://accounts.spotify.com/en/login") {
				t.Error("the window cancelled Spotify's own page")
			}
			if closeFirst {
				onClosed()
				return
			}
			if !back(fmt.Sprintf("%s?code=CODE&state=%s", q.Get("redirect_uri"), url.QueryEscape(q.Get("state")))) {
				t.Error("the window let Spotify's way back load")
			}
		}()
		return func() { closed.Store(true); onClosed() }, nil
	}
}

// spotifyTokens answers the exchange of the code CODE with a token.
func spotifyTokens(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.PostForm.Get("code") != "CODE" {
			t.Errorf("the exchange sent %v", r.PostForm)
		}
		w.Write([]byte(`{"access_token": "ACCESS", "refresh_token": "REFRESH", "expires_in": 3600}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// loginRetrying is auth.Login, tried again while another package's tests
// hold the callback's port, which is Spotify's fixed one.
func loginRetrying(t *testing.T, ctx context.Context, auth *spotify.Auth, open func(string) error) (spotify.Token, error) {
	t.Helper()
	for {
		tok, err := auth.Login(ctx, open)
		if err == nil || !strings.Contains(err.Error(), "cannot listen") || ctx.Err() != nil {
			return tok, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestSpotifyPhoneSignIn signs in to Spotify on a phone in MixMusic's own
// window (#899): Spotify's pages load in it, and its way back to MixMusic,
// caught as it starts, reaches the sign-in's listener, which exchanges the
// code. The window closes then.
func TestSpotifyPhoneSignIn(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	defer func(was func(string, func(string) bool, func()) (func(), error)) { spotifySignInWindow = was }(spotifySignInWindow)
	onPhone = true
	var closed atomic.Bool
	spotifySignInWindow = fakeSpotifyWindow(t, false, &closed)
	auth := spotify.NewAuth("client")
	auth.TokenURL = spotifyTokens(t).URL
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	in := &spotifySignIn{cancel: cancel}
	tok, err := loginRetrying(t, ctx, auth, in.open)
	in.close()
	if err != nil || tok.AccessToken != "ACCESS" {
		t.Fatalf("the phone's sign-in gave %+v, %v", tok, err)
	}
	if !in.handed.Load() || !closed.Load() || in.closedEarly.Load() {
		t.Errorf("handed back %v, the window closed %v, closed early %v", in.handed.Load(), closed.Load(), in.closedEarly.Load())
	}
}

// TestSpotifyPhoneSignInClosed ends the sign-in at once, saying why, when
// the user closes MixMusic's window before Spotify sends them back.
func TestSpotifyPhoneSignInClosed(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	defer func(was func(string, func(string) bool, func()) (func(), error)) { spotifySignInWindow = was }(spotifySignInWindow)
	onPhone = true
	var closed atomic.Bool
	spotifySignInWindow = fakeSpotifyWindow(t, true, &closed)
	a := newQuietApp(t, nil)
	a.auth.SetClientID("client")
	start := time.Now()
	var err error
	for {
		_, err = (&Accounts{a: a}).SpotifyLogin(context.Background())
		if err == nil || !strings.Contains(err.Error(), "cannot listen") || time.Since(start) > 20*time.Second {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if said, ok := WordsOf(err); !ok || said != locales.AccountSettingsSpotifyWindowClosedDevice() {
		t.Errorf("closing the window early said %q (%v)", said, err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the sign-in waited %v after the window closed", time.Since(start))
	}
}
