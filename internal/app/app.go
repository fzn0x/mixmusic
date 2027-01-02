// Package app wires MixMusic together: the services its windows call, the
// player, and its place on the desktop: windows, the tray, media keys and
// notifications.
package app

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/autoeq"
	"github.com/fzn0x/mixmusic/internal/backup"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/clips"
	"github.com/fzn0x/mixmusic/internal/diag"
	"github.com/fzn0x/mixmusic/internal/dislikes"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/fcast"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/nowplaying"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/phonefiles"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/taskbar"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/upnp"
	"github.com/fzn0x/mixmusic/internal/youtube"
	"github.com/fzn0x/mixmusic/lyrics"
)

// artworkLimit bounds the artwork kept on disk, in bytes.
const artworkLimit = 256 << 20

// streamScheme is the scheme of the addresses of the audio PrepareStream
// finds, which the audio engine opens, and of the picture of music videos,
// which their page fetches.
const streamScheme = "stream"

// Options configure the app.
type Options struct {
	// DataDir keeps the user's settings, library and add-ons.
	DataDir string
	// CacheDir keeps what can be fetched again: audio, yt-dlp's cache.
	CacheDir string
	// DownloadsDir keeps the downloads, unless the user chose another
	// folder: DataDir's downloads when it's empty.
	DownloadsDir string
	// WatchMusic, when set, watches a folder of music for changes in place
	// of the system, from the first scan on, not only once the app started:
	// tests set it.
	WatchMusic localfiles.WatchFolder
	// ShareSecrets, when set, keeps the passwords of the network shares
	// of the music folders in place of the system's credential store:
	// tests set it (networkshares.go).
	ShareSecrets SecretKeeper
	// Builtin holds the add-ons MixMusic ships with.
	Builtin fs.FS
	// TrayIcon is the PNG of the tray icon.
	TrayIcon []byte
	// Version is the app's version, for LRCLIB's user agent.
	Version string
	// LogsDir holds the log and the crash reports.
	LogsDir string
	// LastCrash is the crash report of the run before, when it crashed.
	LastCrash string
	// Interface opens the main window, hidden when asked, and Mini the
	// mini player: windows that MyGo draws, of package client.
	Interface func(a *App, hidden bool) *mygo.Window
	Mini      func(a *App) *mygo.Window
	// MiniOnPhone reports whether a phone or tablet shows the mini player
	// all the same: an iPad does, in a window of the system's own beside
	// the others (#913). Nil for none.
	MiniOnPhone func() bool
	// TVApp tells that this is the TV build (#1013), which updates from
	// the release's TV APKs.
	TVApp bool
	// Notch opens the player around the notch of a MacBook's screen, or
	// returns nil where no screen has a camera housing (#46).
	Notch func(a *App) *mygo.Window
	// FloatingLyrics opens the floating lyrics: a see-through strip of the
	// lyrics sung, above the other windows (#607).
	FloatingLyrics func(a *App) *mygo.Window
	// Hotkeys registers the user's global shortcuts: mygo.GlobalShortcut
	// when nil, once the app is ready.
	Hotkeys Hotkeys
	// ProblemWait is how long a settings.json with a mistake waits to be
	// told of, a second when zero: tests shorten it, at once when
	// negative.
	ProblemWait time.Duration
	// BeforeSettingsSave, when set, is called before each save of
	// settings.json, which fails with its error: tests hold a save back with
	// it, as a disk that stalls does.
	BeforeSettingsSave func() error
	// LyricsURLs, when set, has LRCLIB, Unison and Better Lyrics asked at
	// these addresses in place of their own: tests set it.
	LyricsURLs *LyricsURLs
	// RomajiURL is where the dictionary of the readings of kanji, which
	// romaji downloads, comes from: romaji.DictionaryURL when empty. Tests
	// give their own.
	RomajiURL string
	// AutoEqURL is where AutoEq's results, its index and its profiles of
	// headphones, are fetched from: autoeq.ResultsURL when empty. Tests
	// give their own.
	AutoEqURL string
	// Clips finds the clips of the albums' moving covers: none while it's
	// nil, as MixMusic ships no source of them: plugins give them
	// (albumclips.go, #927). Tests set it.
	Clips ClipSource
	// CastBrowse, when set, finds the cast devices on the network in place
	// of mDNS: tests set it.
	CastBrowse func(ctx context.Context) ([]cast.Device, error)
	// RendererSearch and FCastBrowse, when set, find the DLNA and UPnP
	// renderers and the FCast receivers on the network in place of SSDP
	// and mDNS: tests set them. A test that sets any of the three finds
	// nothing of those it leaves unset.
	RendererSearch func(ctx context.Context) ([]upnp.Renderer, error)
	FCastBrowse    func(ctx context.Context) ([]fcast.Receiver, error)
	// Browsers, when set, finds the browsers that sign in to YouTube Music,
	// and signs in with one, in place of those installed: tests set it
	// (youtube_browser.go).
	Browsers *BrowserSignIn
	// Remote, when set, has remote control find the other computers,
	// listen and keep its key in place of the network and the credential
	// store: tests set it (remote.go).
	Remote *RemoteOptions
	// PluginSecrets, when set, keeps the secrets of plugins in place of
	// the system's credential store: tests set it (pluginsecrets.go).
	PluginSecrets SecretKeeper
	// PhoneMusic, when set, has the app read its music as a phone does,
	// from the folder it names: tests set it (phonemusic.go).
	PhoneMusic *PhoneMusicOptions
	// PhoneEdits, when set, stands in for Android's leave to change the
	// songs of other apps: tests set it (phoneedit.go).
	PhoneEdits MediaEdits
	// Cards, when set, stands in for an Android phone's SD cards and USB
	// drives, where the downloads may go: tests set it (sdcard.go).
	Cards phonefiles.Storage
	// Room, when set, has the rooms of Listen with friends find each other
	// and listen in place of the network, and play in step without the
	// engine: tests set it (room.go).
	Room *RoomOptions
	// Firewall, when set, reads and changes the firewall in place of
	// Windows Defender Firewall; one with no Check is none: tests set it
	// (firewall.go).
	Firewall *Firewall
	// OutputDevices, when set, lists the audio output devices in place of
	// the system: tests set it.
	OutputDevices func() ([]OutputDevice, error)
	// ASIODrivers, when set, lists the ASIO drivers in place of the
	// system's registry, in a build that plays through them: tests set it
	// (asio.go).
	ASIODrivers func() ([]output.ASIODriver, error)
	// ASIOPanel, when set, has an ASIO driver show its own settings in
	// place of the driver, as output.ASIOPanel does: tests set it
	// (asio.go).
	ASIOPanel func(id string) (closed <-chan struct{}, err error)
	// OnBattery, when set, tells whether the computer runs on battery in
	// place of the system: tests set it (power.go).
	OnBattery func() bool
	// ReadShow, when set, reads a show's first page for the checks of new
	// episodes in place of its service: tests set it (newepisodes.go).
	ReadShow func(ctx context.Context, id string) (media.Podcast, error)
	// FindVideo, when set, looks up the official music video of a song in
	// place of YouTube Music, with youtube.ErrNotFound for none: tests set
	// it (songvideo.go).
	FindVideo func(ctx context.Context, song media.Track) (media.Track, error)
	// Controls, when set, reaches the system's media controls in place of
	// nowplaying.Open on MyGo's main thread: tests, which run no event
	// loop, set it, since macOS's controls would wait for one for ever.
	Controls func(handle func(nowplaying.Request)) (*nowplaying.Controls, error)
	// OverlayListen, when set, opens the listener of the server of overlays
	// in place of net.Listen: tests, which listen on a port the system
	// picks, set it.
	OverlayListen OverlayListen
	// BackupsDir is the folder of the automatic backups unless the user
	// chooses one: "MixMusic backups" in the Documents folder when empty.
	// A portable copy keeps them in its own folder, and tests in theirs.
	BackupsDir string
	// Restored is what the start swapped in of a restore staged, or its
	// undo, before the app opened (backup.Apply), for the main window to
	// tell.
	Restored *backup.Applied
}

