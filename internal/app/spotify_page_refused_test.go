package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSpotifyPageRefused words a session Spotify refused, read from
// its page inside MixMusic on a phone, in the phone's words: open Spotify's
// sign-in again, or sign in from a computer, not copy a cookie it has no
// way to copy. A cookie pasted keeps the cookie's words, on a phone too
// (#1420).
func TestPhoneSpotifyPageRefused(t *testing.T) {
	_, accts := spdcTestApp(t)
	f := &spotifyWebCookies{}
	spotifyOnPhone(t, f, nil)

	f.set("sp_dc=wrong-cookie-value")
	_, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true})
	if !errors.Is(err, spotify.ErrInvalidSPDC) {
		t.Fatalf("a refused session: %v", err)
	}
	if got, want := ErrorText(err), locales.AccountSettingsSpotifyPageRefused(); got != want {
		t.Errorf("a phone's refused page says %q, want %q", got, want)
	}
	if strings.Contains(ErrorText(err), "copy") || strings.Contains(ErrorText(err), "sp_dc") {
		t.Errorf("a phone's refused page asks to copy a cookie: %q", ErrorText(err))
	}

	// The page couldn't forget the refused session. Opened again, it waits
	// for a new sign-in rather than taking the refused one at its first
	// read: while it stays open, it signs nothing in.
	f.set("sp_dc=wrong-cookie-value")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	_, err = accts.spotifyPageLogin(ctx, &fakeSignInPage{wait: true})
	cancel()
	if got, want := ErrorText(err), locales.AccountSettingsSpotifyTooLong(); got != want {
		t.Errorf("open over the refused session: %q, want %q", got, want)
	}
	// The window of an iPhone or iPad reads it the same way.
	if dc, _, _ := freshSpotifyWindowSession(); dc != "" {
		t.Errorf("the window takes the refused session %q", dc)
	}
	// Left signed out over it, the page says it closed; ended signed in,
	// the session is tried, and its refusal said again.
	_, err = accts.spotifyPageLogin(context.Background(), &fakeSignInPage{})
	if got, want := ErrorText(err), locales.AccountSettingsSpotifyWindowClosedDevice(); got != want {
		t.Errorf("left over the refused session: %q, want %q", got, want)
	}
	f.set("sp_dc=wrong-cookie-value")
	_, err = accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true})
	if got, want := ErrorText(err), locales.AccountSettingsSpotifyPageRefused(); got != want {
		t.Errorf("ended signed in over the refused session: %q, want %q", got, want)
	}
	// A new sign-in brings a new session, which signs in.
	f.set("sp_dc=valid-spdc-token")
	if dc, _, _ := freshSpotifyWindowSession(); dc != "valid-spdc-token" {
		t.Errorf("the window passes over a new session: %q", dc)
	}
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true}); err != nil {
		t.Errorf("a new session after a refused one: %v", err)
	}

	if _, err := accts.SpotifyPasteSPDC(context.Background(), "sp_dc=wrong-cookie-value"); ErrorText(err) != locales.AccountSettingsSpotifyInvalidSPDC() {
		t.Errorf("a pasted cookie Spotify refused says %q", ErrorText(err))
	}
}

// TestComputerSpotifyWindowRefused keeps the cookie's words on a computer,
// whose sign-in window's session Spotify refused (#1420).
func TestComputerSpotifyWindowRefused(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = false
	refuseSpotifySession("")
	t.Cleanup(func() { refuseSpotifySession("") })
	_, accts := spdcTestApp(t)
	_, err := accts.spotifyWindowSignIn(context.Background(), spotifySession{spDC: "wrong-cookie-value"})
	if !errors.Is(err, spotify.ErrInvalidSPDC) || ErrorText(err) != locales.AccountSettingsSpotifyInvalidSPDC() {
		t.Errorf("a computer's refused window: %v, %q", err, ErrorText(err))
	}
}

// TestRemoteSpotifySignInRefused tells the device that asked, a phone in
// use, that Spotify refused the session a paired computer handed over,
// naming the computer to sign in again on, not a cookie to copy (#1420).
func TestRemoteSpotifySignInRefused(t *testing.T) {
	n := remotetest.New()
	desk := newRemoteApp(t, n, "Desktop")
	phone := newRemoteApp(t, n, "Laptop")
	if err := desk.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	pairApps(t, phone, desk)
	fakeSpotifyWeb(t, desk)
	fakeSpotifyWeb(t, phone)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := (&Accounts{desk}).SpotifyPasteSPDC(ctx, "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}
	// Spotify has since ended that session: the phone's exchange of it is
	// refused, as an anonymous token.
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"accessToken":"","isAnonymous":true}`))
	}))
	t.Cleanup(refusing.Close)
	phone.auth.WebTokenURL = refusing.URL + "/api/token"

	done := make(chan error, 1)
	go func() {
		_, err := phone.Remote().SpotifySignIn(ctx, idOf(desk))
		done <- err
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, ok := desk.Remote().SignInAsk(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the computer never asked its user")
		}
	}
	desk.Remote().AnswerSignIn(true)
	err := <-done
	if !errors.Is(err, spotify.ErrInvalidSPDC) {
		t.Fatalf("a refused hand-over: %v", err)
	}
	if got, want := ErrorWords(err), locales.AccountSettingsSpotifyHandOverRefused("Desktop"); got != want {
		t.Errorf("a refused hand-over says %q, want %q", got, want)
	}
	if strings.Contains(ErrorWords(err), "copy") {
		t.Errorf("a refused hand-over asks to copy a cookie: %q", ErrorWords(err))
	}
}
