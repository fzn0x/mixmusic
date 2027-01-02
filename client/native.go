// Package native draws MixMusic's native interface, a beta beside the web
// one: windows MyGo draws itself with its ui package, without a webview.
// They show what the web interface shows, from the same services, and play
// through the queue in Go (internal/player).
package main

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/fontcover"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// Open opens the native interface's main window, hidden when asked.
func Open(a *app.App, hidden bool) *mygo.Window {
	registerFonts()
	s := newShell(a, a.GoPlayer())
	s.main = true
	// A screen smaller than the window, as a laptop's, gets one that fits.
	work := mygo.Screen.PrimaryDisplay().WorkArea
	size := fitIn(mygo.Rectangle{X: work.X, Y: work.Y, Width: 1280, Height: 820}, work)
	least := fitIn(mygo.Rectangle{X: work.X, Y: work.Y, Width: 940, Height: 600}, work)
	// Quit from the full-screen player, it starts out of full screen.
	useWindowStates()
	s.attach(mygo.NewWindow(mygo.WindowOptions{
		Title:           "MixMusic",
		Width:           size.Width,
		Height:          size.Height,
		MinWidth:        least.Width,
		MinHeight:       least.Height,
		BackgroundColor: hexColor(s.lk.bg),
		Vibrancy:        windowMaterial(runtime.GOOS, s.lk.glass),
		StateKey:        "main",
		TitleBarStyle:   titleBarStyle(runtime.GOOS),
		Hidden:          hidden,
		AlwaysOnTop:     s.startOnTop(),
		Content:         ui.View(s.view),
	}))
	fitOnScreen(s.win)
	s.start()
	// The place the system ended MixMusic at comes back, before the first
	// start's page, which a new install shows instead.
	s.keepPlace()
	s.offerServices()
	s.useMenuBar()
	// Another script's lines may be taller (lineOf).
	s.stop = append(s.stop, mygo.App.OnLocaleChanged(func(string) { s.update(s.restyle) }))
	s.watchMemory()
	s.useKeypad()
	s.usePlugins()
	s.offerCrashReport()
	s.captureFromEnv()
	return s.win
}

// fitOnScreen moves the window into the work area of its display, as the
// place it had at the last run, which comes back, may leave its title bar
// out of reach there.
func fitOnScreen(w *mygo.Window) {
	if w.IsMaximized() || w.IsFullScreen() {
		return
	}
	b := w.Bounds()
	if r := fitIn(b, mygo.Screen.DisplayMatching(b).WorkArea); r != b {
		w.SetBounds(r)
	}
}

// fitIn returns the bounds r of a window within work, the work area of its
// display, where r is taller or wider than work or starts above it: as on
// a screen smaller than the window, its title bar is out of reach then.
// Other bounds stay as they are.
func fitIn(r, work mygo.Rectangle) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 || r.Y >= work.Y && r.Width <= work.Width && r.Height <= work.Height {
		return r
	}
	r.Width, r.Height = min(r.Width, work.Width), min(r.Height, work.Height)
	r.X = min(max(r.X, work.X), work.X+work.Width-r.Width)
	r.Y = min(max(r.Y, work.Y), work.Y+work.Height-r.Height)
	return r
}

// titleBarStyle is the main window's title bar on goos: the system's own,
// whose buttons are drawn as the system draws them, but on macOS, where
// the traffic lights sit over the window, as in the system's apps.
func titleBarStyle(goos string) mygo.TitleBarStyle {
	if goos == "darwin" {
		return mygo.TitleBarHidden
	}
	return mygo.TitleBarDefault
}

