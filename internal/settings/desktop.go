package settings

import (
	"cmp"
	"regexp"
	"strings"
)

// DefaultDiscordAppID is MixMusic's own Discord application, whose name
// Discord shows beside what plays when the user set no other. Discord's
// Developer Terms keep an application's ID out of open-source code, 2(d):
// the release's builds link it in from the repository's DISCORD_APP_ID
// secret (.github/scripts/discordapp.sh), with
//
//	-X github.com/fzn0x/mixmusic/internal/settings.DefaultDiscordAppID=<id>
//
// Others, as Flathub's, Nix's and those built from the source, have none,
// and show what plays as an application the user pastes the ID of alone.
// OwnDiscordApp reads it.
var DefaultDiscordAppID string

// discordIDRe matches a Discord application ID, a number.
var discordIDRe = regexp.MustCompile(`^[0-9]{15,22}$`)

// Desktop is how MixMusic fits in the desktop: Settings › Desktop.
type Desktop struct {
	// CloseToTray keeps the music playing as the window closes, from the
	// tray icon. It is off at first.
	CloseToTray bool `json:"closeToTray"`
	// Notifications tell what starts playing while MixMusic is in the
	// background.
	Notifications bool `json:"notifications"`
	// NewEpisodeNotices tell of each show the user follows that has a new
	// episode (#647), apart from Notifications. It is on at first.
	NewEpisodeNotices bool `json:"newEpisodeNotices"`
	// ShowInTitle names what plays in the main window's title.
	ShowInTitle bool `json:"showInTitle"`
	// KeepOnTop keeps the main window above the other windows (#350). It
	// is off at first; the mini player has its own, MiniOnTop.
	KeepOnTop bool `json:"keepOnTop"`
	// FontNotice tells, in a toast, of letters that no font of a Linux
	// computer draws (#673). It is on at first, and off once the user
	// asks for no more of it; other systems never tell.
	FontNotice bool `json:"fontNotice"`
	// MiniOnTop keeps the mini player, and its video window, above the
	// other windows (#685): the pin beside its close button turns it off
	// and on. It is on at first, as the mini player always was.
	MiniOnTop bool `json:"miniOnTop"`
	// MiniPanel is the panel the mini player shows beside it as it opens
	// (#371): MiniQueue, MiniLyrics or MiniOutput, or "" for none.
	MiniPanel string `json:"miniPanel"`
	// MiniShape is the shape the mini player has, and opens in (#608):
	// MiniStrip, MiniBar, as at first, or MiniCard.
	MiniShape string `json:"miniShape"`
	// MiniZoom is the zoom the mini player's window was last sized for:
	// the size the window keeps of its last run suits it, and the mini
	// player scales it to the zoom as it opens (#717). 0 before it opened.
	MiniZoom float64 `json:"miniZoom"`
	// MiniVideo plays the picture of music videos in the mini player, in
	// its cover, and lets its Video button turn it into a video window
	// (#685). It needs the music videos' own setting, MusicVideos, and is
	// off at first.
	MiniVideo bool `json:"miniVideo"`
	// MiniVideoWindow is set while the mini player is a video window, which
	// its Video button turns on and off, and which it opens as again. It
	// counts only while MiniVideo does.
	MiniVideoWindow bool `json:"miniVideoWindow"`
	// MediaKeys has the keyboard's play, next and previous keys control
	// MixMusic.
	MediaKeys bool `json:"mediaKeys"`
	// MediaLyrics shows the line of the lyrics sung now in the system's
	// media controls (#557), in place of the artist or the title (see
	// MediaLyricsIn), where car and headset screens that read them show it
	// too. It is off at first. Lyrics whose source asks for a linked
	// credit never show there. Phones read NotificationLyrics in its place.
	MediaLyrics bool `json:"mediaLyrics"`
	// MediaLyricsIn is what the line takes the place of, MediaLyricsArtist
	// as at first, or MediaLyricsTitle: on an iPhone and an iPad too, and
	// not on Android, whose controls take the line apart from both.
	MediaLyricsIn string `json:"mediaLyricsIn"`
	// NotificationLyrics shows the line of the lyrics sung now in the
	// notification of a phone's music and on its lock screen (#1814), a
	// tablet's and a TV's too. It is
	// on at first, where MediaLyrics is off, and apart from it, so that a
	// computer's backup restored on a phone doesn't turn it off.
	NotificationLyrics bool `json:"notificationLyrics"`
	// AssistantControl lets the AI assistants of this computer control
	// MixMusic over MCP (#477), through the command they start. It is off
	// at first.
	AssistantControl bool `json:"assistantControl"`
	// RoomName is the user's name in the rooms of Listen with friends
	// (#561), which the host and the other guests show, of at most 50
	// characters: "" is the computer's name.
	RoomName string `json:"roomName"`
	// RoomSongs is what becomes of the songs the guests of the user's room
	// add (#734): RoomSongsAdd, RoomSongsAsk, as at first, or RoomSongsOff.
	RoomSongs string `json:"roomSongs"`
	// RoomGuestControl lets the guests of the user's room play, pause and
	// change its tracks. It is off at first.
	RoomGuestControl bool `json:"roomGuestControl"`
	// RoomAskJoin has the user let in each computer that joins their room.
	// It is off at first.
	RoomAskJoin bool `json:"roomAskJoin"`
	// RoomFollowVolume has a guest of a room play at the host's volume,
	// rather than its own. It is off at first.
	RoomFollowVolume bool `json:"roomFollowVolume"`
	// RoomChat shows the chat of the user's room, and of the rooms they
	// join, and its emoji reactions, on the room's page (#651). It is on
	// at first.
	RoomChat bool `json:"roomChat"`
	// RoomAnywhere lets friends outside this network join the user's room
	// (#562): MixMusic asks the router to forward the room's port, and the
	// invite link carries where they reach it. It is off at first.
	RoomAnywhere bool `json:"roomAnywhere"`
	// RoomPort is the TCP port rooms listen on, kept so that a forward
	// made by hand keeps working: picked at random from 1024 to 65535 as
	// the first room opens, 0 before.
	RoomPort int `json:"roomPort"`
	// RoomAddress is the address invites carry in place of those MixMusic
	// finds, as a VPN's both sides run or a forward made by hand: a host,
	// with a port or not. "" has MixMusic find them.
	RoomAddress string `json:"roomAddress"`
	// Proxy is how MixMusic picks the proxy of its requests (#660):
	// ProxySystem, as at first, the one the environment or the system's
	// settings name; ProxyNone, none; or ProxyManual, ProxyAddress.
	Proxy string `json:"proxy"`
	// ProxyAddress is the proxy of ProxyManual, scheme://host:port, as
	// ParseProxyAddress reads it: "" connects directly.
	ProxyAddress string `json:"proxyAddress"`
	// ProxyUser is the user name MixMusic signs in to the proxy of
	// ProxyAddress with, "" for none. Its password stays in the system's
	// credential store, never here: plugins read this file.
	ProxyUser string `json:"proxyUser"`
	// ProxyBypass is the addresses that connect directly under
	// ProxyManual, in the form of Windows' bypass list, separated by
	// semicolons: DefaultProxyBypass at first.
	ProxyBypass string `json:"proxyBypass"`
	// ProxyDirectStreams has YouTube's streams connect directly under
	// ProxyManual: yt-dlp, the player's requests and the audio together,
	// as a stream found from one address may be refused from another. It
	// is off at first.
	ProxyDirectStreams bool `json:"proxyDirectStreams"`
	// IPVersion is the version of IP MixMusic connects over (#660):
	// IPAutomatic, as at first, IPv4Only or IPv6Only.
	IPVersion string `json:"ipVersion"`
	// DoH is the resolver MixMusic looks up the names of its connections
	// with over DNS-over-HTTPS (#661): DoHOff, as at first, the system's
	// DNS; DoHCloudflare, DoHGoogle, DoHQuad9 or DoHAdGuard; or DoHCustom,
	// DoHAddress.
	DoH string `json:"doh"`
	// DoHAddress is the resolver of DoHCustom, https://host/dns-query, as
	// ParseDoHAddress reads it: "" for none.
	DoHAddress string `json:"dohAddress"`
	// DiscordPresence shows what plays on the user's Discord profile, as
	// the Discord application of DiscordAppID, or MixMusic's own when it
	// is empty: in a build without one (OwnDiscordApp), nothing shows
	// until the user sets it.
	DiscordPresence bool `json:"showOnDiscord"`
	// DiscordAppID is the ID of the user's own Discord application, which
	// DiscordPresence shows as; "" is MixMusic's, where the build has it.
	DiscordAppID string `json:"discordAppId"`
	// DiscordActivity is what Discord says the user does: one of
	// DiscordActivities, DiscordListening at first (#682).
	DiscordActivity string `json:"discordActivity"`
	// DiscordMemberLine is what the member list shows beside the user's
	// name: one of DiscordMemberLines, the second line, the artist's, at
	// first. An empty line falls back to the name. Its key was
	// discordMemberLine up to 0.5.15 (UnmarshalJSON).
	DiscordMemberLine string `json:"discordMemberShows"`
	// DiscordName is what Discord shows after "Listening to", a template
	// whose placeholders, as {title}, name the track's. Empty at first,
	// so Discord shows the application's name.
	DiscordName string `json:"discordName"`
	// DiscordFirstLine is the first line of the Discord status, a template
	// whose placeholders, as {title}, name the track's (#352). Empty, the
	// line shows nothing.
	DiscordFirstLine string `json:"discordFirstLine"`
	// DiscordSecondLine is the status's second line, a template as
	// DiscordFirstLine is.
	DiscordSecondLine string `json:"discordSecondLine"`
	// DiscordCover and DiscordServiceBadge were the switches of the
	// status's cover and service badge. They say what the pictures show
	// until DiscordLargeImage and DiscordSmallImage are chosen (#682), and
	// are not shown any more.
	DiscordCover        bool `json:"discordCover"`
	DiscordServiceBadge bool `json:"discordServiceBadge"`
	// DiscordLargeImage and DiscordSmallImage are what the large and the
	// small picture of the status show: one of DiscordImages, or "" until
	// the user chose, for DiscordCover and DiscordServiceBadge to say.
	DiscordLargeImage string `json:"discordLargeImage"`
	DiscordSmallImage string `json:"discordSmallImage"`
	// DiscordLargeURL and DiscordSmallURL are the https links of the
	// pictures that are DiscordImageCustom, up to DiscordImageURLMax
	// characters.
	DiscordLargeURL string `json:"discordLargeUrl"`
	DiscordSmallURL string `json:"discordSmallUrl"`
	// DiscordLargeText and DiscordSmallText are what the pictures say as
	// they are hovered, templates as the lines are; empty, nothing.
	DiscordLargeText string `json:"discordLargeText"`
	DiscordSmallText string `json:"discordSmallText"`
	// DiscordTimeLeft shows the time played and the time left in the
	// status.
	DiscordTimeLeft bool `json:"discordTimeLeft"`
	// DiscordListenButton shows the first button of the status, which
	// opens the track on its service at first. It is off at first.
	DiscordListenButton bool `json:"discordListenButton"`
	// DiscordButton2 shows the status's second button. It is off at first.
	DiscordButton2 bool `json:"discordButton2"`
	// DiscordButtons are how the two buttons look and where they lead
	// (#682): the first leads to the track on its service at first, the
	// second to the artist's page.
	DiscordButtons [2]DiscordButton `json:"discordButtons"`
	// DiscordKeepWhilePaused keeps the status while the track is paused,
	// marked as paused and without its times, where pausing clears it at
	// first.
	DiscordKeepWhilePaused bool `json:"discordKeepWhilePaused"`
	// NotchPlayer shows what plays around the camera housing of a
	// MacBook's screen, and opens a player there (#46). It is on at
	// first, and does nothing on other screens and systems.
	NotchPlayer bool `json:"notchPlayer"`
	// FloatingLyrics shows the lyrics sung in a see-through strip of their
	// own, above the other windows, while a track is loaded (#607). It is
	// off at first.
	FloatingLyrics bool `json:"floatingLyrics"`
	// FloatingLyricsLocked lets every click through the strip to the
	// windows under it, and hides its toolbar. It is off at first.
	FloatingLyricsLocked bool `json:"floatingLyricsLocked"`
	// FloatingLyricsNext shows the line after the one sung under it, at
	// half its size. It is on at first.
	FloatingLyricsNext bool `json:"floatingLyricsNext"`
	// FloatingLyricsSize is the size of the strip's line sung, in pixels at
	// 100%: from MinFloatingLyricsSize to MaxFloatingLyricsSize, in steps
	// of FloatingLyricsSizeStep, DefaultFloatingLyricsSize at first.
	FloatingLyricsSize int `json:"floatingLyricsSize"`
	// FloatingLyricsOpacity is how opaque the strip's words are, in
	// percent: from 40 to 100, in steps of 10, 100 at first.
	FloatingLyricsOpacity int `json:"floatingLyricsOpacity"`
	// FloatingLyricsBackdrop is how opaque the backdrop behind the strip's
	// words is, in percent: from 0, as at first, to 100, in steps of 10.
	FloatingLyricsBackdrop int `json:"floatingLyricsBackdrop"`
	// FloatingLyricsColor is the colour of the words sung in the strip: ""
	// for the theme's accent, as at first, FloatingLyricsWhite, or one of
	// the user's, as "#ff8800".
	FloatingLyricsColor string `json:"floatingLyricsColor"`
	// BackupEvery is how often MixMusic backs itself up (#592):
	// BackupOff, as at first, BackupDaily, BackupWeekly, BackupMonthly or
	// BackupAtQuit.
	BackupEvery string `json:"backupEvery"`
	// BackupFolder is the folder the automatic backups go to, an absolute
	// path: "" is "MixMusic backups" in the Documents folder, but in the
	// Flatpak, which asks for one.
	BackupFolder string `json:"backupFolder"`
	// BackupKeep is how many automatic backups the folder keeps: one of
	// BackupKeeps, 5 at first, all of them for 0, and one file written
	// over for 1.
	BackupKeep int `json:"backupKeep"`
}

