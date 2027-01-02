package app

import (
	"context"
	"errors"
	"log"
	"net/url"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/aac"
	"github.com/fzn0x/mixmusic/ape"
	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/artwork"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/coverwash"
	"github.com/fzn0x/mixmusic/internal/hct"
	"github.com/fzn0x/mixmusic/internal/qualityart"
	"github.com/fzn0x/mixmusic/internal/ripple"
	"github.com/fzn0x/mixmusic/internal/romaji"
	"github.com/fzn0x/mixmusic/internal/romanize"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/smb"
	"github.com/fzn0x/mixmusic/internal/sponsorblock"
	"github.com/fzn0x/mixmusic/internal/spotify"
	"github.com/fzn0x/mixmusic/internal/tools"
	"github.com/fzn0x/mixmusic/internal/wordlight"
	"github.com/fzn0x/mixmusic/opus"
)

// Info describes the app.
type Info struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Platform    string `json:"platform"`
	Arch        string `json:"arch"`
	Dev         bool   `json:"dev"`
	DataDir     string `json:"dataDir"`
	RedirectURI string `json:"redirectUri"`
	// NativeAudio is set where MixMusic's own audio engine can play: on
	// 64-bit Windows, macOS and Linux, with its audio library installed.
	NativeAudio bool `json:"nativeAudio"`
	// Flatpak is set inside a Flatpak, whose sandbox sees only its own
	// folders, and has Node.js for yt-dlp.
	Flatpak bool `json:"flatpak"`
	// GPL is set on a build under the GNU GPL, version 3, as a whole, as it
	// includes code under it only: on Windows, the ASIO host's definitions
	// (internal/audio/asio), but with -tags noasio.
	GPL bool `json:"gpl"`
}

// System is what the windows need of the desktop and the app.
type System struct{ a *App }

// Info describes the app.
func (s *System) Info() Info {
	return Info{
		Name:        mygo.App.Name(),
		Version:     s.a.version(),
		Platform:    runtime.GOOS,
		Arch:        runtime.GOARCH,
		Dev:         mygo.IsDev(),
		DataDir:     s.a.opts.DataDir,
		RedirectURI: spotify.RedirectURI,
		NativeAudio: settings.NativeAudio && output.Available() == nil,
		Flatpak:     inFlatpak(),
		GPL:         gplBuild,
	}
}

// version is the version of MixMusic that runs.
func (a *App) version() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return a.opts.Version
}

// Tools describes the tools MixMusic runs: yt-dlp and a JavaScript
// runtime.
func (s *System) Tools(ctx context.Context) tools.Status { return s.a.tools.Status(ctx) }

// ArtworkColor returns the accent color of a piece of artwork, as
// "#rrggbb", for themes that follow what plays.
func (s *System) ArtworkColor(ctx context.Context, url string) (string, error) {
	if c, ok := s.a.colors.get(url); ok {
		return c, nil
	}
	c, err := s.a.artwork.Color(ctx, url)
	if err != nil {
		return "", err
	}
	s.a.colors.put(url, c)
	return c, nil
}

// ErrNotWebPage is OpenExternal's error for an address that isn't a web
// page, and ErrNoWebApp for one the device has no app to open, as a TV
// without a browser: the windows say them in the user's language, without
// the system's own words (#1291).
var (
	ErrNotWebPage = errors.New("only web pages open in the browser")
	ErrNoWebApp   = errors.New("no app opens web pages")
)

// openShell opens an address in the system's way: tests replace it.
var openShell = func(address string) error { return mygo.Shell.OpenExternal(address) }

// OpenExternal opens a web page in the default browser.
func (s *System) OpenExternal(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ErrNotWebPage
	}
	if err := openShell(u.String()); err != nil {
		// The system's words name the address, which can hold what the user
		// typed or a prefilled report: only the log keeps them.
		log.Printf("mixmusic: opening a web page: %v", err)
		return ErrNoWebApp
	}
	return nil
}

// HasTray tells whether the tray icon was added: where it wasn't, as on a
// desktop whose tray library is missing, closing the window quits.
func (s *System) HasTray() bool { return s.a.hasTray() }

// OpenSystemSettings opens a page of Windows' settings, as
// ms-settings:network-proxy, which OpenExternal doesn't: it opens web pages
// only. Other systems have none (#1291).
func (s *System) OpenSystemSettings(uri string) error {
	if runtime.GOOS != "windows" || !strings.HasPrefix(uri, "ms-settings:") {
		return ErrNotWebPage
	}
	if err := openShell(uri); err != nil {
		log.Printf("mixmusic: opening Windows' settings: %v", err)
		return ErrNoWebApp
	}
	return nil
}

