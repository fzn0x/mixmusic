package app

// Renewing an imported session (#684). MixMusic remembers the browser and
// the profile each imported session was read from. Once YouTube ends one,
// it reads that browser again, once, through the same yt-dlp import, with
// no click, and keeps what it reads only when YouTube Music answers it as
// the same Google account, by its address. On macOS, reading a browser
// made from Chromium can bring up a Keychain prompt, which nothing the user
// did would explain: a notice asks first there. A browser that can't be
// read, as an open one may hold its cookies, or that no longer holds that
// account, leaves the session ended, which the accounts say as before.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

// renewFor bounds the renewal of an imported session. Tests shorten it.
var renewFor = 90 * time.Second

// renewOS is the system whose browsers may ask before they're read again
// (asksRenewal): a variable for tests.
var renewOS = runtime.GOOS

// asksRenewal reports whether reading the browser of id again asks the
// user first, on goos: on macOS, the browsers made from Chromium keep the
// key of their cookies in the Keychain, which may ask for the user's
// password as they're read.
func asksRenewal(goos, browser string) bool {
	if goos != "darwin" {
		return false
	}
	i := slices.IndexFunc(browsersOn(goos), func(b cookieBrowser) bool { return b.id == browser })
	return i >= 0 && browsersOn(goos)[i].engine != "firefox" && browsersOn(goos)[i].engine != "safari"
}

// youtubeSessionEnded marks the session of id as one YouTube ended, and
// has one imported read again from its browser, once: at once, or once
// the user says yes where that asks first (asksRenewal).
func (a *App) youtubeSessionEnded(id string) {
	k := &a.youtubeKept
	k.mu.Lock()
	i := k.index(id)
	if i < 0 || k.ended[id] {
		k.mu.Unlock()
		return
	}
	if k.ended == nil {
		k.ended, k.renewed, k.asks = map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	k.ended[id] = true
	session := k.list[i]
	renew := session.browser != "" && !k.renewed[id]
	if renew {
		k.renewed[id] = true
	}
	ask := renew && asksRenewal(renewOS, session.browser)
	if ask {
		k.asks[id] = true
	}
	k.mu.Unlock()
	if renew && !ask {
		go a.renewYouTube(context.Background(), id)
	}
}

// YouTubeRenew reads the session of id again from the browser it was
// imported from, as the user said yes to where that asks first
// (asksRenewal). It fails as an ended session's account does when the
// browser can't give it back.
func (s *Accounts) YouTubeRenew(ctx context.Context, id string) error {
	k := &s.a.youtubeKept
	k.mu.Lock()
	delete(k.asks, id)
	k.mu.Unlock()
	if err := s.a.renewYouTube(ctx, id); err != nil {
		return errSessionEnded
	}
	return nil
}

// renewYouTube reads the session of id again from its browser, within
// renewFor, and tells the windows how it went.
func (a *App) renewYouTube(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, renewFor)
	defer cancel()
	err := a.renewSession(ctx, id)
	if err != nil {
		log.Printf("mixmusic: reading the ended YouTube Music session again: %v", err)
	} else {
		log.Print("mixmusic: read the ended YouTube Music session again from its browser")
	}
	notify()
	return err
}

// renewSession reads the session of id again from the browser it was
// imported from, as YouTubeImportCookies did, and keeps the cookies read
// when YouTube Music answers them as the same Google account, by its
// address, at whichever index the browser has it now: the session goes on
// as the account and channel it used.
func (a *App) renewSession(ctx context.Context, id string) error {
	k := &a.youtubeKept
	k.mu.Lock()
	i := k.index(id)
	if i < 0 {
		k.mu.Unlock()
		return errNotSignedIn
	}
	session := k.list[i]
	k.mu.Unlock()
	browsers := browsersOn(runtime.GOOS)
	j := slices.IndexFunc(browsers, func(b cookieBrowser) bool { return b.id == session.browser })
	if j < 0 {
		return fmt.Errorf("MixMusic can't import the cookies of %q", session.browser)
	}
	home, _ := os.UserHomeDir()
	spec, err := browsers[j].spec(session.profile, runtime.GOOS, home, os.Getenv)
	if err != nil {
		return err
	}
	cookies, _, err := a.browserCookies(ctx, spec)
	if !youtube.HasSigningCookie(cookies) {
		return errors.Join(fmt.Errorf("%s holds no YouTube Music session", browsers[j].name), err)
	}
	c := a.youtubeClient()
	c.SetCookies(cookies)
	authUser := session.authUser
	if session.email != "" {
		list, err := c.Channels(ctx)
		if err != nil {
			return err
		}
		ch, ok := identityOf(list, session.email, "")
		if !ok {
			return fmt.Errorf("the session of %s doesn't reach the account of the one YouTube ended", browsers[j].name)
		}
		authUser = ch.AuthUser
	}
	c.SetAccount(authUser, session.channel)
	me, err := c.Account(ctx)
	switch {
	case err != nil:
		return err
	case session.email == "" && !strings.EqualFold(me.Name, session.name):
		// Without the address, by the name YouTube Music answered as.
		return fmt.Errorf("the session of %s answers as another account", browsers[j].name)
	}
	k.mu.Lock()
	if i = k.index(id); i < 0 {
		k.mu.Unlock()
		return errNotSignedIn // signed out of meanwhile
	}
	was := k.list[i]
	k.list[i].cookies, k.list[i].authUser = c.Cookies(), authUser
	if err := a.saveSessions(); err != nil {
		k.list[i] = was
		k.mu.Unlock()
		return err
	}
	delete(k.ended, id)
	delete(k.renewed, id)
	delete(k.asks, id)
	inUse := id == k.current
	if inUse {
		a.youtube.SetCookies(nil) // the session YouTube ended
		a.takeSession()
	}
	k.mu.Unlock()
	if inUse {
		a.mu.Lock()
		a.youtubeMe, a.profileErrs.youtube = nil, nil
		a.mu.Unlock()
		a.resolver.ForgetRefusals()
		if a.related != nil {
			a.related.clear()
		}
	}
	return nil
}

// browserName names the browser of id, as Import from a browser lists it.
func browserName(id string) string {
	for _, b := range browsersOn(runtime.GOOS) {
		if b.id == id {
			return b.name
		}
	}
	return id
}