// shell is the main window: its state, which belongs to the main thread
// but where its methods say otherwise.
type shell struct {
	// signals are what the window's parts follow (signals.go).
	signals
	// The state of each area of the window, in its own files.
	stateCoreB
	stateSettings
	statePlayer
	statePages1
	statePages2
	stateDialogs
	stateLyrics
	stateLyrics2
	stateWindows
	statePhone

	a   *app.App
	svc app.Services
	p   *player.Player
	win *mygo.Window

	router *ui.Router
	// phone is the phone's layout, while the window is narrow (#889).
	phone phoneState
	// twoPanes is set while the window is a tablet's two panes, from
	// phoneWidth to tabletWidth wide (#892).
	twoPanes bool
	// orient is how a phone's screen may turn (#895).
	orient orientationState
	// set is the settings, as the window's controls change them, and base
	// what refresh read last, which save tells the changes from.
	set, base settings.Settings
	inv       addons.Inventory
	lk        look
	// colorFile is what the app read of the colour file the settings
	// name, and oneMode is set while the look wears a file with one set of
	// colours, which decides light or dark.
	colorFile app.ColorFileStatus
	oneMode   bool
	art       *artworks
	loads     map[string]any
	notes     []player.Notice
	// otherAsks counts the presses of the switch between a song and its
	// video (songorvideo.go).
	otherAsks int
	// otherLook is what that switch looks for, the zero value for nothing.
	otherLook *ui.Signal[otherLook]
	// noVideo is the entry of the song known to have no official video, whose
	// Video the switch greys, and videoAsked the entry looked up last as the
	// switch showed (songorvideo.go, #1861).
	noVideo    *ui.Signal[string]
	videoAsked string
	// videoAgain counts the times the network came back, for the switch to
	// look again for a song it couldn't while offline.
	videoAgain *ui.Signal[int]
	// hidVideo is the entry whose video the command hid, which it brings back
	// when it runs again; empty for none, or once the videos show again.
	hidVideo string
	// hiding is the filter of what the settings and the blocked artists
	// hide, while neither changes (blockartist.go).
	hiding       filterMemo
	actionToasts []actionToast
	keyedToasts  []ui.Toast
	// closeToasts are the IDs of toasts to close, as a phone's export's
	// once it ends (#1379).
	closeToasts []string
	// phoneExport is set while the export of a phone, a tablet or a TV
	// runs: one runs at a time.
	phoneExport bool
	stop        []func()
	// clearingCovers is set while the covers kept on disk are removed.
	clearingCovers bool
	// pending holds what update ran without a window, which pendingMu
	// guards with win while it's set.
	pendingMu sync.Mutex
	pending   []func()

	// st is what the player does, as the frame shows it, kept what the
	// downloads hold and do, and cacheSnap what the offline audio cache
	// holds now.
	st        player.State
	kept      *downloads.Snapshot
	cacheSnap *stream.CacheSnapshot
	// markRooms are the lists' answers of whether they keep the
	// offline-mark column, by page and list (downloadMarkRoom).
	markRooms map[string]markRoom
	// artURL is the artwork the accent follows, and artColor its colour,
	// once known: the colour Greenroom's and Glasshouse's grounds take
	// too.
	artURL, artColor string
	// tint is the colour of the cover the ground takes, as it changes;
	// impact is the track that last burst Anime's speed lines as it
	// started to play, tone Anime's screentone, drawn once for the
	// window's size, and rise how long Mochi's sparkles have risen.
	tint   tint
	impact impact
	tone   tone
	rise   rise
	// lights are Aurora's or Glasshouse's, drawn once for their colours.
	lights groundLights
	// coverGround is the now playing ground of the cover (nowground.go).
	coverGround coverGround
	// own is the picture of the user's own behind the app (ownground.go).
	own ownGround
	// asking is the question a dialog asks before an action, if any.
	asking *ui.Signal[*question]
	// queued are the questions that wait for it to be answered.
	queued []*question
	// failure is the dialog of the details of a track that couldn't play
	// (playbackerrors.go).
	failure failureView
	// identify is song recognition's sheet, card and tab (identify.go).
	identify identifyView
	// remote is the page of a computer controlled, and the dialog of the
	// code this one shows (remote.go).
	remote remoteView
	// rooms is the rooms' page's: the code the user types (rooms.go).
	rooms roomView
	// firewall is what the settings know of Windows Firewall
	// (settings_firewall.go).
	firewall firewallView
	// panel is the side panel shown: "queue", "lyrics", "comments" or "".
	panel *ui.Signal[string]
	// mini is what the mini player keeps from frame to frame: its panel,
	// and its window as the panel grows it (minipanel.go).
	mini miniState
	// query is what the search box holds, typed last at queryAt; suggested
	// is what it suggested for suggestedFor.
	query        string
	queryAt      time.Time
	suggested    media.Suggestions
	suggestedFor string
	// showSuggestions, set by capture mode, opens the box's suggestions
	// once it has the focus, or, set false, closes them.
	searchBox ui.Element
	// searchChose is set when a suggestion or a recent search was chosen,
	// until the box has put its caret at the end of the text and, on a
	// phone, given the focus to searchAway (finishChoice).
	searchChose bool
	searchAway  ui.Element
	// seeking and seekTo are the seek bar while the user drags it, and
	// seekPin its offset as a Draggable, which never moves (holdSeek).
	// seekBy is the bar that holds the seek, and seekSeen that the view's
	// pass built it (ownSeek). seekLoad is the queue entry whose load a
	// seek let go of waits for, as the track stood at seekAt (seekFrame).
	seeking  bool
	seekTo   float64
	seekBy   *seekHold
	seekLoad string
	seekAt   time.Duration
	// loopDrag is the loop's handle dragged on a seek bar (abloop.go).
	loopDrag loopDrag
	// song is the song's time, as the lyrics read it (songNow).
	song songClock
	// linkOpens is the link the search box or the palette opens once it
	// is read (links.go).
	linkOpens *media.Link

	// narrow is set while the window is at most narrowWidth wide, which
	// folds the rail; narrowFold is the fold the user gave it there.
	narrow     bool
	narrowFold *bool
	foldVer    *ui.Signal[int]
	// windowW is the window's width as the frame began, which the widths
	// of the sidebar and the side panel fit (windowlayout.go), and edge
	// the sidebar's or the panel's edge the pointer drags, as it began.
	windowW  float32
	edgeGrab edgeDrag
	// wordmark is the size of MixMusic's name in the rail (wordmarkSize).
	wordmark wordmarkFit
	// zoom is the zoom the window shows, zoomRoom the largest it has room
	// for, and zoomToast set when the next frame tells of a new zoom.
	zoom, zoomRoom float64
	// pixelScale is how many device pixels a DIP of the window is, the
	// zoom's and the display's, as its last frame painted (notePixels).
	pixelScale float32
	zoomToast  bool
	// zoomIn is macOS's View › Zoom In, and zoomInAccelerator its key
	// (zoomInKey).
	zoomIn            *mygo.MenuItem
	zoomInAccelerator string
	// onTop is whether the main window was kept on top (keepontop.go).
	onTop onTop
	// privateTold is what the main window told of the private session
	// (privatesession.go).
	privateTold privateTold
	// letters learns which scripts the computer has no font for, as the
	// interface shows them (missingfont.go).
	letters *fontcover.Watch
	// screen is the main window's full screen (fullscreen.go).
	screen fullScreen
	// full is the full-screen player (fullplayer.go).
	full fullPlayer
	// liveSince is when the live tile began turning over to what plays
	// next, zero while it doesn't.
	// video is the picture of music videos on the now playing page.
	video videoView
	// moving is the covers that move (movingcover.go).
	moving movingCovers
	// home is Home's own state, as the user arranges it (homeedit.go).
	home homeArrange
	// arr is the editor of the player bar and the sidebar (windowedit.go).
	arr windowArrange
	// order is how the user searches and moves the lists of their library
	// (libraryorder.go), and tabs the Library's tabs as they edit them
	// (librarytabs.go).
	order libraryOrder
	tabs  tabsArrange
	// The pages' own state. local are the home page's own shelves, of the
	// library at localVersion, in the language localLocale, while a
	// private session kept the plays or not, localPrivate, once
	// localBuilt.
	homeFilter   int
	local        []media.Shelf
	localVersion uint64
	localLocale  string
	localPrivate bool
	localBuilt   bool
	// shelfMore is which shelves show all they hold in place (shelfmore.go).
	shelfMore shelfMoreState
	// shelfHold is the shelf that scrolls, which the islands of its page
	// wait for (shelfhold.go).
	shelfHold shelfHold
	// rootHears see the input of the window before what it goes to does: the
	// window's root observes it for them all, as MyGo keeps one observer an
	// element.
	rootHears []func(ui.InputEvent)
	// shelfScroll is where the shelves scrolled, by page and shelf.
	shelfScroll map[string]*ui.ScrollState
	// chipChosen is the line of chips one was just chosen in, by its key in
	// shelfScroll, until it scrolls to it (chipsWith); "" for none.
	chipChosen string
	// nearRooms are the parts of the pages that build near the view alone
	// (nearview.go).
	nearRooms nearRooms
	// versions are the versions of the albums the lists showed, and the
	// version each album's page shows (versions.go).
	versions albumVersions
	// artistPivot is the pivot chosen on the page of the artist artistOf.
	artistPivot int
	searchScope int
	// segmentLines are the controls of segments a phone showed, by page and
	// key (segmented).
	segmentLines map[string]*segmentLine
	// loadStamp counts the answers of loads, and the loads forgotten, as
	// what the library search follows to keep its index current
	// (librarysearch.go).
	loadStamp uint64
	library   libraryIndex
	// searchSort is the order chosen for the search results (searchsort.go).
	searchSort searchSorting
	statsRange int
	// statsDay is the day the stats' chart tells of, and statsTable
	// whether its days show as a table too, whose rows keep their place.
	statsDay   dayTip
	statsTable bool
	// statsBack is how many periods before the current one each kind of
	// period of Stats shows (statsperiods.go); statsTips are the tips of
	// the habits' charts, by key; statsAll the lists that show every row,
	// whose places statsRowsOf keeps; statsArtists the artists the filter
	// keeps, by name, all while it holds none (statslists.go).
	statsBack    [periodYear + 1]int
	statsTips    map[string]*dayTip
	statsAll     map[string]bool
	statsArtists map[string]bool
	// taste is the taste map of Stats, and tasteList whether its groups
	// show as a list too (statstaste.go).
	taste tasteState
	// recapPick is the year of the recap on the stats, by its place in
	// the years it lists, the latest first.
	// paletteOpen is set while the command palette shows.
	paletteOpen *ui.Signal[bool]
	lyricsView  lyricsState
	// commentsView is the comments' (comments.go).
	commentsView commentsView
	// stage is the full-screen lyrics' (lyricsstage.go).
	stage stageState
	// pagePath is the path of the page being built.
	pagePath string
	// cur is the page being built, nil for none, and pages those the
	// router keeps made (shell.go).
	cur   *pageCtx
	pages map[*pageCtx]bool
	// shown are the keys of what the page shown and the side panel fetched
	// in the frame before, which a refresh asks again for; showing those
	// of the frame being built, while collecting is set. refreshAt is the
	// page a refresh asked again for, until it ended, and refreshTold is
	// set once one of its answers failed, which a toast told. refreshOff
	// and refreshBusy are what the refresh button showed in the frame:
	// dimmed, or a spinner; refreshTip its tooltip, of the keys
	// refreshTipOf.
	shown, showing          map[string]bool
	collecting              bool
	refreshAt               string
	refreshTold             bool
	refreshOff, refreshBusy bool
	// pull is a pull of the page shown down past its top, which refreshes
	// it once let go (pullrefresh.go).
	pull pullState
	// swipe is the row slid sideways (rowswipe.go).
	swipe rowSwipe
	// menus is the menu a phone or a tablet shows (phonemenus.go).
	menus phoneMenus
	// messageButtons are the buttons of the messages that show, by their IDs,
	// messageFocus the ID of the one told anew that had the focus, and reader
	// whether a screen reader runs (messages.go).
	messageButtons map[string]ui.Element
	messageFocus   string
	reader         *ui.Signal[bool]
	// goes is how the focus goes on from the search box (searchfound.go).
	goes searchGoes
	// ai is what the lists leave out for their songs' AI labels (explicit.go).
	ai aiView
	// capScroll scrolls the pages in capture mode, nil otherwise.
	capScroll *ui.ScrollState
	// here is what the top bar and the rows pinned under it know of the
	// page shown: where it scrolled, and its head.
	here shownPage
	// back is where the page shown scrolled before the system ended
	// MixMusic in the background, until it scrolls as far (place.go).
	back *backTo
	// Dialogs, and their subjects; naming asks for a name, as a new mix's.
	naming                              *ui.Signal[*namePrompt]
	savingLook                          *ui.Signal[bool]
	renaming, deleting, clearingHistory bool
	renameTo, renameID                  string
	deleteID, deleteTitle               string
	// details is the dialog that renames and describes a playlist of the
	// user's on a service (playlistdetails.go).
	details detailsEdit
	// mixSync is what the window holds of the mixes kept in step with
	// YouTube Music (mixsync.go).
	mixSync mixSyncView
	// headphones is the dialog of AutoEq's profiles of headphones
	// (settings_headphones.go).
	headphones headphonesPicker
	// lyricPick is the lines of lyrics being chosen to share (lyricsshare.go).
	lyricPick lyricsPick
	// ffmpegGet is a download of ffmpeg (sharevideo.go).
	ffmpegGet ffmpegGet
	// soloistWork is what goes on with Spotify Soloist (settings_soloist.go).
	soloistWork soloistWork
	// spotifyLiked are the liked songs on Spotify the library shows: the
	// first page, of answer spotifyLikedAt of spotifyLikedOf, then those
	// loaded past it, while loadingMore.
	spotifyLiked   []media.Track
	spotifyLikedOf *loaded[app.TrackPage]
	spotifyLikedAt int
	// keeping holds the pages whose saving or following waits for the
	// service, by their keys.
	keeping map[string]bool
	// drafts are the texts of the settings' inputs, by key; the Last.fm
	// sign-in's fields; and the service whose sign-in waits.
	drafts    map[string]*draft
	signingIn string
	// discordLink ends the link of the Discord account under way on an
	// iPhone or an iPad, its own as it waits for the user on Discord's
	// page (#1151): nil while none is.
	discordLink context.CancelFunc
	// librefm is the Libre.fm form's choices.
	librefm librefmForm
	// youtubeCookies and spotifyCookies are the sign-ins with a browser's
	// cookies: the browsers to import from, their names, which the search of
	// the settings finds the sign-in by too, the one chosen and its profile,
	// the value pasted, and why the last try failed; youtubePick asks for the
	// account and channel of the YouTube session it signed in with.
	youtubeCookies, spotifyCookies cookieSignInForm
	// youtubeBrowser and spotifyBrowser are the sign-ins through a browser of
	// the user's, with a profile of its own (accounts_browser.go).
	youtubeBrowser, spotifyBrowser youtubeBrowserSignIn
	spotifyWebProblem              string
	spotifyMethod                  int  // 0 = Web session (sp_dc), 1 = Client ID (Developer API)
	spotifyMethodPicked            bool // set once the user explicitly toggles the method switcher
	youtubePick                    bool
	// youtubeInUse is the YouTube Music account and channel the pages were
	// asked as (Accounts.YouTubeInUse).
	youtubeInUse string
	// youtubeAdd is add account, chosen; youtubeMenuOpen is set while the
	// top bar's menu of the accounts shows; renewAsked are the sessions
	// whose renewal the main window asked about (youtubeaccounts.go).
	youtubeAdd      youtubeAdding
	youtubeMenuOpen bool
	renewAsked      map[string]bool
	// country is the country of YouTube Music's content the pages asked it
	// for; countries the Country list, as last made
	// (settings_youtubecountry.go).
	country   string
	countries countryList
	// proxyAsked is set from when the user presses Test connection until its end
	// is read out.
	proxyAsked bool
	// wells are the colour wells' colours, by key; tools are how the user
	// sorted and searched the lists of tracks, by key.
	wells map[string]*colorWell
	tools map[string]*trackTool
	// moves is what the keys moved last in a mix (mixorder.go).
	moves rowMoves
	// rowsLast is the list whose rows had the focus last (rowkeys.go).
	rowsLast *rowStops
	// picks are the tracks selected in a track list, which the bar above
	// the player bar acts on (trackselect.go).
	picks trackPicks
	// queuePicks are the entries selected in Up next (queueselect.go).
	queuePicks queuePicks
	// exports is whether the tracks selected have any to export
	// (export.go).
	exports exportMemo
	// copying is the ID of the playlist someone else made that plugins
	// read, to copy into a mix, "" while none is (hiddentracks.go).
	copying string
	// listTops are where the track lists and the shelves were in the frame
	// before, by key.
	// cardLooks are the looks of the themes' cards in Settings, by theme,
	// made for the themes cardThemes in the layout design cardLayout.
	cardLooks map[string]*look
	// entryLooks are the looks of the registry's themes, which their cards
	// in the Marketplace draw (marketdraw.go).
	entryLooks map[string]*look
	cardThemes []addons.Theme
	cardLayout settings.Layout
	cardStrong bool
	// lowLayoutChoices are the layout designs' choices in Tiles' words.
	lowLayoutChoices []choice
	// find is the search of the settings.
	find settingsFind
	// asideWhy is why the part of the settings that builds is set aside,
	// as exclusive mode sets the effects aside (settings_exclusive.go).
	asideWhy string
	// rowAbout is what is written under the title of the setting whose
	// control builds, which its switch reads (switchOf).
	rowAbout string
	// pointed tells, once a control has been given a key, whether the focus
	// it has shows no ring, as after a click (pointerKeys).
	pointed bool

	// plugins runs the app's plugins, for the main window; nil in others.
	plugins *plugins.Host
	// mountedViews are the plugins' views the window mounted, seenViews
	// those the frame showed; pluginInputs the texts of their inputs,
	// canvasSizes the sizes their canvases drew at, cssColors the colours
	// they drew in, and svgs their icons.
	mountedViews map[*plugins.View]bool
	pluginInputs map[string]bool
	canvasSizes  map[*plugins.Canvas][2]float32
	cssColors    map[string]style.Color
	svgs         map[string]*ui.SVG
	// licenseOpen is the license shown.
	licenseOpen int
	// trackInfo is the dialog of a track's Track info (trackinfo.go).
	trackInfo trackInfoView
	// installing is set while yt-dlp installs, which installDone of
	// installTotal bytes came of.
	installing bool
	// resetting asks to reset the settings; recording is the command whose
	// shortcut the user presses the keys of, recordingFocused whether its
	// button had the focus in the last frame.
	resetting *ui.Signal[bool]
	recording *ui.Signal[string]
	// plainKeys are the commands' keys without modifiers that a focused
	// control takes, as the frame's runShortcuts found them;
	// themeCommands choose the themes, made once for the add-ons.
	plainKeys     []plainKey
	themeCommands []command
	// heads is where the keys that go from heading to heading go from
	// (headings.go).
	heads headKeys
	// keyboardSeen is set once a phone or a tablet has a keyboard
	// attached, which its keys told (#898).
	keyboardSeen bool
	// offer is the new version the window offers, until the user answers;
	// updating is set while it downloads, updated once it is installed.
	offer                   *app.Release
	offering                *ui.Signal[*app.Release]
	updating                bool
	updateDone, updateTotal int64
	updated                 string
	// tvQR are the QR codes of the release's download on the TV build, which
	// has no browser to open it, by address.
	tvQR map[string]*ui.SVG
	// The add-on installing, and the plugin whose install the user
	// confirms.
	installingAddon  string
	pluginToInstall  addons.Entry
	confirmingPlugin bool
	// The add-on a link opened the marketplace at (marketlink.go).
	marketSig *ui.Signal[marketLink]
	// marketQueries are the searches of the marketplace's tabs (marketsearch.go).
	marketQueries map[addons.Kind]*marketQuery
	marketFind    marketFind
	// The downloads: what the pages miss of their collections, the
	// collection the downloads page shows, the tracks it lists, and the
	// move of their folder under way, which moveDone of moveTotal bytes
	// came of.
	missingMemos        map[string]missingMemo
	syncMemos           map[string]syncMemo // the pages their downloads took the tracks of last
	albumMemos          map[string]albumMemo
	downloadsOf         string
	downloadsList       downloadsView
	movingDownloads     bool
	moveDone, moveTotal int64

	// cache is what Settings › Playback › Offline cache keeps between
	// frames (settings_cache.go).
	cache cacheView
	// cached are the tracks the offline cache keeps, as Library ›
	// Downloads lists them (downloadscached.go).
	cached cachedList

	// podcasts is what the podcasts' pages keep between frames.
	podcasts podcastPages
	// radio is what the Radio page keeps between frames (radio.go).
	radio radioPages

	// computer is what Library › On this computer keeps between frames.
	computer computerPage

	// backups is what the backups and their dialogs keep between frames.
	backups backupView

	// themeHour restyles the window as the hours of the themes change it
	// (#1852), until hoursClosed, as the window closes.
	themeHour   *time.Timer
	hoursClosed bool

	// main is set in the main window, which alone tells of settings.json.
	// file is settings.json as refresh read it last, toldFile the last of
	// its notices the window told or let go, and fileNotice the one the
	// next frame tells.
	main       bool
	file       app.SettingsFile
	toldFile   int
	fileNotice *app.FileNotice
}

