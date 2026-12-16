package app

// The YouTube Music sessions MixMusic keeps (#684). Each way of signing in
// ends with a session of Google, which may reach several Google accounts;
// Add account keeps another beside them. The client (a.youtube) signs in
// with the session in use, and as its account and channel; the others wait
// beside it, sealed in youtube-session.bin as that one is (youtubeStore),
// and never in settings.json or a backup.

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

// youtubeKept is what MixMusic keeps of the YouTube Music sessions while
// it runs, as youtubeStore keeps it on disk. mu is held while the sessions
// change and are saved, and while the client takes the one in use: what is
// on disk and what the client signs in with agree.
type youtubeKept struct {
	mu sync.Mutex
	youtubeSessions
	// formerChannel is the brand channel settings.json kept before #684,
	// as MixMusic read it at start, and formerKey tells whether the file
	// had the key (settings.FormerYouTubeChannel).
	formerChannel string
	formerKey     bool
	// ended are the sessions YouTube ended, by id, as MixMusic found them
	// ended since it started: each stays kept, marked, until it's signed
	// out of or in again, or read again from its browser, and the others go
	// on. renewed are the imported ones read again since they ended, once,
	// and asks those that wait for the user's yes to be (youtube_renew.go).
	ended, renewed, asks map[string]bool
}

// clone is a copy of k whose list the caller may change.
func (k youtubeSessions) clone() youtubeSessions {
	k.list = slices.Clone(k.list)
	return k
}

// inUse returns the session in use, and false while none is kept.
func (k youtubeSessions) inUse() (youtubeSession, bool) {
	if i := k.index(k.current); i >= 0 {
		return k.list[i], true
	}
	return youtubeSession{}, false
}

// youtubeSessionsNow returns a copy of the sessions kept.
func (a *App) youtubeSessionsNow() youtubeSessions {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.clone()
}

// saveSessions keeps the sessions on disk; none left, it clears the store.
// The caller holds a.youtubeKept.mu.
func (a *App) saveSessions() error {
	k := &a.youtubeKept
	if len(k.list) == 0 {
		return a.youtubeStore.Clear()
	}
	return a.youtubeStore.Save(k.youtubeSessions)
}

// takeSession has the client sign in with the session in use, as its
// account and channel, or sign out with none. The caller holds
// a.youtubeKept.mu.
func (a *App) takeSession() {
	s, ok := a.youtubeKept.inUse()
	if !ok {
		a.youtube.SetCookies(nil)
		return
	}
	if !youtube.SameSession(a.youtube.Cookies(), s.cookies) {
		a.youtube.SetCookies(s.cookies)
	}
	a.youtube.SetAccount(s.authUser, s.channel)
}

// YouTubeInUse names the session in use, with the account and the channel
// it uses YouTube Music as, which the windows' pages are of: it changes as
// they do. It is "" while none is kept.
func (s *Accounts) YouTubeInUse() string {
	k := &s.a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	session, ok := k.inUse()
	if !ok {
		return ""
	}
	return session.id + "|" + strconv.Itoa(session.authUser) + "|" + session.channel
}

// keepCookies keeps the cookies YouTube changed of the session of id, ""
// for the one in use, as a client reports them: of that session alone,
// which the client may have switched from since.
func (a *App) keepCookies(id string, cookies []*http.Cookie) {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	i := k.index(cmp.Or(id, k.current))
	if i < 0 || !youtube.SameSession(k.list[i].cookies, cookies) {
		return
	}
	k.list[i].cookies = cookies
	if err := a.saveSessions(); err != nil {
		log.Printf("mixmusic: keeping the YouTube session: %v", err)
	}
}

// sessionClient returns a client of its own signed in with session, as its
// account and channel, to ask YouTube Music of a session other than the
// one in use: the cookies YouTube changes stay with the session.
func (a *App) sessionClient(session youtubeSession) *youtube.Client {
	c := a.youtubeClient()
	c.SetCookies(session.cookies)
	c.SetAccount(session.authUser, session.channel)
	c.OnCookies = func(cookies []*http.Cookie) { a.keepCookies(session.id, cookies) }
	return c
}

// sessionNamed keeps name, as YouTube Music answered the session in use,
// as the name of the account or channel it uses.
func (a *App) sessionNamed(name string) {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	if i := k.index(k.current); i >= 0 && name != "" && k.list[i].name != name {
		k.list[i].name = name
		if err := a.saveSessions(); err != nil {
			log.Printf("mixmusic: keeping the YouTube session: %v", err)
		}
	}
}

// youtubeEnded reports whether YouTube ended the session of id.
func (a *App) youtubeEnded(id string) bool {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.ended[id]
}