// defaultDesktop is how a new install fits in the desktop.
func defaultDesktop() Desktop {
	var d Desktop
	d.Notifications = true
	d.NewEpisodeNotices = true
	d.ShowInTitle = true
	d.FontNotice = true
	d.MediaKeys = true
	d.RoomSongs = RoomSongsAsk
	d.MediaLyricsIn = MediaLyricsArtist
	d.NotificationLyrics = true
	d.RoomChat = true
	d.ProxyBypass = DefaultProxyBypass
	d.DiscordPresence = true
	d.DiscordActivity, d.DiscordMemberLine = DiscordListening, DiscordMemberSecond
	d.DiscordName = DefaultDiscordName
	d.DiscordLargeText, d.DiscordSmallText = DefaultDiscordLargeText, DefaultDiscordSmallText
	d.DiscordButtons = [2]DiscordButton{{Link: DiscordLinkTrack}, {Link: DiscordLinkArtist}}
	d.DiscordFirstLine, d.DiscordSecondLine = DefaultDiscordFirstLine, DefaultDiscordSecondLine
	d.DiscordCover, d.DiscordTimeLeft = true, true
	d.MiniShape = MiniBar
	d.MiniOnTop = true
	d.NotchPlayer = true
	d.FloatingLyricsNext = true
	d.FloatingLyricsSize, d.FloatingLyricsOpacity = DefaultFloatingLyricsSize, 100
	d.BackupKeep = 5
	return d
}