func newShell(a *app.App, p *player.Player) *shell {
	s := &shell{a: a, svc: a.Services(), p: p, router: ui.NewRouter("/"), loads: map[string]any{}, drafts: map[string]*draft{}, shelfScroll: map[string]*ui.ScrollState{},
		wells: map[string]*colorWell{}, tools: map[string]*trackTool{}, keeping: map[string]bool{}, licenseOpen: -1,
		mountedViews: map[*plugins.View]bool{},
		canvasSizes:  map[*plugins.Canvas][2]float32{}, cssColors: map[string]style.Color{}, svgs: map[string]*ui.SVG{},
		shown: map[string]bool{}, showing: map[string]bool{}, segmentLines: map[string]*segmentLine{}, missingMemos: map[string]missingMemo{}}
	s.here.visits = []*visit{{path: s.router.Path()}}
	s.router.BeforeNavigate = s.visited
	s.newSignals()
	s.asking = ui.NewSignal[*question](nil)
	s.naming = ui.NewSignal[*namePrompt](nil)
	s.savingLook = ui.NewSignal(false)
	s.panel = ui.NewSignal("")
	s.paletteOpen = ui.NewSignal(false)
	s.recording = ui.NewSignal("")
	s.resetting = ui.NewSignal(false)
	s.offering = ui.NewSignal[*app.Release](nil)
	// The faces of the font files the user added, before the first look.
	s.registerUserFonts()
	// The player's notices say the errors they know in the language.
	p.SetErrorWords(errorText)
	// The notice of a failure the playback settings change offers them.
	p.SetSettingsErrors(settingsError)
	// The notice of a track the account may play once offers it (#644).
	p.SetAccountErrors(accountError)
	// The notice of a failure at the proxy offers its settings (#660).
	p.SetProxyErrors(proxyError)
	// The covers the downloads keep show without the network, as those of
	// the music on this computer do.
	s.art = newArtworks(s.update, keptArt{s.localArt, s.svc.System.Artwork()})
	s.keptChanged()
	s.cacheChanged()
	s.playChanged()
	s.refresh()
	// The side panel the user left.
	s.panel.Set(s.shownPanel(s.set.Panel))
	// What became of settings.json before the window opened, as the tray
	// opens it again, it doesn't tell.
	s.toldFile = s.file.Seq
	return s
}

