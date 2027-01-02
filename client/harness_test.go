package main

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// strictUI fails the tests whose views read a signal outside a binding,
// which never follows it, or write one while a view is made. Off, they log
// where.
const strictUI = false

// shownOf holds the Testers open of each shell, which drain runs the frames
// of. Only the tests' goroutine, the main thread, reads or changes it.
var shownOf = map[*shell][]*ui.Tester{}

// The palette's colours read as numbers are black, which no test of a
// layout shows: reading one fails the test.
func init() {
	themedRead = func() { panic("a colour of the theme's palette read as numbers: take k.accentRaw") }
	// A frame is 16 ms of a Tester's clock: this is due once the one that
	// lays the dialog out is done.
	dialogShown = func(s *shell, key string) { ui.Current().After(20*time.Millisecond, func() { readDialog(s, key) }) }
}

// dialogsBroken is what readDialog found wrong with the dialogs of each
// shell, which the test's cleanup fails for.
var dialogsBroken = map[*shell][]string{}

// readDialog reads the dialog key of s as screen readers get it, by the
// rules of every window (accessRules), as the frame that opened it is done:
// so each dialog a test opens is held to them, whatever the test is about
// (#1596).
func readDialog(s *shell, key string) {
	for _, tt := range shownOf[s] {
		if !slices.ContainsFunc(laidOut(tt), func(a ui.AccessInfo) bool { return a.Role == ui.RoleDialog || a.Role == ui.RoleAlertDialog }) {
			continue
		}
		for _, why := range accessBroken(tt, false) {
			why = fmt.Sprintf("the dialog %s: %s", key, why)
			if !slices.Contains(dialogsBroken[s], why) {
				dialogsBroken[s] = append(dialogsBroken[s], why)
			}
		}
	}
}

// newTester makes a window of a size that shows view, of the shell s or of
// none (nil), and closes it as the test ends. Its clock starts now, and
// moves with its frames alone.
func newTester(t testing.TB, s *shell, view func(), w, h float32) *ui.Tester {
	t.Helper()
	if s != nil {
		s.drain()
		s.readNow()
	}
	tt := ui.NewTesterWith(view, w, h, ui.TesterOptions{Now: time.Now()})
	if s != nil {
		shownOf[s] = append(shownOf[s], tt)
		sawLoads(s)
	}
	t.Cleanup(func() {
		if s != nil {
			for _, why := range dialogsBroken[s] {
				t.Error(why)
			}
			delete(dialogsBroken, s)
			delete(shownOf, s)
			delete(loadsSeen, s)
			delete(notesSeen, s)
			delete(actionsSeen, s)
			delete(keyedSeen, s)
			delete(playGiven, s)
		}
		tt.Close()
		// The language of a Tester (SetLocale) stays until the next one: a
		// test after it would take it for the app's own.
		ui.NewTesterWith(func() {}, 1, 1, ui.TesterOptions{}).Close()
		for _, found := range []struct {
			what string
			at   []string
		}{
			{"reads a signal outside a binding", tt.Untracked()},
			{"follows nothing", tt.StaticEffects()},
			{"writes a signal while a view is made", tt.OwnedWrites()},
		} {
			for _, at := range found.at {
				if strictUI {
					t.Errorf("%s %s", at, found.what)
				} else {
					t.Logf("%s %s", at, found.what)
				}
			}
		}
	})
	return tt
}

// partTester is newTester of a part of the shell's window, which view
// makes: it has what the window's view gives its parts, the context, the
// theme and the player's memos, and is made again as the look changes.
func partTester(t testing.TB, s *shell, view func(), w, h float32) *ui.Tester {
	t.Helper()
	return newTester(t, s, func() {
		s.setCtx(ui.Current())
		ui.OnCleanup(func() { s.setCtx(nil) })
		s.mount()
		ui.DynamicOn(s.layout.Get, func(int) { view() })
	}, w, h)
}