// LyricsURLs are the addresses of the APIs of the sources of lyrics, as
// lyrics.Client's BaseURL and its likes have them.
type LyricsURLs struct {
	LRCLIB, Unison, BetterLyrics string
	LrcRed, QQMusic              string
	Spotify                      string
}

// App is MixMusic.
type App struct {
	opts Options
	// lastCrash is the crash report of the run before, until the user
	// answers about it.
	lastCrash string
	// memory records how MixMusic uses its memory while the user asks, in
	// the logs folder (memory.go): made at its first use.
	memory     *diag.MemoryRecorder
	memoryOnce sync.Once
	// marking are the likes and dislikes kept beside their callers, from
	// the media keys (goplayer.go) and the programs' control (control.go),
	// which Close waits for.
	marking sync.WaitGroup
	// uncovering are the covers of mixes whose files were in use as they
	// were removed, until they're gone (mixcovers.go).
	uncovering sync.WaitGroup

	// taste is what MixMusic learned of the user's taste on this computer
	// (taste.go).
	taste  *affinity.Profile
	picked pickedMemo

	settings     *store.File[settings.Settings]
	library      *library.Library
	positions    *library.Positions
	youtube      *youtube.Client
	auth         *spotify.Auth
	spotify      *spotify.Client
	tokens       tokenStore
	lastfmStore  lastfmStore
	youtubeStore *youtubeStore
	// youtubeKept are the YouTube Music sessions kept (youtube_sessions.go).
	youtubeKept youtubeKept
	// audioChannel is the data sync ID of the brand channel yt-dlp asks as
	// (audioasaccount.go).
	audioChannel audioChannel
	tools        *tools.Manager
	resolver     *stream.Resolver
	proxy        *stream.Proxy
	online       *online.Watch
	cache        *stream.Cache
	downloads    *downloads.Manager
	// keptOffline is what the app keeps of the offline cache's tracks,
	// the lookups of the lyrics it keeps of them and of the downloads, and
	// the tracks fetched ahead (offlinetracks.go).
	keptOffline offlineState
	// ownTold are the tracks whose chosen file went missing, told once
	// (#680, ownfile.go).
	ownTold ownTold
	// localFiles is the index of the music on the computer, localScans
	// its scans, and fileMeasures the measures of how loud its files are
	// (fileloudness.go); phoneMedia the permission to read a phone's
	// (phonemusic.go), and shares the network shares it reads
	// (networkshares.go).
	localFiles   *localfiles.Index
	localScans   localScans
	shares       shareState
	fileMeasures fileMeasures
	phoneMedia   phoneMedia
	phoneEdits   phoneEdits
	cards        cards
	loudness     *loudnessBook
	matcher      *match.Matcher
	labels       *labelCache
	parts        *partCache
	dislikes     *dislikes.Client
	lyrics       *lyrics.Client
	unison       *lyrics.Unison
	betterLyrics *lyrics.BetterLyrics
	lrcred       *lyrics.LrcRed
	qqmusic      *lyrics.QQMusic
	// captions reads the captions of videos, which lyrics come from too.
	captions     *stream.Direct
	translations *translations
	romaji       *romaji.Dictionary
	autoEq       *autoeq.Client // the corrections of headphones (headphones.go)
	addons       *addons.Manager
	storage      *addons.Storage
	lyricsMemo   *memo[lyrics.Lyrics]
	// lyricsPicks keeps the lyrics the listener picked for tracks,
	// lyricsAsked what the sources answered for them, captionLists the
	// caption tracks of their videos, and lyricsTold who is told of a pick
	// (lyricspick.go).
	lyricsPicks     *lyricsPicks
	lyricsAsked     *memo[*lyricsAsked]
	captionLists    *memo[[]stream.CaptionTrack]
	youtubePageMemo *memo[[]lyrics.Candidate]
	lyricsTold      lyricsTold
	// lyricsPlugins are the sources of lyrics plugins add
	// (lyricsplugins.go).
	lyricsPlugins lyricsPlugins
	// lyricsTranslators are the translators of lyrics plugins add
	// (lyricstranslators.go).
	lyricsTranslators lyricsTranslators
	// lyricsTiming times music videos' lyrics to them (lyricsvideo.go).
	lyricsTiming lyricsTiming
	// songVideos finds the official music videos of songs, whose pictures
	// the now playing page shows over them (songvideo.go).
	songVideos pairs
	// videoSongs finds the songs of official music videos, which play in
	// their place (videosong.go).
	videoSongs pairs
	// mixpoints keeps the ends of songs measured, for crossfades and
	// Automix (automix.go).
	mixpoints mixpoints
	// lyricsOffset keeps how far the listener moved tracks' lyrics
	// (lyricsoffset.go).
	lyricsOffset *lyricsOffsets
	related      *memo[[]media.Shelf]
	artwork      *artwork.Client
	artStore     *artwork.Store
	clips        *clips.Store // the clips of moving covers (movingcovers.go)
	colors       *memo[string]
	// songClips gives the clips of songs, beside the clips of moving
	// covers: the plugins' (songclips.go).
	songClips atomic.Pointer[SongClips]
	// clipFlight shares the ask of a source of albums' clips among the
	// tracks of an album (albumclips.go).
	clipFlight clipFlight
	// colorFile follows the colour file the settings name.
	colorFile colorFile
	// episodeDetails keeps the details of the episodes the player showed.
	episodeDetails *memo[media.EpisodeDetails]
	// releases keeps what the artists the user follows put out lately.
	releases releaseBook
	// newEpisodes keeps the new episodes of the shows the user follows
	// (newepisodes.go).
	newEpisodes episodeChecks
	// listChecks reads the playlists and albums downloaded for the tracks
	// added to them (downloadchecks.go).
	listChecks listChecks
	// heard are the downloaded episodes that counted as played, which
	// Delete once played removes (episodedownloads.go).
	heard heardEpisodes
	// genres keeps the genres of the artists played, for the stats.
	genres genreBook
	// discovery holds the songs found through ListenBrainz (#669).
	discovery discoverBook
	// mixes keeps the mixes as they were sorted last (order.go).
	mixes mixMemo
	// steps keeps mixes in step with their playlists on YouTube Music
	// (mixsync.go).
	steps mixSteps

	presence presence
	// nowQuality is the quality of what plays (nowquality.go).
	nowQuality nowQuality
	// overlay serves what plays to the overlays of streams, and takes the
	// programs' commands (overlay.go, control.go).
	overlay overlayHost
	// control keeps the token those programs carry (control.go).
	control controlHold
	// imports is the import of playlists under way (playlistimport.go).
	imports importState
	// playlistPlugins are the sources of playlists plugins add, which
	// read the playlists others made on Spotify (playlistplugins.go).
	playlistPlugins playlistPlugins
	// assistants serves the AI assistants of this computer (assistant.go).
	assistants assistantHost
	// watchtime reports the listening to YouTube Music's episodes to the
	// history there.
	watchtime watchtime
	// private is what the app keeps of the private session (#662,
	// private.go).
	private privateState
	// native is MixMusic's own audio engine, made at its first use.
	native     *audio.Engine
	nativeOnce sync.Once
	// controls shows the engine's track in the system's media controls.
	controls controls
	// sung follows the line sung now, to read it out (sungline.go): the
	// media controls have a tracker of their own.
	sung *sungTracker
	// sungLyrics looks lyrics up for both trackers (controlslyrics.go).
	sungLyrics *sungLookup
	// voice says what screen readers read out (say.go).
	voice voice
	// sight tells whether a phone's MixMusic can be seen (sight.go).
	sight sight
	// radio is what plays of internet radio (radio.go).
	radio radioState
	// goPlayer is the player, once the main window opened, and queue its
	// queue as kept between runs.
	goPlayer atomic.Pointer[player.Player]
	// webSessionTold is set once the player told that Spotify tracks play
	// from YouTube Music while signed in with a web session, or found the
	// file that says it did, and unset as MixMusic signs in to Spotify or
	// out of it (spotifywebsession.go).
	webSessionTold atomic.Bool
	queue          *store.File[player.Saved]
	// queues keeps the queues besides the active one (queues.json).
	queues *store.File[player.SavedQueues]
	// listen hears what the player plays outside the engine, with the
	// player.
	listen atomic.Pointer[listener]
	// identify is song recognition's: its key, the take and the songs it
	// named (identify.go).
	identify identifyState
	// soloist is Spotify Soloist's: its builds and the listener's key
	// (soloist.go).
	soloist soloistState
	// network is the proxy's password and Test connection (network.go).
	network networkState
	// here is MixMusic's own Spotify device, which the player plays
	// Spotify tracks on where it can, and soloistPlay Spotify Soloist as
	// another (spotifyown.go).
	here        spotifyHere
	soloistPlay soloistPlay
	// ownOn is the device MixMusic's own Spotify device last played on
	// (spotifyown.go).
	ownOn atomic.Int32
	// cast is the cast devices found, and the one the player plays on.
	cast castState
	// remote is remote control's: the server, the computers found and
	// paired, and the one controlled (remote.go).
	remote remoteState
	// room is Listen with friends': the room this computer hosts, the one
	// it is a guest of, and the rooms found (room.go).
	room roomState
	// output is the audio output device the engine plays on.
	output outputState
	// videoPage is the page of the window that plays the picture of music
	// videos, the main window's or the mini player's (#685), while it is
	// open: the stream scheme serves one page at a time, the window that
	// shows the picture's.
	videoPage atomic.Pointer[mygo.Page]
	// miniOpen is set while the mini player is open, which the main
	// window's frames ask without taking mu.
	miniOpen atomic.Bool
	// notch is the player around the notch, while it shows.
	notch notchPlayer
	// floating is the floating lyrics, while they show.
	floating floatingLyrics
	// onNavigate shows the pages of the main window.
	onNavigate *func(target string)
	// opened gathers the files the system opens MixMusic with, for the
	// main window to play (openfiles.go).
	opened openedFiles
	// updates keeps the user's choices of updates.
	updates *store.File[updatePrefs]
	// backups is what became of the backups (backup.go).
	backups backupState
	// checkUpdates has MixMusic look for a new version at once.
	checkUpdates chan struct{}
	// readingProfiles is set while the accounts' profiles are read in the
	// background.
	readingProfiles atomic.Bool
	// updating is held while an update installs.
	updating sync.Mutex
	// quitting is set once MixMusic starts to quit: its windows close then,
	// even with close to the tray on.
	quitting atomic.Bool
	// trayHide hides the main window in the tray, out of full screen first
	// on macOS (#84).
	trayHide trayHide
	// backgroundAsks is what became of asking the desktop to let MixMusic
	// run in the background (background.go).
	backgroundAsks backgroundAsks
	// global holds the user's global shortcuts as registered (#80).
	global globalShortcuts
	// metered is set while the system tells the connection is metered, and
	// meteredWatch is who is told as it changes.
	metered      atomic.Bool
	meteredWatch watchList
	// connectHere is set while the Spotify Connect device that plays is this
	// computer's own Spotify app (othersound.go).
	connectHere atomic.Bool
	// onBattery is set while the computer runs on battery, as last checked
	// (power.go).
	onBattery atomic.Bool

	mu         sync.Mutex
	installed  string // the version installed to run at the next start
	lastfm     *scrobbles
	youtubeMe  *youtube.Account
	spotifyMe  *spotify.Profile
	nowPlaying NowPlaying
	// listenbrainz is the ListenBrainz connection, beside Last.fm's.
	listenbrainz listenbrainzState
	// librefm is the connection to Libre.fm or another GNU FM server,
	// beside those.
	librefm librefmState
	// server is the user's own music server (server.go).
	server serverState
	// musicPlugins are the sources of music plugins add
	// (musicplugins.go).
	musicPlugins musicPlugins
	// started is the ID of the track whose start the reports told last
	// (startOf).
	started    string
	main, mini *mygo.Window
	// retitling is set while the main window's title waits to change.
	retitling bool
	tray      *mygo.Tray
	// taskbar is the buttons on the thumbnail of the main window's
	// taskbar button, on Windows.
	taskbar   *taskbar.Bar
	mediaKeys bool
	// offer is the new version the main window offers, until the user
	// answers; putOff the one they put off until putOffUntil.
	offer       *Release
	putOff      string
	putOffUntil time.Time
	// profileErrs is why the accounts' profiles could not be read, until
	// they are, or the user signs in or out.
	profileErrs profileErrors
	// flushers save what the windows hold back, as MixMusic quits or is
	// suspended, and quits end what runs, as it quits alone.
	flushers []*func()
	quits    watchList
	// stopWatch stops the watch of settings.json, as MixMusic quits.
	stopWatch context.CancelFunc
	// stopDownloads stops the downloads watcher that invalidates the cache
	// snapshot when merged with downloads.
	stopDownloads func()

	// fileMu guards file, what the windows are told of settings.json;
	// watcher is its watch, while one runs.
	fileMu  sync.Mutex
	file    fileState
	watcher atomic.Pointer[mygo.FileWatcher]

	// country is the country YouTube Music shows the content of (#650).
	country countryState
}

