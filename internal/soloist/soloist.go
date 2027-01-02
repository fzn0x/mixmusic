// Package soloist gets Spotify Soloist onto the computer, keeps it current
// and runs it (#1628). Soloist is Spotify's own player without a window:
// other programs of the computer tell it what to play. Spotify lets nobody
// pass it on, so MixMusic holds no copy of it: it downloads Spotify's build
// from Spotify's address once the listener asks for it.
package soloist

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
)

// PageURL is Spotify's page about Soloist, which leads to its downloads, its
// terms and the listener's key; TermsURL and KeyURL are the last two.
const (
	PageURL  = "https://developer.spotify.com/personal/documentation/soloist"
	TermsURL = "https://developer.spotify.com/personal/documentation/terms"
	KeyURL   = "https://developer.spotify.com/dashboard/soloist"
)

// goos and goarch are the system Soloist runs on. They are variables for
// tests.
var goos, goarch = runtime.GOOS, runtime.GOARCH

// now tells the time. It is a variable for tests.
var now = time.Now

var (
	// ErrNoBuild tells that Spotify has no build for this system.
	ErrNoBuild = errors.New("Spotify has no Soloist for this system")
	// ErrNotInstalled tells that the listener didn't install Soloist.
	ErrNotInstalled = errors.New("Spotify Soloist is not installed")
	// ErrNoKey tells that the listener gave no key.
	ErrNoKey = errors.New("Spotify Soloist has no key")
	// ErrBadKey tells that a key can't be one (CheckKey).
	ErrBadKey = errors.New("this is not a key of Spotify Soloist")
	// ErrExpired tells that the build is past its 90 days, and that there
	// is no newer one.
	ErrExpired = errors.New("this build of Spotify Soloist has expired")
	// ErrNotSpotifys tells that a download isn't signed by Spotify.
	ErrNotSpotifys = errors.New("the download is not signed by Spotify")
	// ErrStopped tells that MixMusic stopped Soloist as it started.
	ErrStopped = errors.New("Spotify Soloist was stopped")
)

// lifetime is how long a build runs, from the time it was built.
const lifetime = 90 * 24 * time.Hour

// Build is a build of Soloist on this computer. The zero Build is none.
type Build struct {
	// Version is Spotify's name for it, such as 2.1.1.14.
	Version string `json:"version"`
	// Built is when Spotify made it, by which builds are told apart.
	Built time.Time `json:"built"`
	// Tag is the ETag of its download, which tells a newer one.
	Tag string `json:"tag,omitempty"`
	// Played tells that a track played with it, and Failures how often it
	// ended by itself, or didn't start, before one did.
	Played   bool `json:"played,omitempty"`
	Failures int  `json:"failures,omitempty"`
}

// Expires returns when the build stops working.
func (b Build) Expires() time.Time { return b.Built.Add(lifetime) }

// here tells whether b is a build, and runs still.
func (b Build) here() bool    { return !b.Built.IsZero() }
func (b Build) expired() bool { return !now().Before(b.Expires()) }

// folder is the name of the build's folder.
func (b Build) folder() string { return strconv.FormatInt(b.Built.Unix(), 10) }

// state is what installed.json keeps.
type state struct {
	// Current is the build that runs, and Previous the one before it, which
	// takes over from one that fails.
	Current  Build `json:"current,omitzero"`
	Previous Build `json:"previous,omitzero"`
	// Dropped is the last build that failed too often, which Update doesn't
	// install again, and Passed the ETag of the last download it had no use
	// for: a build it has, or dropped, under another tag, or an older one.
	Dropped Build  `json:"dropped,omitzero"`
	Passed  string `json:"passed,omitempty"`
	// Checked is when MixMusic last looked for a newer build, and Failed tells
	// that it found one that isn't here yet.
	Checked time.Time `json:"checked,omitzero"`
	Failed  bool      `json:"failed,omitempty"`
	// SignedIn tells that a Spotify app signed Soloist in, as MixMusic last
	// saw it (SawSignIn): Soloist keeps that sign-in in its data.
	SignedIn bool `json:"signed_in,omitempty"`
}

// Manager installs Soloist and runs it.
type Manager struct {
	// Dir holds the builds, and the folder Soloist keeps its data in. Cache
	// is Soloist's cache.
	Dir, Cache string
	// Name is what Spotify's apps call this Soloist among their devices.
	Name string
	// Key returns the listener's key, or ErrNoKey.
	Key func() (string, error)
	// HTTP downloads the builds.
	HTTP *http.Client
	// Phone tells that this is a phone or a tablet: Spotify has no build
	// for them, whatever their processor.
	Phone bool
	// Audio returns how Soloist is to sound, read as it starts. Nil, it is
	// started as Soloist itself chooses.
	Audio func() Audio

	// starting is held as Soloist starts, and installing as a build is
	// installed or removed, whose folders change under it alone. They are
	// taken in this order, then mu, which is never held for long: the
	// settings read the status on the main thread.
	starting, installing lock
	// starts and installs are the calls that take them, for Stop, Forget and
	// Remove to end: a download may go on for long.
	starts, installs calls

	mu   sync.Mutex
	file *store.File[state]
	// proc is the Soloist that runs, or nil. uses counts who needs it, and
	// idle stops it a while after the last.
	proc *process
	uses int
	idle *time.Timer
}

