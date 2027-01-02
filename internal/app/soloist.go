package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
)

// Spotify Soloist (#1628), Spotify's own player without a window: MixMusic
// gets it from Spotify once the listener asks for it, keeps it current, and
// runs it with the listener's own key. Its folder is soloist/ in the data
// folder and in the cache's; the key is in the system's credential store, and
// neither is in a backup or a bug report.

// soloistSecret is the listener's Soloist API key in the credential store.
const soloistSecret = "spotify soloist key"

// soloistState is Soloist's, made as it's first used.
type soloistState struct {
	once    sync.Once
	manager *soloist.Manager
	keys    *secretStore

	mu sync.Mutex
	// key is the key kept, once read, and keyErr why there is none. reading
	// closes as the read under way ends, if there is one, and keeps counts
	// the keys the listener gave or removed.
	keyRead bool
	key     string
	keyErr  error
	reading chan struct{}
	keeps   int
	// server is the sound server that answered, on Linux (soundServer).
	server atomic.Pointer[string]
}

// soloistState returns Soloist's state, made on first use.
func (a *App) soloistState() *soloistState {
	st := &a.soloist
	st.once.Do(func() {
		st.keyErr = soloist.ErrNoKey
		st.keys = newSecretStore(a.opts.DataDir, soloistSecret, "soloist-key.json", "soloist-key.dpapi")
		if testing.Testing() {
			// Tests keep keys apart from the user's credential store.
			st.keys.keep, st.keys.seal = &memorySecrets{}, nil
		}
		st.manager = &soloist.Manager{
			Dir:   filepath.Join(a.opts.DataDir, "soloist"),
			Cache: filepath.Join(a.opts.CacheDir, "soloist"),
			Name:  "MixMusic",
			Key:   func() (string, error) { return st.loadKey(true) },
			HTTP:  &http.Client{},
			Phone: onPhone,
			Audio: func() soloist.Audio {
				return soloistAudioOf(a.settings.Get(), runtime.GOOS, st.soundServer, soloistDevicePresent, soloistTakesRate)
			},
		}
	})
	return st
}

// loadKey returns the key kept, or soloist.ErrNoKey. It reads it once, and with
// again set anew after the store refused: a locked one may ask the listener to
// open it, which it does for a track, but not each time the settings are made.
// They don't wait for it either, as they are made on the main thread.
func (st *soloistState) loadKey(again bool) (string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if r := st.reading; r != nil {
		if again {
			st.mu.Unlock()
			<-r
			st.mu.Lock()
		}
		return st.key, st.keyErr
	}
	refused := st.keyRead && st.keyErr != nil && !errors.Is(st.keyErr, soloist.ErrNoKey)
	if st.keyRead && !(again && refused) {
		return st.key, st.keyErr
	}
	r, keeps := make(chan struct{}), st.keeps
	st.reading = r
	st.mu.Unlock()
	data, err := st.keys.Load()
	st.mu.Lock()
	st.reading = nil
	close(r)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		err = soloist.ErrNoKey
	}
	if st.keeps == keeps { // or it is older than the listener's last word
		st.key, st.keyErr, st.keyRead = string(data), err, true
	}
	if refused && err == nil {
		go notify() // for the settings to tell of it
	}
	return st.key, st.keyErr
}

// SoloistStatus is what the settings tell of Soloist.
type SoloistStatus struct {
	soloist.Status
	// Key tells that a key is kept, and KeyHint its last characters, which
	// tell it from another, or "…" for a short one.
	Key     bool
	KeyHint string
	// KeyErr is why MixMusic can't tell of the key.
	KeyErr error
	// Err is why MixMusic can't tell of the build here.
	Err error
}

// SoloistStatus returns what the settings tell of Soloist.
func (a *App) SoloistStatus() SoloistStatus {
	st := a.soloistState()
	out := SoloistStatus{}
	if out.Status, out.Err = st.manager.Status(); !out.Supported {
		return out
	}
	key, err := st.loadKey(false)
	if err != nil {
		if !errors.Is(err, soloist.ErrNoKey) {
			out.KeyErr = err
		}
		return out
	}
	out.Key, out.KeyHint = true, "…"
	if n := len(key); n > 8 {
		out.KeyHint = key[n-4:]
	}
	return out
}

// InstallSoloist downloads Spotify's build for this computer, which the
// listener asked for, and tells how far it came.
func (a *App) InstallSoloist(ctx context.Context, progress func(done, total int64)) error {
	return a.soloistState().manager.Install(ctx, progress)
}

// RemoveSoloist removes Soloist from this computer. The key stays, for the
// next time: ClearSoloistKey forgets it.
func (a *App) RemoveSoloist() error { return a.soloistState().manager.Remove() }

// SetSoloistKey keeps the listener's key, in place of another: soloist.ErrNoKey
// for none, and soloist.ErrBadKey for what can't be one.
func (a *App) SetSoloistKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return soloist.ErrNoKey
	}
	if err := soloist.CheckKey(key); err != nil {
		return err
	}
	st := a.soloistState()
	if err := st.keys.Save([]byte(key)); err != nil {
		return err
	}
	st.keep(key, nil)
	st.manager.NewKey()
	return nil
}