// clean is d without a Discord application ID that isn't one, with lines of
// the Discord status that Discord takes, with a panel and a shape of the mini player
// it has, and a zoom of it that is one, with floating lyrics of a size,
// opacities and a colour they take, and with a proxy and an IP version
// MixMusic connects by.
func (d Desktop) clean() Desktop {
	d.MiniPanel = cleanMiniPanel(d.MiniPanel)
	d.MiniShape = cleanMiniShape(d.MiniShape)
	d.MiniZoom = zoomStep(d.MiniZoom, 0)
	d.FloatingLyricsSize = cleanFloatingSize(d.FloatingLyricsSize)
	d.FloatingLyricsOpacity = cleanPercent(d.FloatingLyricsOpacity, MinFloatingLyricsOpacity)
	d.FloatingLyricsBackdrop = cleanPercent(d.FloatingLyricsBackdrop, 0)
	d.FloatingLyricsColor = cleanFloatingColor(d.FloatingLyricsColor)
	d.RoomPort, d.RoomAddress = cleanRoomPort(d.RoomPort), cleanRoomAddress(d.RoomAddress)
	d.Proxy, d.ProxyAddress, d.ProxyUser = cleanProxy(d.Proxy), cleanProxyAddress(d.ProxyAddress), cleanProxyUser(d.ProxyUser)
	d.ProxyBypass, d.IPVersion = cleanProxyBypass(d.ProxyBypass), cleanIPVersion(d.IPVersion)
	d.DoH, d.DoHAddress = cleanDoH(d.DoH), cleanDoHAddress(d.DoHAddress)
	d.RoomName = cleanRoomName(d.RoomName)
	d.RoomSongs = cleanRoomSongs(d.RoomSongs)
	d.MediaLyricsIn = cleanMediaLyricsIn(d.MediaLyricsIn)
	if d.DiscordAppID = strings.TrimSpace(d.DiscordAppID); !discordIDRe.MatchString(d.DiscordAppID) {
		d.DiscordAppID = ""
	}
	d.DiscordActivity = cleanChoice(d.DiscordActivity, DiscordActivities, DiscordListening)
	d.DiscordMemberLine = cleanChoice(d.DiscordMemberLine, DiscordMemberLines, DiscordMemberSecond)
	d.DiscordLargeImage, d.DiscordSmallImage = cleanDiscordImage(d.DiscordLargeImage), cleanDiscordImage(d.DiscordSmallImage)
	d.DiscordLargeURL, d.DiscordSmallURL = cleanDiscordImageURL(d.DiscordLargeURL), cleanDiscordImageURL(d.DiscordSmallURL)
	d.DiscordLargeText, d.DiscordSmallText = cleanDiscordLine(d.DiscordLargeText), cleanDiscordLine(d.DiscordSmallText)
	d.DiscordButtons[0], d.DiscordButtons[1] = d.DiscordButtons[0].clean(DiscordLinkTrack), d.DiscordButtons[1].clean(DiscordLinkArtist)
	d.DiscordName = cleanDiscordLine(d.DiscordName)
	d.DiscordFirstLine, d.DiscordSecondLine = cleanDiscordLine(d.DiscordFirstLine), cleanDiscordLine(d.DiscordSecondLine)
	d.BackupEvery, d.BackupFolder, d.BackupKeep = cleanBackups(d.BackupEvery, d.BackupFolder, d.BackupKeep)
	return d
}

// DiscordApp returns the ID of the Discord application that shows what
// plays: the user's, or MixMusic's own, "" in a build without one while
// the user set none.
func (d Desktop) DiscordApp() string { return cmp.Or(d.DiscordAppID, OwnDiscordApp()) }

// OwnDiscordApp returns the ID of MixMusic's own Discord application in
// this build, DefaultDiscordAppID, or "" for none: a build without it, or
// with a value that is no ID.
func OwnDiscordApp() string {
	if !discordIDRe.MatchString(DefaultDiscordAppID) {
		return ""
	}
	return DefaultDiscordAppID
}
