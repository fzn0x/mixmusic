package app

// Downloads on an SD card (#1440): an Android phone or tablet keeps them in
// MixMusic's own storage at first, and the user may keep them instead on
// its SD card, or a USB drive, in the folder Android gives the app there
// (internal/phonefiles): it needs no permission, Android 11 and later keep
// other apps out of it, and the app's removal deletes it. They move as a
// computer's do to another folder, with the offline cache while it's
// merged with them, and the settings keep the card's folder as
// DownloadsFolder.
//
// A card that goes, ejected, taken out or not mounted yet as the phone
// starts, holds the downloads, and deletes nothing: they come back with it
// (downloads.Manager.SetAway and Reach). An eject closes the files
// MixMusic has open there before Android unmounts it, which ends an app
// that keeps any.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/phonefiles"
	"github.com/fzn0x/mixmusic/locales"
)

// cardSpare is the room a move leaves free on the storage the downloads
// move to, beyond what they take.
const cardSpare = 64 << 20

// cardFolder is the folder of the downloads on a card: in the app's own
// folder there.
const cardFolder = "downloads"

// cards is what the app keeps of the removable storage: the module, made
// at its first use, as the module can't load while Go starts, and the
// volumes found last.
type cards struct {
	once    sync.Once
	storage phonefiles.Storage
	sub     io.Closer

	mu sync.Mutex
	// ejects counts the ejects of each card, by its root, so that a mount
	// handled late lifts no hold of an eject that came after it.
	ejects map[string]uint64
	// move is the move of the downloads, or of the cache merged with them,
	// under way, nil when none is.
	move     *cardMove
	volumes  []phonefiles.Volume
	free     int64 // this device's, -1 unknown
	read     bool  // once read, and reading while it reads
	reading  bool
	watchers []*func()
}

// cardStorage is the removable storage, nil where there's none to have:
// on computers, iPhones and iPads.
func (a *App) cardStorage() phonefiles.Storage {
	if a.opts.Cards != nil {
		return a.opts.Cards
	}
	c := &a.cards
	c.once.Do(func() {
		if runtime.GOOS != "android" {
			return
		}
		s, err := phonefiles.NewStorage()
		if err != nil {
			log.Printf("mixmusic: the SD cards: %v", err)
			return
		}
		c.storage = s
	})
	return c.storage
}

// watchCards follows the cards as they go and come back, once MixMusic
// started: a card mounted meanwhile, as some seconds after the phone
// starts, brings the downloads on it back at once.
func (a *App) watchCards() {
	s := a.cardStorage()
	if s == nil {
		return
	}
	sub := s.OnChange(a.cardChanged)
	a.mu.Lock()
	a.cards.sub = sub
	a.mu.Unlock()
	if a.opts.Cards == nil {
		// A broadcast held while Android froze MixMusic comes as it wakes;
		// this checks again all the same.
		mygo.Power.OnResume(func() { go a.reachCards() })
	}
	go a.reachCards()
}

// stopCards stops following the cards.
func (a *App) stopCards() {
	a.mu.Lock()
	sub := a.cards.sub
	a.cards.sub = nil
	a.mu.Unlock()
	if sub != nil {
		sub.Close()
	}
}

// reachCards reads the cards again, and checks the downloads' folder.
func (a *App) reachCards() {
	a.downloads.Reach()
	a.readCards()
}

// cardChanged takes in a card mounted, or going: ejected, unmounted or
// taken out. One going that holds the downloads, or the offline cache,
// has them let go of it at once, before Android unmounts it.
func (a *App) cardChanged(root string, mounted bool) {
	dl := a.downloads
	if mounted {
		// Beside the main thread, which Android tells it on: the
		// downloads read their index again. The ejects are counted here,
		// on the thread that takes them in, so that none that comes
		// while the mount is handled is undone.
		go a.cardMounted(root, a.cardEjects(root), dl.Aways())
		return
	}
	// What goes before Android unmounts it, and reads or writes nothing
	// there: a move from or to it stops, and takes back what it did, then
	// the cache lets go of the files it serves and writes there, and those
	// it copies into the downloads there, then the downloads of theirs,
	// before they forget which files are theirs.
	a.stopMoveOn(root)
	here := under(dl.Folder(), root)
	c := &a.cards
	c.mu.Lock()
	if c.ejects == nil {
		c.ejects = map[string]uint64{}
	}
	c.ejects[filepath.Clean(root)]++
	if here || under(a.cache.Folder(), root) {
		a.cache.SetAway(root, true)
	}
	c.mu.Unlock()
	if here {
		dl.SetAway(true)
	} else {
		// Another card, or this one by another name: a folder that went
		// is held all the same.
		go dl.Reach()
	}
	go a.readCards()
}

