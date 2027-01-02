package app

// The private session (#662): while it is on, what it covers stays out of
// the user's history in MixMusic and out of the services that keep one.
// Its plays: none joins the history or the play log behind Stats, Your
// year and the Plays sort, and none goes to YouTube Music's history, as a
// play or an episode's watch time, to Last.fm, ListenBrainz, Libre.fm or
// the music server, as a scrobble, a now-playing update or a play report;
// the Discord status clears, and Home and the car's screen leave out
// Recently played (carscreen.go). A play
// counts as the session is at its count point, once: the player counts it
// as before, and the app keeps it or not then. Its searches: none joins
// the recent searches, which hide, no song named joins Identified, and
// YouTube Music is searched signed out. Likes, mixes, downloads, where
// episodes were left, the saved queue and the offline cache still keep
// what they keep, and the scrobbles queued before the session still go.
// Spotify keeps its own history of what it plays: its Web API can't start
// a private session.
//
// The session is a setting (settings.Private), which Settings › Accounts,
// the palette and the tray turn on and off, and which MixMusic ends as it
// starts, unless it's kept on after a restart.

import (
	"log"
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/locales"
)

// maxKept is how many tracks privateState.kept holds at most: the time a
// play sounded is told as it ends, long before as many others count.
const maxKept = 64

// privateState is what the app keeps of the private session: the plays it
// kept from the history, and the session as the tray's menu shows it.
type privateState struct {
	mu sync.Mutex
	// kept holds the tracks, by ID, whose play counted last during a
	// session, which kept it from the history: the time it sounded, which
	// the player tells as it ends, then amends no earlier play of the
	// track.
	kept map[string]bool
	// menuOn is the session as the tray's menu was made last: Linux keeps
	// its menu until it's made again (desktop.go).
	menuOn bool
}

// endPrivateAtStart ends the private session the last run left on, unless
// it is kept on after a restart, and reports whether it did.
func (a *App) endPrivateAtStart() bool {
	if p := a.settings.Get().Private; !p.On || p.Keep {
		return false
	}
	if err := a.settings.Update(func(s *settings.Settings) error {
		s.Private.On = false
		return nil
	}); err != nil {
		// It stays on, which keeps more private, not less.
		log.Printf("mixmusic: ending the private session of the last run: %v", err)
		return false
	}
	return true
}

// privateSession is the private session as the settings have it.
func (a *App) privateSession() settings.Private {
	if a.settings == nil {
		return settings.Private{}
	}
	return a.settings.Get().Private
}

// PlaysPrivate reports whether a private session keeps the plays private
// now: plugins read it in the player's state.
func (a *App) PlaysPrivate() bool { return a.privateSession().CoversPlays() }

// searchesPrivate reports whether a private session keeps the searches
// private now.
func (a *App) searchesPrivate() bool { return a.privateSession().CoversSearches() }

// SetPrivateSession starts the private session, or ends it, as the tray
// and the palette do; the windows hear of it as of any setting.
func (a *App) SetPrivateSession(on bool) error {
	_, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.Private.On = on })
	return err
}

// applyPrivate has what keeps the session outside the app's own records
// follow it: YouTube Music's client, which checks it just before it sends,
// and the check of the tray's menu, which Linux keeps as it was made.
func (a *App) applyPrivate(s settings.Settings) {
	if a.youtube != nil {
		a.youtube.SetPrivate(youtube.Private{Plays: s.Private.CoversPlays(), Searches: s.Private.CoversSearches()})
	}
	a.mu.Lock()
	tray := a.tray
	a.mu.Unlock()
	a.private.mu.Lock()
	stale := a.private.menuOn != s.Private.On
	a.private.mu.Unlock()
	if tray != nil && stale && runtime.GOOS == "linux" {
		tray.SetMenu(mygo.NewMenu(a.trayMenu()))
	}
}

// privateTrayItem is the check of the private session in the tray's menu.
func (a *App) privateTrayItem() *mygo.MenuItem {
	on := a.privateSession().On
	a.private.mu.Lock()
	a.private.menuOn = on
	a.private.mu.Unlock()
	return &mygo.MenuItem{Label: locales.PrivateSession(), Type: mygo.MenuItemCheckbox, Checked: on,
		// MyGo checks it, or not, before it calls Click.
		Click: func(item *mygo.MenuItem, _ *mygo.Window) {
			if err := a.SetPrivateSession(item.IsChecked()); err != nil {
				log.Printf("mixmusic: the private session: %v", err)
			}
		}}
}

// countsPlay reports whether the play of t that counts now joins the
// history: not while a private session keeps the plays. It keeps which,
// for the time the play sounded, which the player tells as it ends
// (heardCounts).
func (a *App) countsPlay(t media.Track) bool {
	private := a.PlaysPrivate()
	id := a.asSong(t).ID
	p := &a.private
	p.mu.Lock()
	defer p.mu.Unlock()
	if !private {
		delete(p.kept, id)
		return true
	}
	if p.kept == nil || len(p.kept) >= maxKept {
		p.kept = map[string]bool{}
	}
	p.kept[id] = true
	return false
}

// heardCounts reports whether the time the play of t that counted last
// sounded is kept: not when a private session kept the play.
func (a *App) heardCounts(t media.Track) bool {
	id := a.asSong(t).ID
	a.private.mu.Lock()
	defer a.private.mu.Unlock()
	return !a.private.kept[id]
}

// privateNow is np as Discord hears of it: nothing while a private session
// keeps the plays, which clears its status.
func privateNow(s settings.Settings, np NowPlaying) NowPlaying {
	if s.Private.CoversPlays() {
		return NowPlaying{}
	}
	return np
}