// drain runs what the shell was given to run on the main thread, by the
// player, the app and what it fetched, and shows it in its windows.
func drain(s *shell) {
	followLoads(s)
	followPrefs(s)
	// The downloads tell the windows a few times a second at most.
	if s.kept != nil && s.kept != s.svc.Downloads.Snapshot() {
		s.keptChanged()
	}
	// The app tells the window of a backup made, or failed (refresh).
	if was := s.backups.shown; was != nil && *was != s.a.Backups().Status() {
		s.tellBackups()
	}
	sawNotes(s)
	s.drain()
	s.keepPlay()
	sawNotes(s)
	for range 3 {
		for _, tt := range shownOf[s] {
			tt.Frame()
		}
		// The player may have told of its own with the frame.
		if !s.keepPlay() {
			break
		}
	}
	sawLoads(s)
}

// redraw shows in the windows of s what a test changed itself, as the
// handler that changes it does once it is done (touch). drain leaves that
// out, so that a handler of the window that forgets it fails a test.
func redraw(s *shell) {
	s.touch()
	s.loadsChanged()
	drain(s)
}

// followPrefs tells the windows of s of the settings a control or a test
// changed, as the app tells the window that saved them (refresh).
func followPrefs(s *shell) {
	if now := s.set.Clean(); s.prefs != nil && !reflect.DeepEqual(now, s.prefs.Peek()) {
		s.prefs.Set(now)
		s.saves.Set(s.savesNow())
	}
}

// notesSeen are the notices each shell told, which its window takes as it
// shows them (told).
var notesSeen = map[*shell][]player.Notice{}

// actionsSeen and keyedSeen are notesSeen of the toasts with a button, and
// of those with an ID, in their order, each as told.
var (
	actionsSeen = map[*shell][]actionToast{}
	keyedSeen   = map[*shell][]ui.Toast{}
)

func init() {
	notesToasts = func(s *shell) {
		sawNotes(s)
		actionsSeen[s] = append(actionsSeen[s], s.actionToasts...)
		keyedSeen[s] = append(keyedSeen[s], s.keyedToasts...)
	}
}

func sawNotes(s *shell) {
	for _, n := range s.notes {
		if !slices.ContainsFunc(notesSeen[s], func(m player.Notice) bool { return m.Message == n.Message && m.Error == n.Error }) {
			notesSeen[s] = append(notesSeen[s], n)
		}
	}
}

// holdLoads holds what the pages ask of the services from now on, until
// release starts it, or for the whole test.
func holdLoads(t testing.TB) (release func()) {
	var held []func()
	was := startLoad
	startLoad = func(ask func()) { held = append(held, ask) }
	t.Cleanup(func() { startLoad = was })
	return func() {
		startLoad = was
		for _, ask := range held {
			go ask()
		}
		held = nil
	}
}

// readAgain is whether l is asked again since the test made it, or will
// be as the page showing it next reads it.
func readAgain[T any](l *loaded[T]) bool { return l.again || l.asks > 0 }

// cacheGiven are the offline caches tests gave shells (setCache).
var cacheGiven = map[*shell]*stream.CacheSnapshot{}

// setArtColor shows color as the colour of the cover that plays, as
// followArtwork does once it reads it.
func setArtColor(s *shell, color string) {
	s.artColor = color
	k := s.lk
	s.look.Set(&k)
}

// setCache has the window hold what the offline cache snap holds, in
// place of the app's.
func setCache(s *shell, snap *stream.CacheSnapshot) {
	cacheGiven[s] = snap
	s.cacheSnap = snap
	s.cacheNow.Set(snap)
}

// loadsSeen are the loads each shell's windows showed last.
var loadsSeen = map[*shell]map[string]any{}

// sawLoads keeps the loads the windows of s show now.
func sawLoads(s *shell) {
	if len(shownOf[s]) > 0 {
		loadsSeen[s] = maps.Clone(s.loads)
	}
}

// followLoads tells the windows of s of the loads a test put in s.loads
// itself since they showed, as an answer does.
func followLoads(s *shell) {
	was, ok := loadsSeen[s]
	if !ok || maps.Equal(was, s.loads) {
		return
	}
	for key, l := range was {
		if l, ok := l.(interface{ changed() }); ok && any(l) != s.loads[key] {
			l.changed()
		}
	}
	s.loadsChanged()
	s.touch()
}

// readNow reads what the player, the downloads and the cache hold now, as
// what follows them does once they tell of a change.
func (s *shell) readNow() {
	if playGiven[s] == nil {
		s.playChanged()
	}
	s.keptChanged()
	s.readCache()
}

