package main

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// view builds the main window: the rail, the top bar over the main pane
// and the side panel, and the player bar across the bottom; or, in a
// window as narrow as a phone's, the phone's layout (phoneShell).
func (s *shell) view(c *ui.Context) {
	s.art.startFrame()
	s.moving.frameAt = s.moving.clock()
	s.shelfMore.focusFrame()
	s.st = s.p.State()
	s.seekFrame(c)
	s.startPage()
	s.kept = s.svc.Downloads.Snapshot()
	s.cacheSnap = s.svc.System.CacheSnapshot()
	s.applyZoom(c)
	s.usePhone(c)
	// A window that turns narrow or wide drops the fold the user gave
	// its rail.
	w, _ := c.Size()
	s.windowW = w
	if (w <= narrowWidth) != s.narrow {
		s.narrow, s.narrowFold = w <= narrowWidth, nil
	}
	s.followArtwork()
	s.keepYouTubePlaylists()
	s.keepSpotifyPlaylists()
	s.keepYouTubeSongs()
	s.keepLibrary()
	c.SetTheme(&s.lk.theme)
	// A link read since the last frame opens, and says why it can't
	// with this frame's toasts.
	s.followLink()
	// The private session's toast shows with this frame's (privatesession.go).
	s.privateToast()
	s.missingFontToast()
	s.toasts(c)
	s.fileToast(c)
	s.runShortcuts(c)
	s.remoteKeys(c)
	s.zoomInKey()
	s.followOnTop()
	k := &s.lk
	root := ui.Column(c).Fill().Background(k.bg).TextColor(k.text).Font(k.body).DrawOver(s.notePixels)
	s.noteKeyboard(c, root)
	s.ground(c, root)
	root.Children(func() {
		switch {
		case s.fullPlayerShown(c):
			// The full-screen player, in place of the window's parts (#605).
			s.fullPlayer(c)
		case s.phone.on:
			s.phoneShell(c)
		default:
			s.computerShell(c)
		}
		if !s.full.open {
			s.picksBar(c)
		}
		// Escape closes the full-screen player, or leaves full screen, once
		// the bar of the tracks selected had it.
		s.fullScreenEscape(c)
		s.overlay(c)
	})
	s.lyricStage(c)
	s.palette(c)
	s.coverDialog(c)
	s.headphonesDialog(c)
	s.updateOffer(c)
	s.backupDialogs(c)
	s.audioAsAccountOffer(c)
	s.questionDialog(c)
	s.detailsDialog(c)
	s.trackInfoDialog(c)
	s.identifyDialogs(c)
	s.tagDialog(c)
	s.moveDialog(c)
	s.libraryTagDialogs(c)
	s.copiesDialog(c)
	s.ownFileDialog(c)
	s.lyricsPickDialogs(c)
	s.shareVideoPanel(c)
	s.choosePlaylistsDialog(c)
	s.promptDialog(c)
	s.failureDialog(c)
	s.remoteCodeDialog(c)
	s.remoteSignInDialog(c)
	s.phoneDialogs(c)
	s.sweepDialogs()
	s.sweepViews()
	s.followVideo()
	s.sweepMovingCovers()
	s.keepShown(c)
}

