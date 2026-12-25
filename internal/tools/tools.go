// Package tools finds and installs the programs MixMusic runs: yt-dlp,
// which finds the audio streams YouTube's player API won't give MixMusic
// itself, and a JavaScript runtime, which yt-dlp needs to solve the
// challenges YouTube sends.
package tools

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/netdial"
	"github.com/fzn0x/mixmusic/internal/proc"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
)

// releaseURL is where the latest yt-dlp release's files are downloaded. It
// is a variable for tests.
var releaseURL = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"

// tagURL is where the files of a yt-dlp release are downloaded by its
// version, as .../releases/download/2026.08.19/. GitHub can fail the
// latest/download address alone, as it did on 2026-11-08 while each
// release's own address worked (#412, #431). It is a variable for tests.
var tagURL = "https://github.com/yt-dlp/yt-dlp/releases/download/"

// latestURL redirects to the page of the latest yt-dlp release, whose path
// ends in its version. It is a variable for tests.
var latestURL = "https://github.com/yt-dlp/yt-dlp/releases/latest"

// apiURL tells the latest yt-dlp release, as GitHub's API, when latestURL
// doesn't. It is a variable for tests.
var apiURL = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"

// ErrNoYTDLP is returned when yt-dlp is not installed.
var ErrNoYTDLP = errors.New("yt-dlp is not installed: install it from Settings › Playback")

// missingError is returned when the yt-dlp the user chose is not where they
// said. It tells where, and is ErrNoYTDLP to errors.Is.
type missingError struct{ path string }

func (e missingError) Error() string        { return "yt-dlp not found at " + e.path }
func (e missingError) Is(target error) bool { return target == ErrNoYTDLP }

// ErrPhone is why a phone or a tablet runs no yt-dlp, nor a JavaScript
// runtime: iOS runs no other program, and Android none an app downloaded
// (#887). It is ErrNoYTDLP to errors.Is, so that what needs yt-dlp gives
// up as without it, and the windows tell it apart.
var ErrPhone error = phoneError{}

type phoneError struct{}

func (phoneError) Error() string        { return "yt-dlp doesn't run on phones and tablets" }
func (phoneError) Is(target error) bool { return target == ErrNoYTDLP }

// latestTTL is how long the latest yt-dlp release found is trusted before
// GitHub is asked again, and retryTTL how long a failure to find it is.
const (
	latestTTL = 6 * time.Hour
	retryTTL  = 10 * time.Minute
)

// Manager finds the tools, and installs yt-dlp into Dir.
type Manager struct {
	// Dir holds the tools MixMusic installs.
	Dir string
	// HTTP downloads them.
	HTTP *http.Client
	// Bundled is the yt-dlp that comes with MixMusic, as Flathub's build
	// has it, which MixMusic's package keeps up to date: while it's
	// there, MixMusic runs it unless the user chose another, and downloads
	// none.
	Bundled string
	// Phone is set on phones and tablets, which run no yt-dlp nor a
	// JavaScript runtime: YTDLP returns ErrPhone, JSRuntime finds none,
	// and nothing installs. It is set before the manager is used.
	Phone bool

	mu         sync.Mutex
	ytdlpPath  string    // a path the user chose, overriding the search
	jsRuntime  string    // a runtime the user chose: "deno", "node", "bun" or "quickjs"
	ffmpegPath string    // an ffmpeg the user chose, overriding the search
	latest     string    // the latest yt-dlp release, as last found
	checked    time.Time // when GitHub was last asked for it
	versions   map[versionKey]knownVersion
}

// versionKey is a program's path and the flag that has it print its
// version.
type versionKey struct{ path, flag string }

// knownVersion is the version a program printed, while its file is the
// size it had then and changed when it did.
type knownVersion struct {
	size    int64
	changed time.Time
	version string
}

