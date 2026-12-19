package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/browser"
	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/locales"
)

const spotifyWebLoginURL = "https://accounts.spotify.com/login?continue=https%3A%2F%2Faccounts.spotify.com%2Fstatus"

// spotifyStatusURL is the page Spotify's sign-in goes on to once the user
// is in: spotifyWebLoginURL's continue.
const spotifyStatusURL = "https://accounts.spotify.com/status"

func spotifyDomain(domain []byte, sub bool) bool {
	d := strings.TrimPrefix(strings.ToLower(string(domain)), ".")
	return d == "spotify.com" || strings.HasSuffix(d, ".spotify.com")
}

func spotifyNetscapeCookies(data []byte, now time.Time) []*http.Cookie {
	return netscapeCookies(data, now, spotifyDomain)
}

func spotifyCookiesFromList(cookies []*http.Cookie, now time.Time) (spDC, spKey, spT string) {
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		if c.Domain != "" && !spotifyDomain([]byte(c.Domain), true) {
			continue
		}
		if !c.Expires.IsZero() && c.Expires.Before(now) {
			continue
		}
		switch c.Name {
		case "sp_dc":
			if spDC == "" {
				spDC = strings.TrimSpace(c.Value)
			}
		case "sp_key":
			if spKey == "" {
				spKey = strings.TrimSpace(c.Value)
			}
		case "sp_t":
			if spT == "" {
				spT = strings.TrimSpace(c.Value)
			}
		}
	}
	return spDC, spKey, spT
}

// parseSPDC extracts sp_dc (plus optional sp_key and sp_t) from a raw sp_dc
// value, a `sp_dc=...` pair, a full `Cookie:` header, or a Netscape cookies.txt
// block.
func parseSPDC(text string) (spDC, spKey, spT string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", "", ""
	}
	if strings.Contains(trimmed, "\t") {
		return spotifyCookiesFromList(spotifyNetscapeCookies([]byte(trimmed), time.Now()), time.Now())
	}
	header := ""
	for _, line := range strings.Split(trimmed, "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(name), "cookie") {
			header = value
			break
		}
	}
	if header == "" {
		header = strings.NewReplacer("\r", "", "\n", "").Replace(trimmed)
	}
	if strings.Contains(header, "=") {
		for _, part := range strings.Split(header, ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			parsed, err := http.ParseCookie(part)
			if err != nil || len(parsed) != 1 {
				continue
			}
			switch parsed[0].Name {
			case "sp_dc":
				if spDC == "" {
					spDC = strings.TrimSpace(parsed[0].Value)
				}
			case "sp_key":
				if spKey == "" {
					spKey = strings.TrimSpace(parsed[0].Value)
				}
			case "sp_t":
				if spT == "" {
					spT = strings.TrimSpace(parsed[0].Value)
				}
			}
		}
		return spDC, spKey, spT
	}
	if !strings.ContainsAny(trimmed, " \t\r\n;") && len(trimmed) >= 16 {
		return trimmed, "", ""
	}
	return "", "", ""
}

// spotifySignInSPDC exchanges spDC for a web-player token, persists it, switches
// Spotify playback to YouTube Music matching when needed, and reads the profile.
func (a *App) spotifySignInSPDC(ctx context.Context, spDC, spKey, spT string) (AccountsStatus, error) {
	tok, err := a.auth.ExchangeSPDC(ctx, spDC, spKey, spT)
	if err != nil {
		if errors.Is(err, spotify.ErrInvalidSPDC) {
			return AccountsStatus{}, worded("Spotify rejected that sp_dc token: sign in to open.spotify.com again and copy a fresh sp_dc cookie",
				locales.AccountSettingsSpotifyInvalidSPDC(), err)
		}
		return AccountsStatus{}, wordedLater("Spotify could not verify the web session: "+err.Error(),
			func() string { return locales.AccountSettingsSpotifyWebNotAccepted(ErrorText(err)) }, err)
	}

	a.spotify.SetToken(tok)
	a.mu.Lock()
	a.spotifyMe, a.profileErrs.spotify = nil, nil
	a.mu.Unlock()
	a.here.close()
	if err := a.tokens.Save(tok); err != nil {
		return AccountsStatus{}, err
	}
	// A phone keeps no other copy, whichever way it signed in, as from a
	// computer after its window's sign-in failed on the network.
	forgetPhoneSpotifyWindow()
	if a.settings != nil && a.settings.Get().SpotifyPlayback == settings.SpotifyPlaybackHere {
		if err := a.settings.Update(func(set *settings.Settings) error {
			set.SpotifyPlayback = settings.SpotifyPlaybackMatch
			return nil
		}); err != nil {
			log.Printf("mixmusic: switching Spotify playback to YouTube Music: %v", err)
		} else {
			a.apply(a.settings.Get())
		}
	}
	return a.spotifySignedIn(ctx)
}