// shownPanel is the side panel shown for the setting panel: "" for none,
// and for the comments while they are hidden, as in the settings of a
// computer that a tablet restored.
func (s *shell) shownPanel(panel string) string {
	if panel == "none" || panel == panelComments && s.hidesComments() {
		return ""
	}
	return panel
}

// start follows the player and the app, until the window closes, and
// shows the player's notices and the pages that deep links ask for, and
// takes MixMusic's global keys as the user records keys. The colours the
// settings' wells hold back are saved as the window closes, and as
// MixMusic quits, as Windows ending the session doesn't close it.
func (s *shell) start() {
	s.follow(
		s.p.Notices(func(n player.Notice) { s.update(func() { s.tell(n) }) }),
		s.a.OnNavigate(func(target string) { s.update(func() { s.open(target) }) }),
		s.followCast(),
		s.followQuality(),
		s.followRemote(),
		s.followRooms(),
		s.followOutput(),
		s.followDevices(),
		s.followExclusive(),
		s.a.OnGlobalShortcut(s.globalPress),
		s.a.OnIdentify(func() { s.update(s.identifyChanged) }),
		s.a.OnFlush(s.keepColors),
		s.keepColors,
		// No frame comes while the window is hidden, as in the tray, or
		// minimized, to stop the picture of a music video.
		s.win.OnHide(func() { s.update(s.idleVideo) }),
		s.win.OnMinimize(func() { s.update(s.idleVideo) }),
		s.win.OnShow(func() { s.update(s.wakeVideo) }),
		s.win.OnRestore(func() { s.update(s.wakeVideo) }),
		// Full screen, which the full-screen player follows (#605).
		s.followFullScreen(),
		// Music files dropped on the window play, as those opened with
		// MixMusic do (#645).
		s.win.OnFileDrop(s.dropFiles),
		s.a.OnOpenFiles(func(paths []string) { go s.playFiles(paths) }),
		s.closeVideo,
	)
}

