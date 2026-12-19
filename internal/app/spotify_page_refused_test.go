package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// TestPhoneSpotifyPageRefused words a session Spotify refused, read from
// its page inside MixMusic on a phone, in the phone's words: open Spotify's
// sign-in again, or sign in from a computer, not copy a cookie it has no
// way to copy. A cookie pasted or handed over from a computer keeps the
// cookie's words (#1420).
func TestPhoneSpotifyPageRefused(t *testing.T) {
	a, accts := spdcTestApp(t)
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

	_, err = a.spotifySignInSPDC(context.Background(), "wrong-cookie-value", "", "")
	if got, want := ErrorText(err), locales.AccountSettingsSpotifyInvalidSPDC(); got != want {
		t.Errorf("a pasted cookie Spotify refused says %q, want %q", got, want)
	}
}
