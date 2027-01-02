package main

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// view builds the main window: the rail, the top bar over the main pane
// and the side panel, and the player bar across the bottom; or, in a
// window as narrow as a phone's, the phone's layout (phoneShell). It runs
// once, as the window opens: the window is made again, keeping its pages'
// scroll and the focus, as the look changes more than its accent (layout),
// or on a phone more than its colours (inks), and its parts follow the
// shell's signals.
func (s *shell) view() {
	c := ui.Current()
	s.setCtx(c)
	ui.OnCleanup(func() { s.setCtx(nil) })
	s.messages()
	s.mount()
	s.followWindow()
	s.followSay()
	s.followVideos()
	// What the view did in every frame before MyGo 1.0, which does nothing
	// while what it reads didn't change.
	s.keepUp(s.seekFrame, s.followArtwork, s.keepYouTubePlaylists, s.keepSpotifyPlaylists, s.keepYouTubeSongs,
		s.keepLibrary, s.followLink, s.privateToast, s.missingFontToast, s.fileToast, s.followOnTop, s.zoomInKey, s.keepShown)
	s.shortcuts()
	// A TV's remote moves the focus by its arrows (tvremote.go).
	s.remoteKeys()
	// And it goes along with a phone's screen reader (readalong.go).
	s.followReader()
	// What was told before the window, as at its start.
	s.toastSoon()
	// Nor does what is under the window's parts have a background, for the
	// see-through rail (seethrough.go).
	c.Root().Style(style.Dynamic(func() style.Attr {
		s.look.Get()
		if s.seeThrough() {
			return style.Background(style.Transparent)
		}
		return style.Attr{}
	}))
	ui.DynamicOn(s.layout.Get, func(int) { s.window() })
}

// window builds the window's parts, as the look is: made again as it
// changes (view). On a phone, what the look's colours show in is made again
// as they alone change, and the pages' view stays (inked).
func (s *shell) window() {
	ink := func(of func(k *look) style.Color) func() style.Color {
		return func() style.Color { return of(s.look.Get()) }
	}
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(func() style.Color {
		if s.seeThrough() {
			return style.Transparent
		}
		return s.look.Get().bg
	}),
		style.TextColor(ink(func(k *look) style.Color { return k.text })), style.Font(s.lk.body)).DrawOver(s.notePixels)
	if !onPhone {
		s.computerToasts()
	}
	s.rootHears = []func(ui.InputEvent){s.shelfHears}
	root.ObserveInput(func(ev ui.InputEvent) {
		for _, hears := range s.rootHears {
			hears(ev)
		}
	})
	s.noteKeyboard()
	s.pageKeys(root)
	s.ground(root)
	s.restsUnderStage(root)
	root.Children(func() {
		// The full-screen player, in place of the window's parts (#605).
		ui.Show(s.fullPlayerShown, func() { s.inked(s.fullPlayer) }, func() {
			if s.lk.phone {
				s.phoneShell()
			} else {
				s.computerShell()
			}
		})
		s.inked(func() {
			// The trial's Escape first, which the picks bar's goes before.
			ui.Show(func() bool { return !s.fullOpen() }, s.trialBar)
			ui.Show(func() bool { return !s.fullOpen() }, s.picksBar)
			// Escape closes the full-screen player, or leaves full screen,
			// once the bar of the tracks selected had it.
			s.fullScreenEscape()
			s.overlay()
		})
	})
	s.underMenu(root)
	s.inked(s.windowDialogs)
}

// windowDialogs builds what shows over the window's parts.
func (s *shell) windowDialogs() {
	s.lyricStage()
	s.palette()
	s.coverDialog()
	s.headphonesDialog()
	s.updateOffer()
	s.resetDialog()
	s.backupDialogs()
	s.audioAsAccountOffer()
	s.questionDialog()
	s.detailsDialog()
	s.trackInfoDialog()
	s.qualitySheet()
	s.soloistGuide()
	s.identifyDialogs()
	s.tagDialog()
	s.moveDialog()
	s.libraryTagDialogs()
	s.copiesDialog()
	s.ownFileDialog()
	s.lyricsPickDialogs()
	s.shareVideoPanel()
	s.choosePlaylistsDialog()
	s.promptDialog()
	s.saveLookDialog()
	s.failureDialog()
	s.remoteCodeDialog()
	s.remoteSignInDialog()
	s.phoneDialogs()
	if onPhone {
		// Over the dialogs, whose menus show in it too.
		s.menuSheet()
	}
}

