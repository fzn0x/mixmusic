package app

// What a car's screen lists of MixMusic, as Android Auto shows it (#1919):
// the tracks after the one that plays, in the queue's order, and the songs
// played last, each of which a tap there plays, through the phone's media
// session (internal/phoneaudio's CarScreen.kt). The session keeps the lists
// it was shown last, for a car that connects before MixMusic starts.

import (
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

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
	// carQueued and carRecently start the IDs of the two lists' items: a
	// queue entry's run (carRun), UID and track's ID, a recent track's ID.
	// The UIDs are new at each start: the track's ID finds the entry that
	// a car chose from the lists the phone kept from the run before.
	carQueued   = "q:"
	carRecently = "r:"
)

// carRun tells the lists of this run from those the phone kept of the run
// before, whose UIDs name no entry now.
var carRun = strconv.FormatInt(time.Now().UnixNano(), 36)

// carEntry is the ID of the queue's entry it on the car's screen.
func carEntry(it player.Item) string {
	return carQueued + carRun + ":" + it.UID + ":" + it.Track.ID
}

// carLists is what the car's screen was shown last.
type carLists struct {
	mu    sync.Mutex
	shown *nowplaying.Browse
	// pending is set while a goroutine is on its way to show the lists,
	// which going waits for.
	pending atomic.Bool
	going   sync.WaitGroup
}

// startCar has the phone's media controls listen from the start, as a car
// may have started MixMusic with no window to ask it for a track, and the
// car's screen follow p.
func (a *App) startCar(p *player.Player) {
	a.controls.mu.Lock()
	a.controls.early = true
	a.controls.mu.Unlock()
	a.showControls()
	a.followCar(p)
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
// own, off the player's and the settings' way: the changes that come
// meanwhile show once.
func (a *App) carChanged() {
	if !carScreen || !a.car.pending.CompareAndSwap(false, true) {
		return
	}
	a.car.going.Add(1)
	go func() {
		defer a.car.going.Done()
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
	// A private session keeps the plays out of Recently played, as Home
	// does (private.go).
	var recent []media.Track
	if !a.PlaysPrivate() {
		recent = a.library.RecentTracks(carRecent)
	}
	b := carBrowse(p.State(), recent)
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
// most carUpNext, and recent, under the names the app shows them by, and
// the current entry.
func carBrowse(st player.State, recent []media.Track) nowplaying.Browse {
	b := nowplaying.Browse{UpNextName: locales.PanelUpNext(), RecentName: locales.HomeShelfRecent()}
	for i := max(st.Index+1, 0); i < len(st.Queue) && len(b.UpNext) < carUpNext; i++ {
		if it := st.Queue[i]; it.Skip == "" {
			b.UpNext = append(b.UpNext, carItem(carEntry(it), it.Track))
		}
	}
	if cur, ok := st.Current(); ok {
		it := carItem(carEntry(cur), cur.Track)
		b.Current = &it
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
// of that UID, or, from lists the phone kept from the run before, the
// first after the current one of that track, else any; or the tracks
// played last from the one of that ID, as Home's Recently played plays
// them. An entry of this run that went meanwhile plays nothing.
func (a *App) playCarItem(id string) {
	p := a.goPlayer.Load()
	if p == nil {
		return
	}
	if rest, ok := strings.CutPrefix(id, carQueued); ok {
		run, rest, _ := strings.Cut(rest, ":")
		uid, tid, _ := strings.Cut(rest, ":")
		if run == carRun {
			// The player finds it by its UID, where it is then, if it's
			// still there.
			p.PlayEntry(uid)
			return
		}
		st := p.State()
		found := ""
		for i, it := range st.Queue {
			switch {
			case it.UID == uid:
				// The player finds it again by its UID, where it is then.
				p.PlayEntry(uid)
				return
			case found == "" && tid != "" && it.Track.ID == tid && i > st.Index:
				found = it.UID
			}
		}
		if found == "" {
			for _, it := range st.Queue {
				if tid != "" && it.Track.ID == tid {
					found = it.UID
					break
				}
			}
		}
		if found != "" {
			p.PlayEntry(found)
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