// follow sets the window's signals as the player, the app and the
// computer's appearance change, until it closes, and runs stop then too.
func (s *shell) follow(stop ...func()) {
	s.stop = append(s.stop,
		s.followTrial(),
		s.followPlayer(),
		s.a.Watch(func() { s.update(s.refresh) }),
		s.followLyricsTiming(),
		s.followLyricsPicks(),
		s.svc.Downloads.Watch(func() { s.update(s.keptChanged) }),
		s.svc.System.WatchCache(func() { s.update(s.cacheChanged) }),
		s.svc.LocalFiles.Watch(func() { s.update(s.localChanged) }),
		s.followLibrary(),
		s.followMetered(s.a),
		s.svc.Downloads.OnNetwork(func(online bool) { s.update(func() { s.followNetwork(online) }) }),
		s.followListChecks(),
		mygo.Theme.OnUpdated(func() { s.update(s.restyle) }),
		func() { delete(headsHeld, s.heads.in) },
	)
	s.stop = append(s.stop, stop...)
	s.stop = append(s.stop, s.closeThemeHours)
	s.win.OnClosed(func() {
		for _, fn := range s.stop {
			fn()
		}
	})
}

// attach gives the shell its window, which runs what update kept for it.
func (s *shell) attach(win *mygo.Window) {
	s.pendingMu.Lock()
	s.win = win
	fns := s.pending
	s.pending = nil
	s.pendingMu.Unlock()
	for _, fn := range fns {
		win.Update(fn)
	}
}