// computerShell is the main window's layout on a computer: the rail, the
// top bar over the main pane and the side panel, and the player bar
// across the bottom. A tablet's two panes have no side panel: its lyrics
// and queue are the now playing sheet's, over the window (tablet.go).
func (s *shell) computerShell(c *ui.Context) {
	// Swapped, the sidebar is at the end of the window and the panel at
	// its start (#588): the rows lay out the other way round.
	body := ui.Row(c.Key(keyBody)).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
	if s.set.SwapSides {
		body.Reverse()
	}
	body.Children(func() {
		s.rail(c)
		ui.Column(c.Key(keyMain)).Grow(1).MinWidth(0).Children(func() {
			s.topBar(c)
			pane := ui.Row(c.Key(keyPane)).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
			if s.set.SwapSides {
				pane.Reverse()
			}
			pane.Children(func() {
				s.mainPane(c)
				if s.sidePanelShown() {
					// The panel's lyrics refresh with the page.
					s.collecting = true
					s.sidePanel(c)
					s.collecting = false
					s.panelEdge(c)
				}
			})
		})
		s.sidebarEdge(c)
	})
	s.playerBar(c)
	if s.twoPanes {
		s.nowSheet(c)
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
func (s *shell) mainPane(c *ui.Context) {
	s.router.View(c, func(r *ui.Route) { s.page(c, r) }).Grow(1).MinWidth(0)
}

// titleByHead names the page of r, which is named by what it shows, as an
// album's, by the title its header showed, or the kind of page while it
// loads: screen readers read the name as the page shows (#915).
func (s *shell) titleByHead(r *ui.Route) { r.Title(s.headTitle) }

// page builds the page of a route.
func (s *shell) page(c *ui.Context, r *ui.Route) {
	s.pagePath = r.Path()
	s.headTitle = ""
	// The page shown, not one that slides away, is what a refresh asks
	// again for.
	s.collecting = r.Path() == s.router.Path()
	switch {
	case r.Match("/"):
		r.Title(locales.ShellTitleHome())
		s.homePage(c)
	case r.Match("/search"):
		r.Title(locales.ShellTitleSearch())
		s.searchPage(c, r.Query("q"))
	case r.Match(welcomePath):
		r.Title(locales.WelcomeTitle())
		s.welcomePage(c)
	case r.Match("/album/{id}"):
		s.albumPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/artist/{id}"):
		s.artistPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/folder/{id}"):
		s.folderPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/playlist/{id}"):
		s.playlistPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/podcast/{id}"):
		s.podcastPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match(radioPagePath):
		r.Title(locales.RadioTitle())
		s.radioPage(c)
	case r.Match("/station/{id}"):
		s.stationPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/library/{tab...}") && oneSection(r.Param("tab")):
		r.Title(locales.RailLibrary())
		s.libraryPage(c, r)
	case r.Match(importPagePath):
		r.Title(locales.PlaylistImportTitle())
		s.importPage(c)
	case r.Match("/now-playing"):
		r.Title(locales.NowPlayingTitle())
		s.nowPlayingPage(c)
	case r.Match(remoteComputersPath):
		r.Title(locales.RemoteTitle())
		s.remoteComputersPage(c)
	case r.Match("/remote/{id}"):
		s.remotePage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match(roomsPath):
		r.Title(roomsTitle())
		s.roomPage(c)
	case r.Match(roomsPath + "/{id}"):
		s.roomFoundPage(c, r.Param("id"))
		s.titleByHead(r)
	case r.Match("/settings/{tab...}") && oneSection(r.Param("tab")):
		r.Title(locales.SettingsTitle())
		s.settingsPage(c, r)
	case r.Match("/explore/{tab...}") && oneSection(r.Param("tab")):
		r.Title(locales.ExploreTitle())
		s.explorePage(c, r)
	case r.Match("/mood/{params}"):
		s.moodPage(c, r.Param("params"))
		s.titleByHead(r)
	case r.Match("/stats"):
		r.Title(locales.StatsTitle())
		s.statsPage(c)
	case r.Match(morePath):
		r.Title(locales.PhoneTabMore())
		s.morePage(c)
	case r.Match("/plugin/{plugin}/{page}"):
		s.pluginPage(c, "/plugin/"+r.Param("plugin")+"/"+r.Param("page"))
		s.titleByHead(r)
	case r.Match("/marketplace/{tab...}") && oneSection(r.Param("tab")):
		r.Title(locales.MarketplaceTitle())
		s.marketplacePage(c, r)
	default:
		s.lost(c, locales.ShellLostWhy())
		s.titleByHead(r)
	}
	s.collecting = false
}

// lost stands for a page there is none of, saying why.
func (s *shell) lost(c *ui.Context, why string) {
	k := &s.lk
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.ShellLost(), nil, nil)
		ui.Text(c, k.words(locales.ShellNothingHere())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
		ui.Text(c, why).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).Margin(0, 0, 24)
		if s.button(c, "go-home", locales.ShellGoHome(), true).Clicked() {
			s.navigate("/")
		}
	})
}

// toasts shows what the player told, as toasts above the player bar.
func (s *shell) toasts(c *ui.Context) {
	for _, n := range s.notes {
		switch {
		case n.Failure != 0:
			s.failureToast(c, n)
		case n.Proxy:
			c.AddToast(ui.Toast{Title: n.Message, Type: "error", Action: locales.ShellToastProxySettings(), OnAction: s.openProxySettings})
		case n.Settings:
			c.ToastAction(n.Message, locales.ShellToastSettings(), func() { s.navigate("/settings/playback") })
		case n.Undo != nil:
			c.ToastAction(n.Message, locales.PlayerUndo(), n.Undo)
		case n.Error:
			c.AddToast(ui.Toast{Title: n.Message, Type: "error"})
		default:
			c.Toast(n.Message)
		}
	}
	s.notes = s.notes[:0]
	for _, a := range s.actionToasts {
		c.ToastAction(a.message, a.action, a.run)
	}
	s.actionToasts = s.actionToasts[:0]
	// Toasts with IDs: one takes the place of the one of its ID showing,
	// as what a save of the queue came to takes the place of how far it is
	// (savequeue.go).
	for _, t := range s.keyedToasts {
		c.AddToast(t)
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
