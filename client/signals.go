package main

import (
	"reflect"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// signals are what the main window shows that changes, as MyGo 1.0 follows
// it: a view runs once, and only what reads a signal in a binding (a
// property given a function, Show, For, Dynamic, a Watch) follows it. The
// shell's plain fields stay what handlers work with; the signals are set
// beside them, on the main thread.
type signals struct {
	// look is the look, set as restyle makes it again; layout counts the
	// looks whose measures, faces or colours changed: the window is made
	// again then, and reads the look's plain fields as they are (s.lk).
	// The accent alone changes in place, through the theme's palette
	// (tokenAccent). inks counts the looks of a phone that changed their
	// colours alone: what shows is made again, and the pages' view stays
	// (inked).
	look   *ui.Signal[*look]
	layout *ui.Signal[int]
	inks   *ui.Signal[int]
	// prefs is the settings, as refresh read them last; outerPrefs counts
	// the changes of them that the window's controls didn't make, which the
	// settings page follows: a control's own change makes the rows again
	// with touch, and a slider's doesn't, as it would let go of it.
	prefs      *ui.Signal[settings.Settings]
	outerPrefs *ui.Signal[int]
	// saves is whether effects ease off on battery (saving), as refresh
	// read it last.
	saves *ui.Signal[bool]
	// play is what the player does, but its position, which pos follows
	// apart, as it changes many times a second.
	play *ui.Signal[player.State]
	pos  *ui.Signal[time.Duration]
	// keptNow is what the downloads hold and do, cacheNow what the offline
	// cache holds, and localVer counts the changes of the music on this
	// computer.
	keptNow *ui.Signal[*downloads.Snapshot]
	// keptTick counts what the downloads told, how far those under way came
	// too, which leaves keptNow as it was.
	keptTick *ui.Signal[int]
	cacheNow *ui.Signal[*stream.CacheSnapshot]
	localVer *ui.Signal[int]
	// metered is whether the connection is metered, as a phone's mobile data,
	// which some settings have values of their own for.
	metered *ui.Signal[bool]
	// identifyVer counts what song recognition told (app.OnIdentify).
	identifyVer *ui.Signal[int]
	// qualityVer counts the changes of the quality of what plays
	// (app.Player.WatchQuality): what shows it reads the count first.
	qualityVer *ui.Signal[int]
	// tick counts the waits wake asked for that ended; tickAt is when the
	// next ends, zero while none waits.
	tick   *ui.Signal[int]
	tickAt time.Time
	// viewVer counts the changes handlers made to the plain state the
	// islands of the page shown read (touch).
	viewVer *ui.Signal[int]
	// ownVer counts what came of the picture behind the app: it opened, it
	// was first drawn, or drawn brighter or darker, or all its frames were
	// drawn (ownground.go).
	ownVer *ui.Signal[int]
	// scale is the device pixels of a DIP the window paints at, 0 before
	// its first frame (notePixels).
	scale *ui.Signal[float32]
	// loadsVer counts the answers of loads, and the loads forgotten: what
	// keepers follow, as they followed every frame (keepUp).
	loadsVer *ui.Signal[uint64]
	// partsVer counts the parts of the pages that fetched something, or
	// went with what they fetched; partsTold is whether a count is on its
	// way.
	partsVer  *ui.Signal[int]
	partsTold bool

	// ctx is the window's context, while its view is mounted: update posts
	// through it where there is no window, as in tests.
	ctx *ui.Context
	// posQueued is set while a post of the position waits to run, as the
	// player tells of it many times a second.
	posQueued atomic.Bool
	// libQueued is posQueued for the changes of the library.
	libQueued atomic.Bool
	// toastsDue is set while a post to show the toasts queued waits.
	toastsDue bool

	// The memos of play that rows and buttons follow, made as the view
	// mounts: the track playing, the queue entry, and whether it plays.
	curTrack, curUID *ui.Memo[string]
	// curOther is the other recording of the track playing: the music video
	// a song plays for, or the song of a video (songorvideo.go).
	curOther *ui.Memo[string]
	// shifted is the entry of the queue that the keys or a menu moved last
	// (trackmove.go).
	shifted *ui.Signal[queueShift]
	// curEntry is what a view that shows the entry playing is made of: it
	// changes with the entry, and with the tags of its file.
	curEntry *ui.Memo[entryNow]
	// heard is how it plays, as far as its picture goes (video.go).
	heard *ui.Memo[heardAs]
	// isCur and isOther tell the rows of a track that it is curTrack, or
	// curOther (playsNow).
	isCur, isOther *ui.Selector[string]
	playing        *ui.Memo[bool]
}

// entryNow is an entry of the queue, as its file's tags are now.
type entryNow struct {
	uid  string
	tags int
}

// newSignals makes the shell's signals, before its first refresh sets the
// settings and the look.
func (s *shell) newSignals() {
	s.look = ui.NewSignal(&look{})
	s.layout, s.inks = ui.NewSignal(0), ui.NewSignal(0)
	s.otherLook = ui.NewSignal(otherLook{})
	s.noVideo = ui.NewSignal("")
	s.videoAgain = ui.NewSignal(0)
	s.prefs = ui.NewSignalFunc(settings.Settings{}, nil)
	s.shelfHold.freed = ui.NewSignal(0)
	s.saves = ui.NewSignal(false)
	s.outerPrefs = ui.NewSignal(0)
	s.play = ui.NewSignalFunc(player.State{}, nil)
	s.pos = ui.NewSignal(time.Duration(0))
	s.shifted = ui.NewSignal(queueShift{})
	s.keptNow = ui.NewSignal[*downloads.Snapshot](nil)
	s.keptTick = ui.NewSignal(0)
	s.cacheNow = ui.NewSignal[*stream.CacheSnapshot](nil)
	s.localVer = ui.NewSignal(0)
	s.metered = ui.NewSignal(false)
	s.identifyVer = ui.NewSignal(0)
	s.qualityVer = ui.NewSignal(0)
	s.loadsVer = ui.NewSignal(uint64(0))
	s.partsVer = ui.NewSignal(0)
	s.video.newSignals()
	s.scale = ui.NewSignal(float32(0))
	s.viewVer = ui.NewSignal(0)
	s.ownVer = ui.NewSignal(0)
	s.tick = ui.NewSignal(0)
}

// mount makes what the window's parts follow of the shell, as its view
// runs: the memos of the player, and the theme of the look.
func (s *shell) mount() {
	s.mountWith(func(k *look) *ui.Theme { return &k.theme })
	s.hoverDrags()
}

// mountWith is mount for a window whose theme theme makes of the look, as
// the notch's and the floating lyrics' are.
func (s *shell) mountWith(theme func(k *look) *ui.Theme) {
	s.curTrack = ui.NewMemo(func() string {
		if e, ok := s.play.Get().Current(); ok {
			return e.Track.ID
		}
		return ""
	})
	s.curOther = ui.NewMemo(func() string {
		if e, ok := s.play.Get().Current(); ok && e.Other != nil {
			return e.Other.ID
		}
		return ""
	})
	s.curUID = ui.NewMemo(func() string {
		if e, ok := s.play.Get().Current(); ok {
			return e.UID
		}
		return ""
	})
	s.curEntry = ui.NewMemo(func() entryNow {
		e, _ := s.play.Get().Current()
		return entryNow{e.UID, e.Tags}
	})
	s.heard = ui.NewMemo(func() heardAs { return heardOf(s.play.Get()) })
	s.isCur, s.isOther = ui.NewSelector[string](s.curTrack), ui.NewSelector[string](s.curOther)
	s.playing = ui.NewMemo(func() bool { return s.play.Get().Playing })
	c := ui.Current()
	ui.Watch(s.look.Get, func(k, _ *look) { c.SetTheme(theme(k)) })
}

// playsNow reports whether the track id is the one that plays, or the music
// video or the song that the one playing stands for, as what shows it follows it.
func (s *shell) playsNow(id string) bool { return s.isCur.Is(id) || s.isOther.Is(id) }

// setCtx gives the shell the window's context, or takes it back (nil) as
// the view goes. What update kept for it runs then, posted: the view's
// body may not write the signals those functions set.
func (s *shell) setCtx(c *ui.Context) {
	s.pendingMu.Lock()
	s.ctx = c
	var queued []func()
	if s.win == nil && c != nil {
		queued, s.pending = s.pending, nil
	}
	s.pendingMu.Unlock()
	for _, fn := range queued {
		c.Post(fn)
	}
}

// update runs fn on the main thread, as a handler, whose writes of signals
// show together. Until the shell has its window or a view's context, fn
// waits for it; without either, as in tests, for drain.
func (s *shell) update(fn func()) {
	s.pendingMu.Lock()
	win, c := s.win, s.ctx
	if win == nil && c == nil {
		s.pending = append(s.pending, fn)
	}
	s.pendingMu.Unlock()
	switch {
	case win != nil:
		win.Update(fn)
	case c != nil:
		c.Post(fn)
	}
}

// followPlayer sets play and pos as the player changes, from its own
// goroutines: one post of the position at a time, as it comes many times a
// second.
func (s *shell) followPlayer() func() {
	return s.p.Subscribe(func(e player.Event) {
		if e != player.Progress {
			s.update(s.playChanged)
			return
		}
		if s.posQueued.CompareAndSwap(false, true) {
			s.update(func() {
				s.posQueued.Store(false)
				st := s.p.State()
				s.st.Position = st.Position
				s.pos.Set(st.Position)
			})
		}
	})
}

// playChanged reads what the player does, on the main thread.
func (s *shell) playChanged() {
	st := s.p.State()
	s.st = st
	s.play.Set(st)
	s.pos.Set(st.Position)
}

// keptChanged reads what the downloads and the offline cache hold, on the
// main thread.
func (s *shell) keptChanged() {
	s.kept = s.svc.Downloads.Snapshot()
	s.keptNow.Set(s.kept)
	s.keptTick.Set(s.keptTick.Peek() + 1)
}

func (s *shell) cacheChanged() {
	s.cacheSnap = s.svc.System.CacheSnapshot()
	s.cacheNow.Set(s.cacheSnap)
}

// followMetered shows what follows from the connection as it turns metered, or
// no longer is, as of, the app, tells.
func (s *shell) followMetered(of interface {
	Metered() bool
	OnMetered(fn func()) (cancel func())
}) func() {
	read := func() { s.metered.Set(of.Metered()) }
	stop := of.OnMetered(func() { s.update(read) })
	read()
	return stop
}

// followLibrary shows what changes in the library in the page shown, the
// side panel and the sidebar: a like, a play, a mix or its folder, made
// here, by another window or by the player. Changes that come together
// show at once.
func (s *shell) followLibrary() func() {
	return s.svc.Collection.Watch(func() {
		if s.libQueued.CompareAndSwap(false, true) {
			s.update(func() {
				s.libQueued.Store(false)
				s.touchFreed()
			})
		}
	})
}

// localChanged counts a change of the music on this computer, and shows it
// in the page shown, the side panel and the sidebar.
func (s *shell) localChanged() {
	s.localVer.Set(s.localVer.Peek() + 1)
	s.touchFreed()
}

// identifyChanged counts what song recognition told.
func (s *shell) identifyChanged() { s.identifyVer.Set(s.identifyVer.Peek() + 1) }

// loadsChanged counts an answer of a load, or a load forgotten.
func (s *shell) loadsChanged() {
	s.loadStamp++
	s.loadsVer.Set(s.loadStamp)
}

// keepUp runs fns now, and again as the player, the settings, the look,
// the downloads or the loads change: the keepers of the window, which
// MyGo before 1.0 ran in every frame, and which do nothing while nothing
// they read changed. They run as a handler does, and may write signals.
// The position is left out: it changes many times a second.
func (s *shell) keepUp(fns ...func()) {
	ui.WatchFunc(func() struct{} {
		s.play.Get()
		s.prefs.Get()
		s.look.Get()
		s.keptNow.Get()
		s.cacheNow.Get()
		s.localVer.Get()
		s.identifyVer.Get()
		s.loadsVer.Get()
		return struct{}{}
	}, func(struct{}, struct{}) {
		for _, fn := range fns {
			fn()
		}
	}, nil)
}

// touch tells the islands of the page shown, and the side panel's, that
// the plain state they read changed: a handler that changes a field an
// island shows calls it, and the island is made again. The pages the router
// keeps hidden are made again as they show.
func (s *shell) touch() { s.viewVer.Set(s.viewVer.Peek() + 1) }

// touchFreed is touch for what changes by itself, as a play counted or a
// like made elsewhere, rather than by what the user does in the part shown:
// while a slider is held, the islands stay, which made again would take it
// from under the hand (#1584), and are made as it lets go (slideHold), or
// after slideHoldMost.
func (s *shell) touchFreed() {
	if s.slideHolds > 0 {
		s.slideTouch = true
		if s.slideCap == nil && s.ctx != nil {
			s.capSlide()
		}
		return
	}
	s.touch()
}

// wake has what reads it, a binding or an island, run again once d has
// passed: as the view asked for a frame later before MyGo 1.0 (c.After(d)),
// to tell again once the typing pauses.
func (s *shell) wake(d time.Duration) {
	s.tick.Get()
	c := ui.Current()
	at := c.Now().Add(d)
	if !s.tickAt.IsZero() && !s.tickAt.After(at) {
		return
	}
	s.tickAt = at
	c.After(d, func() {
		if s.tickAt.Equal(at) {
			s.tickAt = time.Time{}
		}
		s.tick.Set(s.tick.Peek() + 1)
	})
}

// tell shows notices as toasts, above the player bar.
func (s *shell) tell(ns ...player.Notice) {
	s.notes = append(s.notes, ns...)
	s.toastSoon()
}

// tellAction shows a toast with an action, as "use it" once a theme
// installed.
func (s *shell) tellAction(a actionToast) {
	s.actionToasts = append(s.actionToasts, a)
	s.toastSoon()
}

// tellKeyed shows a toast with an ID, in place of the one of its ID showing.
func (s *shell) tellKeyed(t ui.Toast) {
	s.keyedToasts = append(s.keyedToasts, t)
	s.toastSoon()
}

// closeToast closes the toast of id.
func (s *shell) closeToast(id string) {
	s.closeToasts = append(s.closeToasts, id)
	s.toastSoon()
}

// toastSoon posts the toasts queued to the window, once, on the main
// thread; before the window, they wait for its view.
func (s *shell) toastSoon() {
	if s.toastsDue {
		return
	}
	s.toastsDue = true
	s.update(func() {
		s.toastsDue = false
		if s.ctx != nil {
			if notesToasts != nil {
				notesToasts(s)
			}
			s.toasts()
		}
	})
}

// notesToasts, set by tests, takes note of the toasts queued as they show.
var notesToasts func(s *shell)

// tokenAccent puts the accent's colours of k into the theme's palette, where
// the look's are the theme's own, so that the accent the artwork gives
// changes in place, without the window made again: k.accent is
// style.Palette.Accent then, and accentRaw what it was, for what mixes it.
// What is chosen takes the accent's colours too, or, with tonal controls, a
// fill of the theme's with an ink of the accent's, which the palette holds
// as Warning (newLook). Material's looks are made again as the accent
// changes all the same: every other colour of theirs follows it.
func tokenAccent(k *look) {
	k.accentRaw, k.accentTextRaw = k.accent, k.accentText
	rule, sub := float32(0.45), float32(0.78)
	if k.strong {
		rule, sub = 1, 1
	}
	if k.theme.Accent != k.accent || k.theme.AccentText != k.accentText || k.rule != k.accent.Alpha(rule) {
		return
	}
	switch {
	case k.selected == k.accent && k.selectedText == k.accentText && k.selectedSub == k.accentText.Alpha(sub):
		k.selected, k.selectedText, k.selectedSub = style.Palette.Accent, style.Palette.AccentText, style.Palette.AccentText.Alpha(sub)
	case k.tonal && k.selectedText == k.theme.Warning:
		k.selectedText = style.Palette.Warning
	default:
		return
	}
	k.accent, k.accentText = style.Palette.Accent, style.Palette.AccentText
	k.rule = style.Palette.Accent.Alpha(rule)
}

// sameLayout reports whether a and b show alike but for the theme, which
// the window takes as it changes (mount): the window isn't made again.
func sameLayout(a, b *look) bool {
	x, y := *a, *b
	x.theme, y.theme = ui.Theme{}, ui.Theme{}
	x.accentRaw, y.accentRaw = style.Color{}, style.Color{}
	x.accentTextRaw, y.accentTextRaw = style.Color{}, style.Color{}
	// The caches of words cased.
	x.lowered, y.lowered, x.capped, y.capped = nil, nil, nil, nil
	return reflect.DeepEqual(x, y)
}

// uncoloured is k without its colours.
func uncoloured(k *look) *look {
	x, none := *k, style.Color{}
	x.bg, x.surface, x.surface2, x.surface3, x.border = none, none, none, none, none
	x.text, x.muted, x.accent, x.accentText = none, none, none, none
	x.danger, x.success, x.youtube, x.spotify = none, none, none, none
	x.tiles, x.tileText, x.themeAccent = [4]style.Color{}, none, none
	x.hover, x.press, x.rule, x.outline, x.scrim, x.raised, x.pane = none, none, none, none, none, none, none
	x.selected, x.selectedText, x.selectedSub, x.tonalFill, x.tonalInk = none, none, none, none, none
	return &x
}

// setLook shows s.lk, made again: in place, where the accent alone changed,
// or by making the window again. On a phone, whose system shows the pages
// under its bar, a change of colours alone, as each cover's is in the
// Material themes, leaves the pages' view: the bar would go with it and
// come back, and move the page (#1552).
func (s *shell) setLook() {
	k := s.lk
	switch old := s.look.Peek(); {
	case sameLayout(old, &k):
	case onPhone && k.phone && sameLayout(uncoloured(old), uncoloured(&k)):
		s.inks.Set(s.inks.Peek() + 1)
	default:
		s.layout.Set(s.layout.Peek() + 1)
	}
	if old := s.look.Peek(); s.main && s.win != nil && old.glass != k.glass {
		s.win.SetVibrancy(windowMaterial(runtime.GOOS, k.glass))
	}
	s.look.Set(&k)
}

// inked builds fn, a part of a phone's window that reads the look's
// colours, and makes it again as they alone change (setLook).
func (s *shell) inked(fn func()) {
	if !onPhone {
		fn()
		return
	}
	ui.DynamicOn(s.inks.Get, func(int) { fn() })
}

// inkedPage is inked for what the router's page of r shows: a page that the
// router keeps while another shows is made again as it shows once more.
func (s *shell) inkedPage(r *ui.Route) {
	var pg *pageCtx
	build := func() {
		was := pg
		pg = s.newPage(ui.Untrack(r.Path))
		if was != nil {
			// Its name stays in the system's bar until the page tells it anew.
			pg.title = was.title
			pg.visit = was.visit
			if h := was.here; h != nil && h.showing != nil {
				// Of a page of sections, the section it shows by now.
				pg.visit = h.showing
			}
		}
		s.inPage(pg, func() { s.pageOf(r) })
	}
	if !onPhone {
		build()
		return
	}
	view, seen := r.Page().InView(ui.InViewOptions{}), s.inks.Peek()
	ui.DynamicOn(func() int {
		// A gesture going back uncovers the page before the router is there.
		// A page of sections waits for the router: made again before, it has
		// no section to show.
		active, uncovered := r.Active(), view.Get()
		if active || uncovered && (pg == nil || !*pg.sections) {
			seen = s.inks.Get()
		}
		return seen
	}, func(int) { build() })
}

// madeAt counts the times the page being built was made again with the
// window, or for its colours.
func (s *shell) madeAt() int { return s.layout.Peek() + s.inks.Peek() }