// ClearSoloistKey forgets Soloist's own copy of the key with its sign-in, and
// then the key, which stays if either is refused, for the listener to try again.
func (a *App) ClearSoloistKey() error {
	st := a.soloistState()
	if err := st.manager.Forget(); err != nil {
		return err
	}
	if err := st.keys.Clear(); err != nil {
		return err
	}
	st.keep("", soloist.ErrNoKey)
	return st.manager.Forget() // a track may have started since the first
}

// keep keeps key as the key read, or that there is none for err.
func (st *soloistState) keep(key string, err error) {
	st.mu.Lock()
	st.key, st.keyErr, st.keyRead = key, err, true
	st.keeps++
	st.mu.Unlock()
}

// How often MixMusic asks whether to look for a newer Soloist: a while after
// it started, and then again. Update looks only as often as it takes.
const (
	soloistFirst = 2 * time.Minute
	soloistAgain = 6 * time.Hour
)

// keepSoloistCurrent keeps the Soloist the listener installed current: each
// build stops working 90 days after Spotify made it. Phones have none.
func (a *App) keepSoloistCurrent() {
	if onPhone {
		return
	}
	for wait := soloistFirst; ; wait = soloistAgain {
		time.Sleep(wait)
		a.updateSoloist()
	}
}

// updateSoloist gets a newer Soloist if it's time to, and Spotify has one.
func (a *App) updateSoloist() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	updated, err := a.soloistState().manager.Update(ctx)
	switch {
	case err != nil:
		log.Printf("mixmusic: updating Spotify Soloist: %v", err)
	case updated:
		log.Printf("mixmusic: updated Spotify Soloist")
		notify()
	}
}

// stopSoloist ends Soloist as MixMusic quits, if any was started: paused
// first, as Spotify resumes on a Soloist that starts what the account last
// played there, and let go of, for no track to start it again.
func (a *App) stopSoloist() {
	<-a.soloistPlay.Stop()
	a.soloistState().manager.Stop()
}

// soloistAudioOf is how Soloist sounds under the settings s on goos, as
// MixMusic's own player does (#1635): on the output device chosen, to
// itself with Exclusive mode where the device takes Spotify's rate so
// (takes), and with Even loudness at Spotify's level nearest its own, set
// aside while it plays to itself, as for MixMusic's player. Soloist takes
// a device by its name only where the system lists it now (present), and
// on Linux only while PipeWire serves the sound (server), by its node's
// name, shared: MixMusic's own player shares the sound server's devices
// too. Elsewhere, and for an ASIO driver or an ALSA device, it plays on
// the system's default device, shared.
func soloistAudioOf(s settings.Settings, goos string, server func() string, present, takes func(id string) bool) soloist.Audio {
	var a soloist.Audio
	d := s.OutputDevice
	switch {
	case d.ID == "" || d.IsASIO():
	case goos == "linux":
		if !strings.HasPrefix(d.ID, "alsa:") && server() == "PipeWire" && present(d.ID) {
			a.Device = d.ID
		}
	case present(d.ID):
		a.Device = d.ID
		a.Exclusive = settings.ExclusiveModes && s.ExclusiveMode && takes(d.ID)
	}
	if s.Loudness && !a.Exclusive {
		a.Loudness = soloistLevel(s.LoudnessLevel)
	}
	return a
}

// soloistRate is the sample rate of Spotify's tracks, 44.1 kHz, which
// Soloist asks a device it has to itself for as it is: on one that doesn't
// take it so, as many USB headsets take 48 kHz alone, it plays nothing
// ("Could not negotiate a format", seen live on Windows), where MixMusic's
// own player would play at another rate.
const soloistRate = 44100

// soloistTakesRate tells whether the output device id takes soloistRate to
// itself. Tests tell it themselves.
var soloistTakesRate = func(id string) bool { return output.TakesExclusive(id, soloistRate) }

// soloistDevicePresent tells whether the system lists the output device id
// now: one that doesn't, unplugged, would have Soloist play nowhere. Where
// it can't tell, it is. Tests tell it themselves.
var soloistDevicePresent = func(id string) bool {
	found, err := output.DevicesFor(false)
	if err != nil {
		return true
	}
	return slices.ContainsFunc(found, func(d output.Device) bool { return d.ID == id })
}

// serverName is output.ServerName. Tests tell it themselves.
var serverName = output.ServerName

// soundServer is output.ServerName, kept once a server answered: a
// question that ran out of time tells of no other server.
func (st *soloistState) soundServer() string {
	if name := st.server.Load(); name != nil {
		return *name
	}
	name := serverName()
	if name != "" {
		st.server.Store(&name)
	}
	return name
}

// soloistLevel is Soloist's level of loudness nearest Even loudness's
// level, in LKFS: Quiet is -19 LUFS, Normal -14 and Loud -11.
func soloistLevel(lkfs int) string {
	switch {
	case lkfs <= -17:
		return soloist.LoudnessQuiet
	case lkfs >= -12:
		return soloist.LoudnessLoud
	}
	return soloist.LoudnessNormal
}