// followWindow follows the window's size and zoom: the zoom it has room
// for, the phone's layout and the tablet's two panes, which make the
// window again as they change, and the rail's fold, which a window that
// turns narrow or wide drops.
func (s *shell) followWindow() {
	c := ui.Current()
	size := c.Size()
	type at struct {
		size ui.Size
		zoom float32
		pick float64
	}
	ui.Watch(func() at { return at{size.Get(), c.Zoom(), s.prefs.Get().Zoom} }, func(v, _ at) {
		s.applyZoom(v.size.Width, v.size.Height, v.zoom)
	})
	// Where larger text leaves the pages a phone's room (crowded), or no longer,
	// their rows are made again, with the columns there is room for.
	ui.Watch(func() bool { w := s.paneWidth(); return w > 0 && s.crowded() }, func(now, was bool) {
		if now != was {
			s.touchFreed()
		}
	})
	// The phone's system stack and the screen's turns follow the full-screen
	// lyrics too, which take the whole screen.
	type window struct {
		size  ui.Size
		stage bool
	}
	ui.Watch(func() window { return window{size.Get(), s.stageOpen().Get()} }, func(at, _ window) {
		v := at.size
		w := v.Width
		s.windowW = w
		if (w <= narrowWidth) != s.narrow {
			s.narrow, s.narrowFold = w <= narrowWidth, nil
		}
		two := s.twoPanes
		s.usePhone(w, v.Height)
		if s.twoPanes != two {
			s.layout.Set(s.layout.Peek() + 1)
		}
		s.setLook()
	})
}

// computerShell is the main window's layout on a computer: the rail, the
// top bar over the main pane and the side panel, and the player bar
// across the bottom. A tablet's two panes have no side panel: its lyrics
// and queue are the now playing sheet's, over the window (tablet.go).
func (s *shell) computerShell() {
	// Swapped, the sidebar is at the end of the window and the panel at
	// its start (#588): the rows lay out the other way round.
	swapped := func() bool { return s.prefs.Get().SwapSides }
	ui.Row().Key(keyBody).Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch), style.Reverse(swapped)).Children(func() {
		s.rail()
		ui.Column().Key(keyMain).Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.topBar()
			ui.Row().Key(keyPane).Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch), style.Reverse(swapped)).Children(func() {
				s.mainPane()
				// The panel's loads refresh with the page's (shownKeys).
				ui.Show(s.sidePanelShown, func() {
					s.inPage(s.newPage(panelPath), func() {
						s.sidePanel()
						s.panelEdge()
					})
				})
				if s.underBars() {
					s.topGlass()
				}
			})
		})
		s.sidebarEdge()
	})
	s.playerBar()
	if s.twoPanes {
		s.nowSheet()
	}
}

// The keys of what holds the page and the search box, alike in the
// computer's layout and the phone's (#896). MyGo knows an element by its
// parents' keys, and keeps what it holds of it by that: whether it has the
// focus, and a field's caret and selection. A window that crosses
// phoneWidth, as an iPad's in Split View or Slide Over, or an Android
// tablet's in split screen, then keeps them, rather than drop the focus
// of the field the user types in.
const (
	keyBody = "shell-body"
	keyMain = "shell-main"
	keyTop  = "shell-top"
	keyPane = "shell-pane"
)

// mainPane shows the page of the router's path. Pages scroll themselves,
// as pageScroll does, or as lists, which build only the rows in view.
//
// On a phone the system shows them as its stack of screens, under its bar.
// MyGo gives a window's stack to one view of the pages at a time, the one
// made while no other has it, and reads SystemStack only then. So as the
// window is made again (view), the pages wait for those before them to go,
// or the bar would go with those; and they are made again as the
// full-screen lyrics open and close, which take the bar away (usePhone).
func (s *shell) mainPane() {
	c := ui.Current()
	before, gone := s.here.gone, ui.NewSignal(false)
	s.here.gone = gone
	ui.OnCleanup(func() { gone.Set(true) })
	pages := func() {
		ui.DynamicOn(func() bool { return s.stageOpen().Get() && s.phone.on }, func(bool) {
			s.keepField()
			showPages(s)
			// The field takes the focus as it is laid out: until then, a
			// window made again once more needs its name, and under the
			// lyrics it waits for them to close.
			c.Post(func() {
				if !s.stageOpen().Peek() || !s.phone.on {
					s.here.typing = ""
				}
			})
		})
	}
	if before == nil || before.Peek() || !systemBarNames(s) {
		pages()
		return
	}
	s.keepField()
	ui.Show(before, pages)
}

