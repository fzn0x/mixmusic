package app

import (
	"context"
	"log"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/locales"
)

// URLScheme is the scheme of MixMusic's deep links, such as
// mixmusic://search?q=daft+punk.
const URLScheme = "mixmusic"

// mediaKeys are the global shortcuts of the keyboard's media keys.
var mediaKeys = map[string]Command{
	"MediaPlayPause":     CommandToggle,
	"MediaNextTrack":     CommandNext,
	"MediaPreviousTrack": CommandPrevious,
	"MediaStop":          CommandPause,
}

// Start opens the main window and puts MixMusic on the desktop: the tray
// icon, the media keys and the user's global shortcuts, the deep links of
// portable copies. It runs once the app is ready. Phones have none of
// these: what belongs to computers stays out there (#885).
func (a *App) Start() {
	// Before any window: the first web view may open with one.
	nameFlatpak()
	// Quitting closes every window; the main window must close then, not
	// hide in the tray, or the quit stops there.
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting.Store(true) })
	// What waits a moment to be saved is saved as MixMusic quits: once its
	// windows closed, before the single instance lock is released and an
	// update's restart starts the new copy, and again once the loop
	// stopped, which is all that runs when Windows ends the session. The
	// second writes the queue again only if the player changed since.
	// Nothing after mygo.App.Run in main would do: Windows ends the
	// process before it returns.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.flush() })
	mygo.App.OnQuit(a.flush)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.stopSoloist() })
	// The listener stops hearing Spotify as MixMusic quits: on macOS, its
	// tap and the device that reads it go.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if l := a.listen.Load(); l != nil {
			l.close()
		}
	})
	if registersScheme(runtime.GOOS, mygo.App.IsPackaged()) {
		if err := mygo.App.RegisterURLScheme(URLScheme); err != nil {
			log.Printf("mixmusic: registering %s links: %v", URLScheme, err)
		}
	}
	// Dates, times and numbers in the computer's formats, from the main
	// window's first frame.
	followRegion()
	// YouTube Music's country, which may be the computer's region (#650).
	a.followCountry()
	// A start at login hides the window in the tray: where the desktop
	// shows no tray icon, it opens as any start does (#1294).
	atLogin := mygo.App.WasOpenedAtLogin()
	hidden := atLogin && trayHost()
	if a.openMain(hidden) == nil {
		return
	}
	// Edits of settings.json apply while MixMusic runs. The watch starts
	// beside the main thread, as WatchFiles waits for it to enroll.
	ctx, stop := context.WithCancel(context.Background())
	a.mu.Lock()
	a.stopWatch = stop
	a.mu.Unlock()
	go a.watchSettings(ctx)
	a.watchPower(ctx)
	a.tellStart()
	a.setupTray()
	if hidden && !a.hasTray() {
		// No tray came up: the window it hid has no other way back.
		a.showMain()
	}
	a.followLanguage()
	if a.settings.Get().CloseToTray && !onPhone {
		a.runInBackground()
	}
	a.applyMediaKeys(a.settings.Get().MediaKeys)
	// The colour file New read: from now on, as it changes.
	a.followColorFile(a.settings.Get().Clean())
	// Keys that were in use at the last start may be free now.
	if a.applyGlobalShortcuts(false) {
		notify()
	}
	a.watchUpdates()
	a.watchNewEpisodes()
	a.watchListChecks()
	a.watchBackups()
	a.watchMemory()
	a.watchNetwork()
	// The notices of Discord's Social SDK, in a phone's build that has it,
	// read beside the windows, which About's licenses show (#1151).
	phoneDiscordNotices()
	a.saveAsSuspended()
	a.watchCast()
	a.watchRemote()
	a.watchRooms()
	a.downloads.Start()
	a.watchCards()
	a.fillDownloadsLyrics()
	a.startLocalFiles()
	a.resumeImport()
	a.keepMixesInStep()
	go a.keepYTDLPCurrent()
	go a.keepSoloistCurrent()
}