// cardMounted takes in a card mounted at root, after ejects of it, as
// cardEjects counted them, and the downloads' Aways: the downloads on it come back, those it ejected
// first, and those of a folder that went, as at a start. The downloads
// first, so that the cache that comes back knows which of the files it
// shares with them are theirs. An eject that came since, as of a USB drive
// that comes and goes, keeps its holds.
func (a *App) cardMounted(root string, ejects, aways uint64) {
	dl := a.downloads
	c := &a.cards
	// Another card's mount leaves the eject of this one as it is.
	if under(dl.Folder(), root) && a.cardEjects(root) == ejects {
		dl.BackAfter(aways)
	}
	dl.Reach()
	c.mu.Lock()
	if c.ejects[filepath.Clean(root)] == ejects {
		a.cache.SetAway(root, false)
	}
	c.mu.Unlock()
	a.readCards()
}

// cardEjects counts the ejects of the card at root.
func (a *App) cardEjects(root string) uint64 {
	c := &a.cards
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ejects[filepath.Clean(root)]
}

// ErrCardWent is why the downloads, or the offline cache merged with them,
// didn't move: the SD card or the USB drive they moved from or to was
// ejected or taken out meanwhile.
var ErrCardWent = errors.New("the card the downloads moved from or to went")

// cardMove is a move of the downloads, or of the offline cache merged with
// them, under way, from and to its folders, which an eject of a card that
// holds either stops: cancel ends it, and the move takes back what it did,
// as of any move that fails.
type cardMove struct {
	from, to string
	cancel   context.CancelFunc
	went     bool
}

// watchCardMove has an eject of the card that holds from or to stop a move,
// under ctx: done takes the move's error, and returns it as ErrCardWent
// too when the card went.
func (a *App) watchCardMove(ctx context.Context, from, to string) (_ context.Context, done func(error) error) {
	ctx, cancel := context.WithCancel(ctx)
	mv := &cardMove{from: from, to: to, cancel: cancel}
	c := &a.cards
	c.mu.Lock()
	c.move = mv
	c.mu.Unlock()
	return ctx, func(err error) error {
		c.mu.Lock()
		if c.move == mv {
			c.move = nil
		}
		went := mv.went
		c.mu.Unlock()
		cancel()
		if went && err != nil {
			return fmt.Errorf("%w: %w", ErrCardWent, err)
		}
		return err
	}
}

// stopMoveOn stops the move of the downloads, or of the cache, from or to
// a folder on root, a card that goes.
func (a *App) stopMoveOn(root string) {
	c := &a.cards
	c.mu.Lock()
	mv := c.move
	if mv != nil && (under(mv.from, root) || under(mv.to, root)) {
		mv.went = true
	} else {
		mv = nil
	}
	c.mu.Unlock()
	if mv != nil {
		mv.cancel()
	}
}

// under reports whether folder is root or in it.
func under(folder, root string) bool {
	return sameFolder(folder, root) || insideFolder(folder, root)
}

// readCards reads the volumes mounted, and this device's free space, in
// the background: the windows read what it found.
func (a *App) readCards() {
	s := a.cardStorage()
	if s == nil {
		return
	}
	vols, err := s.Volumes()
	if err != nil {
		log.Printf("mixmusic: reading the SD cards: %v", err)
		vols = nil
	}
	free, err := s.Free(a.opts.DataDir)
	if err != nil {
		free = -1
	}
	c := &a.cards
	c.mu.Lock()
	c.volumes, c.free, c.read, c.reading = vols, free, true, false
	fns := c.watchers
	c.mu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// watchPlaces has fn told when the cards change, until cancel.
func (a *App) watchPlaces(fn func()) (cancel func()) {
	c := &a.cards
	f := &fn
	c.mu.Lock()
	c.watchers = append(slices.Clone(c.watchers), f)
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		c.watchers = slices.DeleteFunc(slices.Clone(c.watchers), func(g *func()) bool { return g == f })
		c.mu.Unlock()
	}
}