// keepField notes the text field that has the focus, for the one that takes
// its place as the pages are made again.
func (s *shell) keepField() {
	for name, field := range s.fields {
		if field.Valid() && field.Focused() {
			s.here.typing = name
		}
	}
}

// showPages shows the router's pages. Tests set it, to follow as they are
// made and go: a Tester has no system's stack.
var showPages = func(s *shell) {
	pages := s.router.View(func(r *ui.Route) { s.page(r) }).Style(style.Grow(1), style.MinWidth(0))
	landmark(pages, ui.RoleMain, "")
}

// titleByHead names the page of r, which is named by what it shows, as an
// album's, by the title its header showed, or the kind of page while it
// loads: screen readers read the name as the page shows (#915).
func (s *shell) titleByHead(r *ui.Route) { r.Title(s.barName(r, s.cur.title.Get)) }

// pageCtx is a page the router keeps made, or a part of one, made again on
// its own (island): its path, its title as its head names it, and the keys
// of what it fetched, which a refresh asks again for while it shows.
type pageCtx struct {
	path  string
	title *ui.Signal[string]
	// named is set while a name it took is on its way to title.
	named *bool
	keys  map[string]bool
	// visit is the entry of the history the page is of (visits.go), nil for
	// the side panel's.
	visit *visit
	// here is where the page is scrolled and what it pins, once it made its
	// scroll container (showPage).
	here *pageHere
	// sections is set for a page of sections (sectionView), and what is of
	// it but not of one of them: it shows whichever section does.
	sections *bool
	// active is set for a section, and tells whether it shows, rather than
	// being kept for the user to come back to (showing).
	active func() bool
}

// showing tells whether the section shows; what isn't one does.
func (pg *pageCtx) showing() bool { return pg.active == nil || pg.active() }

// newPage is the page of path, which the shell knows of while it is made.
func (s *shell) newPage(path string) *pageCtx {
	return s.madePage(&pageCtx{path: path, title: ui.NewSignal(""), named: new(bool), sections: new(bool)})
}

// partOf is a part of pg, made again on its own: what it fetches is the
// page's until then.
func (s *shell) partOf(pg *pageCtx) *pageCtx {
	return s.madePage(&pageCtx{path: pg.path, title: pg.title, named: pg.named, visit: pg.visit, here: pg.here, sections: pg.sections, active: pg.active})
}

// sectionOf is the section of pg at path, a part of it that shows alone.
func (s *shell) sectionOf(pg *pageCtx, path string) *pageCtx {
	*pg.sections = true
	return s.madePage(&pageCtx{path: path, title: pg.title, named: pg.named, here: pg.here, sections: new(bool)})
}

func (s *shell) madePage(pg *pageCtx) *pageCtx {
	pg.keys = map[string]bool{}
	if s.pages == nil {
		s.pages = map[*pageCtx]bool{}
	}
	s.pages[pg] = true
	ui.OnCleanup(func() {
		delete(s.pages, pg)
		if len(pg.keys) > 0 {
			s.partsChanged()
		}
	})
	return pg
}

// partsChanged tells what follows what the page shown fetched
// (nothingToRefresh) that a part of it went, or fetched something new to
// it, once the frame is made: what it asks for may have come already.
func (s *shell) partsChanged() {
	if s.partsTold {
		return
	}
	s.partsTold = true
	s.update(func() {
		s.partsTold = false
		s.partsVer.Set(s.partsVer.Peek() + 1)
	})
}

// showsPage tells whether pg shows, as the router's page or as the side
// panel's.
func (s *shell) showsPage(pg *pageCtx) bool {
	path := s.router.Path()
	return pg.path == path || pg.path == panelPath || *pg.sections && section(pg.path) == section(path)
}

// inSightNow tells whether what is being built shows once it is laid out:
// not in a page that the router keeps while another shows.
func (s *shell) inSightNow() bool {
	return s.cur == nil || ui.Untrack(func() bool { return s.showsPage(s.cur) })
}

// inPage runs fn, which builds a part of pg: what fn fetches is pg's, and
// s.pagePath is its path meanwhile. pg is nil for none.
func (s *shell) inPage(pg *pageCtx, fn func()) {
	prev, prevPath := s.cur, s.pagePath
	s.cur, s.pagePath = pg, ""
	if pg != nil {
		s.pagePath = pg.path
	}
	fn()
	s.cur, s.pagePath = prev, prevPath
}