// keepYTDLPCurrent updates the yt-dlp MixMusic installed a minute after
// start, then once a day: YouTube changes often, and an old yt-dlp stops
// finding its streams. Phones run no yt-dlp: it returns at once there.
func (a *App) keepYTDLPCurrent() {
	if onPhone {
		return
	}
	wait := time.Minute
	for {
		time.Sleep(wait)
		wait = 24 * time.Hour
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		updated, err := a.tools.UpdateYTDLP(ctx)
		cancel()
		switch {
		case err != nil:
			log.Printf("mixmusic: updating yt-dlp: %v", err)
		case updated:
			log.Printf("mixmusic: updated yt-dlp")
		}
	}
}

// openMain opens the main window, with its player, hidden when MixMusic
// starts at login. Where MixMusic can't play, it says why and quits, and
// returns nil. With close to the tray on, closing it hides it, on macOS
// out of full screen first.
func (a *App) openMain(hidden bool) *mygo.Window {
	if _, err := a.startGoPlayer(); err != nil {
		log.Printf("mixmusic: can't play: %v", err)
		cant := locales.PlayerCantPlayHere()
		if onPhone {
			cant = locales.PlayerCantPlayHereDevice()
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageError, Title: "MixMusic",
			Message: cant, Detail: ErrorWords(err)})
		mygo.App.Quit()
		return nil
	}
	win := a.opts.Interface(a, hidden)
	if !onPhone {
		a.attachTaskbar(win)
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if a.closeHides() {
			e.PreventDefault()
			a.trayHide.hide(win) // keep playing in the tray
		}
	})
	win.OnEnterFullScreen(func() { a.trayHide.entered(win) })
	win.OnLeaveFullScreen(func() { a.trayHide.left(win) })
	win.OnClosed(func() {
		a.mu.Lock()
		if a.main == win {
			// The thumbnail's buttons go with their window.
			a.main, a.taskbar = nil, nil
			a.trayHide.forget()
		}
		mini := a.mini
		a.mu.Unlock()
		if mini != nil {
			mini.Close()
		}
		a.closeNotch()
		a.closeFloatingLyrics()
		// Spotify's hidden page goes with the main window: open, it would
		// keep MixMusic running, and playing, with no window to show it.
		a.here.close()
	})
	a.mu.Lock()
	a.main = win
	a.mu.Unlock()
	// The player may have told what plays before the window opened.
	a.retitle()
	a.followNotch()
	a.followFloatingLyrics()
	return win
}

// titleWait is how long the main window's title waits to change. As one
// track ends and the next loads, the player tells of a pause a moment
// before it tells of the next track: the title goes from one track to the
// other.
var titleWait = 200 * time.Millisecond

// retitle names what plays in the main window's title, a moment later,
// with what changes meanwhile (#105). It changes while the window is
// minimized too, when it draws no frames, for the taskbar and the window
// switcher show the title then.
func (a *App) retitle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.main == nil || a.retitling {
		return
	}
	a.retitling = true
	time.AfterFunc(titleWait, func() {
		mygo.App.WhenReady(func() {
			a.mu.Lock()
			a.retitling = false
			win, np := a.main, a.nowPlaying
			a.mu.Unlock()
			// On the main thread, where SetTitle doesn't wait, and never
			// with a.mu held, which the main thread takes too.
			if t := windowTitle(np, a.settings.Get().ShowInTitle); win != nil && win.Title() != t {
				win.SetTitle(t)
			}
		})
	})
}

// showMain shows the main window, opening it again if it was closed.
func (a *App) showMain() {
	a.mu.Lock()
	win := a.main
	a.mu.Unlock()
	if win == nil {
		if win = a.openMain(false); win == nil {
			return
		}
	}
	if win.IsMinimized() {
		win.Restore()
	}
	// Hidden in the tray out of full screen, it goes back in. A hide on its
	// way out of full screen is called off.
	fullScreen := a.trayHide.shown(win.IsVisible())
	win.Show()
	win.Focus()
	if fullScreen {
		win.SetFullScreen(true)
	}
}

// showMini shows the mini player. Phones have none: the window shown last
// fills their screen. An iPad shows it in a window of its own
// (Options.MiniOnPhone, #913).
func (a *App) showMini() {
	if onPhone && (a.opts.MiniOnPhone == nil || !a.opts.MiniOnPhone()) {
		return
	}
	a.mu.Lock()
	mini := a.mini
	a.mu.Unlock()
	if mini != nil {
		mini.Show()
		mini.Focus()
		return
	}
	if a.goPlayer.Load() == nil {
		return
	}
	mini = a.opts.Mini(a)
	if mini == nil {
		return
	}
	mini.OnClosed(func() {
		a.mu.Lock()
		if a.mini == mini {
			a.mini = nil
			a.miniOpen.Store(false)
		}
		a.mu.Unlock()
		// The main window shows the picture of a music video again.
		notify()
	})
	a.mu.Lock()
	a.mini = mini
	a.miniOpen.Store(true)
	a.mu.Unlock()
	// The main window leaves the picture of a music video to it.
	notify()
}