// drain runs what update kept without a window.
func (s *shell) drain() {
	s.pendingMu.Lock()
	fns := s.pending
	s.pending = nil
	s.pendingMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// refresh reads the settings and the add-ons again, and the look they make.
// It asks for the accounts again too, which show as they were until the
// answer comes: forgotten, they read as signed out meanwhile, and Spotify
// blinked out of the pages each time the app told of a change (#50).
func (s *shell) refresh() {
	// Before the first, base is the zero value, whose theme no settings
	// read have.
	old, first := s.set, s.base.Theme == ""
	was := s.base
	s.set = s.svc.Preferences.Get()
	// A copy of its own, as the controls change s.set's maps and slices.
	s.base = s.set.Clean()
	if !first {
		s.keepSlid(was, old)
	}
	s.prefs.Set(s.base.Clean())
	s.saves.Set(s.savesNow())
	// Settings changed elsewhere than by the window's controls, which
	// saved what they changed (save): settings.json edited, another window.
	if !first && !reflect.DeepEqual(was, s.base) {
		s.outerPrefs.Set(s.outerPrefs.Peek() + 1)
	}
	s.colorFile = s.svc.Preferences.ColorFile()
	s.file = s.svc.Preferences.File()
	if !first {
		s.followSettings(old)
	}
	if s.main && s.file.Seq > s.toldFile {
		s.toldFile = s.file.Seq
		n := s.file.Notice
		s.fileNotice = &n
	}
	s.inv = s.svc.Addons.List()
	// A command to choose each theme, which the frames list.
	s.themeCommands = s.themeCommands[:0]
	for _, t := range s.inv.Themes {
		id := t.ID
		s.themeCommands = append(s.themeCommands, command{"theme." + id, locales.CmdThemeTitle(t.Name), "", "themes", func() { s.chooseTheme(id) }})
	}
	s.refetch("accounts")
	// The pages are of the account or channel used before, as after a
	// choice in Settings › Accounts, which another window may have made.
	if using := s.svc.Accounts.YouTubeInUse(); using != s.youtubeInUse {
		if !first {
			s.forgetLoads()
		}
		s.youtubeInUse = using
	}
	s.followCountry()
	if s.offer == nil {
		s.offer = s.svc.System.UpdateOffer()
		s.offering.Set(s.offer)
	}
	s.restyle()
	s.syncPlugins()
	// What the app tells of, as the power, the file's mistake or an assistant
	// connected, which the pages show: they ask again.
	s.touch()
}

// restyle makes the look again, of the settings, the colour file, the
// computer's appearance and the artwork playing. The windows' own parts,
// as the title bar and its buttons, take the theme's light or dark: the
// computer's while the theme follows it, which it reads then. A colour
// file with one set of colours, as pywal's, decides light or dark instead,
// and while the theme follows the computer, the theme of the file's mode
// shows. The appearance is set straight to the file's mode then, never to
// the computer's first, which would make the title bar flicker.
func (s *shell) restyle() {
	set := s.worn()
	set.FontScale = s.textScale()
	// A theme tried, its own colours (themetry.go).
	themes := wearTrial(&set, s.inv.Themes)
	var file colorfile.Colors
	if set.ColorSource != settings.ColorsTheme && !onPhone {
		file = s.colorFile.Colors
	}
	dark, one := fileMode(file)
	if s.oneMode = one; one {
		s.stopThemeHour()
		s.lk = newLook(set, themes, dark, s.artColor, file)
		if s.lk.dark {
			setAppearance(mygo.ThemeDark)
		} else {
			setAppearance(mygo.ThemeLight)
		}
	} else {
		// Themes that go by the hours set the window's mode as a theme does.
		bySystem := set.FollowSystem && !set.ByHours()
		if bySystem {
			setAppearance(mygo.ThemeSystem)
		}
		s.lk = newLook(set, themes, set.DarkAt(themeClock(), computerDark()), s.artColor, file)
		switch {
		case bySystem:
		case s.lk.dark:
			setAppearance(mygo.ThemeDark)
		default:
			setAppearance(mygo.ThemeLight)
		}
		s.followThemeHours()
	}
	if trial.theme != nil {
		// A theme tried offers no style of the lyrics to choose and keep.
		s.lk.themeLyrics = themeLyricStyles(s.inv.Themes)
	}
	s.art.phosphor = s.lk.fx.phosphor
	s.plugins.SetTheme(pluginTheme(&s.lk))
	// The look made again keeps the phone's measures, and a phone's
	// status bar draws its icons to read on the theme's ground.
	s.phoneLook(s.phone.on)
	if onPhone {
		setBarStyle(barStyleOf(s.lk.dark))
	}
	tokenAccent(&s.lk)
	s.setLook()
}

// artColorRetry is how long the accent waits to ask for the colour of
// artwork that couldn't load again; tests shorten it.
var artColorRetry = 10 * time.Second

// followArtwork takes the accent from the artwork of what plays, as the
// settings ask, or the theme's ground does: once a track with other
// artwork starts, it asks for the artwork's colour, beside the main
// thread, and again a while after it couldn't.
func (s *shell) followArtwork() {
	url := ""
	if cur, ok := s.st.Current(); ok {
		url = artworkURL(cur.Track.Artwork, 120)
	}
	switch {
	case url == "":
		s.artURL = ""
		if s.artColor != "" {
			s.artColor = ""
			s.restyle()
		}
		return
	case !s.set.DynamicAccent && !s.lk.fx.wash && !s.lk.fx.cover && *s.set.LayoutGround() == settings.GroundTheme, url == s.artURL:
		return
	}
	s.artURL = url
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		color, err := s.svc.System.ArtworkColor(ctx, url)
		s.update(func() {
			if s.artURL != url {
				return // another track's meanwhile
			}
			if err != nil {
				color = ""
				time.AfterFunc(artColorWait(err), func() {
					s.update(func() {
						if s.artURL == url {
							s.artURL = "" // the next frame asks again
						}
					})
				})
			}
			if color != s.artColor {
				s.artColor = color
				s.restyle()
			}
		})
	}()
}

// question is what a dialog asks before an action: run does it, and
// cancel, if set, runs when the user turns it down.
type question struct {
	title, message, ok string
	run, cancel        func()

	// cancelLabel, if set, is the words of the button that turns it down.
	cancelLabel string
}

// ask has a dialog ask the user before run does what it says.
func (s *shell) ask(title, message, ok string, run func()) {
	s.asking.Set(&question{title: title, message: message, ok: ok, run: run})
}

// questionDialog shows the question asked, if any. What waited its turn
// comes up once the one before it was answered.
func (s *shell) questionDialog() {
	ui.Watch(s.asking.Get, func(q, _ *question) {
		if q == nil && len(s.queued) > 0 {
			next := s.queued[0]
			s.queued = s.queued[1:]
			s.asking.Set(next)
		}
	})
	dialogOf(s.asking, func(q *question, open *ui.Signal[bool]) {
		cancel := q.cancelLabel
		if cancel == "" {
			cancel = locales.ShortcutsCancel()
		}
		answered := false
		ui.OnCleanup(func() {
			if !answered && q.cancel != nil {
				q.cancel()
			}
		})
		s.confirmWith("question", open, q.title, q.message, q.ok, cancel, func() {
			answered = true
			q.run()
		})
	})
}

