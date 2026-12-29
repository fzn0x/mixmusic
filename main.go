// Command mixmusic is a music player for macOS, Windows, Linux, Android,
// iPhone and iPad. It plays Spotify, YouTube Music, the user's own files and
// music server, podcasts and internet radio from one search, one queue and
// one library.
package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/backup"
	"github.com/fzn0x/mixmusic/internal/diag"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
)

//go:embed brand/tray.png
var trayIcon []byte

// allowAudio lets pages play sound no click started: the hidden page of
// MixMusic's own Spotify device gets none. WebView2 takes the arguments of
// its browser from this variable, which must be set before its first page.
func allowAudio() {
	const name, arg = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--autoplay-policy=no-user-gesture-required"
	if args := os.Getenv(name); !strings.Contains(args, "--autoplay-policy") {
		os.Setenv(name, strings.TrimSpace(args+" "+arg))
	}
}

// version is the version of builds made without the mygo CLI, which links
// the version of mygo.config.ts into the app.
const version = "0.5.16"

// gcPercent is how far Go's heap grows past what is in use before it
// collects: a quarter, where Go's default lets it double. What MixMusic
// keeps in use is small, under 30 MB with a song playing, so the default
// held about 17 MiB more on Windows, for a collection every 2.5 s at 25
// rather than every 10 s: about 1% of a core (#1511). GOGC in the
// environment still decides.
const gcPercent = 25

func main() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(gcPercent)
	}
	// MIXMUSIC_DATA_DIR keeps everything in one folder: a portable copy,
	// or a test run apart from the user's own data.
	portable := os.Getenv("MIXMUSIC_DATA_DIR")
	if dir := portable; dir != "" {
		mygo.App.SetPath(mygo.PathUserData, filepath.Join(dir, "data"))
		mygo.App.SetPath(mygo.PathCache, filepath.Join(dir, "cache"))
		mygo.App.SetPath(mygo.PathLogs, filepath.Join(dir, "logs"))
	}
	// Phones start apps with no command line: its commands are computers'.
	if !onPhone {
		commandLine()
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return // the running instance takes over
	}
	allowAudio()
	// The log and the crash reports, once this is the instance that runs.
	logsDir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		log.Fatal(err)
	}
	running := mygo.App.Version()
	if running == "" {
		running = version
	}
	logs, lastCrash, err := diag.Start(logsDir, running)
	if err != nil {
		log.Printf("mixmusic: writing the log: %v", err)
		logsDir = ""
	} else {
		defer logs.Close()
	}
	if tvBuild {
		// The TV build (#1013), and whether Android says the device is a TV.
		log.Printf("mixmusic: the TV build, on a TV: %v", television())
	}
	// The proxy of the system's settings, followed from now on, and logged.
	sysproxy.Install()
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		log.Fatal(err)
	}
	// A restore staged before the restart swaps in now, before anything
	// opens the files it replaces (#592).
	restored := backup.Apply(dataDir)
	home, _ := os.UserHomeDir()
	a, err := app.New(app.Options{
		DataDir:      dataDir,
		CacheDir:     cacheDir,
		DownloadsDir: defaultDownloadsDir(runtime.GOOS, portable, dataDir, cacheDir, home, os.Getenv("XDG_DATA_HOME")),
		Builtin:      builtin.FS,
		TrayIcon:     trayIcon,
		Version:      version,
		LogsDir:      logsDir,
		LastCrash:    lastCrash,
		Interface:    Open,
		Mini:         OpenMini,
		MiniOnPhone:  miniScene,
		TVApp:        tvBuild,
		Notch:        OpenNotch,
		// The floating lyrics (#607).
		FloatingLyrics: OpenFloatingLyrics,
		BackupsDir:     portableBackups(portable),
		Restored:       &restored,
	})
	if err != nil {
		log.Fatal(err)
	}
	// The web pages take the proxy of the settings, on Windows (#660).
	proxyWebPages(a)
	a.Bind()
	mygo.App.OnSecondInstance(a.SecondInstance)
	mygo.App.OnActivate(a.Activate)
	mygo.App.OnOpenURL(a.HandleURL)
	// Music files opened with MixMusic play (#645): those of the file
	// manager's Open with, and those its command line gives of every kind
	// the library takes, also in builds made without mygo build.
	mygo.App.SetOpenFileExtensions(localfiles.Extensions()...)
	mygo.App.OnOpenFile(a.OpenFile)
	mygo.App.WhenReady(a.Start)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// commandLine does what the command line asks of MixMusic, and exits, if
// it asks for anything but to run: to relay an AI assistant, to allow
// MixMusic in Windows Firewall, or to control the MixMusic that runs.
func commandLine() {
	// An AI assistant starts MixMusic --mcp to reach the MixMusic that runs.
	userData := func() (string, error) { return mygo.App.Path(mygo.PathUserData) }
	if relayed, status := relayAssistant(os.Args[1:], userData, os.Stdin, os.Stdout, os.Stderr); relayed {
		os.Exit(status)
	}
	// Windows Firewall's Allow starts MixMusic --allow-firewall as
	// administrator, to change the firewall's rules and end.
	if allowed, status := allowFirewall(os.Args[1:], os.Stderr); allowed {
		os.Exit(status)
	}
	// A Stream Deck key or a script starts MixMusic --next and the like,
	// for the MixMusic that runs to do. Should this one take the single
	// instance's lock, none runs: it ends all the same, and the lock it
	// leaves goes to the next start, as one a crash left does.
	handOver := func() bool { return !mygo.App.RequestSingleInstanceLock() }
	if controlled, status := controlRunning(os.Args[1:], handOver, os.Stderr); controlled {
		os.Exit(status)
	}
}

// defaultDownloadsDir is the folder the downloads are in on goos, unless
// the user chose another: in the folder of the app's data that the system
// keeps, never its cache, whose files may go, nor the Windows folder that
// roams. A portable copy keeps them in its own folder.
//
//   - Windows: %LocalAppData%\MixMusic\downloads, beside the cache
//   - macOS: ~/Library/Application Support/MixMusic/downloads
//   - iOS and iPadOS: the app's Library/Application Support/MixMusic/downloads
//   - Android: the app's own files/MixMusic/downloads, which no other app
//     reads, and the system never clears as it does the cache
//   - Linux and others: $XDG_DATA_HOME/MixMusic/downloads, of
//     ~/.local/share without it; a relative XDG_DATA_HOME doesn't count,
//     as the XDG specification says.
func defaultDownloadsDir(goos, portable, dataDir, cacheDir, home, xdgDataHome string) string {
	switch {
	case portable != "":
		return filepath.Join(portable, "downloads")
	case goos == "windows":
		return filepath.Join(cacheDir, "downloads")
	case goos == "darwin", goos == "ios", goos == "android":
		return filepath.Join(dataDir, "downloads")
	}
	base := xdgDataHome
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, filepath.Base(dataDir), "downloads")
}

// portableBackups is the folder of the automatic backups of a portable
// copy, which keeps everything in its own folder: "" for others, whose
// backups go to the Documents folder.
func portableBackups(portable string) string {
	if portable == "" {
		return ""
	}
	return filepath.Join(portable, "backups")
}