// New opens what the app keeps in opts.DataDir and opts.CacheDir.
func New(opts Options) (*App, error) {
	a := &App{opts: opts, lastCrash: opts.LastCrash}
	a.here.a = a
	a.songVideos.find = opts.FindVideo
	a.soloistPlay.a = a
	a.presence.artistOf = (&Catalog{a}).DiscordArtistImage
	a.presence.qualityOf = a.discordQualityNow
	a.presence.tv = opts.TVApp
	a.global.repeats = runtime.GOOS == "linux"
	var err error
	// The brand channel settings.json kept before #684 goes into its
	// session, once (openYouTube): read before anything writes the file,
	// which keeps the key no more.
	if data, err := store.ReadFile(filepath.Join(opts.DataDir, "settings.json")); err == nil {
		a.youtubeKept.formerChannel, a.youtubeKept.formerKey = settings.FormerYouTubeChannel(data)
	}
	if a.settings, err = store.OpenWith(filepath.Join(opts.DataDir, "settings.json"), settings.Default(), settings.Decode); err != nil {
		return nil, fmt.Errorf("opening settings: %w", err)
	}
	if err := a.settings.Aside(); err != nil {
		log.Printf("mixmusic: settings.json didn't read (%v): kept it as settings.json.broken, and started with the settings of a new install", err)
	}
	if a.library, err = library.Open(filepath.Join(opts.DataDir, "library.json")); err != nil {
		return nil, fmt.Errorf("opening the library: %w", err)
	}
	if a.positions, err = library.OpenPositions(filepath.Join(opts.DataDir, "positions.json")); err != nil {
		return nil, fmt.Errorf("opening where episodes were left: %w", err)
	}
	a.positions.OnChange(a.library.Tell)
	keepExclusiveRecords(opts.DataDir)
	a.followGivenBack()
	a.openTaste()
	a.lyricsOffset = newLyricsOffsets(filepath.Join(opts.DataDir, "lyrics-offsets"))
	a.OnFlush(a.lyricsOffset.flush)
	if a.updates, err = store.Open(filepath.Join(opts.DataDir, "updater.json"), updatePrefs{}); err != nil {
		return nil, fmt.Errorf("opening the update preferences: %w", err)
	}
	a.checkUpdates = make(chan struct{}, 1)
	matches, err := store.Open(filepath.Join(opts.CacheDir, "matches.json"), map[string]media.Track{})
	if err != nil {
		return nil, fmt.Errorf("opening matches: %w", err)
	}
	loudness, err := store.Open(filepath.Join(opts.CacheDir, "loudness.json"), map[string]float64{})
	if err != nil {
		return nil, fmt.Errorf("opening loudness: %w", err)
	}
	aiLabels, err := store.Open(filepath.Join(opts.CacheDir, "ai-labels.json"), map[string]int64{})
	if err != nil {
		return nil, fmt.Errorf("opening AI labels: %w", err)
	}
	marked, err := store.Open(filepath.Join(opts.CacheDir, "sponsorblock.json"), map[string]keptParts{})
	if err != nil {
		return nil, fmt.Errorf("opening the parts SponsorBlock marks: %w", err)
	}
	s := a.settings.Get().Clean()
	// The proxy and the IP version of the settings, before any request.
	a.applyNetwork(s)

	a.youtube = youtube.New()
	a.auth = spotify.NewAuth(s.SpotifyClientID)
	a.spotify = spotify.NewClient(a.auth)
	a.tokens = tokenStore{newSecretStore(opts.DataDir, tokenSecret, "spotify-token.json", "spotify-token.dpapi")}
	a.spotify.OnToken = func(t spotify.Token) {
		if err := a.tokens.Save(t); err != nil {
			log.Printf("mixmusic: keeping the Spotify token: %v", err)
		}
	}
	if t, err := a.tokens.Load(); err == nil {
		a.spotify.SetToken(t)
	}
	a.lastfmStore = lastfmStore{newSecretStore(opts.DataDir, lastfmSecret, "lastfm.json", "lastfm.dpapi")}
	a.openLastfm()
	a.listenbrainz.store = listenbrainzStore{newSecretStore(opts.DataDir, listenbrainzSecret, "listenbrainz.json", "listenbrainz.dpapi")}
	a.openListenBrainz()
	a.librefm.store = librefmStore{newSecretStore(opts.DataDir, librefmSecret, "librefm.json", "librefm.dpapi")}
	a.openLibrefm()
	a.server.store = serverStore{newSecretStore(opts.DataDir, serverSecret, "music-server.json", "music-server.dpapi")}
	a.openServer()
	a.tools = tools.New(filepath.Join(opts.DataDir, "bin"))
	a.tools.Bundled = bundledYTDLP()
	// Phones run no yt-dlp: YouTube's player API alone finds the streams
	// there (#887).
	a.tools.Phone = onPhone
	a.resolver = stream.NewResolver(a.tools, filepath.Join(opts.CacheDir, "yt-dlp"))
	a.resolver.Told = a.surroundTold
	a.resolver.Session = a.audioAsAccountSession
	a.resolver.NoSession = a.noAudioAsAccountSession
	a.resolver.DataSyncID = a.audioAsAccountDataSyncID
	// MIXMUSIC_YTDLP_ONLY has yt-dlp find every stream, as before MixMusic
	// asked YouTube's player API: to time one against the other, or to
	// tell which fails. The API still tells how loud tracks are.
	direct := stream.NewDirect()
	if onPhone {
		direct.SetAlone()
	}
	if os.Getenv("MIXMUSIC_YTDLP_ONLY") == "" {
		a.resolver.Direct = direct
	} else {
		log.Print("mixmusic: yt-dlp alone finds the streams (MIXMUSIC_YTDLP_ONLY)")
	}
	a.loudness = newLoudnessBook(direct.Loudness, loudness)
	a.cache = stream.NewCache(a.defaultCacheDir(), 0)
	a.proxy = stream.NewProxy(a.resolver)
	// The player asks whether the network answers, which audio coming
	// tells too.
	a.online = online.New(online.Probe)
	a.proxy.Seen = a.online.Seen
	a.youtubeStore = newYouTubeStore(opts.DataDir)
	a.openYouTube()
	a.proxy.Cache, a.proxy.Upgrades, a.proxy.Closed = a.cache, a.playsBetter, a.songClosed
	a.matcher = match.New(youtube.Here{Client: a.youtube}, matches)
	a.labels = newLabelCache(a.youtube.MadeWithAI, aiLabels, time.Now)
	userAgent := a.userAgent()
	a.parts = a.newSponsorBlock(userAgent, marked)
	a.dislikes = dislikes.New(userAgent)
	a.lyrics = lyrics.New(userAgent)
	a.unison = lyrics.NewUnison(userAgent)
	a.betterLyrics = lyrics.NewBetterLyrics(userAgent)
	a.lrcred = lyrics.NewLrcRed(userAgent)
	a.qqmusic = lyrics.NewQQMusic(userAgent)
	a.captions = direct
	a.translations = newTranslations(filepath.Join(opts.CacheDir, "lyrics-translations"))
	a.romaji = newRomaji(opts, userAgent)
	a.autoEq = newAutoEq(opts, userAgent)
	a.lyricsMemo = newMemo[lyrics.Lyrics](200)
	a.openSung()
	a.lyricsPicks = newLyricsPicks(filepath.Join(opts.DataDir, "lyrics-picks"))
	a.lyricsAsked = newMemo[*lyricsAsked](200)
	a.captionLists = newMemo[[]stream.CaptionTrack](200)
	a.youtubePageMemo = newMemo[[]lyrics.Candidate](12)
	if u := opts.LyricsURLs; u != nil {
		a.lyrics.BaseURL, a.unison.BaseURL, a.betterLyrics.BaseURL = u.LRCLIB, u.Unison, u.BetterLyrics
		setURL := func(base *string, url string) bool {
			if url == "" {
				return false
			}
			*base = url
			return true
		}
		if !setURL(&a.lrcred.BaseURL, u.LrcRed) {
			a.lrcred = nil
		}
		if !setURL(&a.qqmusic.BaseURL, u.QQMusic) {
			a.qqmusic = nil
		}
		if u.Spotify != "" && a.spotify != nil {
			a.spotify.LyricsURL = u.Spotify
		}
	}
	a.related = newMemo[[]media.Shelf](100)
	a.episodeDetails = newMemo[media.EpisodeDetails](100)
	a.artStore = artwork.NewStore(filepath.Join(opts.CacheDir, "artwork"), artworkLimit)
	a.artStore.Authorize = a.authorizeArtwork
	a.clips = clips.NewStore(filepath.Join(opts.CacheDir, "moving-covers"), clipLimit(s.MovingCoversMB))
	a.artwork = artwork.New()
	a.artwork.Store = a.artStore
	a.colors = newMemo[string](500)
	a.addons = addons.NewManager(filepath.Join(opts.DataDir, "addons"), opts.Builtin)
	a.storage = addons.NewStorage(filepath.Join(opts.DataDir, "addons", ".storage"))
	a.openDownloads(s.DownloadsFolder)
	a.cache.SetProtected(a.cacheProtected)
	if err := a.openLocalFiles(); err != nil {
		return nil, fmt.Errorf("opening the index of the music on this computer: %w", err)
	}
	a.takeRestored()
	if a.endPrivateAtStart() {
		s = a.settings.Get().Clean()
	}
	// What the start wrote was saved as it did.
	if settingsBehind {
		a.settings.SaveBehind(a.settingsSaved, opts.BeforeSettingsSave)
	}
	a.apply(s)
	return a, nil
}

