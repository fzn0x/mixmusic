package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/locales"
)

// spotifyWebCookies is a phone's cookie store, which a sign-in page fills
// on one goroutine while the sign-in reads it on another: Header answers
// header, or err, and Forget keeps the origins it was asked to forget.
type spotifyWebCookies struct {
	mu      sync.Mutex
	header  string
	err     error
	forgot  []string
	forgets int
}

func (f *spotifyWebCookies) Header(_ context.Context, url string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if url != "https://open.spotify.com/" {
		return "", nil
	}
	return f.header, f.err
}

func (f *spotifyWebCookies) Forget(_ context.Context, origins []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgets++
	f.forgot = origins
	f.header = ""
	return nil
}

// set has the store hold header, as a page signed in to Spotify leaves it.
func (f *spotifyWebCookies) set(header string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.header = header
}

// forgotten is how many times the store was told to forget, and what.
func (f *spotifyWebCookies) forgotten() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.forgets, f.forgot
}

// spotifyOnPhone runs MixMusic as on a phone whose sign-in page is page and
// whose web views' cookies are f, reading them every few milliseconds.
func spotifyOnPhone(t *testing.T, f *spotifyWebCookies, page phonenet.SignInPage) {
	t.Helper()
	onPhoneWith(t, f, nil)
	// No session refused by an earlier test (#1420).
	refuseSpotifySession("")
	t.Cleanup(func() { refuseSpotifySession("") })
	wasEvery, wasAvailable, wasPage := spotifyCookiesEvery, webViewAvailable, newSignInPage
	t.Cleanup(func() { spotifyCookiesEvery, webViewAvailable, newSignInPage = wasEvery, wasAvailable, wasPage })
	spotifyCookiesEvery = 5 * time.Millisecond
	webViewAvailable = func() bool { return true }
	newSignInPage = func() (phonenet.SignInPage, error) { return page, nil }
}

// TestPhoneSpotifySession reads a phone's Spotify web session from its web
// views' cookies, which MixMusic reads itself there (#1251): sp_dc, sp_key
// and sp_t, those a request to open.spotify.com sends.
func TestPhoneSpotifySession(t *testing.T) {
	f := &spotifyWebCookies{header: "sp_t=t1; sp_landing=x; sp_dc=dc1; sp_key=k1"}
	onPhoneWith(t, f, nil)
	if dc, key, spt := spotifyWindowSession(); dc != "dc1" || key != "k1" || spt != "t1" {
		t.Errorf("read %q %q %q", dc, key, spt)
	}
	f.set("sp_t=t1")
	if dc, _, _ := spotifyWindowSession(); dc != "" {
		t.Errorf("signed out, read sp_dc %q", dc)
	}
	f.set("")
	if dc, _, _ := spotifyWindowSession(); dc != "" {
		t.Errorf("no cookies, read sp_dc %q", dc)
	}
	f.err = errors.New("no store")
	if dc, _, _ := spotifyWindowSession(); dc != "" {
		t.Errorf("the store failed, read sp_dc %q", dc)
	}
}

// TestPhoneSpotifyWebLogin signs a phone in to Spotify at Spotify's own
// page in a plain web view, as Android does (#1251): the page closes once
// its cookies hold sp_dc, wherever it is, and the phone forgets them once
// MixMusic keeps its copy.
func TestPhoneSpotifyWebLogin(t *testing.T) {
	a, accts := spdcTestApp(t)
	f := &spotifyWebCookies{}
	page := &fakeSignInPage{wait: true}
	page.opened = func() { f.set("sp_t=t1; sp_dc=valid-spdc-token") }
	spotifyOnPhone(t, f, page)
	status, err := accts.SpotifyWebLogin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if page.url != spotifyWebLoginURL || page.done != spotifyStatusURL {
		t.Errorf("opened %q until %q", page.url, page.done)
	}
	if !status.Spotify.SignedIn || !status.Spotify.WebSession || !a.spotify.IsWebSession() {
		t.Errorf("not signed in: %+v", status.Spotify)
	}
	if n, origins := f.forgotten(); n != 1 || !slices.Equal(origins, spotifyOrigins) {
		t.Errorf("forgot %v, %d times, once signed in", origins, n)
	}

	// Signing out forgets the window's session again.
	if err := a.signOutSpotify(); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.forgotten(); n != 2 {
		t.Errorf("forgot the window's session %d times after signing out", n)
	}
}