// sessionRead keeps what list, the channels of the session of id, tells
// of the account or channel it uses: its name and its account's address,
// which name it while YouTube isn't asked.
func (a *App) sessionRead(id string, list []youtube.AccountChannel) {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	i := k.index(id)
	if i < 0 {
		return
	}
	s := &k.list[i]
	for _, ch := range list {
		if ch.AuthUser != s.authUser || ch.PageID != s.channel || ch.Unswitchable {
			continue
		}
		email := cmp.Or(accountEmail(list, s.authUser), s.email)
		if ch.Name == s.name && email == s.email {
			return
		}
		s.name, s.email = ch.Name, email
		if err := a.saveSessions(); err != nil {
			log.Printf("mixmusic: keeping the YouTube session: %v", err)
		}
		return
	}
}

// accountEmail returns the address of the Google account of index
// authUser, as the list of a session's channels tells it, "" when it
// doesn't.
func accountEmail(list []youtube.AccountChannel, authUser int) string {
	for _, ch := range list {
		if ch.AuthUser == authUser && ch.Email != "" {
			return ch.Email
		}
	}
	return ""
}

// reaches reports whether the list of a session's channels holds one of
// the Google account of email.
func reaches(list []youtube.AccountChannel, email string) bool {
	return email != "" && slices.ContainsFunc(list, func(ch youtube.AccountChannel) bool { return strings.EqualFold(ch.Email, email) })
}

// identityOf returns, of the list of a session's channels, the one of the
// Google account of email, by its address, that is the brand channel of
// pageID, or the account itself with "": what a session used, as another
// session of the same account lists it, whose index may differ.
func identityOf(list []youtube.AccountChannel, email, pageID string) (youtube.AccountChannel, bool) {
	for _, ch := range list {
		if email != "" && strings.EqualFold(ch.Email, email) && ch.PageID == pageID && !ch.Unswitchable {
			return ch, true
		}
	}
	return youtube.AccountChannel{}, false
}

// YouTubeSession is a YouTube Music session MixMusic keeps, as Settings ›
// Accounts lists them, each with its own Sign out (#684).
type YouTubeSession struct {
	ID string `json:"id"`
	// Name names the account or channel it uses, and Email that account's
	// address, as last read.
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	// Current is set for the session in use, and Ended for one YouTube
	// ended.
	Current bool `json:"current,omitempty"`
	Ended   bool `json:"ended,omitempty"`
	// Browser names the browser an imported session was read from, which
	// MixMusic reads again once YouTube ends it, and AsksRenew is set while
	// it waits for the user's yes to (YouTubeRenew).
	Browser   string `json:"browser,omitempty"`
	AsksRenew bool   `json:"asksRenew,omitempty"`
}

// youtubeSessionList lists the sessions kept, as the windows show them.
func (a *App) youtubeSessionList() []YouTubeSession {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	list := make([]YouTubeSession, len(k.list))
	for i, s := range k.list {
		list[i] = YouTubeSession{ID: s.id, Name: s.name, Email: s.email, Current: s.id == k.current, Ended: k.ended[s.id], AsksRenew: k.asks[s.id]}
		if s.browser != "" {
			list[i].Browser = browserName(s.browser)
		}
	}
	return list
}

// YouTubeSessionLogout signs MixMusic out of the session of id alone,
// which it forgets; the others stay (#684). Of the session in use, the
// first of those left that YouTube didn't end is used then, as the account
// and channel it used. The last one left signs out as YouTubeLogout does.
func (s *Accounts) YouTubeSessionLogout(ctx context.Context, id string) error {
	a := s.a
	k := &a.youtubeKept
	k.mu.Lock()
	i := k.index(id)
	switch {
	case i < 0:
		k.mu.Unlock()
		return nil
	case len(k.list) == 1:
		k.mu.Unlock()
		return s.YouTubeLogout(ctx)
	}
	was := k.clone()
	inUse := id == k.current
	k.list = slices.Delete(k.list, i, i+1)
	if inUse {
		next := slices.IndexFunc(k.list, func(s youtubeSession) bool { return !k.ended[s.id] })
		k.current = k.list[max(next, 0)].id
	}
	if err := a.saveSessions(); err != nil {
		k.youtubeSessions = was
		k.mu.Unlock()
		return err
	}
	delete(k.ended, id)
	delete(k.renewed, id)
	delete(k.asks, id)
	if inUse {
		a.youtube.SetCookies(nil) // what the session before was told
		a.takeSession()
	}
	k.mu.Unlock()
	if inUse {
		a.mu.Lock()
		a.youtubeMe, a.profileErrs.youtube = nil, nil
		a.mu.Unlock()
		a.resolver.ForgetRefusals()
		a.resolver.ForgetAccountStreams()
		if a.related != nil {
			a.related.clear()
		}
	}
	notify()
	return nil
}