// apply makes settings take effect in the parts of the app they configure.
func (a *App) apply(s settings.Settings) {
	a.tools.Configure(s.YTDLPPath, s.JSRuntime)
	a.tools.ConfigureFFmpeg(s.FFmpegPath)
	a.applyQuality(s)
	// Both take yt-dlp, which phones don't run: their switches hide there,
	// and settings brought over from a computer don't turn them on.
	a.resolver.SetAsAccount(s.AudioAsAccount && !onPhone)
	a.resolver.SetAsAccountWhenAsked(s.AudioAsAccountWhenAsked && !onPhone)
	a.applyCache(s)
	a.followQuality(s)
	// The line sung in the media controls goes with its settings at once.
	defer func() {
		a.showControls()
		a.followSung()
	}()
	a.clips.SetLimit(clipLimit(s.MovingCoversMB))
	a.downloads.SetMetered(a.metered.Load(), s.DownloadOnMetered)
	a.followLocalFiles(s)
	a.followMeasures(measuresWanted(s))
	if a.auth.ClientID() != s.SpotifyClientID {
		a.auth.SetClientID(s.SpotifyClientID)
	}
	// A service that's off acts signed out, keeping its sign-in (#951).
	a.spotify.SetOff(!s.SpotifyOn)
	if a.youtube.SetOff(!s.YouTubeMusicOn) {
		// Related was asked as the identity before: signed in, or a
		// visitor (#1369).
		a.related.clear()
	}
	// A private session keeps the plays and the searches from the
	// accounts and the tray shows it (private.go).
	a.applyPrivate(s)
	a.applyCountry(s)
	a.applyNetwork(s)
	if mygo.App.IsReady() {
		a.applyMediaKeys(s.MediaKeys)
	}
	// Whether they can register yet, hotkeys tells, which tests give
	// their own. The settings' save tells the windows of the problems.
	a.applyGlobalShortcuts(false)
	// Discord shows what plays as the settings now choose, or nothing, at
	// once, even while paused, when no report comes: nothing while a
	// private session keeps the plays.
	a.mu.Lock()
	np := a.nowPlaying
	a.mu.Unlock()
	a.presence.update(s.Desktop, privateNow(s, np))
	a.applyOverlay(s)
	a.applyAssistants(s)
	if p := a.goPlayer.Load(); p != nil {
		// A guest of a room plays as its host does (roomfollow.go), with
		// what exclusive mode sets aside set aside (exclusive.go).
		// A web session plays Spotify tracks from YouTube Music where they
		// would play in MixMusic (spotifywebsession.go).
		p.SettingsChanged(a.roomSettings(a.playSettings(s)).SetAside())
		a.applyEngine(s)
	}
	// Spotify's player in MixMusic, and its DRM, go once Spotify plays
	// otherwise, or is off.
	if a.spotifyPlays(s) != settings.SpotifyPlaybackHere {
		a.here.close()
	}
	// Soloist runs while Spotify tracks play on it, and stops a while after;
	// it starts anew once its audio changed.
	if a.spotifyPlays(s) != settings.SpotifyPlaybackSoloist {
		a.soloistPlay.Stop()
	} else {
		a.soloistPlay.audioChanged(s)
	}
	a.followColorFile(s)
	a.retitle()
}