// BuildHere tells whether Spotify has a build of Soloist for this computer, a
// phone or a tablet if phone.
func BuildHere(phone bool) bool {
	_, err := (&Manager{Phone: phone}).archive()
	return err == nil
}

// archive returns the name of Spotify's build for this system: ErrNoBuild on
// phones and tablets, Intel Macs and Windows on Arm.
func (m *Manager) archive() (string, error) {
	if !m.Phone {
		switch goos + "/" + goarch {
		case "windows/amd64":
			return "soloist_release_windows_x86_64.zip", nil
		case "darwin/arm64":
			return "soloist_release_osx_arm64.tar.gz", nil
		case "linux/amd64":
			return "soloist_release_x86_64.tar.gz", nil
		case "linux/arm64":
			return "soloist_release_arm64.tar.gz", nil
		}
	}
	return "", ErrNoBuild
}

// program is the name of Soloist's program.
func program() string {
	if goos == "windows" {
		return "soloist.exe"
	}
	return "soloist"
}

// builds is the folder of the builds, each in a folder of its own.
func (m *Manager) builds() string { return filepath.Join(m.Dir, "builds") }

// data is the folder Soloist keeps its data in: who it is among Spotify's
// devices, its own copy of the key and its sign-in.
func (m *Manager) data() string { return filepath.Join(m.Dir, "data") }

// path is the program of the build b.
func (m *Manager) path(b Build) string { return filepath.Join(m.builds(), b.folder(), program()) }

// kept returns what installed.json keeps, without a build whose program is
// gone. m.mu is held.
func (m *Manager) kept() (state, error) {
	if m.file == nil {
		f, err := store.Open(filepath.Join(m.Dir, "installed.json"), state{})
		if err != nil {
			return state{}, err
		}
		m.file = f
	}
	st := m.file.Get()
	if st.Previous.here() && !isFile(m.path(st.Previous)) {
		st.Previous = Build{}
	}
	if st.Current.here() && !isFile(m.path(st.Current)) {
		st.Current, st.Previous = st.Previous, Build{}
	}
	return st, nil
}

// change changes what installed.json keeps. m.mu is held.
func (m *Manager) change(fn func(st *state)) error {
	st, err := m.kept()
	if err != nil {
		return err
	}
	fn(&st)
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	return m.file.Update(func(kept *state) error {
		*kept = st
		return nil
	})
}

// Status is what the settings tell of Soloist.
type Status struct {
	// Supported tells that Spotify has a build for this computer.
	Supported bool
	// Installed tells that one is here: its version, when it stops working,
	// and whether it did.
	Installed bool
	Version   string
	Expires   time.Time
	Expired   bool
	// SignedIn tells that a Spotify app signed it in, as MixMusic last saw.
	SignedIn bool
}

// Status returns what the settings tell of Soloist.
func (m *Manager) Status() (Status, error) {
	if _, err := m.archive(); err != nil {
		return Status{}, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, err := m.kept()
	if err != nil || !st.Current.here() {
		return Status{Supported: true, SignedIn: st.SignedIn}, err
	}
	b := st.Current
	return Status{Supported: true, Installed: true, Version: b.Version, Expires: b.Expires(), Expired: b.expired(), SignedIn: st.SignedIn}, nil
}

// SawSignIn keeps whether a Spotify app signed Soloist in, as MixMusic saw
// it, for the settings to tell, and tells whether that changed.
func (m *Manager) SawSignIn(in bool) (changed bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, err := m.kept()
	if err != nil || st.SignedIn == in {
		return false, err
	}
	return true, m.change(func(st *state) { st.SignedIn = in })
}

// Remove stops Soloist, and a download of it, and removes its data, with its
// sign-in and its copy of the key, its cache and its builds. They go last, and
// only after the rest: until then it is installed, and can be removed again.
func (m *Manager) Remove() error {
	m.starting.takeFrom(&m.starts)
	defer m.starting.give()
	m.installing.takeFrom(&m.installs)
	defer m.installing.give()
	m.stop()()
	for _, dir := range []string{m.data(), m.Cache, m.builds()} {
		if err := patiently(func() error { return os.RemoveAll(dir) }); err != nil {
			return err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.change(func(st *state) { *st = state{} })
}

// patience is how long patiently goes on, a variable for tests.
var patience = 2 * time.Second

// patiently does fn again for a while as long as a file is busy.
func patiently(fn func() error) error {
	for since := time.Now(); ; {
		err := fn()
		if err == nil || !busy(err) || time.Since(since) >= patience {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// CheckKey returns ErrBadKey for a key Soloist wouldn't take: it takes 1 to
// 4096 letters, digits and signs, without a space.
func CheckKey(key string) error {
	if len(key) == 0 || len(key) > 4096 {
		return ErrBadKey
	}
	for i := range len(key) {
		if key[i] <= ' ' || key[i] > '~' {
			return ErrBadKey
		}
	}
	return nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