// Notice is the license of code MixMusic includes from another project.
type Notice struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// ASIONotice names the notice of Steinberg's ASIO SDK, which the builds for
// Windows include the definitions of (notices_asio_windows.go).
const ASIONotice = "Steinberg's ASIO® SDK, for playing through ASIO drivers on Windows"

// Notices returns the licenses of the code MixMusic includes from other
// projects, which its copies must reproduce.
func (s *System) Notices() []Notice {
	return slices.Concat([]Notice{
		{Name: "libopus, which decodes Opus audio", Text: opus.License},
		{Name: "SharpJaad, which decodes AAC audio", Text: aac.License},
		{Name: "go-mp3, which decodes MP3 audio", Text: audio.MP3License},
		{Name: "jfreymuth/vorbis, which decodes Vorbis audio", Text: audio.VorbisLicense},
		{Name: "Monkey's Audio, which decodes APE audio", Text: ape.License},
		{Name: "Chromium's Web Audio, which shapes the sound", Text: audio.License},
	}, outputNotices, phoneNotices(), []Notice{
		{Name: "Material Color Utilities, which make the Material themes' colours", Text: hct.License},
		{Name: "Kawarp, which the moving cover ground is a port of", Text: coverwash.KawarpLicense},
		{Name: "Lyric Glow, whose settings the moving cover ground moves by", Text: coverwash.LyricGlowLicense},
		{Name: "Clarity, whose player bar the Glass layout's is after", Text: builtin.ClarityLicense},
		{Name: "SponsorBlock's data, the parts of videos MixMusic skips", Text: sponsorblock.License},
		{Name: "Unihan, whose readings of Chinese characters write Chinese lyrics in pinyin", Text: romanize.UnihanLicense},
		{Name: "Sustain, whose springs move the lines of the full-screen lyrics", Text: ripple.License},
		{Name: "pinyin-data and phrase-pinyin-data, the readings of Chinese characters and words in pinyin", Text: romanize.PinyinLicense},
		{Name: "kagome, which reads the kanji of Japanese lyrics for their romaji", Text: romaji.License},
		{Name: "The IPA dictionary (mecab-ipadic), which romaji downloads the first time it's turned on", Text: romaji.DictionaryNotice},
		{Name: "go-smb2, which reads network folders over SMB", Text: smb.License},
		{Name: "Phosphor and Qlementine Icons, whose icons show the quality of the sound", Text: qualityart.License},
		{Name: "Braccato, whose timing lights the words of lyrics as they're sung", Text: wordlight.BraccatoLicense},
	})
}

// CacheUsage is what the audio cache holds.
type CacheUsage struct {
	Bytes  int64 `json:"bytes"`
	Tracks int   `json:"tracks"`
}

// CacheUsage returns what the audio cache holds.
func (s *System) CacheUsage() CacheUsage {
	b, n := s.a.cache.Usage()
	return CacheUsage{Bytes: b, Tracks: n}
}

// ClearCache empties the audio cache.
func (s *System) ClearCache() error { return s.a.cache.Clear() }

// Artwork downloads the artwork the windows show, and keeps it on disk.
func (s *System) Artwork() *artwork.Store { return s.a.artStore }

// ArtworkUsage is what the artwork kept on disk holds.
type ArtworkUsage struct {
	Bytes  int64 `json:"bytes"`
	Images int   `json:"images"`
}

// ArtworkUsage returns what the artwork kept on disk holds.
func (s *System) ArtworkUsage() ArtworkUsage {
	b, n := s.a.artStore.Usage()
	return ArtworkUsage{Bytes: b, Images: n}
}

// ClearArtwork removes the artwork kept on disk.
func (s *System) ClearArtwork() error { return s.a.artStore.Clear() }

// ShowMiniPlayer shows the mini player, a small window over the others.
func (s *System) ShowMiniPlayer() { s.a.showMini() }

// ShowMainWindow shows the main window and closes the mini player.
func (s *System) ShowMainWindow() {
	s.a.showMain()
	s.a.mu.Lock()
	mini := s.a.mini
	s.a.mu.Unlock()
	if mini != nil {
		mini.Close()
	}
}

// Notify shows a desktop notification, for plugins.
func (s *System) Notify(title, body string) error {
	return mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
}

// Quit quits MixMusic.
func (s *System) Quit() { mygo.App.Quit() }
