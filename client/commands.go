package main

import (
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/plugins"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// command is something the user can do from anywhere: by its shortcut, or
// from the command palette. Its id and shortcut are the web interface's,
// so the shortcuts the user set apply to both.
type command struct {
	id, title, shortcut, group string
	run                        func()
}

// commands are MixMusic's own commands, and those of plugins.
func (s *shell) commands() []command {
	cur, playing := s.st.Current()
	cmds := []command{
		{"player.toggle", locales.CmdPlayerToggle(), "Space", locales.CmdGroupPlayback(), s.p.Toggle},
		{"player.next", locales.CmdPlayerNext(), "Mod+ArrowRight", locales.CmdGroupPlayback(), s.p.Next},
		{"player.previous", locales.CmdPlayerPrevious(), "Mod+ArrowLeft", locales.CmdGroupPlayback(), s.p.Previous},
		{"player.forward", s.skipLabel(true), "ArrowRight", locales.CmdGroupPlayback(), func() { s.skip(true) }},
		{"player.back", s.skipLabel(false), "ArrowLeft", locales.CmdGroupPlayback(), func() { s.skip(false) }},
		{"player.highlight", locales.PlayerJumpToHighlight(), "", locales.CmdGroupPlayback(), s.jumpToHighlight},
		{"player.volumeUp", locales.CmdPlayerVolumeUp(), "ArrowUp", locales.CmdGroupPlayback(), func() { s.p.SetVolume(s.st.Volume + 0.05) }},
		{"player.volumeDown", locales.CmdPlayerVolumeDown(), "ArrowDown", locales.CmdGroupPlayback(), func() { s.p.SetVolume(s.st.Volume - 0.05) }},
		{"player.mute", locales.CmdPlayerMute(), "M", locales.CmdGroupPlayback(), s.p.ToggleMute},
		{"player.faster", locales.CmdPlayerFaster(), "", locales.CmdGroupPlayback(), func() { s.stepSpeed(1) }},
		{"player.slower", locales.CmdPlayerSlower(), "", locales.CmdGroupPlayback(), func() { s.stepSpeed(-1) }},
		{"player.normalSpeed", locales.CmdPlayerNormalSpeed(), "", locales.CmdGroupPlayback(), func() { s.changeSpeed(1) }},
		{"player.shuffle", locales.PlayerShuffle(), "Mod+S", locales.CmdGroupPlayback(), s.p.ToggleShuffle},
		{"player.repeat", locales.CmdPlayerRepeat(), "Mod+R", locales.CmdGroupPlayback(), s.p.CycleRepeat},
		{"player.like", locales.CmdPlayerLike(), "Mod+L", locales.CmdGroupPlayback(), func() {
			if playing {
				s.setLiked(cur.Track, !s.a.IsLiked(cur.Track.ID))
			}
		}},
		{"player.dislike", locales.CmdPlayerDislike(), "Mod+D", locales.CmdGroupPlayback(), func() {
			if playing {
				s.setDisliked(cur.Track, !s.a.IsDisliked(cur.Track.ID))
			}
		}},
		{"player.radio", locales.CmdPlayerRadio(), "", locales.CmdGroupPlayback(), func() {
			if playing {
				s.startRadio(cur.Track)
			} else {
				s.tell(notice(locales.CmdPlayFirst()))
			}
		}},
		{"player.openFiles", locales.CmdPlayerOpenFiles(), "Mod+O", locales.CmdGroupPlayback(), s.openMusicFiles},
		{"go.home", locales.CmdGoHome(), "Alt+1", locales.CmdGroupGoTo(), func() { s.navigate("/") }},
		{"go.search", locales.RailSearch(), "Mod+F", locales.CmdGroupGoTo(), s.focusSearch},
		{"go.explore", locales.ExploreTitle(), "Alt+5", locales.CmdGroupGoTo(), func() { s.navigate("/explore") }},
		{"go.radio", locales.RadioTitle(), "", locales.CmdGroupGoTo(), func() { s.navigate(radioPagePath) }},
		{"radio.openAddress", locales.RadioOpenAddress(), "", locales.CmdGroupPlayback(), s.openAddressPage},
		{"go.library", locales.RailLibrary(), "Alt+2", locales.CmdGroupGoTo(), func() { s.navigate("/library") }},
		{"go.liked", locales.RailLikedSongs(), "Alt+3", locales.CmdGroupGoTo(), func() { s.navigate("/library/liked") }},
		{"go.downloads", locales.RailDownloads(), "", locales.CmdGroupGoTo(), func() { s.navigate("/library/downloads") }},
		{"go.computer", onThisDevice(), "", locales.CmdGroupGoTo(), func() { s.navigate("/library/computer") }},
		{"go.nowPlaying", locales.CmdGoNowPlaying(), "Alt+4", locales.CmdGroupGoTo(), func() { s.navigate("/now-playing") }},
		{"go.stats", locales.RailStats(), "", locales.CmdGroupGoTo(), func() { s.navigate("/stats") }},
		{"go.marketplace", locales.RailMarketplace(), "", locales.CmdGroupGoTo(), func() { s.navigate("/marketplace") }},
		{"go.settings", locales.RailSettings(), "Mod+,", locales.CmdGroupGoTo(), func() { s.navigate("/settings") }},
		{"go.settingsSearch", locales.SettingsSearchLabel(), "", locales.CmdGroupGoTo(), s.searchSettings},
		{"view.queue", locales.CmdViewQueue(), "Mod+J", locales.CmdGroupView(), func() { s.togglePanel("queue") }},
		{"queue.saveAsMix", locales.SaveQueueCommand(), "", locales.CmdGroupPlayback(), s.saveQueueAsMix},
		{"view.lyrics", locales.CmdViewLyrics(), "Mod+Shift+L", locales.CmdGroupView(), func() { s.togglePanel("lyrics") }},
		{"view.comments", locales.CmdViewComments(), "", locales.CmdGroupView(), func() { s.togglePanel(panelComments) }},
		// Its keys are the full-screen player's now (fullscreen.go).
		{"view.lyricsStage", locales.CmdViewLyricsStage(), "", locales.CmdGroupView(), s.toggleStage},
		{"view.audioQuality", locales.AudioQualityTitle(), "", locales.CmdGroupView(), func() { s.qualityOpen().Set(true) }},
		{"view.lyricsFind", locales.LyricsFind(), "", locales.CmdGroupView(), s.findInLyrics},
		{"view.palette", locales.CmdViewPalette(), "Mod+K", locales.CmdGroupView(), func() { s.paletteOpen.Set(!s.paletteOpen.Peek()) }},
		{"view.mini", locales.CmdViewMini(), miniKeys(), locales.CmdGroupView(), s.showMini},
		{"view.keepOnTop", locales.CmdViewKeepOnTop(), "", locales.CmdGroupView(), s.toggleOnTop},
		{"view.video", locales.CmdViewVideo(), "", locales.CmdGroupView(), s.showOrHideVideos},
		{"view.videoLarger", locales.VideoLargerView(), "", locales.CmdGroupView(), s.toggleLargerVideo},
		{"view.movingCovers", locales.CmdViewMovingCovers(), "", locales.CmdGroupView(), s.toggleMovingCovers},
		{"view.sidebar", locales.CmdViewSidebar(), "Mod+B", locales.CmdGroupView(), s.toggleRail},
		{"view.lastMessage", locales.CmdViewLastMessage(), "", locales.CmdGroupView(), s.toLastMessage},
		{"view.refresh", locales.CmdViewRefresh(), refreshKeys, locales.CmdGroupView(), s.refreshPage},
		{"view.zoomIn", locales.CmdViewZoomIn(), "Mod+=", locales.CmdGroupView(), func() { s.zoomBy(1) }},
		{"view.zoomOut", locales.CmdViewZoomOut(), "Mod+-", locales.CmdGroupView(), func() { s.zoomBy(-1) }},
		{"view.zoomReset", locales.CmdViewZoomReset(), "Mod+0", locales.CmdGroupView(), func() { s.setZoom(1) }},
		{"addons.reload", locales.CmdAddonsReload(), "", locales.CmdGroupAddons(), func() {
			s.plugins.Retry()
			s.svc.Addons.Reload()
			s.tell(notice(locales.CmdAddonsReloaded()))
		}},
		{"settings.openFile", locales.CmdSettingsOpenFile(), "", locales.CmdGroupSettings(), s.openSettingsFile},
		{"library.importPlaylist", locales.PlaylistImportCommand(), "", locales.RailLibrary(), s.openImport},
		{"library.exportLibrary", locales.PlaylistExportLibrary(), "", locales.RailLibrary(), s.exportLibrary},
	}
	cmds = append(cmds, s.headingCommands()...)
	cmds = append(cmds, s.queueCommands()...)
	cmds = append(cmds, s.backupCommands()...)
	cmds = append(cmds, s.themeCommands...)
	cmds = append(cmds, s.floatingLyricsCommands()...)
	cmds = append(cmds, s.miniShapeCommands()...)
	// Full screen, and the full-screen player (#605).
	cmds = append(cmds, s.fullScreenCommands()...)
	cmds = append(cmds, s.lyricStyleCommands()...)
	cmds = append(cmds, s.identifyCommands()...)
	cmds = append(cmds, s.privateCommands()...)
	cmds = append(cmds, s.youtubeAccountCommands()...)
	cmds = append(cmds, s.sleepCommands()...)
	cmds = append(cmds, s.sayCommands()...)
	cmds = append(cmds, s.loopCommands()...)
	cmds = append(cmds, s.moodCommands()...)
	cmds = append(cmds, s.pitchCommands()...)
	cmds = append(cmds, s.arrangeCommands()...)
	for _, pc := range s.plugins.Commands() {
		cmds = append(cmds, command{pc.ID, pc.Title, pc.Shortcut, locales.CmdGroupPlugins(), pc.Run})
	}
	if !s.set.YouTubeMusicOn {
		// Explore is YouTube Music's (#951).
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return c.id == "go.explore" })
	}
	if !canKeepOnTop() {
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return c.id == "view.keepOnTop" })
	}
	if s.phoneWindow() {
		// A phone's window has no sidebar to collapse (#1292).
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return c.id == "view.sidebar" })
	}
	if onPhone {
		cmds = slices.DeleteFunc(cmds, func(c command) bool {
			// An iPad keeps the mini player's (#913).
			return computerCommands[c.id] && !(c.id == "view.mini" && hasMini())
		})
	}
	if s.hidesComments() {
		cmds = slices.DeleteFunc(cmds, func(c command) bool { return c.id == "view.comments" })
	}
	return cmds
}

