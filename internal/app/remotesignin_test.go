package app

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
)

// TestRemoteYouTubeSignIn signs a phone in to YouTube Music with the
// sign-in of the computer it is paired with (#901): not while the computer
// is signed out, nor when its user refuses; once they allow it, with the
// computer's session, which the phone keeps.
func TestRemoteYouTubeSignIn(t *testing.T) {
	n := remotetest.New()
	desk := newRemoteApp(t, n, "Desktop")
	phone := newRemoteApp(t, n, "Laptop")
	if err := desk.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	pairApps(t, phone, desk)
	srv := httptest.NewServer(signedIn(true))
	t.Cleanup(srv.Close)
	for _, a := range []*App{desk, phone} {
		a.youtube.BaseURL = srv.URL
		a.youtubeStore = testYouTube(t, newKeeper(), nil)
	}
	deskID := idOf(desk)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := phone.Remote().YouTubeSignIn(ctx, deskID); err == nil || !strings.Contains(err.Error(), "isn't signed in to YouTube Music") {
		t.Fatalf("the computer signed out: %v", err)
	}
	if _, ok := desk.Remote().SignInAsk(); ok {
		t.Error("the computer signed out asked its user")
	}
	if _, err := (&Accounts{desk}).YouTubePasteCookies(ctx, "Cookie: SAPISID=desk; SID=s;"); err != nil {
		t.Fatal(err)
	}

	ask := func(allow bool) error {
		t.Helper()
		done := make(chan error, 1)
		go func() {
			_, err := phone.Remote().YouTubeSignIn(ctx, deskID)
			done <- err
		}()
		var got RemoteSignInAsk
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var ok bool
			if got, ok = desk.Remote().SignInAsk(); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the computer never asked its user")
			}
		}
		if got.Name != "Laptop" || got.Account != "Ada" {
			t.Errorf("the computer asked about %+v", got)
		}
		desk.Remote().AnswerSignIn(allow)
		return <-done
	}
	if err := ask(false); err == nil || !strings.Contains(err.Error(), "didn't allow") {
		t.Fatalf("refused: %v", err)
	}
	if phone.youtube.SignedIn() {
		t.Fatal("signed in, refused")
	}
	if err := ask(true); err != nil {
		t.Fatal(err)
	}
	if !phone.youtube.SignedIn() {
		t.Fatal("not signed in, allowed")
	}
	kept, err := loadInUse(phone.youtubeStore)
	if err != nil || !slices.Contains(cookieNames(kept.cookies), "SAPISID=desk") {
		t.Errorf("the phone keeps %q, %v", cookieNames(kept.cookies), err)
	}
	if _, ok := desk.Remote().SignInAsk(); ok {
		t.Error("the computer still asks its user")
	}
}

// TestRemoteSpotifySignIn signs a phone in to Spotify with the web session
// of the computer it is paired with (#1041): not while the computer has
// none, nor when its user refuses; once they allow it, with the computer's
// sp_dc, as the computer's Spotify account.
func TestRemoteSpotifySignIn(t *testing.T) {
	n := remotetest.New()
	desk := newRemoteApp(t, n, "Desktop")
	phone := newRemoteApp(t, n, "Laptop")
	if err := desk.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	pairApps(t, phone, desk)
	fakeSpotifyWeb(t, desk)
	fakeSpotifyWeb(t, phone)
	deskID := idOf(desk)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := phone.Remote().SpotifySignIn(ctx, deskID); err == nil || !strings.Contains(err.Error(), "isn't signed in to Spotify with a web session") {
		t.Fatalf("the computer without a web session: %v", err)
	}
	if _, ok := desk.Remote().SignInAsk(); ok {
		t.Error("the computer without a web session asked its user")
	}
	if _, err := (&Accounts{desk}).SpotifyPasteSPDC(ctx, "sp_dc=valid-spdc-token"); err != nil {
		t.Fatal(err)
	}

	ask := func(allow bool) error {
		t.Helper()
		done := make(chan error, 1)
		go func() {
			_, err := phone.Remote().SpotifySignIn(ctx, deskID)
			done <- err
		}()
		var got RemoteSignInAsk
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var ok bool
			if got, ok = desk.Remote().SignInAsk(); ok {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the computer never asked its user")
			}
		}
		if got.Name != "Laptop" || got.Service != "spotify" || got.Account != "Web User" {
			t.Errorf("the computer asked about %+v", got)
		}
		desk.Remote().AnswerSignIn(allow)
		return <-done
	}
	if err := ask(false); err == nil || !strings.Contains(err.Error(), "didn't allow") {
		t.Fatalf("refused: %v", err)
	}
	if phone.spotify.SignedIn() {
		t.Fatal("signed in, refused")
	}
	if err := ask(true); err != nil {
		t.Fatal(err)
	}
	if spDC, _, _, ok := phone.spotify.WebSession(); !ok || spDC != "valid-spdc-token" {
		t.Errorf("the phone's web session: %q, %v", spDC, ok)
	}
	if phone.youtube.SignedIn() {
		t.Error("a Spotify sign-in signed the phone in to YouTube Music")
	}
}