// TestPhoneSpotifyPageLogin signs nothing in when the page is left, ends
// signed out, fails or takes too long; a session Spotify refused is
// forgotten, and one a network failure stopped is kept, so that trying
// again needs no password. Signed in another way, as from a computer, the
// phone forgets the window's session too.
func TestPhoneSpotifyPageLogin(t *testing.T) {
	a, accts := spdcTestApp(t)
	f := &spotifyWebCookies{}
	spotifyOnPhone(t, f, nil)
	closed := locales.AccountSettingsSpotifyWindowClosedDevice()

	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{}); ErrorText(err) != closed {
		t.Errorf("a page left: %v", err)
	}
	f.set("sp_t=t1")
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true}); ErrorText(err) != closed {
		t.Errorf("a page that ended signed out: %v", err)
	}
	failed := errors.New("no activity")
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{err: failed}); !errors.Is(err, failed) {
		t.Errorf("a page that failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := accts.spotifyPageLogin(ctx, &fakeSignInPage{wait: true}); ErrorText(err) != locales.AccountSettingsSpotifyTooLong() {
		t.Errorf("a page that took too long: %v", err)
	}
	if n, _ := f.forgotten(); n != 0 {
		t.Errorf("forgot the window's session %d times, nothing signed in", n)
	}

	// Refused by Spotify, the session is of no use to keep.
	f.set("sp_dc=wrong-cookie-value")
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true}); !errors.Is(err, spotify.ErrInvalidSPDC) {
		t.Errorf("a refused session: %v", err)
	}
	if n, _ := f.forgotten(); n != 1 {
		t.Errorf("forgot a refused session %d times", n)
	}

	// Spotify unreachable: the web view keeps its session.
	tokenURL := a.auth.WebTokenURL
	a.auth.WebTokenURL = "http://127.0.0.1:1/api/token"
	f.set("sp_dc=valid-spdc-token")
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true}); err == nil {
		t.Error("signed in with Spotify unreachable")
	}
	if n, _ := f.forgotten(); n != 1 {
		t.Errorf("forgot the window's session after a failed sign-in, %d times in all", n)
	}

	// A computer's session Spotify refused leaves the phone's own.
	a.auth.WebTokenURL = tokenURL
	if _, err := a.spotifySignInSPDC(context.Background(), "wrong-cookie-value", "", ""); !errors.Is(err, spotify.ErrInvalidSPDC) {
		t.Errorf("a computer's refused session: %v", err)
	}
	if n, _ := f.forgotten(); n != 1 {
		t.Errorf("forgot the window's session for a computer's refused one, %d times in all", n)
	}

	// From a computer, the phone forgets what the window left.
	if _, err := a.spotifySignInSPDC(context.Background(), "valid-spdc-token", "", ""); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.forgotten(); n != 2 {
		t.Errorf("forgot the window's session %d times in all once signed in another way", n)
	}

	// The store failing, the page's sign-in fails with why, not as left.
	failing := &spotifyWebCookies{err: errors.New("no cookie store")}
	onPhoneWith(t, failing, nil)
	if _, err := accts.spotifyPageLogin(context.Background(), &fakeSignInPage{signed: true}); !errors.Is(err, failing.err) {
		t.Errorf("a store that failed: %v", err)
	}
}

// TestPhoneSpotifySignOut forgets the window's session on a phone however
// it signed in: a Client ID's sign-in page leaves Spotify's session in the
// same store, as one of before 0.5.15 does, which the sign-in window would
// otherwise take at once as the account (#1251).
func TestPhoneSpotifySignOut(t *testing.T) {
	a, _ := spdcTestApp(t)
	f := &spotifyWebCookies{header: "sp_dc=left-by-a-client-id-sign-in"}
	onPhoneWith(t, f, nil)
	a.spotify.SetToken(spotify.Token{AccessToken: "oauth", RefreshToken: "r", Expiry: time.Now().Add(time.Hour)})
	if a.spotify.IsWebSession() {
		t.Fatal("a Client ID's token is a web session")
	}
	if err := a.signOutSpotify(); err != nil {
		t.Fatal(err)
	}
	if n, origins := f.forgotten(); n != 1 || !slices.Equal(origins, spotifyOrigins) {
		t.Errorf("forgot %v, %d times, signing out of a Client ID's sign-in", origins, n)
	}
}