// spotifySession is the web session of Spotify a sign-in window holds.
type spotifySession struct {
	spDC, spKey, spT string
}

// SpotifyWebLogin opens an embedded window to Spotify's login page and captures
// the sp_dc cookie once the user finishes signing in. Android opens the
// page in a plain web view of its own (spotifyPageLogin).
func (s *Accounts) SpotifyWebLogin(ctx context.Context) (AccountsStatus, error) {
	if err := needWebView(webViewSpotifySignIn); err != nil {
		return AccountsStatus{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	if onPhone {
		if page, err := newSignInPage(); err == nil {
			return s.spotifyPageLogin(ctx, page)
		}
	}

	done := make(chan spotifySession, 1)
	closed := make(chan struct{})
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  locales.AccountSettingsSpotifyWindowTitle(),
		Width:  480,
		Height: 720,
		URL:    spotifyWebLoginURL,
	})
	s.a.answerProxySignIn(win)

	check := func() {
		dc, key, spt := freshSpotifyWindowSession()
		if dc != "" {
			select {
			case done <- spotifySession{dc, key, spt}:
			default:
			}
		}
	}
	win.Page().OnDidNavigate(func(string) { go check() })
	win.OnClosed(func() { close(closed) })
	defer win.Close()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case sess := <-done:
			return s.spotifyWindowSignIn(ctx, sess)
		case <-closed:
			return AccountsStatus{}, worded("the Spotify sign-in window closed before signing in",
				spotifyWindowClosedWords(), nil)
		case <-ctx.Done():
			return AccountsStatus{}, worded("signing in to Spotify took too long; try again",
				locales.AccountSettingsSpotifyTooLong(), nil)
		case <-ticker.C:
			go check()
		}
	}
}

// spotifyCookiesEvery is how often a phone's sign-in page has its cookies
// read. A variable for tests.
var spotifyCookiesEvery = time.Second

// spotifyPageLogin is SpotifyWebLogin in page, a plain web view of
// Android's own, as YouTube Music's sign-in is there (#1398). The web view's
// cookies are read each second, as the window's are: the page Spotify ends
// on may put a language in its address, so no page is waited for. The page
// closes once sp_dc is there (#1251).
func (s *Accounts) spotifyPageLogin(ctx context.Context, page phonenet.SignInPage) (AccountsStatus, error) {
	pageCtx, closePage := context.WithCancel(ctx)
	defer closePage()
	type opened struct {
		signed bool
		err    error
	}
	ended := make(chan opened, 1)
	go func() {
		signed, err := page.Open(pageCtx, spotifyWebLoginURL, spotifyStatusURL)
		ended <- opened{signed, err}
	}()
	ticker := time.NewTicker(spotifyCookiesEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if dc, key, spt := freshSpotifyWindowSession(); dc != "" {
				closePage()
				<-ended
				return s.spotifyWindowSignIn(ctx, spotifySession{dc, key, spt})
			}
		case o := <-ended:
			dc, key, spt, err := phoneSpotifySession()
			// Ended signed in, the page's session is tried even if it was
			// refused before: Spotify's page took it, and a second refusal
			// says so in honest words.
			if dc != "" && (o.signed || !refusedSpotifySession(dc)) {
				return s.spotifyWindowSignIn(ctx, spotifySession{dc, key, spt})
			}
			switch {
			case ctx.Err() != nil:
				return AccountsStatus{}, worded("signing in to Spotify took too long; try again",
					locales.AccountSettingsSpotifyTooLong(), nil)
			case o.err != nil:
				return AccountsStatus{}, o.err
			case err != nil:
				// The page may have signed in: its cookies couldn't be read.
				return AccountsStatus{}, err
			default:
				// Left, or at Spotify's page signed out.
				return AccountsStatus{}, worded("the Spotify sign-in page closed before signing in",
					spotifyWindowClosedWords(), nil)
			}
		}
	}
}

// spotifyWindowClosedWords says the sign-in closed early as a page on a
// phone, a tablet or a TV, whose window is MyGo's on iPhone and iPad, and
// as a window on a computer (#1401).
func spotifyWindowClosedWords() string {
	if onPhone {
		return locales.AccountSettingsSpotifyWindowClosedDevice()
	}
	return locales.AccountSettingsSpotifyWindowClosed()
}