// trayMenu is the menu of the tray icon, which controls the player, in
// the app's language.
func (a *App) trayMenu() []*mygo.MenuItem {
	cmd := func(c Command) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { a.command(PlayerCommand{Command: c}) }
	}
	items := []*mygo.MenuItem{
		{Label: locales.TrayPlayPause(), Click: cmd(CommandToggle)},
		{Label: locales.TrayNext(), Click: cmd(CommandNext)},
		{Label: locales.TrayPrevious(), Click: cmd(CommandPrevious)},
		a.sleepTrayItem(),
		a.identifyTrayItem(),
		a.privateTrayItem(),
		mygo.Separator(),
		{Label: locales.TrayShowMixMusic(), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMain() }},
		// The full-screen player, beside the mini player (#605).
		{Label: locales.FullPlayerTitle(), Click: func(*mygo.MenuItem, *mygo.Window) { a.showFullPlayer() }},
		{Label: locales.TrayMiniPlayer(), Click: func(*mygo.MenuItem, *mygo.Window) { a.showMini() }},
	}
	// The floating lyrics, beside the mini player (#607).
	items = append(items, a.floatingTrayItems()...)
	return append(items, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleQuit})
}

// closeHides tells whether closing the main window hides it in the tray:
// with close to the tray on, a tray, a desktop that lets MixMusic run in
// the background, and one that shows its icon, where the window comes
// back. The host may come and go, so it is asked as the window closes
// (#1294).
func (a *App) closeHides() bool {
	return a.hasTray() && a.settings.Get().CloseToTray && !a.backgroundAsks.refused.Load() && !a.quitting.Load() && trayHost()
}

// hasTray tells whether the tray icon was added.
func (a *App) hasTray() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tray != nil
}

// setupTray adds the tray icon, whose menu controls the player. Phones
// have no tray.
func (a *App) setupTray() {
	if len(a.opts.TrayIcon) == 0 || onPhone {
		return
	}
	opts := mygo.TrayOptions{Icon: a.opts.TrayIcon, ToolTip: "MixMusic"}
	if runtime.GOOS == "linux" {
		// AppIndicator reports no clicks: it shows the menu, made again as
		// the language changes (followLanguage).
		opts.Menu = mygo.NewMenu(a.trayMenu())
	}
	tray, err := mygo.NewTray(opts)
	if err != nil {
		log.Printf("mixmusic: tray: %v", err)
		return
	}
	if runtime.GOOS != "linux" {
		// A click shows the window; a right click, the menu.
		tray.OnClick(a.showMain)
		tray.OnRightClick(func() {
			tray.SetMenu(mygo.NewMenu(a.trayMenu()))
			tray.PopUpMenu()
			tray.SetMenu(nil)
		})
	}
	a.mu.Lock()
	a.tray = tray
	a.mu.Unlock()
	// The settings page shows Close to the tray only with a tray (#1291).
	notify()
}

// MediaKeysAsShortcuts reports whether the keyboard's media keys reach
// MixMusic as global shortcuts on goos, which the Media keys switch turns
// on and off. On macOS they reach it through Now Playing, as the buttons
// of headphones do (nowplaying_darwin.go): its global shortcuts take no
// media keys, and each one failed to register at every start. On Wayland
// the desktop hands them to the player through MPRIS (nowplaying), as it
// does to every player, and a shortcut for them would only ask the user to
// confirm keys nobody set (#1294). Phones have no global shortcuts.
func MediaKeysAsShortcuts(goos string) bool {
	return mediaKeysAsShortcuts(goos, OnWayland())
}

// mediaKeysAsShortcuts is MediaKeysAsShortcuts, told whether the session
// is Wayland's.
func mediaKeysAsShortcuts(goos string, wayland bool) bool {
	return goos != "darwin" && !phoneOS(goos) && !(goos == "linux" && wayland)
}