// DownloadPlace is where the downloads may be kept: this device's own
// storage, or a card.
type DownloadPlace struct {
	// Card is the card's name, as the system gives it, in the user's
	// language: "" for this device.
	Card string
	// Folder is the folder of the downloads there: "" for a card that
	// isn't in.
	Folder string
	// Free is how many bytes it has free, as last read: -1 when unknown.
	Free int64
	// Here is set for the place the downloads are in now.
	Here bool
	// Away is set for the card the downloads are on, which isn't in.
	Away bool
}

// Places returns where the downloads may be kept, this device first, as
// last read: nil but where a card is in, or holds the downloads, so that
// the settings show no choice of one place. Reading takes no time: the
// cards are read in the background, and Watch tells when they change.
func (d *Downloads) Places() []DownloadPlace {
	a := d.a
	if a.cardStorage() == nil {
		return nil
	}
	c := &a.cards
	c.mu.Lock()
	vols, free, read := c.volumes, c.free, c.read
	first := !read && !c.reading
	if first {
		c.reading = true
	}
	c.mu.Unlock()
	if first {
		go a.readCards()
	}
	if !read {
		return nil
	}
	cur, def := d.Folder(), d.Default()
	places := []DownloadPlace{{Folder: def, Free: free, Here: sameFolder(cur, def)}}
	here := places[0].Here
	for _, v := range vols {
		dir := filepath.Join(v.Folder, cardFolder)
		// Android names each volume; its ID stands in should one have none.
		name := cmp.Or(v.Name, v.ID, "SD")
		p := DownloadPlace{Card: name, Folder: dir, Free: v.Free, Here: sameFolder(cur, dir)}
		here = here || p.Here
		places = append(places, p)
	}
	if !here {
		places = append(places, DownloadPlace{Free: -1, Here: true, Away: true})
	}
	if len(places) == 1 {
		return nil
	}
	return places
}

// NoRoomError is why the downloads can't move to a place: it has Free
// bytes free, and they need Need, the room a move leaves with theirs.
type NoRoomError struct {
	Place      DownloadPlace
	Free, Need int64
}

func (e *NoRoomError) Error() string {
	return fmt.Sprintf("there isn't room for the downloads: %d bytes free, and they need %d", e.Free, e.Need)
}

// errPlaceAway is why the downloads can't move to a card that isn't in.
var errPlaceAway = errors.New("the card isn't in")

// MoveTo moves the downloads to p, telling progress how many of their
// bytes moved, once it has room for them, and the offline cache's while
// it's merged with them, and returns the folder they are in then, which
// the settings keep as DownloadsFolder: "" for this device's. A card gets
// a .nomedia file, so that no media library of an older Android lists the
// downloads as songs of the phone.
func (d *Downloads) MoveTo(ctx context.Context, p DownloadPlace, progress func(done, total int64)) (string, error) {
	if p.Away || p.Folder == "" {
		return "", errPlaceAway
	}
	a := d.a
	if s := a.cardStorage(); s != nil {
		need := a.downloads.Status().Bytes
		if a.settings.Get().Clean().CacheWithDownloads && a.cache != nil {
			bytes, _ := a.cache.Usage()
			need += bytes
		}
		// The room they need is said with the room a move leaves.
		if free, err := s.Free(p.Folder); err == nil && need+cardSpare > free {
			return "", &NoRoomError{Place: p, Free: free, Need: need + cardSpare}
		}
	}
	if p.Card != "" {
		if err := os.WriteFile(filepath.Join(filepath.Dir(p.Folder), ".nomedia"), nil, 0o644); err != nil {
			log.Printf("mixmusic: hiding the downloads from the media library: %v", err)
		}
	}
	got, err := d.move(ctx, p.Folder, true, progress)
	go a.readCards()
	return got, err
}

// downloadsProblem says why the downloads of st wait, whose folder can't
// be used: on a phone, a tablet or a TV, with no path, and of a folder
// other than its own, as the SD card or the USB drive they are on that
// isn't in, and of its own, as this device's.
func downloadsProblem(st downloads.Status) string {
	if st.HoldKind == downloads.HoldFolder && len(st.HoldArgs) > 1 {
		if onPhone {
			// The error's words without the paths of its files.
			return locales.DownloadsHoldUnreadableDevice(st.HoldArgs[len(st.HoldArgs)-1])
		}
		return locales.DownloadsHoldUnreadable(st.HoldArgs[0], st.HoldArgs[1])
	}
	switch {
	case onPhone && st.Chosen:
		return locales.DownloadsHoldCardOut()
	case onPhone:
		return locales.DownloadsHoldUnreachableDevice()
	}
	return locales.DownloadsHoldUnreachable(st.Folder)
}