// askLater has a dialog ask q, once the question asked now, if any, was
// answered.
func (s *shell) askLater(q *question) {
	if s.asking.Peek() == nil {
		s.asking.Set(q)
		return
	}
	s.queued = append(s.queued, q)
}

// withdraw takes back a question asked, answered or not.
func (s *shell) withdraw(q *question) {
	s.queued = slices.DeleteFunc(s.queued, func(o *question) bool { return o == q })
	if s.asking.Peek() == q {
		s.asking.Set(nil)
	}
}

// namePrompt asks for a name, as a new mix's: what the dialog says, the
// name so far, and what is done with it once confirmed.
type namePrompt struct {
	title, label, confirm string
	value                 *ui.Signal[string]
	done                  func(name string)

	// check, if set, is a check box under the name, which done reads: Keep
	// it in step, of a mix saved to YouTube Music (mixsync.go).
	check *nameCheck
}

// promptName asks for a name, starting from value, and runs done with it
// once the user confirms it.
func (s *shell) promptName(title, label, value, confirm string, done func(name string)) {
	s.naming.Set(&namePrompt{title: title, label: label, value: ui.NewSignal(value), confirm: confirm, done: done})
}

// promptDialog shows the name asked for, if any.
func (s *shell) promptDialog() {
	dialogOf(s.naming, func(p *namePrompt, open *ui.Signal[bool]) {
		name := func() string { return strings.TrimSpace(p.value.Get()) }
		ok := func() {
			if n := strings.TrimSpace(p.value.Peek()); n != "" {
				s.closeDialog(open)
				p.done(n)
			}
		}
		s.dialog(open, dialogOptions{key: "prompt", title: s.lk.words(p.title)}, func() {
			s.keyboard(ui.TextInput(p.value), fieldName).Placeholder(s.lk.sentence(p.label)).OnSubmit(ok).Key("prompt").AutoFocus().Label(p.label).Style(fieldWidth(360))
			if p.check != nil {
				s.checkboxOf(p.check.on, p.check.label).Key("prompt-check")
			}
		}, func() {
			s.dialogButton("prompt-cancel", locales.ShortcutsCancel(), false).OnClick(func() { s.closeDialog(open) })
			s.dialogButton("prompt-ok", p.confirm, true).Disabled(func() bool { return name() == "" }).OnClick(ok)
		})
	})
}

// offerCrashReport asks, when MixMusic crashed the time before, to report
// it on GitHub; either way, it doesn't ask again.
func (s *shell) offerCrashReport() {
	report := s.svc.System.LastCrash()
	if report == "" {
		return
	}
	message := locales.NativeCrashMessage(report)
	if !opensFolders() {
		message = locales.NativeCrashMessagePhone(report)
	}
	s.asking.Set(&question{
		title:   locales.NativeCrashTitle(),
		message: message,
		ok:      locales.NativeCrashReport(),
		run: func() {
			s.svc.System.DismissCrash()
			go func() {
				s.opened(s.svc.System.OpenExternal(s.svc.System.ReportURL(context.Background())))
				if opensFolders() {
					_ = s.svc.System.OpenLogsFolder()
					return
				}
				// A phone's logs folder can't be opened: the report goes
				// to the system's save picker, to attach to the report.
				_, _ = s.svc.System.SaveLogCopy(report)
			}()
		},
		cancel: s.svc.System.DismissCrash,
	})
}

// isDark reports whether the computer is in dark mode. It asks MyGo's main
// loop, which tests don't run.
var isDark = func() bool { return mygo.Theme.IsDark() }

// systemTextScale is how many times larger than usual the system asks for
// text to be: 1 on a Mac, which has no such setting. It asks MyGo's main
// loop, which tests don't run.
var systemTextScale = func() float64 { return mygo.Theme.Preferences().TextScale }

// textScale is how large the text shows: the size of the settings, of the one
// the system asks for, up to the largest the pages have room for (#1614).
func (s *shell) textScale() float64 {
	return min(s.set.FontScale*systemTextScale(), settings.MaxFontScale)
}

// setAppearance gives the windows' own parts, their title bars and the
// system's menus, a light or dark appearance, or the computer's. Once set,
// isDark tells it.
var setAppearance = func(source mygo.ThemeSource) {
	if mygo.Theme.Source() != source {
		mygo.Theme.SetSource(source)
	}
}

// copyText puts text on the computer's clipboard. It asks MyGo's main
// loop, which tests don't run.
var copyText = func(text string) { mygo.Clipboard.WriteText(text) }

// navigate shows the page at path.
func (s *shell) navigate(path string) { s.router.Push(path) }

// open shows what a deep link asks for: a page, or the lyrics, which show
// in the side panel. A search shows in the search box too.
func (s *shell) open(target string) {
	if target == "/lyrics" {
		s.showPanel("lyrics")
		return
	}
	// The tray's Full-screen player (#605).
	if target == app.FullPlayerPath {
		s.openFullPlayer()
		return
	}
	// The floating lyrics' badge (#1608).
	if target == app.AudioQualityPath {
		s.qualityOpen().Set(true)
		return
	}
	if s.openIdentified(target) {
		return
	}
	if u, err := url.Parse(target); err == nil && u.Path == "/search" {
		s.query = u.Query().Get("q")
		if s.searchIn != nil {
			// With the caret at its end, where the box has the focus.
			s.searchIn.ReplaceText(0, 1<<30, s.query)
		}
		s.boxHolds(s.query)
		s.queryTyped.Set(s.query)
	}
	if l, ok := marketLinkOf(target); ok {
		s.openMarketAt(l)
		return
	}
	s.navigate(target)
}

// loaded is what a page shows that comes from the network.
type loaded[T any] struct {
	// ver counts its changes, made as it is first followed (follow): fetch
	// reads it, for what is built of it, as an island, to follow it.
	ver   *ui.Signal[int]
	value T
	err   error
	done  bool
	// again has fetch ask once more; asks counts the times it asked, and
	// answers the answers it took. asking is set while the last ask has no
	// answer yet.
	again   bool
	asks    int
	answers int
	asking  bool
	// refreshing is set from the user's refresh until its answer comes.
	refreshing bool
	// part is what a list that streams (streamed) has read so far, while
	// it comes: its first answer isn't done, and coming is set. A page
	// that wants the whole list waits for done, as it did.
	part   T
	coming bool
}