// readCache reads what the offline cache holds now, or what a test gave in
// its place: the app's own tells of its first scan whenever that ends.
func (s *shell) readCache() {
	if snap, ok := cacheGiven[s]; ok {
		setCache(s, snap)
		return
	}
	s.cacheChanged()
}

// followAll has the shell follow the player and the app as its window does
// (follow), but the settings, which the tests change themselves (setPref),
// and the downloads, which drain reads: they tell on a timer of their own, up
// to a quarter of a second late, which asked windows at rest for a frame.
func (s *shell) followAll(t testing.TB) {
	for _, stop := range []func(){
		s.followPlayer(),
		s.followLyricsTiming(),
		s.followLyricsPicks(),
		s.svc.System.WatchCache(func() { s.update(s.readCache) }),
		s.svc.LocalFiles.Watch(func() { s.update(s.localChanged) }),
		s.followLibrary(),
		s.followMetered(s.a),
		s.a.OnIdentify(func() { s.update(s.identifyChanged) }),
		s.followCast(),
		s.followQuality(),
		s.followRemote(),
		s.followRooms(),
		s.followOutput(),
		s.followDevices(),
		s.followExclusive(),
	} {
		t.Cleanup(stop)
	}
}

// setPref changes the shell's settings by f, as a page's handlers do
// before they save them. Tests change them by it alone, as the window
// follows them by a signal.
func (s *shell) setPref(f func(st *settings.Settings)) {
	f(&s.set)
	s.prefs.Set(s.set.Clean())
	s.saves.Set(s.savesNow())
	s.touch()
}

// setPlay shows the player at st, and editPlay at its state as f changes
// it, alike.
func (s *shell) setPlay(st player.State) {
	if s.play == nil { // a shell of no window
		s.newSignals()
	}
	s.st = st
	s.play.Set(st)
	s.pos.Set(st.Position)
	playGiven[s] = &st
}

// keepPlay gives s what its test gave it to play again, once the player told
// of its own in its place, as while it starts: it reports whether it had.
func (s *shell) keepPlay() bool {
	st := playGiven[s]
	if st == nil || reflect.DeepEqual(s.st, *st) {
		return false
	}
	s.setPlay(*st)
	return true
}

// playGiven are the shells whose test gave them what plays (setPlay), in
// place of what the player plays, until it settles.
var playGiven = map[*shell]*player.State{}

func (s *shell) editPlay(f func(st *player.State)) {
	s.keepPlay()
	st := s.st
	f(&st)
	s.setPlay(st)
}

// pt is the point at x and y of a window.
func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// clickWith clicks what shows or is labeled label holding mods, as a
// Shift-click.
func clickWith(tt *ui.Tester, mods ui.Modifiers, label string) error {
	tt.HoldModifiers(mods)
	defer tt.HoldModifiers(0)
	return tt.Click(label)
}

// typeKey presses key as a keyboard types it: the key goes down, its text
// comes, and the key goes up.
func typeKey(tt *ui.Tester, mods ui.Modifiers, key ui.Key, text string) {
	tt.KeyPress(mods, key)
	tt.Type(text)
	tt.KeyRelease(mods, key)
}

// setOffer has the window offer the new version r, or none (nil).
func (s *shell) setOffer(r *app.Release) {
	s.offer = r
	s.offering.Set(r)
}

// inWindow returns what read gives in the shell's window, as its handlers
// read it: what depends on the window's size, which nothing outside knows.
func inWindow[T any](s *shell, read func() T) (v T) {
	s.update(func() { v = read() })
	drain(s)
	return v
}

// drawnMenu returns the items of the menu drawn in the window, as a phone's
// show (phonemenus.go), which Tester.Menu, the system's, doesn't tell; nil
// while none shows.
func drawnMenu(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		switch a.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			out = append(out, a.Name)
		}
	}
	return out
}

// chooseDrawn chooses the item of drawnMenu named name.
func chooseDrawn(t *testing.T, s *shell, tt *ui.Tester, name string) {
	t.Helper()
	if menu := drawnMenu(tt); !slices.Contains(menu, name) {
		t.Fatalf("no %q in the menu: %q", name, menu)
	}
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	drain(s)
	tt.Frame()
}