// New returns a manager that installs tools into dir.
func New(dir string) *Manager {
	return &Manager{Dir: dir, HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// Configure sets the paths the user chose; empty values search for the
// tools.
func (m *Manager) Configure(ytdlpPath, jsRuntime string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ytdlpPath, m.jsRuntime = ytdlpPath, jsRuntime
}

// exe adds the executable suffix of the platform to name.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// managedPath is where InstallYTDLP puts yt-dlp: on macOS, in the folder
// it unpacks it in (unpackedPath).
func (m *Manager) managedPath() string {
	if goos == "darwin" {
		return m.unpackedPath()
	}
	return filepath.Join(m.Dir, exe("yt-dlp"))
}

// bundled returns the path of the yt-dlp that comes with MixMusic while
// it's there, else "".
func (m *Manager) bundled() string {
	if m.Bundled != "" && isFile(m.Bundled) {
		return m.Bundled
	}
	return ""
}

// toolDirs are the folders where installers put programs that an app
// opened from the desktop does not find on its PATH: opened from the
// Finder, the Dock or a desktop menu, it gets a short PATH, without
// Homebrew's folders or the ones Deno and Bun install into. It is a
// variable for tests.
var toolDirs = func() []string {
	home, _ := os.UserHomeDir()
	var dirs []string
	inHome := func(parts ...string) {
		if home != "" {
			dirs = append(dirs, filepath.Join(append([]string{home}, parts...)...))
		}
	}
	inHome(".deno", "bin")
	inHome(".bun", "bin")
	if runtime.GOOS == "windows" {
		inHome("scoop", "shims")
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			dirs = append(dirs, filepath.Join(d, "Microsoft", "WinGet", "Links"))
		}
		if d := os.Getenv("ProgramFiles"); d != "" {
			dirs = append(dirs, filepath.Join(d, "nodejs"))
		}
		return dirs
	}
	inHome(".local", "bin")
	inHome("bin")
	inHome(".volta", "bin")
	return append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin", "/home/linuxbrew/.linuxbrew/bin", "/snap/bin")
}

// lookPath finds a program on the PATH, else in the folders installers
// put programs in.
func lookPath(name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	for _, dir := range toolDirs() {
		if p := filepath.Join(dir, exe(name)); isFile(p) {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}

// YTDLP returns the path of yt-dlp: the one the user chose, else the one
// that comes with MixMusic, else the one MixMusic installed, else one
// installed on the system.
func (m *Manager) YTDLP() (string, error) {
	if m.Phone {
		return "", ErrPhone
	}
	m.mu.Lock()
	chosen := m.ytdlpPath
	m.mu.Unlock()
	if chosen != "" {
		if isFile(chosen) {
			return chosen, nil
		}
		return "", missingError{chosen}
	}
	if p := m.bundled(); p != "" {
		return p, nil
	}
	if p := m.managedPath(); isFile(p) {
		return p, nil
	}
	if p, err := lookPath("yt-dlp"); err == nil {
		return p, nil
	}
	return "", ErrNoYTDLP
}

// jsRuntimes are the runtimes yt-dlp can use, in the order it prefers them,
// with the names of their executables.
var jsRuntimes = []struct{ name, command string }{
	{"deno", "deno"},
	{"node", "node"},
	{"bun", "bun"},
	{"quickjs", "qjs"},
}

// JSRuntime returns the JavaScript runtime yt-dlp should use, and its path.
func (m *Manager) JSRuntime() (name, path string, ok bool) {
	if m.Phone {
		return "", "", false
	}
	m.mu.Lock()
	chosen := m.jsRuntime
	m.mu.Unlock()
	for _, rt := range jsRuntimes {
		if chosen != "" && rt.name != chosen {
			continue
		}
		if p := filepath.Join(m.Dir, exe(rt.command)); isFile(p) {
			return rt.name, p, true
		}
		if p, err := lookPath(rt.command); err == nil {
			return rt.name, p, true
		}
	}
	return "", "", false
}

// YTDLPArgs returns the arguments every yt-dlp run gets: the JavaScript
// runtime to use, where to cache what it learns about YouTube's player,
// the proxy MixMusic uses when yt-dlp wouldn't find it, and the version of
// IP the settings keep to.
func (m *Manager) YTDLPArgs(cacheDir string) []string {
	args := []string{"--no-warnings", "--no-progress"}
	if cacheDir != "" {
		args = append(args, "--cache-dir", cacheDir)
	}
	if name, path, ok := m.JSRuntime(); ok {
		args = append(args, "--js-runtimes", name+":"+path)
	}
	args = append(args, sysproxy.YTDLPArgs(youtubeMusic)...)
	return append(args, netdial.YTDLPArgs()...)
}

// YTDLPEnv returns the environment every yt-dlp run gets, nil for
// MixMusic's own: the proxy of MixMusic's settings goes there when it has
// a sign-in, off yt-dlp's command line (sysproxy.YTDLPEnv).
func (m *Manager) YTDLPEnv() []string { return sysproxy.YTDLPEnv(youtubeMusic, os.Environ()) }

// youtubeMusic is the address yt-dlp's runs reach first, whose proxy they
// take.
const youtubeMusic = "https://music.youtube.com/"

// Tool describes an installed tool.
type Tool struct {
	Found   bool   `json:"found"`
	Name    string `json:"name,omitempty"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	// Managed is set for tools MixMusic installed, which it can update.
	Managed bool `json:"managed,omitempty"`
	// Bundled is set for the yt-dlp that comes with MixMusic, which
	// MixMusic's package updates.
	Bundled bool `json:"bundled,omitempty"`
	// Latest is the version of the latest yt-dlp release, set when the
	// yt-dlp found is older.
	Latest string `json:"latest,omitempty"`
	// UpdateCommand updates an old yt-dlp the user installed, when where it
	// is tells how they installed it: "winget upgrade yt-dlp" and the like.
	UpdateCommand string `json:"updateCommand,omitempty"`
}

// Status describes the tools MixMusic runs.
type Status struct {
	YTDLP     Tool `json:"ytdlp"`
	JSRuntime Tool `json:"jsRuntime"`
	// FFmpeg makes videos of lyrics (#1378).
	FFmpeg Tool `json:"ffmpeg"`
}

// Status finds the tools and asks them their versions, and GitHub the
// latest yt-dlp release.
func (m *Manager) Status(ctx context.Context) Status {
	var s Status
	if p, err := m.YTDLP(); err == nil {
		s.YTDLP = m.ytdlpTool(ctx, p, m.version(ctx, p, "--version"))
	}
	if name, p, ok := m.JSRuntime(); ok {
		flag := "--version"
		if name == "quickjs" {
			flag = "-h"
		}
		s.JSRuntime = Tool{Found: true, Name: name, Path: p, Version: m.version(ctx, p, flag)}
	}
	if p, err := m.FFmpeg(); err == nil {
		s.FFmpeg = m.ffmpegTool(ctx, p)
	}
	return s
}

// version returns the first line the program at path prints for flag, as
// version does, asking it once while its file stays the same: Settings asks
// for the tools again at each change of them, and yt-dlp for macOS takes 8
// s to start (#246).
func (m *Manager) version(ctx context.Context, path, flag string) string {
	info, err := os.Stat(path)
	if err != nil {
		return version(ctx, path, flag)
	}
	key := versionKey{path, flag}
	m.mu.Lock()
	known, ok := m.versions[key]
	m.mu.Unlock()
	if ok && known.size == info.Size() && known.changed.Equal(info.ModTime()) {
		return known.version
	}
	v := version(ctx, path, flag)
	if v == "" {
		// It failed, or ran out of time: ask again next time.
		return v
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.versions == nil {
		m.versions = map[versionKey]knownVersion{}
	}
	m.versions[key] = knownVersion{info.Size(), info.ModTime(), v}
	return v
}

// ytdlpTool describes the yt-dlp at path, whose version is v. That of
// MixMusic's package is as new as the package: GitHub isn't asked.
func (m *Manager) ytdlpTool(ctx context.Context, path, v string) Tool {
	t := Tool{Found: true, Name: "yt-dlp", Path: path, Version: v, Managed: path == m.managedPath()}
	if path == m.Bundled {
		t.Bundled = true
		return t
	}
	if latest := m.knownLatest(ctx); older(v, latest) {
		t.Latest = latest
		if !t.Managed {
			t.UpdateCommand = updateCommand(path)
		}
	}
	return t
}

// Outdated reports whether the yt-dlp MixMusic runs is older than the
// latest release, as Settings › Playback tells it: false when it is
// MixMusic's package's, or when either version isn't known within ctx.
// Each is asked once and kept, yt-dlp's version while its file stays the
// same (version) and the latest for latestTTL (knownLatest): a refusal of
// YouTube's audio asks this to say whether updating it may help (#1520).
func (m *Manager) Outdated(ctx context.Context) bool {
	p, err := m.YTDLP()
	if err != nil || p == m.Bundled {
		return false
	}
	v := m.version(ctx, p, "--version")
	if v == "" {
		return false
	}
	return older(v, m.knownLatest(ctx))
}

// knownLatest returns the version of the latest yt-dlp release, asking
// GitHub at most every latestTTL, or "" while it is not known, as offline.
func (m *Manager) knownLatest(ctx context.Context) string {
	m.mu.Lock()
	latest, checked := m.latest, m.checked
	m.mu.Unlock()
	ttl := latestTTL
	if latest == "" {
		ttl = retryTTL
	}
	if !checked.IsZero() && time.Since(checked) < ttl {
		return latest
	}
	asked := ctx
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := m.LatestYTDLP(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	// A caller that gave up early didn't let GitHub answer: the next asks
	// again (#1520).
	if err != nil && asked.Err() != nil {
		return m.latest
	}
	m.checked = time.Now()
	if err == nil {
		m.latest = v
	}
	return m.latest
}

// older reports whether the yt-dlp version v, such as 2025.01.15 or the
// nightly 2026.08.20.232811, is older than latest. A version that is not
// numbers between dots is not.
func older(v, latest string) bool {
	a, okA := versionNumbers(v)
	b, okB := versionNumbers(latest)
	return okA && okB && slices.Compare(a, b) < 0
}

// versionNumbers returns the numbers of a version such as 2026.08.19.
func versionNumbers(v string) ([]int, bool) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) < 2 {
		return nil, false
	}
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		nums[i] = n
	}
	return nums, true
}

// updateCommands tell how a yt-dlp was installed by the folders of its
// path, all of which it has, with the command that updates it: the first
// that matches applies.
var updateCommands = []struct {
	dirs    []string
	command string
}{
	{[]string{"/winget/"}, "winget upgrade yt-dlp"},
	{[]string{"/scoop/"}, "scoop update yt-dlp"},
	{[]string{"/chocolatey/"}, "choco upgrade yt-dlp"},
	{[]string{"/pipx/"}, "pipx upgrade yt-dlp"},
	{[]string{"/python", "/scripts/"}, "python -m pip install -U yt-dlp"},
	{[]string{"/homebrew/"}, "brew upgrade yt-dlp"},
	{[]string{"/linuxbrew/"}, "brew upgrade yt-dlp"},
	{[]string{"/cellar/"}, "brew upgrade yt-dlp"},
	{[]string{"/snap/"}, "sudo snap refresh yt-dlp"},
}

// updateCommand returns the command that updates the yt-dlp at path, when
// its path, or the path its link leads to, tells how it was installed;
// else "".
func updateCommand(path string) string {
	paths := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil && real != path {
		paths = append(paths, real)
	}
	for _, p := range paths {
		p = strings.ReplaceAll(strings.ToLower(p), `\`, "/")
		for _, c := range updateCommands {
			if !slices.ContainsFunc(c.dirs, func(d string) bool { return !strings.Contains(p, d) }) {
				return c.command
			}
		}
	}
	return ""
}

// version returns the first line a program prints for flag. It is a
// variable for tests.
var version = func(ctx context.Context, path, flag string) string {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := proc.Command(ctx, path, flag).Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.TrimSpace(line)
}

// asset returns the name of the yt-dlp executable of a platform in its
// releases: on macOS, the zip archive of it unpacked (installUnpacked).
func asset(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "yt-dlp.exe", nil
	case "windows/arm64":
		return "yt-dlp_arm64.exe", nil
	case "windows/386":
		return "yt-dlp_x86.exe", nil
	case "linux/amd64":
		return "yt-dlp_linux", nil
	case "linux/arm64":
		return "yt-dlp_linux_aarch64", nil
	case "darwin/amd64", "darwin/arm64":
		return "yt-dlp_macos.zip", nil
	}
	return "", fmt.Errorf("yt-dlp has no build for %s/%s: install it with your package manager", goos, goarch)
}

// Progress reports how many bytes of a download arrived, of total (0 when
// unknown).
type Progress func(done, total int64)

// InstallYTDLP downloads the latest yt-dlp for this platform into Dir,
// checking it against the checksums the release publishes. It replaces a
// yt-dlp installed before, so it also updates it. With the yt-dlp that
// comes with MixMusic there, it downloads none: that one runs once the
// user's choice of another is cleared.
func (m *Manager) InstallYTDLP(ctx context.Context, progress Progress) error {
	if m.Phone {
		return ErrPhone
	}
	if m.bundled() != "" {
		return nil
	}
	name, err := asset(goos, goarch)
	if err != nil {
		return err
	}
	data, err := m.download(ctx, releaseURL, name, progress)
	if errors.As(err, new(fetchError)) && ctx.Err() == nil {
		// The release's own address, which GitHub can serve while the
		// latest one fails (tagURL).
		if v, verr := m.LatestYTDLP(ctx); verr == nil {
			log.Printf("mixmusic: downloading yt-dlp %s from its release's address: %v", v, err)
			data, err = m.download(ctx, tagURL+v+"/", name, progress)
		}
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(name, ".zip") {
		return m.installUnpacked(ctx, data)
	}
	tmp, err := os.CreateTemp(m.Dir, ".yt-dlp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), m.managedPath())
}

// download fetches the yt-dlp file name from base, the address of a
// release's files, and checks it against the checksums published beside
// it. A download that failed is a fetchError. A file that doesn't match
// its checksum isn't downloaded again.
func (m *Manager) download(ctx context.Context, base, name string, progress Progress) ([]byte, error) {
	sums, err := m.fetch(ctx, base+"SHA2-256SUMS", nil)
	if err != nil {
		return nil, fetchError{fmt.Errorf("downloading yt-dlp checksums: %w", err)}
	}
	want, err := checksum(sums, name)
	if err != nil {
		return nil, err
	}
	data, err := m.fetch(ctx, base+name, progress)
	if err != nil {
		return nil, fetchError{fmt.Errorf("downloading yt-dlp: %w", err)}
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return nil, errors.New("downloaded yt-dlp does not match its published checksum")
	}
	return data, nil
}

// fetchError is a download that failed, which another address of the
// same files may not.
type fetchError struct{ err error }

func (e fetchError) Error() string { return e.err.Error() }
func (e fetchError) Unwrap() error { return e.err }

// LatestYTDLP returns the version of the latest yt-dlp release, such as
// 2026.08.19: from where the release page redirects, or from GitHub's API
// when that fails.
func (m *Manager) LatestYTDLP(ctx context.Context) (string, error) {
	v, err := m.latestOfPage(ctx)
	if err == nil || ctx.Err() != nil {
		return v, err
	}
	if v, apiErr := m.latestOfAPI(ctx); apiErr == nil {
		return v, nil
	}
	return "", err
}

// latestOfAPI asks GitHub's API for the latest yt-dlp release.
func (m *Manager) latestOfAPI(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := m.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("finding the latest yt-dlp: HTTP %d", res.StatusCode)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release); err != nil {
		return "", fmt.Errorf("finding the latest yt-dlp: %w", err)
	}
	if !validVersion(release.Tag) {
		return "", fmt.Errorf("finding the latest yt-dlp: release %q", release.Tag)
	}
	return release.Tag, nil
}

// validVersion reports whether v can name a release in a path of its
// address, as 2026.08.19 does: letters, digits, dots, dashes, underscores
// and pluses, not dots alone.
func validVersion(v string) bool {
	if strings.Trim(v, ".") == "" {
		return false
	}
	for _, r := range v {
		if (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && !strings.ContainsRune(".-_+", r) {
			return false
		}
	}
	return true
}

// latestOfPage reads the latest yt-dlp release from where its page
// redirects.
func (m *Manager) latestOfPage(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, latestURL, nil)
	if err != nil {
		return "", err
	}
	client := *m.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	_, v, ok := strings.Cut(res.Header.Get("Location"), "/releases/tag/")
	if !ok || !validVersion(v) {
		return "", fmt.Errorf("finding the latest yt-dlp: HTTP %d without a release", res.StatusCode)
	}
	return v, nil
}

// UpdateYTDLP replaces the yt-dlp MixMusic installed with the latest
// release when that is newer, or when it is macOS's single file of before,
// and reports whether it did. It leaves alone a yt-dlp the user installed
// or chose, which they keep up to date, and one installed before the
// yt-dlp that comes with MixMusic, which runs in its place.
func (m *Manager) UpdateYTDLP(ctx context.Context) (bool, error) {
	if m.Phone {
		return false, nil
	}
	m.mu.Lock()
	chosen := m.ytdlpPath
	m.mu.Unlock()
	if chosen != "" || m.bundled() != "" || !isFile(m.managedPath()) {
		return false, nil
	}
	if m.singleOnMac() {
		// The single file installed before, which starts in 8 s: the
		// unpacked build replaces it, whatever its version (#245).
		if err := m.InstallYTDLP(ctx, nil); err != nil {
			return false, err
		}
		return true, nil
	}
	latest, err := m.LatestYTDLP(ctx)
	if err != nil {
		return false, err
	}
	// What Settings › Playback and Outdated tell knows it then too.
	m.mu.Lock()
	m.latest, m.checked = latest, time.Now()
	m.mu.Unlock()
	if m.version(ctx, m.managedPath(), "--version") == latest {
		return false, nil
	}
	if err := m.InstallYTDLP(ctx, nil); err != nil {
		return false, err
	}
	return true, nil
}

// checksum finds the SHA-256 of file in a SHA2-256SUMS listing.
func checksum(sums []byte, file string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum published for %s", file)
}

// fetch tries again for up to retryFor in all, waiting firstRetryWait
// after the first failure, then twice as long after each (#538).
const (
	retryFor       = 2 * time.Minute
	firstRetryWait = time.Second
)

// retryNow tells the time, and retryWait waits d or until ctx ends, for
// fetch's tries. They are variables for tests, which don't wait.
var (
	retryNow  = time.Now
	retryWait = func(ctx context.Context, d time.Duration) error {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
)

// fetch downloads url into memory, reporting progress. GitHub's release
// downloads fail for minutes at a time, with a 502, a 504 or a download
// broken off, though the same address may answer a second later: fetch
// tries again after a network error, a 5xx or a 429, for up to retryFor
// in all while ctx lasts. Each new try reports progress from zero, and
// the log says how many tries it took.
func (m *Manager) fetch(ctx context.Context, url string, progress Progress) ([]byte, error) {
	return m.fetchVia(ctx, m.HTTP, url, progress)
}

// fetchVia fetches url as fetch does, through client.
func (m *Manager) fetchVia(ctx context.Context, client *http.Client, url string, progress Progress) ([]byte, error) {
	data, _, err := Download(ctx, client, url, progress)
	return data, err
}

// Download downloads url into memory through client, reporting progress,
// and tries again as fetch tells. header is the answer's.
func Download(ctx context.Context, client *http.Client, url string, progress Progress) (data []byte, header http.Header, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, err
	}
	start, wait := retryNow(), firstRetryWait
	for tries := 1; ; tries++ {
		data, header, err := fetchOnce(client, req, progress)
		if err == nil {
			if tries > 1 {
				log.Printf("mixmusic: downloaded %s after %d tries", url, tries)
			}
			return data, header, nil
		}
		left := retryFor - retryNow().Sub(start)
		if !retryable(err) || ctx.Err() != nil || left <= 0 {
			if tries > 1 {
				log.Printf("mixmusic: gave up downloading %s after %d tries: %v", url, tries, err)
			}
			return nil, nil, err
		}
		if progress != nil {
			progress(0, 0)
		}
		if retryWait(ctx, min(wait, left)) != nil {
			log.Printf("mixmusic: gave up downloading %s after %d tries: %v", url, tries, err)
			return nil, nil, err
		}
		wait *= 2
	}
}

// statusError is an answer other than 200 OK.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("HTTP %d", int(e)) }

// retryable reports whether a try that failed with err may work later:
// after a network error, a 5xx or a 429, not after a 404 or another
// answer.
func retryable(err error) bool {
	var s statusError
	if errors.As(err, &s) {
		return s >= 500 || s == http.StatusTooManyRequests
	}
	return true
}

// fetchOnce downloads what req asks into memory, reporting progress from
// zero.
func fetchOnce(client *http.Client, req *http.Request, progress Progress) ([]byte, http.Header, error) {
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, statusError(res.StatusCode)
	}
	var buf bytes.Buffer
	r := io.Reader(io.LimitReader(res.Body, 256<<20))
	if progress != nil {
		r = &progressReader{r: r, total: res.ContentLength, fn: progress}
	}
	if _, err := io.Copy(&buf, r); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), res.Header, nil
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	last  time.Time
	fn    Progress
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if now := time.Now(); err != nil || now.Sub(p.last) > 100*time.Millisecond {
		p.last = now
		p.fn(p.done, max(p.total, 0))
	}
	return n, err
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
