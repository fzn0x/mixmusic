package app

// The YouTube Music sessions MixMusic keeps (#684). Each way of signing in
// ends with a session of Google, which may reach several Google accounts;
// Add account keeps another beside them. The client (a.youtube) signs in
// with the session in use, and as its account and channel; the others wait
// beside it, sealed in youtube-session.bin as that one is (youtubeStore),
// and never in settings.json or a backup.

import (
	"log"
	"net/http"
	"slices"
	"strconv"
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

// keepCookies keeps the cookies YouTube changed of the session in use, as
// the client reports them: of that session alone, which the client may
// have switched from since.
func (a *App) keepCookies(cookies []*http.Cookie) {
	k := &a.youtubeKept
	k.mu.Lock()
	defer k.mu.Unlock()
	i := k.index(k.current)
	if i < 0 || !youtube.SameSession(k.list[i].cookies, cookies) {
		return
	}
	k.list[i].cookies = cookies
	if err := a.saveSessions(); err != nil {
		log.Printf("mixmusic: keeping the YouTube session: %v", err)
	}
}