// Bind registers what the page of MixMusic's own Spotify device calls, and
// the stream scheme, at which the page of the picture of music videos
// fetches it. It must run before mygo.App.Run.
func (a *App) Bind() {
	mygo.Bind(&SpotifyPage{a})
	a.handleVideo()
}

// needWebView tells why what, which takes a window showing a web page,
// can't be done, or nil when it can: MixMusic's own windows need no
// webview, so it runs on systems without one, where opening such a window
// would panic.
func needWebView(what string) error {
	if webViewAvailable() {
		return nil
	}
	return webViewMissing(what, runtime.GOOS)
}

// webViewAvailable is mygo.WebViewAvailable, asked on the main thread: a
// variable for tests. On Linux the first call loads WebKitGTK and keeps its
// cookies in a file, which creates WebKit's default web context on the
// calling thread. Created on another thread than GTK's, the context makes
// the web view of the next window abort as GTK's thread creates it (#51).
var webViewAvailable = func() bool {
	var available bool
	mygo.RunOnMain(func() { available = mygo.WebViewAvailable() })
	return available
}

// schemeURL returns the base URL of a custom scheme, as the system's web
// view serves custom schemes: the stream addresses PrepareStream gives keep
// that form.
func schemeURL(scheme string) string { return schemeURLOn(runtime.GOOS, scheme) }

