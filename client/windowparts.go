package main

// The parts of the window the user arranges (#588): the buttons at the
// end of the player bar, and the sidebar's pages, with Your mixes and the
// card of what plays at its foot. Each has a key that stays the same in
// every language, which settings.json keeps (settings.Window).

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The keys of the player bar's buttons, in the order they come in. A
// button a later version adds goes in barDefaults beside its neighbour:
// the list is the player bar's priority list, which also says in what
// order the buttons give room to each other (outputRoom measures it).
const (
	barQuality  = "quality"
	barSurround = "surround"
	barAudio    = "audio"
	barLyrics   = "lyrics"
	barQueue    = "queue"
	barComments = "comments"
	barCast     = "cast"
	barDevices  = "devices"
	barSpeed    = "speed"
	barSleep    = "sleep"
	barOutput   = "output"
	barVolume   = "volume"
	barMini     = "mini"
	// Like and Dislike stay by the title: they can only be hidden.
	barLike    = "like"
	barDislike = "dislike"
)

// barDefaults are the buttons at the end of the player bar, as they come.
// The quality's badge is as wide as its words, and comes and goes with them:
// first, it moves no button after it.
var barDefaults = []string{barQuality, barSurround, barAudio, barLyrics, barQueue, barComments, barCast, barDevices, barSpeed, barSleep, barOutput, barVolume, barMini}

// barOff are the buttons of barDefaults the user has to show: the bar is full
// enough as it comes.
var barOff = []string{barQuality}

// The keys of the sidebar's own parts besides its pages, which are keyed
// by the pages' ids: Your mixes and the card of what plays stay under the
// pages and at the foot, and can only be hidden. A page a plugin adds is
// "plugin:" and its ID.
const (
	sideMixes  = "mixes"
	sideLive   = "live"
	sidePlugin = "plugin:"
)

// keysAbout is the line that tells a part can also be reached by the keys
// of the command id, whose shortcut is def unless the user changed it, or
// "" where it has none.
func (s *shell) keysAbout(id, def string) string {
	keys := s.shortcutOf(command{id: id, shortcut: def})
	if keys == "" || !s.showsKeys() {
		return ""
	}
	return locales.ArrangeAlsoKeys(shortcutLabel(keys))
}

// aboutOf returns the lines that tell of a part, those that are empty left
// out: each shows on a line of its own under its title.
func aboutOf(lines ...string) []string {
	return slices.DeleteFunc(lines, func(l string) bool { return l == "" })
}

// barParts are the buttons of the player bar the user arranges, as they
// come, each with what the editor tells of it: when it shows, where else
// it is. A mini player only a computer has, and an iPad. A tablet has the
// computer's player bar, but not the buttons its barButton never shows on a
// phone's system: Cast, the output device and 5.1 surround (#1296).
func (s *shell) barParts() []windowPart {
	playback := locales.ArrangeAlsoPlayback()
	mini := ""
	if hasMini() {
		mini = locales.ArrangeAlsoMini()
	}
	palette := locales.ArrangeAlsoPalette()
	parts := []windowPart{
		{key: barQuality, title: locales.AudioQualityTitle(), about: aboutOf(locales.ArrangeWhenQuality(), palette), off: true},
		{key: barSurround, title: locales.TrackInfoSurround(), about: aboutOf(locales.ArrangeWhenSurround(), playback)},
		{key: barAudio, title: locales.PlayerAudioTrack()},
		{key: barLyrics, title: locales.EpisodeLyrics(), about: aboutOf(s.keysAbout("view.lyrics", "Mod+Shift+L"))},
		{key: barQueue, title: locales.PlayerQueue(), about: aboutOf(s.keysAbout("view.queue", "Mod+J"))},
		{key: barComments, title: locales.CommentsTitle(), about: aboutOf(palette)},
		{key: barCast, title: locales.MiniPanelCast(), about: aboutOf(locales.ArrangeWhenCast(), mini)},
		{key: barDevices, title: locales.PlayerDevices(), about: aboutOf(locales.ArrangeWhenDevices(), mini)},
		{key: barSpeed, title: locales.SpeedTitle(), about: aboutOf(playback)},
		{key: barSleep, title: locales.SleepTimerTitle(), about: aboutOf(locales.ArrangeWhenSleep(), palette)},
		{key: barOutput, title: locales.OutputDevice(), about: aboutOf(locales.ArrangeWhenOutput(), playback)},
		{key: barVolume, title: locales.PlayerVolume(), about: aboutOf(s.keysAbout("player.mute", "M"))},
	}
	if onPhone {
		parts = slices.DeleteFunc(parts, func(p windowPart) bool {
			return p.key == barSurround || p.key == barCast || p.key == barOutput || p.key == barComments && s.hidesComments()
		})
	}
	if hasMini() {
		parts = append(parts, windowPart{key: barMini, title: locales.CmdViewMini(), about: aboutOf(s.keysAbout("view.mini", miniKeys()))})
	}
	return append(parts,
		windowPart{key: barLike, title: locales.PlayerLike(), about: aboutOf(locales.ArrangeStaysTitle(), s.keysAbout("player.like", "Mod+L")), fixed: true},
		windowPart{key: barDislike, title: locales.PlayerDislike(), about: aboutOf(locales.ArrangeStaysTitle(), s.keysAbout("player.dislike", "Mod+D")), fixed: true})
}