// computerCommands are the commands a phone leaves out (#893): the mini
// player and a window kept on top, as a phone shows one window; settings.json
// in an editor; and the backups, whose restore starts MixMusic again,
// which a phone never does.
var computerCommands = map[string]bool{
	"view.mini": true, "view.keepOnTop": true, "settings.openFile": true,
	// A phone's window fills its screen, as its now playing sheet does.
	"view.fullScreen": true, "view.fullPlayer": true,
	"backup.now": true, "backup.restore": true, "backup.undo": true,
	// Song recognition hears a computer (#637).
	"identify.song": true,
}

// stepSpeed moves the speed of the kind of track that plays, songs or
// podcasts, a quarter up, or down for a negative dir, to the next quarter:
// 1.1× goes up to 1.25×, then 1.5×, and down to 1×. Down from 0.25×, it
// goes to the slowest, 0.2×, rather than 0× (#652).
func (s *shell) stepSpeed(dir int) {
	speed, _ := s.playingSpeed()
	v := *speed
	if dir > 0 {
		v = (math.Floor(4*v) + 1) / 4
	} else {
		v = max((math.Ceil(4*v)-1)/4, settings.MinSpeed)
	}
	s.changeSpeed(v)
}

// changeSpeed sets the speed of the kind of track that plays, songs or
// podcasts, and tells it: a Spotify device plays its track at its own, as a
// live stream plays.
func (s *shell) changeSpeed(v float64) {
	s.setSpeed(v)
	speed, podcasts := s.playingSpeed()
	kind := "songs"
	if podcasts {
		kind = "podcasts"
	}
	why := s.speedLocked()
	var msg string
	switch {
	case *speed == 1 && why == "":
		msg = locales.CmdSpeedOwn(kind)
	case *speed == 1:
		msg = locales.CmdSpeedOwnWhy(kind, why)
	case why == "":
		msg = locales.CmdSpeedAt(kind, speedLabel(*speed))
	default:
		msg = locales.CmdSpeedAtWhy(kind, speedLabel(*speed), why)
	}
	s.tell(notice(msg))
}