// registersScheme tells whether MixMusic registers its links with the
// system as it starts on goos: a copy that isn't packaged does, as a
// portable one, on Windows and Linux. Packages register them as they
// install, and macOS and phones know them from the bundle and the
// manifest.
func registersScheme(goos string, packaged bool) bool {
	return goos != "darwin" && !phoneOS(goos) && !packaged
}

// trayHost tells whether the desktop shows the tray icon now: it asks at
// once, as a window closes or MixMusic starts hidden, rarely both, and
// waits a moment at most.
var trayHost = TrayHostNow

// applyMediaKeys registers the media keys as global shortcuts, or
// unregisters them.
func (a *App) applyMediaKeys(on bool) {
	hk := a.hotkeys()
	if hk == nil || !MediaKeysAsShortcuts(runtime.GOOS) {
		return
	}
	a.mu.Lock()
	changed := a.mediaKeys != on
	a.mediaKeys = on
	a.mu.Unlock()
	if !changed {
		return
	}
	for key, c := range mediaKeys {
		if !on {
			hk.Unregister(key)
			continue
		}
		if err := hk.Register(key, func() { a.command(PlayerCommand{Command: c}) }); err != nil {
			log.Printf("mixmusic: media key %s: %v", key, err)
		}
	}
}

// deepLinkPathRe matches the paths deep links may open.
var deepLinkPathRe = regexp.MustCompile(`^/(search|album|artist|playlist|library|settings|marketplace|lyrics|stats|explore|mood)(/[A-Za-z0-9:_%=-]*)?$`)

// HandleURL opens a deep link: mixmusic://search?q=…, mixmusic://album/<id>,
// mixmusic://play/<track id> and the like. Register it with
// mygo.App.OnOpenURL before the app runs.
func (a *App) HandleURL(raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != URLScheme {
		return
	}
	path := "/" + u.Host + strings.TrimSuffix(u.Path, "/")
	mygo.App.WhenReady(func() {
		// mixmusic://next and the like control the player, and show
		// nothing.
		if a.followControl(u) {
			return
		}
		if id, ok := strings.CutPrefix(path, "/play/"); ok {
			a.command(PlayerCommand{Command: CommandPlayTrack, TrackID: id})
			return
		}
		// mixmusic://join/<code>#… opens a room's invite (room.go).
		if a.followRoomLink(u, a.showMain) {
			return
		}
		if !deepLinkPathRe.MatchString(path) {
			return
		}
		a.showMain()
		target := path
		if q := u.Query().Encode(); q != "" {
			target += "?" + q
		}
		a.navigateTo(target)
	})
}

// navigateTo shows a page of the main window.
func (a *App) navigateTo(target string) {
	a.mu.Lock()
	fn := a.onNavigate
	a.mu.Unlock()
	if fn != nil {
		(*fn)(target)
	}
}

// OnNavigate has fn show the pages that deep links ask for: the main
// window's, until cancel.
func (a *App) OnNavigate(fn func(target string)) (cancel func()) {
	p := &fn
	a.mu.Lock()
	a.onNavigate = p
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		if a.onNavigate == p {
			a.onNavigate = nil
		}
		a.mu.Unlock()
	}
}

// SecondInstance shows the main window when the user starts MixMusic again,
// unless the start asks for commands of the player, as --next or
// mixmusic://next do: they run with no window coming forward (#590).
func (a *App) SecondInstance(args []string, _ string) {
	whenReady(func() {
		if !a.controlled(args) {
			a.showMain()
		}
	})
}

// Activate shows the main window when the app is activated without it in
// view, as by a click on its Dock icon after it was closed to the tray, or
// while it leaves full screen to hide there.
func (a *App) Activate(bool) {
	whenReady(func() {
		a.mu.Lock()
		win := a.main
		a.mu.Unlock()
		if win == nil || !win.IsVisible() || win.IsMinimized() || a.trayHide.pending() {
			a.showMain()
		}
	})
}

// whenReady runs fn now once MyGo is ready, and before then once it is,
// after Start opened the main window: no window can open earlier, and a
// second start of MixMusic, or a click on its Dock icon, can come while it
// is still starting (#305).
func whenReady(fn func()) {
	if mygo.App.IsReady() {
		fn()
		return
	}
	mygo.App.WhenReady(fn)
}
