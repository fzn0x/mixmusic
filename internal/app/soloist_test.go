package app

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/soloist"
)

// TestSoloistKeyKept keeps the listener's key of Soloist across starts, refuses
// what can't be one, and forgets it with Soloist's own copy (#1628).
func TestSoloistKeyKept(t *testing.T) {
	a := fileApp(t, "")
	if !a.SoloistStatus().Supported {
		t.Skip("Spotify has no build for this computer")
	}
	if st := a.SoloistStatus(); st.Key || st.Err != nil {
		t.Fatalf("at first %+v", st)
	}
	for key, want := range map[string]error{" \n": soloist.ErrNoKey, "two words": soloist.ErrBadKey, "key\x00": soloist.ErrBadKey} {
		if err := a.SetSoloistKey(key); !errors.Is(err, want) || a.SoloistStatus().Key {
			t.Errorf("the key %q: %v, want %v; kept %v", key, err, want, a.SoloistStatus().Key)
		}
	}
	if err := a.SetSoloistKey(" soloist-0123456789 \n"); err != nil {
		t.Fatal(err)
	}
	if st := a.SoloistStatus(); !st.Key || st.KeyHint != "6789" {
		t.Errorf("kept %+v", st)
	}
	// The next start reads it from the store.
	st := a.soloistState()
	st.mu.Lock()
	st.key, st.keyRead = "", false
	st.mu.Unlock()
	if key, err := st.loadKey(false); err != nil || key != "soloist-0123456789" {
		t.Errorf("read again: %q, %v", key, err)
	}

	// Soloist keeps the key and its sign-in in its own folder.
	own := filepath.Join(st.manager.Dir, "data", "credentials")
	if err := os.MkdirAll(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("soloist-0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearSoloistKey(); err != nil {
		t.Fatal(err)
	}
	if st := a.SoloistStatus(); st.Key || st.KeyHint != "" {
		t.Errorf("forgotten, %+v", st)
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Errorf("Soloist's own copy stays: %v", err)
	}
	if _, err := st.keys.Load(); err == nil {
		t.Error("the store keeps the key")
	}
}

// refusingSecrets is a credential store that refuses, as a locked one does.
type refusingSecrets struct{ asked int }

var errLocked = errors.New("the store is locked")

func (r *refusingSecrets) Set(string, []byte) error { return errLocked }
func (r *refusingSecrets) Delete(string) error      { return errLocked }
func (r *refusingSecrets) Get(string) ([]byte, error) {
	r.asked++
	return nil, errLocked
}

// TestSoloistKeyHeld keeps the key while Soloist's own copy can't be deleted, for
// the listener to try again.
func TestSoloistKeyHeld(t *testing.T) {
	a := fileApp(t, "")
	if !a.SoloistStatus().Supported {
		t.Skip("Spotify has no build for this computer")
	}
	if err := a.SetSoloistKey("soloist-0123456789"); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.soloistState().manager.Dir, "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(dir, "api_key")
	if err := os.WriteFile(own, []byte("soloist-0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	var letGo func()
	if runtime.GOOS == "windows" {
		f, err := os.Open(own)
		if err != nil {
			t.Fatal(err)
		}
		letGo = func() { f.Close() }
	} else {
		if os.Geteuid() == 0 {
			t.Skip("nothing is refused to root")
		}
		_ = os.Chmod(dir, 0o500)
		letGo = func() { _ = os.Chmod(dir, 0o700) }
	}
	defer letGo()
	if err := a.ClearSoloistKey(); err == nil || !a.SoloistStatus().Key {
		t.Errorf("held: %v, kept %v", err, a.SoloistStatus().Key)
	}
	letGo()
	if err := a.ClearSoloistKey(); err != nil || a.SoloistStatus().Key {
		t.Errorf("let go: %v, kept %v", err, a.SoloistStatus().Key)
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Errorf("Soloist's own copy stays: %v", err)
	}
}

// askingSecrets is a credential store that asks the listener before it gives a
// secret, as macOS's may.
type askingSecrets struct {
	keeper
	asks, answer chan bool
}

func (k *askingSecrets) Get(key string) ([]byte, error) {
	k.asks <- true
	<-k.answer
	return k.keeper.Get(key)
}

// TestSoloistKeyAsked has the settings told at once, and a track give up, while
// the credential store asks the listener, and forgets no key they give then.
func TestSoloistKeyAsked(t *testing.T) {
	a := fileApp(t, "")
	if !a.SoloistStatus().Supported {
		t.Skip("Spotify has no build for this computer")
	}
	st := a.soloistState()
	asking := &askingSecrets{keeper: st.keys.keep, asks: make(chan bool, 1), answer: make(chan bool)}
	st.keys.keep = asking
	st.keyRead = false
	ctx, cancel := context.WithCancel(t.Context())
	used := make(chan error, 1)
	go func() {
		_, err := st.manager.Use(ctx)
		used <- err
	}()
	<-asking.asks
	told := make(chan SoloistStatus, 1)
	go func() { told <- a.SoloistStatus() }()
	select {
	case got := <-told:
		if got.Key || got.KeyErr != nil {
			t.Errorf("while it asks: %+v", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the settings wait for the listener")
	}
	cancel()
	select {
	case err := <-used:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("a track that gave up: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a track waits for the listener though it gave up")
	}
	st.keep("another-key-0123", nil)
	st.mu.Lock()
	read := st.reading
	st.mu.Unlock()
	asking.answer <- true
	<-read
	if key, err := st.loadKey(false); err != nil || key != "another-key-0123" {
		t.Errorf("after the answer: %q, %v", key, err)
	}
}

// TestSoloistKeyLocked keeps the key while the credential store refuses to
// forget it, and asks a locked one again for a track, but not for the settings,
// each time they are made.
func TestSoloistKeyLocked(t *testing.T) {
	a := fileApp(t, "")
	if !a.SoloistStatus().Supported {
		t.Skip("Spotify has no build for this computer")
	}
	if err := a.SetSoloistKey("soloist-0123456789"); err != nil {
		t.Fatal(err)
	}
	st, locked := a.soloistState(), &refusingSecrets{}
	open := st.keys.keep
	st.keys.keep = locked
	if err := a.ClearSoloistKey(); !errors.Is(err, errLocked) || !a.SoloistStatus().Key {
		t.Errorf("forgetting it: %v, kept %v", err, a.SoloistStatus().Key)
	}
	// As MixMusic starts with the store locked.
	st.keyRead = false
	for range 3 {
		if got := a.SoloistStatus(); got.Key || !errors.Is(got.KeyErr, errLocked) {
			t.Errorf("the locked key is told: %+v", got)
		}
	}
	if _, err := st.manager.Key(); !errors.Is(err, errLocked) || locked.asked != 2 {
		t.Errorf("a track gets %v, and the store was asked %d times", err, locked.asked)
	}
	st.keys.keep = open
	if key, err := st.manager.Key(); err != nil || key != "soloist-0123456789" || !a.SoloistStatus().Key {
		t.Errorf("once it is open: %q, %v", key, err)
	}
}

// TestSoloistShortKeyHint tells no end of a key so short that it is most of it.
func TestSoloistShortKeyHint(t *testing.T) {
	a := fileApp(t, "")
	if !a.SoloistStatus().Supported {
		t.Skip("Spotify has no build for this computer")
	}
	if err := a.SetSoloistKey("abcd1234"); err != nil {
		t.Fatal(err)
	}
	if st := a.SoloistStatus(); !st.Key || st.KeyHint != "…" {
		t.Errorf("%+v", st)
	}
}

// TestBackupLeavesSoloist leaves Soloist, its key and its sign-in out of a
// backup (#1628).
func TestBackupLeavesSoloist(t *testing.T) {
	a := fileApp(t, `{"backupEvery": "daily"}`)
	a.opts.BackupsDir = filepath.Join(t.TempDir(), "MixMusic backups")
	const secret = "soloist-0123456789"
	for _, name := range []string{"soloist/data/credentials", "soloist/2.1.1.14/soloist", "soloist-key.json", "soloist-key.dpapi"} {
		path := filepath.Join(a.opts.DataDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.autoBackup(time.Now(), backupDue); err != nil {
		t.Fatal(err)
	}
	made := backupsIn(t, a.opts.BackupsDir)
	if len(made) != 1 {
		t.Fatalf("made %q", made)
	}
	z, err := zip.OpenReader(filepath.Join(a.opts.BackupsDir, filepath.Base(made[0])))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) == 0 {
		t.Error("the backup is empty")
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil || strings.Contains(strings.ToLower(f.Name), "soloist") || strings.Contains(string(data), secret) {
			t.Errorf("the backup holds %s: %v", f.Name, err)
		}
	}
}