// shortcutOf is a command's shortcut: the user's, or its own, unless
// the user gave those keys to another command, which keeps them.
func (s *shell) shortcutOf(cmd command) string {
	if v, ok := s.set.Shortcuts[cmd.id]; ok {
		return v
	}
	if s.givenAway(cmd.id, cmd.shortcut) {
		return ""
	}
	return cmd.shortcut
}

// givenAway tells whether the user gave the keys of a shortcut to a
// command other than id, as its shortcut or its global shortcut.
func (s *shell) givenAway(id, keys string) bool {
	if keys == "" {
		return false
	}
	for other, v := range s.set.Shortcuts {
		if other != id && sameShortcut(v, keys) {
			return true
		}
	}
	for other, v := range s.set.GlobalShortcuts {
		if other != id && sameShortcut(v, keys) {
			return true
		}
	}
	return false
}

// alsoKeys are more shortcuts of commands, which work while a command
// keeps its own: Mod+Shift+= zooms in too, the keys of + on many
// layouts, and the others are YouTube's (#1825).
var alsoKeys = map[string][]string{
	"view.zoomIn":    {"Mod+Shift+="},
	"go.search":      {"/"},
	"player.toggle":  {"K"},
	"player.next":    {"Shift+N"},
	"player.forward": {"L"},
	"player.back":    {"J"},
}