// barShown returns the keys of the buttons the player bar shows at its
// end, in their order: it runs every frame, and looks at keys alone.
func (s *shell) barShown() []string {
	var keys []string
	for _, e := range arrangedInDefault(s.set.PlayerBar, barDefaults, barOff) {
		if !e.Hidden && slices.Contains(barDefaults, e.Key) && !(e.Key == barComments && s.hidesComments()) {
			keys = append(keys, e.Key)
		}
	}
	return keys
}

// hides reports whether the user hid the part of key in layout.
func hides(layout []settings.Arranged, key string) bool {
	i := shelfAt(layout, key)
	return i >= 0 && layout[i].Hidden
}

// sidebarParts are the sidebar's parts the user arranges, as they come:
// its pages, those plugins add, Your mixes and the card of what plays. The
// Settings page is always shown.
func (s *shell) sidebarParts() []windowPart {
	palette := locales.ArrangeAlsoPalette()
	var parts []windowPart
	for _, n := range s.navShown() {
		p := windowPart{key: n.id, title: n.label(), about: aboutOf(palette)}
		if n.id == "settings" {
			p.keep, p.about = true, aboutOf(locales.ArrangeAlways())
		}
		parts = append(parts, p)
	}
	for _, it := range s.plugins.SidebarItems() {
		parts = append(parts, windowPart{key: sidePlugin + it.ID, title: it.Label})
	}
	return append(parts,
		windowPart{key: sideMixes, title: locales.RailYourMixes(), about: aboutOf(locales.ArrangeStaysMixes()), fixed: true},
		windowPart{key: sideLive, title: locales.ArrangeLiveCard(), about: aboutOf(locales.ArrangeStaysFoot()), fixed: true})
}

// sidebarOrder returns the keys of the pages the sidebar shows, in their
// order, and whether it shows Your mixes and the card of what plays. It
// runs every frame, and looks at keys alone.
func (s *shell) sidebarOrder() (pages []string, mixes, live bool) {
	var defaults []string
	for _, n := range s.navShown() {
		defaults = append(defaults, n.id)
	}
	for _, it := range s.plugins.SidebarItems() {
		defaults = append(defaults, sidePlugin+it.ID)
	}
	for _, e := range arrangedInDefault(s.set.SidebarPages, defaults, nil) {
		if slices.Contains(defaults, e.Key) && (!e.Hidden || e.Key == "settings") {
			pages = append(pages, e.Key)
		}
	}
	return pages, !hides(s.set.SidebarPages, sideMixes), !hides(s.set.SidebarPages, sideLive)
}