// island builds fn, and makes it again as the signals it read change, as
// the loads it fetched land, and, while its page shows, as a handler
// touched the plain state it reads (touch): in the page it was made in.
// For a part of a page that changes rarely and as a whole, where plain if
// and for read the shell's fields as the view did in every frame before
// MyGo 1.0. What changes often, as the position playing, binds its
// properties instead: an island is made anew for each change it reads.
// What must outlive a remake, as a text field's draft or a scroll, lives
// outside it, or on the shell. One made already stays while a shelf of its
// page scrolls (shelfhold.go).
func (s *shell) island(fn func()) {
	pg := s.cur
	if pg == nil {
		ui.Dynamic(func() {
			s.viewVer.Get()
			s.inPage(nil, fn)
		})
		return
	}
	// A page the router keeps while another shows is made again as it
	// shows once more, if something was touched since.
	var seen int
	ver := ui.NewMemo(func() int {
		if s.showsPage(pg) {
			seen = s.viewVer.Get()
		}
		return seen
	})
	waits := s.waitsForShelf(pg)
	ui.Dynamic(func() {
		ver.Get()
		waits()
		s.inPage(s.partOf(pg), fn)
	})
}

// setHeadTitle names the page being built by its head, as an album's by its
// title: the first head's of what is made together. A page made again, as
// an album's once it came, or a plugin's once the plugin started, takes the
// name it shows then.
func (s *shell) setHeadTitle(title string) {
	pg := s.cur
	if pg == nil || title == "" || *pg.named {
		return
	}
	*pg.named = true
	// The view may not write signals as it is made.
	ui.Current().Post(func() {
		*pg.named = false
		pg.title.Set(title)
	})
}

// page builds the page of a route.
func (s *shell) page(r *ui.Route) {
	if s.phone.on && isTabPage(r.Path()) {
		// No tab is deeper than another: the router slid Home's page, whose
		// path the others' go on from, and faded the rest (#1241).
		r.Transition(ui.PageFade)
	}
	if onPhone {
		s.carryGround(r)
	}
	s.barOfSheet(r)
	s.inkedPage(r)
}

// pageOf builds what the page of a route shows.
func (s *shell) pageOf(r *ui.Route) {
	// Made again for its colours (inkedPage), the page is of its visit still.
	if s.cur.visit == nil {
		s.cur.visit = s.here.visitOf(s.cur.path, ui.Untrack(r.Active))
	}
	switch {
	case r.Match("/"):
		r.Title(s.barName(r, locales.ShellTitleHome))
		s.homePage()
	case r.Match("/search"):
		r.Title(s.barName(r, locales.ShellTitleSearch))
		// Its first query: the page follows the next ones itself.
		s.searchPage(ui.Untrack(func() string { return r.Query("q") }))
	case r.Match(welcomePath):
		r.Title(s.barName(r, locales.WelcomeTitle))
		s.welcomePage()
	case r.Match("/album/{id}"):
		s.albumPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/artist/{id}"):
		s.artistPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/folder/{id}"):
		s.folderPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/playlist/{id}"):
		s.playlistPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/podcast/{id}"):
		s.podcastPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match(radioPagePath):
		r.Title(s.barName(r, locales.RadioTitle))
		s.radioPage()
	case r.Match("/station/{id}"):
		s.stationPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/library/{tab...}") && oneSection(r.Param("tab")):
		r.Title(s.barName(r, locales.RailLibrary))
		s.libraryPage(r)
	case r.Match(importPagePath):
		r.Title(s.barName(r, locales.PlaylistImportTitle))
		s.importPage()
	case r.Match("/now-playing"):
		r.Title(s.barName(r, locales.NowPlayingTitle))
		s.nowPlayingPage()
	case r.Match(remoteComputersPath):
		r.Title(s.barName(r, locales.RemoteTitle))
		s.remoteComputersPage()
	case r.Match("/remote/{id}"):
		s.remotePage(r.Param("id"))
		s.titleByHead(r)
	case r.Match(roomsPath):
		r.Title(s.barName(r, roomsTitle))
		s.roomPage()
	case r.Match(roomsPath + "/{id}"):
		s.roomFoundPage(r.Param("id"))
		s.titleByHead(r)
	case r.Match("/settings/{tab...}") && oneSection(r.Param("tab")):
		r.Title(s.barName(r, locales.SettingsTitle))
		s.settingsPage(r)
	case r.Match("/explore/{tab...}") && oneSection(r.Param("tab")):
		r.Title(s.barName(r, locales.ExploreTitle))
		s.explorePage(r)
	case r.Match("/mood/{params}"):
		s.moodPage(r.Param("params"))
		s.titleByHead(r)
	case r.Match("/stats"):
		r.Title(s.barName(r, locales.StatsTitle))
		s.statsPage()
	case r.Match(morePath):
		r.Title(s.barName(r, locales.PhoneTabMore))
		s.morePage()
	case r.Match("/plugin/{plugin}/{page}"):
		s.pluginPage("/plugin/" + r.Param("plugin") + "/" + r.Param("page"))
		s.titleByHead(r)
	case r.Match("/marketplace/{tab...}") && oneSection(r.Param("tab")):
		r.Title(s.barName(r, locales.MarketplaceTitle))
		s.marketplacePage(r)
	default:
		s.lost(locales.ShellLostWhy())
		s.titleByHead(r)
	}
}