// schemeURLOn is schemeURL on goos: WebView2 serves custom schemes at
// http://<scheme>.localhost, and Android's WebView, through MyGo, at
// https://<scheme>.localhost (#904); WebKit at <scheme>://localhost. The
// engine reads a stream's address by its path alone, whichever it is.
func schemeURLOn(goos, scheme string) string {
	switch goos {
	case "windows":
		return "http://" + scheme + ".localhost/"
	case "android":
		return "https://" + scheme + ".localhost/"
	}
	return scheme + "://localhost/"
}

// memo remembers the results of lookups, up to a number of keys. cleared
// counts its clears, so that a lookup that ran across one can tell (mark,
// putSince).
type memo[T any] struct {
	mu      sync.Mutex
	max     int
	order   []string
	items   map[string]T
	cleared uint64
}

func newMemo[T any](max int) *memo[T] {
	return &memo[T]{max: max, items: map[string]T{}}
}

func (m *memo[T]) get(key string) (T, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[key]
	return v, ok
}

// clear forgets every result, and those of the lookups running, which
// putSince then leaves out.
func (m *memo[T]) clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.items)
	m.order = nil
	m.cleared++
}

// mark is the memo's count of clears, which a lookup takes before it asks
// and gives putSince with its result.
func (m *memo[T]) mark() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cleared
}

// putSince remembers v for key, unless the memo was cleared since mark: a
// result asked for before a clear answers for what the clear forgot, as
// the shelves of the YouTube Music identity before a switch (#1369).
func (m *memo[T]) putSince(key string, v T, mark uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cleared != mark {
		return
	}
	m.putLocked(key, v)
}

func (m *memo[T]) put(key string, v T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.putLocked(key, v)
}

func (m *memo[T]) putLocked(key string, v T) {
	if _, ok := m.items[key]; !ok {
		m.order = append(m.order, key)
		if len(m.order) > m.max {
			delete(m.items, m.order[0])
			m.order = m.order[1:]
		}
	}
	m.items[key] = v
}
