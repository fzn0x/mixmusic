package app

// What a car's screen lists of MixMusic, as Android Auto shows it (#1919):
// the tracks after the one that plays, in the queue's order, and the songs
// played last, each of which a tap there plays, through the phone's media
// session (internal/phoneaudio's CarScreen.kt). The session keeps the lists
// it was shown last, for a car that connects before MixMusic starts.

import (
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// carScreen is set where a car's screen lists MixMusic: on Android, whose
// session Android Auto reaches. The media controls open there as the
// player starts, not with the first track, since a car may start MixMusic
// with no window to ask for one. Tests set it.
var carScreen = runtime.GOOS == "android"

const (
	// carUpNext is how many of the tracks after the one that plays the
	// car's screen lists.
	carUpNext = 100
	// carRecent is how many of the tracks played last it lists.
	carRecent = 50
	// carQueued and carRecently start the IDs of the two lists' items:
	// a queue entry's UID, a recent track's ID.
	carQueued   = "q:"
	carRecently = "r:"
)

// carLists is what the car's screen was shown last.
type carLists struct {
	mu    sync.Mutex
	shown *nowplaying.Browse
	// pending is set while a goroutine is on its way to show the lists.
	pending atomic.Bool
}

// followCar has the car's screen follow p's queue, and shows it the lists
// now.
func (a *App) followCar(p *player.Player) {
	p.Subscribe(func(e player.Event) {
		if e == player.TrackChange || e == player.QueueChange {
			a.carChanged()
		}
	})
	a.carChanged()
}

// carChanged shows the car's screen its lists anew, on a goroutine of its
// own, as the library reads the tracks played last from the disk: the
// changes that come meanwhile show once.
func (a *App) carChanged() {
	if !carScreen || !a.car.pending.CompareAndSwap(false, true) {
		return
	}
	go func() {
		a.car.pending.Store(false)
		a.showCar()
	}()
}

// showCar shows the car's screen the lists as they are now, once they
// changed.
func (a *App) showCar() {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	show := carControls(a)
	if show == nil {
		return
	}
	a.car.mu.Lock()
	defer a.car.mu.Unlock()
	b := carBrowse(p.State(), a.library.RecentTracks(carRecent))
	if a.car.shown != nil && reflect.DeepEqual(*a.car.shown, b) {
		return
	}
	a.car.shown = &b
	show(b)
}

// carControls returns what shows the car's screen its lists, the phone's
// media controls, or nil before they open: a variable for tests, which
// open none.
var carControls = func(a *App) func(nowplaying.Browse) {
	a.controls.mu.Lock()
	defer a.controls.mu.Unlock()
	if a.controls.c == nil {
		return nil
	}
	return a.controls.c.Browse
}

// carBrowse is what the car's screen lists of st and the tracks played
// last: the entries after the current one the queue doesn't pass over, at
// most carUpNext, and recent, under the names the app shows them by.
func carBrowse(st player.State, recent []media.Track) nowplaying.Browse {
	b := nowplaying.Browse{UpNextName: locales.PanelUpNext(), RecentName: locales.HomeShelfRecent()}
	for i := max(st.Index+1, 0); i < len(st.Queue) && len(b.UpNext) < carUpNext; i++ {
		if it := st.Queue[i]; it.Skip == "" {
			b.UpNext = append(b.UpNext, carItem(carQueued+it.UID, it.Track))
		}
	}
	for _, t := range recent {
		b.Recent = append(b.Recent, carItem(carRecently+t.ID, t))
	}
	return b
}

// carItem is t as the car's screen lists it, by id.
func carItem(id string, t media.Track) nowplaying.BrowseItem {
	it := nowplaying.BrowseItem{ID: id, Title: t.Title}
	for _, artist := range t.Artists {
		it.Artists = append(it.Artists, artist.Name)
	}
	if t.Album != nil {
		it.Album = t.Album.Name
	}
	return it
}

// playCarItem plays the item id the car's screen chose: the queue's entry
// of that UID, or the tracks played last from the one of that ID, as Home's
// Recently played plays them. One that went meanwhile plays nothing.
func (a *App) playCarItem(id string) {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	if uid, ok := strings.CutPrefix(id, carQueued); ok {
		for i, it := range p.State().Queue {
			if it.UID == uid {
				p.PlayAt(i)
				return
			}
		}
		return
	}
	if tid, ok := strings.CutPrefix(id, carRecently); ok {
		recent := a.library.RecentTracks(carRecent)
		for i, t := range recent {
			if t.ID == tid {
				p.PlayTracks(recent, i)
				return
			}
		}
	}
}