// spotifyWindowSignIn signs in with the web session the sign-in window
// holds. Signed in, a phone forgets the window's own once MixMusic keeps
// its copy (spotifySignInSPDC). It forgets it too once Spotify refused it.
// A sign-in that failed otherwise, as on the network, leaves it, so that
// trying again needs no password. A phone, a tablet or a TV says a refusal
// in its own words: it has no cookie to copy and nowhere to paste one, and
// opening Spotify's page again is the way on (#1420).
func (s *Accounts) spotifyWindowSignIn(ctx context.Context, sess spotifySession) (AccountsStatus, error) {
	status, err := s.a.spotifySignInSPDC(ctx, sess.spDC, sess.spKey, sess.spT)
	if errors.Is(err, spotify.ErrInvalidSPDC) {
		refuseSpotifySession(sess.spDC)
		forgetPhoneSpotifyWindow()
		if onPhone {
			err = wordedLater("Spotify refused the sign-in on its page", locales.AccountSettingsSpotifyPageRefused, err)
		}
	}
	return status, err
}

// spotifyWindowSession returns the web session of Spotify that the sign-in
// window's cookies hold: on a phone, a tablet or a TV, those its web views
// keep, which MixMusic reads itself (#1251), as mygo.Cookies reads none
// there (egoist/mygo#2108).
func spotifyWindowSession() (spDC, spKey, spT string) {
	if onPhone {
		spDC, spKey, spT, _ = phoneSpotifySession()
		return spDC, spKey, spT
	}
	var all []*http.Cookie
	for _, filter := range []mygo.CookieFilter{
		{URL: "https://open.spotify.com/"},
		{Domain: "spotify.com"},
	} {
		list, err := mygo.Cookies.List(filter)
		if err != nil {
			continue
		}
		for _, c := range list {
			all = append(all, &http.Cookie{
				Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path,
				Expires: c.Expires, Secure: c.Secure, HttpOnly: c.HTTPOnly,
			})
		}
	}
	return spotifyCookiesFromList(all, time.Now())
}

// phoneSpotifySession is spotifyWindowSession on a phone, a tablet or a TV:
// the cookies a request to open.spotify.com sends, as sp_dc and the rest
// are of .spotify.com, or why the store couldn't say.
func phoneSpotifySession() (spDC, spKey, spT string, err error) {
	wc, err := newWebCookies()
	if err != nil {
		return "", "", "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), webCookiesWait)
	defer cancel()
	header, err := wc.Header(ctx, "https://open.spotify.com/")
	if err != nil || !strings.Contains(header, "=") {
		return "", "", "", err
	}
	spDC, spKey, spT = parseSPDC(header)
	return spDC, spKey, spT, nil
}

// spotifyOrigins are the origins whose cookies hold the Spotify session a
// phone's sign-in window signed in to, and the sessions of Apple and
// Facebook that Spotify's page signs in with: a phone, a tablet or a TV
// forgets theirs alone, as the cookies of the other sign-ins share its
// store. Google refuses its sign-in in an app's web view.
var spotifyOrigins = []string{
	"https://accounts.spotify.com", "https://open.spotify.com", "https://www.spotify.com", "https://spotify.com",
	"https://appleid.apple.com", "https://www.facebook.com",
}

// forgetPhoneSpotifyWindow forgets, on a phone, a tablet or a TV, the
// Spotify session its sign-in window signed in to (#1251): MixMusic's own copy is encrypted,
// the web view's cookie store isn't, and Android's backup takes it.
// Forgetting it signs nothing out.
func forgetPhoneSpotifyWindow() {
	if onPhone {
		clearSpotifyWindowCookies()
	}
}

// clearSpotifyWindowCookies forgets the Spotify session of the sign-in
// window: on a phone, a tablet or a TV, of its web views' cookie store.
func clearSpotifyWindowCookies() {
	if onPhone {
		wc, err := newWebCookies()
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), webCookiesWait)
			defer cancel()
			err = wc.Forget(ctx, spotifyOrigins)
		}
		if err != nil {
			log.Printf("mixmusic: the sign-in window keeps a Spotify session: %v", err)
		}
		return
	}
	for _, domain := range []string{"spotify.com", "accounts.spotify.com"} {
		list, err := mygo.Cookies.List(mygo.CookieFilter{Domain: domain})
		if err != nil {
			continue
		}
		for _, c := range list {
			_ = mygo.Cookies.Delete(c)
		}
	}
}