// shortcutsOf are all the shortcuts of a command. One of alsoKeys that a
// plugin gives a command of its own stays the plugin's.
func (s *shell) shortcutsOf(cmd command) []string {
	keys := s.shortcutOf(cmd)
	all := []string{keys}
	if _, custom := s.set.Shortcuts[cmd.id]; !custom && keys == cmd.shortcut {
		for _, more := range alsoKeys[cmd.id] {
			if !s.givenAway(cmd.id, more) && !s.pluginHas(more) {
				all = append(all, more)
			}
		}
	}
	return all
}

// pluginHas tells whether a plugin gives keys to a command of its own.
func (s *shell) pluginHas(keys string) bool {
	return slices.ContainsFunc(s.plugins.Commands(), func(pc *plugins.Command) bool {
		return sameShortcut(s.shortcutOf(command{id: pc.ID, shortcut: pc.Shortcut}), keys)
	})
}

// shortcutsLabel writes all the shortcuts of a command, its own first, or ""
// for none.
func (s *shell) shortcutsLabel(cmd command) string {
	var labels []string
	for _, keys := range s.shortcutsOf(cmd) {
		if keys != "" {
			labels = append(labels, shortcutLabel(keys))
		}
	}
	return strings.Join(labels, locales.SettingsFileListSep())
}