// lost stands for a page there is none of, saying why.
func (s *shell) lost(why string) {
	s.pageScroll(func() {
		s.pageHeader(locales.ShellLost(), nil, nil)
		s.nothingHere(why)
	})
}

// nothingHere is what a page there is none of shows, and a section there is
// none of: why, and the way home.
func (s *shell) nothingHere(why string) {
	k := &s.lk
	ui.Text(k.words(locales.ShellNothingHere())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
	ui.Text(why).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Margin(0, 0, 24))
	s.button("go-home", locales.ShellGoHome(), true).OnClick(func() {
		s.navigate("/")
	})
}

// toasts shows what the player told, as toasts above the player bar.
func (s *shell) toasts() {
	c := ui.Current()
	action := func(message, label string, run func()) {
		s.showMessage(ui.Toast{ID: message, Title: message, Action: label, OnAction: run})
	}
	for _, n := range s.notes {
		switch {
		case n.Failure != 0:
			s.failureToast(n)
		case n.Proxy:
			s.showMessage(ui.Toast{Title: n.Message, Type: "error", Action: locales.ShellToastProxySettings(), OnAction: s.openProxySettings})
		case n.Settings:
			action(n.Message, locales.ShellToastSettings(), func() { s.navigate("/settings/playback") })
		case n.Undo != nil:
			action(n.Message, locales.PlayerUndo(), n.Undo)
		case n.Error:
			c.AddToast(ui.Toast{Title: n.Message, Type: "error"})
		default:
			c.Toast(n.Message)
		}
	}
	s.notes = s.notes[:0]
	for _, a := range s.actionToasts {
		action(a.message, a.action, a.run)
	}
	s.actionToasts = s.actionToasts[:0]
	// Toasts with IDs: one takes the place of the one of its ID showing,
	// as what a save of the queue came to takes the place of how far it is
	// (savequeue.go).
	for _, t := range s.keyedToasts {
		s.showMessage(t)
	}
	s.keyedToasts = s.keyedToasts[:0]
	for _, id := range s.closeToasts {
		c.CloseToast(id)
	}
	s.closeToasts = s.closeToasts[:0]
}

// actionToast is a toast with an action, as "use it" once a theme
// installed.
type actionToast struct {
	message, action string
	run             func()
}

// showMini shows the mini player.
func (s *shell) showMini() { go s.svc.System.ShowMiniPlayer() }

// Paths of the pages of things.

func albumPath(id string) string    { return "/album/" + url.PathEscape(id) }
func artistPath(id string) string   { return "/artist/" + url.PathEscape(id) }
func playlistPath(id string) string { return "/playlist/" + url.PathEscape(id) }
func searchPath(q string) string    { return "/search?q=" + url.QueryEscape(q) }

// itemPath is the page of a shelf's item, or "" for a track.
func itemPath(it media.Item) string {
	switch {
	case it.Album != nil:
		return albumPath(it.Album.ID)
	case it.Artist != nil:
		return artistPath(it.Artist.ID)
	case it.Playlist != nil:
		return playlistPath(it.Playlist.ID)
	case it.Podcast != nil:
		return podcastPath(it.Podcast.ID)
	}
	return ""
}

// count writes n, small, as a pivot's count.
func count(n int) string { return strconv.Itoa(n) }

// lower is s in lower case, as the interface's own words are.
func lower(s string) string { return strings.ToLower(s) }