// fetch returns what get gives for key, which it asks for once, beside the
// main thread: until it comes, the result isn't done. Asked to ask again,
// by refetch or a refresh, it keeps what it got until the new answer
// comes, and a refresh that fails keeps it after. Called where signals
// are followed, as in an island, it is followed as it changes.
func fetch[T any](s *shell, key string, get func(ctx context.Context) (T, error)) *loaded[T] {
	return fetchAs(s, key, get, false)
}

// fetchAs is fetch, which for a list that streams hands what get reads of
// it, page after page, to the page as it comes (media.WithPartial), for
// the first answer only: a refresh keeps what it shows until the answer.
func fetchAs[T any](s *shell, key string, get func(ctx context.Context) (T, error), streams bool) *loaded[T] {
	// What a page fetches, a refresh asks again for while it shows. The
	// accounts follow the app's changes (refresh): no page refreshes them.
	if s.cur != nil && key != "accounts" && !s.cur.keys[key] {
		s.cur.keys[key] = true
		s.partsChanged()
	}
	l, ok := s.loads[key].(*loaded[T])
	if !ok || !l.done {
		s.foundWaits()
	}
	if ok && !l.again {
		l.follow()
		return l
	}
	if strings.HasPrefix(key, "search") || strings.HasPrefix(key, "suggest") {
		s.ai.reload() // a new search is a new load: the labels learned since count
	}
	if !ok {
		l = &loaded[T]{}
		s.loads[key] = l
	}
	l.follow()
	l.again = false
	l.asking = true
	l.asks++
	ask, refreshing := l.asks, l.refreshing
	startLoad(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if streams {
			ctx = media.WithPartial(ctx, func(read T) {
				s.update(func() {
					if l.asks == ask && !l.done {
						l.part, l.coming = read, true
						l.changed()
					}
				})
			})
		}
		v, err := get(ctx)
		s.update(func() {
			// An answer to an older ask that comes last is older too.
			if l.asks != ask {
				return
			}
			defer s.loadsChanged()
			if !(l.done && l.err == nil && err == nil && sameAccounts(l.value, v)) {
				defer l.changed()
			}
			var none T
			l.part, l.coming = none, false
			l.refreshing, l.asking = false, false
			if refreshing && err != nil && l.done && l.err == nil {
				// Unless the page forgot it meanwhile, as after signing in.
				if cur, _ := s.loads[key].(*loaded[T]); cur == l {
					s.refreshFailed(err)
				}
				return
			}
			l.value, l.err, l.done = v, err, true
			l.answers++
		})
	})
	return l
}

// sameAccounts tells whether was and now are the same state of the accounts. The
// window asks for it again at each change the app tells of (refresh), which few
// are of the accounts: the page shown isn't made a second time for the answer.
func sameAccounts(was, now any) bool {
	st, ok := was.(app.AccountsStatus)
	return ok && reflect.DeepEqual(any(st), now)
}

// startLoad starts what a load asks, or the switch between a song and its video,
// beside the main thread. Tests hold it.
var startLoad = func(ask func()) { go ask() }

// forget drops what fetch got for key, so that the page asks again: what
// was built of it is made again, and fetches it anew.
func (s *shell) forget(key string) {
	l, ok := s.loads[key]
	delete(s.loads, key)
	if l, follows := l.(interface{ changed() }); follows {
		l.changed()
	} else if ok {
		// What shows it follows no signal of its own.
		s.touch()
	}
	s.loadsChanged()
}

// forgetLoads drops every load the pages fetched, so that what follows them
// asks again: after a sign-in or a change of the services shown, whose
// answers are of the account or the services before. A load that is only
// cleared from the map would leave the pages that read it as they were.
func (s *shell) forgetLoads() {
	for key := range s.loads {
		s.forget(key)
	}
	clear(s.loads)
}

// refetch has fetch ask again for key, while the page goes on showing what
// it got: forgotten, it would show nothing, or what a zero value means,
// until the answer comes.
func (s *shell) refetch(key string) {
	if l, ok := s.loads[key].(interface{ askAgain() }); ok {
		l.askAgain()
		s.loadsChanged()
	}
}

func (l *loaded[T]) askAgain() {
	l.again = true
	l.changed()
}

// follow has what reads l follow its changes.
func (l *loaded[T]) follow() {
	if l.ver == nil {
		l.ver = ui.NewSignal(0)
	}
	l.ver.Get()
}

// changed tells what was built of l that it changed.
func (l *loaded[T]) changed() {
	if l.ver != nil {
		l.ver.Set(l.ver.Peek() + 1)
	}
}

func hexColor(c style.Color) string {
	n := nrgba(c)
	return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B)
}

// themeClock is the time the hours of the themes go by: tests set it.
var themeClock = time.Now

// themeCheck is the longest the window goes without looking at the clock
// while the themes go by the hours: a timer stands still while the computer
// sleeps, and the clock may be set.
const themeCheck = 15 * time.Minute

// themeAfter arms the timer of the hours: tests catch it.
var themeAfter = time.AfterFunc

// followThemeHours has the window made again as the hours of the themes change
// it, where the themes go by them (#1852): at the next hour they say, a
// moment after, as a timer may come early, or sooner to look again.
func (s *shell) followThemeHours() {
	s.stopThemeHour()
	now := themeClock()
	next := s.set.NextThemeHour(now)
	if next.IsZero() || s.hoursClosed || s.oneMode {
		return
	}
	s.themeHour = themeAfter(min(next.Sub(now)+time.Second, themeCheck), func() { s.update(s.themeHourTick) })
}

// themeHourTick makes the window again where the hours have the other theme
// show now, and else looks again later.
func (s *shell) themeHourTick() {
	if s.hoursClosed {
		return
	}
	// A theme tried shows in both modes, until the trial ends: its bar names
	// the theme Back wears, which may be the other mode's now (themetry.go).
	if trial.theme != nil {
		trialChanged(false)
	} else if !s.oneMode && s.set.DarkAt(themeClock(), isDark()) != s.lk.systemDark {
		s.restyle()
		s.touch()
		return
	}
	s.followThemeHours()
}

// closeThemeHours stops the hours of the themes for good, as the window
// closes: a refresh after it arms no timer.
func (s *shell) closeThemeHours() {
	s.hoursClosed = true
	s.stopThemeHour()
}

// stopThemeHour stops the timer of the next hour of the themes, as the window
// closes or the hours change.
func (s *shell) stopThemeHour() {
	if s.themeHour != nil {
		s.themeHour.Stop()
		s.themeHour = nil
	}
}