// keyNames are the keys of shortcuts, as the web interface names them.
var keyNames = map[string]ui.Key{
	"Space": ui.KeySpace, "Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Tab": ui.KeyTab,
	"Backspace": ui.KeyBackspace, "Delete": ui.KeyDelete, "Home": ui.KeyHome, "End": ui.KeyEnd,
	"PageUp": ui.KeyPageUp, "PageDown": ui.KeyPageDown,
	"ArrowLeft": ui.KeyLeft, "ArrowRight": ui.KeyRight, "ArrowUp": ui.KeyUp, "ArrowDown": ui.KeyDown,
	",": ui.KeyComma, ".": ui.KeyPeriod, "/": ui.KeySlash, ";": ui.KeySemicolon, "-": ui.KeyMinus, "=": ui.KeyEqual,
	"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "\\": ui.KeyBackslash, "`": ui.KeyBackquote, "'": ui.KeyQuote,
	"F1": ui.KeyF1, "F2": ui.KeyF2, "F3": ui.KeyF3, "F4": ui.KeyF4, "F5": ui.KeyF5, "F6": ui.KeyF6,
	"F7": ui.KeyF7, "F8": ui.KeyF8, "F9": ui.KeyF9, "F10": ui.KeyF10, "F11": ui.KeyF11, "F12": ui.KeyF12,
}

func init() {
	for i, k := range []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9} {
		keyNames[string(rune('0'+i))] = k
	}
	letters := []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ}
	for i, k := range letters {
		keyNames[string(rune('A'+i))] = k
	}
	for name, k := range keyNames {
		keyNameOf[k] = name
	}
}

// keyNameOf names the keys of shortcuts.
var keyNameOf = map[ui.Key]string{}

// shortcutName writes keys pressed as a shortcut, as "Mod+Shift+L", or ""
// for a key that has no name in shortcuts, as a modifier alone.
func shortcutName(mods ui.Modifiers, key ui.Key) string {
	name, ok := keyNameOf[key]
	if !ok {
		return ""
	}
	var parts []string
	if mods&ui.Cmd != 0 {
		parts = append(parts, "Mod")
	}
	// Control on macOS, where Mod is Cmd, and the Windows key elsewhere.
	if mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ui.Super != 0 && ui.Cmd != ui.Super {
		parts = append(parts, "Meta")
	}
	return strings.Join(append(parts, name), "+")
}

// sameShortcut tells whether two shortcuts are the same keys, however
// written, as Mod+K and Ctrl+K off macOS.
func sameShortcut(a, b string) bool {
	am, ak, aok := parseShortcut(a)
	bm, bk, bok := parseShortcut(b)
	return aok == bok && am == bm && ak == bk
}

// keyBound reports whether a command has key with mods as a shortcut.
func (s *shell) keyBound(mods ui.Modifiers, key ui.Key) bool {
	return slices.ContainsFunc(s.commands(), func(cmd command) bool {
		return slices.ContainsFunc(s.shortcutsOf(cmd), func(keys string) bool {
			m, k, ok := parseShortcut(keys)
			return ok && m == mods && k == key
		})
	})
}

// parseShortcut reads a shortcut as "Mod+Shift+L": Mod is Ctrl, or Cmd on
// macOS.
func parseShortcut(s string) (ui.Modifiers, ui.Key, bool) {
	if s == "" {
		return 0, 0, false
	}
	parts := strings.Split(s, "+")
	// "Mod++" ends in a plus key, which has no name of its own here.
	key, ok := keyNames[parts[len(parts)-1]]
	if !ok {
		return 0, 0, false
	}
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "Mod":
			mods |= ui.Cmd
		case "Ctrl":
			mods |= ui.Ctrl
		case "Shift":
			mods |= ui.Shift
		case "Alt":
			mods |= ui.Alt
		case "Meta", "Cmd":
			mods |= ui.Super
		default:
			return 0, 0, false
		}
	}
	return mods, key, true
}

// shortcutLabel writes a shortcut as the system does: ⌘K on macOS and on
// an iPad, Ctrl+K elsewhere.
func shortcutLabel(s string) string { return shortcutLabelOn(runtime.GOOS, s) }

// shortcutLabelOn is shortcutLabel on goos.
func shortcutLabelOn(goos, s string) string {
	if s == "" {
		return ""
	}
	if macKeys(goos) {
		return macKeyLabels.Replace(s)
	}
	s = strings.ReplaceAll(s, "Mod+", "Ctrl+")
	// The Windows key, as the messages about global keys call it.
	switch goos {
	case "windows":
		s = strings.ReplaceAll(s, "Meta+", "Win+")
	case "linux":
		s = strings.ReplaceAll(s, "Meta+", "Super+")
	}
	return arrowLabels.Replace(s)
}

// miniKeys are the mini player's keys: Mod+M, but not on macOS, where
// Cmd+M stays the system's Minimize (#1292).
func miniKeys() string { return miniKeysOn(runtime.GOOS) }

// miniKeysOn is miniKeys on goos.
func miniKeysOn(goos string) string {
	if goos == "darwin" {
		return "Mod+Shift+M"
	}
	return "Mod+M"
}

// macKeys tells whether goos's keyboards have Apple's keys, where Mod is
// Command, as MyGo's ui.Cmd is: macOS's, and iOS's on an iPad (#898).
func macKeys(goos string) bool { return goos == "darwin" || goos == "ios" }

// arrowLabels write the arrows of shortcuts as arrows, and macKeyLabels
// the modifiers too, as macOS does. Shortcuts' labels show in every frame
// of Settings › Shortcuts and the palette: the replacers are made once.
var (
	arrowLabels  = strings.NewReplacer("ArrowLeft", "←", "ArrowRight", "→", "ArrowUp", "↑", "ArrowDown", "↓")
	macKeyLabels = strings.NewReplacer("Mod+", "⌘", "Shift+", "⇧", "Alt+", "⌥", "Ctrl+", "⌃",
		"ArrowLeft", "←", "ArrowRight", "→", "ArrowUp", "↑", "ArrowDown", "↓")
)

// shortcuts run the commands whose shortcuts were pressed, but while the
// user records one, whose keys are the shortcut's instead. They are made
// again as the keys change: the settings', the commands' as what plays
// changes them, and while a shortcut is recorded.
func (s *shell) shortcuts() {
	ui.DynamicOn(func() string {
		s.prefs.Get()
		s.play.Get()
		if s.recording.Get() != "" {
			return ""
		}
		// A plugin gives its commands their keys as it starts, after the window.
		s.followPlugins(func() string {
			var keys strings.Builder
			for _, pc := range s.plugins.Commands() {
				keys.WriteString(pc.ID + "=" + pc.Shortcut + ";")
			}
			return keys.String()
		})
		return s.shortcutKeys(false)
	}, func(string) {
		s.plainKeys = s.plainKeys[:0]
		if s.recording.Peek() != "" {
			return
		}
		s.bindShortcuts(false)
	})
}

// zoomShortcuts run the zoom's commands whose shortcuts were pressed, the
// only shortcuts of the mini player.
func (s *shell) zoomShortcuts() {
	ui.DynamicOn(func() string {
		s.prefs.Get()
		return s.shortcutKeys(true)
	}, func(string) { s.bindShortcuts(true) })
}

// shortcutKeys writes the shortcuts of the commands, the zoom's alone when
// asked: what shortcuts follows to make them again.
func (s *shell) shortcutKeys(zoom bool) string {
	var b strings.Builder
	for _, cmd := range s.commands() {
		if zoom && !isZoom(cmd.id) {
			continue
		}
		for _, keys := range s.shortcutsOf(cmd) {
			b.WriteString(cmd.id)
			b.WriteByte('=')
			b.WriteString(keys)
			b.WriteByte(';')
		}
	}
	return b.String()
}

// bindShortcuts makes the window's shortcuts of the commands, the zoom's
// alone when asked. A shortcut runs its command as the commands are when
// it is pressed, which may say other things of the track playing.
func (s *shell) bindShortcuts(zoom bool) {
	// What the commands read made the keys, which shortcuts follows:
	// here they are read once.
	for _, cmd := range ui.Untrack(s.commands) {
		if zoom && !isZoom(cmd.id) {
			continue
		}
		id := cmd.id
		run := func() { s.runCommand(id) }
		for _, keys := range s.shortcutsOf(cmd) {
			mods, key, ok := parseShortcut(keys)
			if !ok || remoteArrow(mods, key) {
				continue
			}
			ui.Shortcut(mods, key, run)
			// The keys a focused control takes, which pointerKeys leaves
			// to the command while the control's focus shows no ring, as
			// after a click.
			if !zoom && mods == 0 && (key == ui.KeySpace || key == ui.KeyEnter) {
				s.plainKeys = append(s.plainKeys, plainKey{key, run})
			}
		}
	}
}

// runCommand runs the command of id, as the commands are now.
func (s *shell) runCommand(id string) {
	for _, cmd := range s.commands() {
		if cmd.id == id {
			cmd.run()
			return
		}
	}
}

// plainKey is a key without modifiers that runs a command, as Space plays
// or pauses.
type plainKey struct {
	key ui.Key
	run func()
}

// paletteFound are the commands the palette finds for query, and, for a
// query, its search, or the link it opens, first, and the search of the
// settings last.
func (s *shell) paletteFound(query string) []command {
	var found []command
	q := strings.ToLower(strings.TrimSpace(query))
	for _, cmd := range s.commands() {
		if cmd.id == "view.palette" {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(cmd.title), q) || strings.Contains(cmd.group, q) {
			found = append(found, cmd)
		}
	}
	if query := strings.TrimSpace(query); query != "" {
		// Enter searches what was typed, or opens it, a link (links.go);
		// the arrows reach the commands.
		search := command{"search", locales.CmdSearchFor(query), "", locales.CmdGroupSearch(), func() { s.navigate(searchPath(query)) }}
		if l, ok := media.ParseLink(query); ok {
			search = command{"link", locales.CmdOpenLink(), "", locales.CmdGroupSearch(), func() { s.openLink(l) }}
		}
		// Last, the search of the settings: with no command found, Down
		// reaches it.
		settings := command{"settings.find", locales.CmdSearchSettingsFor(query), "", locales.CmdGroupSettings(), func() {
			s.findSettings("", query)
		}}
		found = append(append([]command{search}, found...), settings)
	}
	return found
}

// paletteRow is a row of the palette: a command found, and its place.
type paletteRow struct {
	at  int
	cmd command
}

// palette finds and runs commands, and goes to pages, while paletteOpen
// is set. It opens empty.
func (s *shell) palette() {
	k := &s.lk
	s.dialogFrame(s.paletteOpen, dialogOptions{key: "palette", title: locales.CmdViewPalette(), width: 640}, func(panel ui.Element) {
		panel.Style(style.Padding(24), style.Gap(12))
		query, at := ui.NewSignal(""), ui.NewSignal(0)
		found := ui.NewMemoFunc(func() []command { return s.paletteFound(query.Get()) }, nil)
		chosen := func() int { return min(max(at.Get(), 0), max(len(found.Get())-1, 0)) }
		// moved is set as the keys move the choice, which comes into view
		// then: the wheel can scroll it away.
		moved := false
		// reads is set from when the arrows move the choice until the user
		// types: screen readers read the command chosen meanwhile, the field's
		// active descendant, and the field as the user types.
		reads := ui.NewSignal(false)
		step := func(d int) {
			at.Set(min(max(at.Peek()+d, 0), max(len(found.Peek())-1, 0)))
			moved = true
			reads.Set(true)
		}
		run := func(cmd command) {
			s.paletteOpen.Set(false)
			cmd.run()
		}
		// Screen readers hear how many commands what was typed found, once the
		// typing pauses, or that Enter opens a link: not the searches, which are
		// there for any words.
		var tells func()
		quiet := func() {
			if tells != nil {
				tells()
				tells = nil
			}
		}
		ui.OnCleanup(quiet)
		c := ui.Current()
		in := s.keyboardIn(ui.TextInputBase(query), fieldFind)
		typed := func() {
			at.Set(0)
			reads.Set(false)
			in.ActiveDescendant(ui.Element{})
			quiet()
			if strings.TrimSpace(query.Peek()) != "" {
				tells = c.After(tellAfter, func() {
					f := found.Peek()
					if len(f) > 0 && f[0].id == "link" {
						c.Announce(f[0].title)
						return
					}
					c.Announce(locales.SettingsMatches(max(len(f)-2, 0)))
				})
			}
		}
		in.Placeholder(k.sentence(locales.CmdPalettePlaceholder())).
			OnChange(typed).
			OnSubmit(func() {
				if f := found.Peek(); len(f) > 0 {
					run(f[min(max(at.Peek(), 0), len(f)-1)])
				}
			}).
			Key("palette-input").AutoFocus().Label(locales.CmdViewPalette()).
			OnShortcut(0, ui.KeyDown, func() { step(1) }).
			OnShortcut(0, ui.KeyUp, func() { step(-1) }).
			Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent), style.Padding(8, 0), style.NoShrink(true))
		if k.strong {
			in.Style(style.Padding(8, 12)) // clear of its border
			k.fieldEdge(in.Element, in.Focused, k.radiusSm)
		}
		rows := func() []paletteRow {
			f := found.Get()
			out := make([]paletteRow, len(f))
			for i, cmd := range f {
				out[i] = paletteRow{i, cmd}
			}
			return out
		}
		keys := s.showsKeys()
		// The list gives up room in a window too short for it, and
		// scrolls: a column keeps its content's height, but for this.
		ui.Column().Style(style.MaxHeight(420), style.MinHeight(0)).Children(func() {
			list := ui.ScrollView().Role(ui.RoleListBox).Label(locales.CmdViewPalette()).Style(style.MaxHeight(420))
			s.readsOver(list)
			list.Children(func() {
				ui.For(rows, func(r paletteRow) string { return r.cmd.id + "\x00" + strconv.Itoa(r.at) }, func(r paletteRow) {
					on := func() bool { return chosen() == r.at }
					ink := func() style.Color {
						if on() {
							return k.accentText
						}
						return k.text
					}
					row := ui.ButtonBase().Key("palette-"+r.cmd.id).Style(style.Height(k.tall(36, k.bodySize())), style.Padding(0, 12, 0, 12), style.Gap(12), style.Justify(style.SpaceBetween), style.Cursor(style.CursorPointer),
						s.hover(style.Background(k.hover)), style.When(on, style.Background(k.accent))).Label(r.cmd.title).
						Role(ui.RoleOption).Checked(on)
					ui.Effect(func() {
						if reads.Get() && on() {
							in.ActiveDescendant(row)
						}
					})
					ui.Watch(on, func(now, _ bool) {
						if now && moved {
							moved = false
							row.ScrollIntoView(ui.ScrollIntoViewOptions{})
						}
					})
					cmd := r.cmd
					row.OnClick(func() { run(cmd) })
					row.Children(func() {
						ui.Text(cmd.group).Style(style.FontSize(k.captionSize()), style.TextColor(func() style.Color { return ink().Alpha(k.quiet(0.6)) }), style.Width(k.wide(72)), style.NoShrink(true), style.SingleLine(true))
						ui.Text(cmd.title).Style(style.FontSize(k.bodySize()), style.TextColor(ink), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
						if keys {
							if mods, key, ok := parseShortcut(s.shortcutOf(cmd)); ok {
								row.KeyShortcuts(mods, key)
							}
							ui.Text(shortcutLabel(s.shortcutOf(cmd))).Style(style.FontSize(k.captionSize()), style.TextColor(func() style.Color { return ink().Alpha(k.quiet(0.7)) }))
						}
					})
				})
			})
		})
	})
}