// SpotifyBrowserLogin opens an isolated browser profile at Spotify's login page
// and captures the sp_dc cookie once the user signs in.
func (s *Accounts) SpotifyBrowserLogin(ctx context.Context, id string) (AccountsStatus, error) {
	ways := s.a.browsers()
	found := ways.Find()
	i := slices.IndexFunc(found, func(b browser.Browser) bool { return b.ID == id })
	if i < 0 {
		return AccountsStatus{}, wordedLater(fmt.Sprintf("MixMusic no longer finds %q on this computer", id),
			func() string { return locales.YoutubeBrowserGone(id) }, nil)
	}
	b := found[i]
	wait, cancel := context.WithTimeout(ctx, browserSignInTimeout)
	defer cancel()
	defer s.a.OnFlush(browser.KillAll)()
	cookies, err := ways.SignIn(wait, b, browser.Options{
		URL: spotifyWebLoginURL,
		SignedIn: func(cookies []*http.Cookie) bool {
			dc, _, _ := spotifyCookiesFromList(cookies, time.Now())
			return dc != ""
		},
	})
	switch {
	case errors.Is(err, browser.ErrClosed):
		return AccountsStatus{}, worded(b.Name+" closed before you signed in to Spotify",
			locales.AccountSettingsSpotifyBrowserClosed(b.Name), err)
	case ctx.Err() != nil:
		return AccountsStatus{}, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		return AccountsStatus{}, worded("signing in to Spotify took too long; try again",
			locales.AccountSettingsSpotifyTooLong(), err)
	case err != nil:
		return AccountsStatus{}, wordedLater(fmt.Sprintf("MixMusic couldn't open %s: %v", b.Name, err),
			func() string { return locales.YoutubeBrowserCouldntOpen(b.Name, ErrorText(err)) }, err)
	}
	dc, key, spt := spotifyCookiesFromList(cookies, time.Now())
	return s.a.spotifySignInSPDC(ctx, dc, key, spt)
}

// SpotifyImportCookies imports a signed-in Spotify web session (sp_dc) from an
// installed browser via yt-dlp's cookie extractor.
func (s *Accounts) SpotifyImportCookies(ctx context.Context, browserID, profile string) (AccountsStatus, error) {
	browsers := browsersOn(runtime.GOOS)
	i := slices.IndexFunc(browsers, func(b cookieBrowser) bool { return b.id == browserID })
	if i < 0 {
		return AccountsStatus{}, fmt.Errorf("MixMusic can't import the cookies of %q", browserID)
	}
	b := browsers[i]
	home, _ := os.UserHomeDir()
	spec, err := b.spec(profile, runtime.GOOS, home, os.Getenv)
	if err != nil {
		return AccountsStatus{}, err
	}
	cookies, undecrypted, err := s.a.browserCookiesFor(ctx, spec, spotifyNetscapeCookies)
	dc, key, spt := spotifyCookiesFromList(cookies, time.Now())
	switch {
	case dc != "":
		return s.a.spotifySignInSPDC(ctx, dc, key, spt)
	case err != nil:
		return AccountsStatus{}, b.problem(err, strings.TrimSpace(profile) != "")
	case undecrypted:
		return AccountsStatus{}, b.problem(tools.ErrCookiesSealed, false)
	}
	name := b.name
	return AccountsStatus{}, wordedLater(fmt.Sprintf("%s has no signed-in Spotify session: sign in to open.spotify.com in it, close it, then import again", name),
		func() string { return locales.AccountSettingsSpotifyNoBrowserSession(name) }, nil)
}

// SpotifyPasteSPDC signs in to Spotify using a pasted sp_dc cookie value,
// Cookie header, or Netscape cookies.txt excerpt.
func (s *Accounts) SpotifyPasteSPDC(ctx context.Context, text string) (AccountsStatus, error) {
	dc, key, spt := parseSPDC(text)
	if dc == "" {
		return AccountsStatus{}, worded("that isn't a Spotify sp_dc cookie: paste the sp_dc value or a Cookie header from open.spotify.com",
			locales.AccountSettingsSpotifyBadSPDC(), nil)
	}
	return s.a.spotifySignInSPDC(ctx, dc, key, spt)
}

// refusedSpotify is the sp_dc Spotify last refused from the sign-in page
// or window. A phone's forgets it, but should that fail, and a computer's
// window keeps its cookies, the next sign-in would read it again at once
// and be refused again: so the page and the window pass over it while they
// wait for the session of a new sign-in (#1420).
var refusedSpotify struct {
	sync.Mutex
	dc string
}

func refuseSpotifySession(dc string) {
	refusedSpotify.Lock()
	refusedSpotify.dc = dc
	refusedSpotify.Unlock()
}

// freshSpotifyWindowSession is the sign-in window's Spotify session, or
// none while it is still the one Spotify refused.
func freshSpotifyWindowSession() (spDC, spKey, spT string) {
	spDC, spKey, spT = spotifyWindowSession()
	if refusedSpotifySession(spDC) {
		return "", "", ""
	}
	return spDC, spKey, spT
}

func refusedSpotifySession(dc string) bool {
	refusedSpotify.Lock()
	defer refusedSpotify.Unlock()
	return dc != "" && dc == refusedSpotify.dc
}
