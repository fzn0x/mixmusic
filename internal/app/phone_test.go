package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/store"
)

func TestPhoneOS(t *testing.T) {
	for goos, want := range map[string]bool{
		"ios":     true,
		"android": true,
		"darwin":  false,
		"linux":   false,
		"windows": false,
		"freebsd": false,
	} {
		if got := phoneOS(goos); got != want {
			t.Errorf("phoneOS(%q) = %v, want %v", goos, got, want)
		}
	}
}

func TestOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, want := range []bool{true, false} {
		onPhone = want
		if got := OnPhone(); got != want {
			t.Errorf("with onPhone %v, OnPhone() = %v", want, got)
		}
	}
}

// TestPhoneLeavesOutComputersParts starts none of what belongs to
// computers on a phone (#885): no global shortcuts, from the settings
// either, nor media keys as such, no tray, no mini player, no player
// around the notch, and no yt-dlp kept current.
func TestPhoneLeavesOutComputersParts(t *testing.T) {
	// Put back after the cleanups below, which stop the player, whose
	// reports read it.
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = true
	a, hk, _ := newShortcutApp(t)
	setGlobal(t, a, map[string]string{"player.toggle": "Mod+Alt+P"})
	a.applyMediaKeys(true)
	if a.applyGlobalShortcuts(true) {
		t.Error("the global shortcuts' problems changed on a phone")
	}
	if calls := hk.take(); len(calls) != 0 {
		t.Errorf("registered on a phone: %q", calls)
	}

	opened := 0
	a.opts.TrayIcon = []byte("png")
	a.opts.Mini = func(*App) *mygo.Window { opened++; return nil }
	a.opts.Notch = func(*App) *mygo.Window { opened++; return nil }
	var err error
	if a.queue, err = store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{}); err != nil {
		t.Fatal(err)
	}
	stream := &quietStream{}
	p := player.New(offlineServices{playerServices{a}}, stream, connectDevice{a}, player.Saved{})
	stream.p.Store(p)
	a.goPlayer.Store(p)
	// The player keeps the queue beside its goroutine, which Close doesn't
	// wait for: the app's Close does, by its flush, before the data folder
	// goes.
	t.Cleanup(func() {
		p.Close()
		a.Close()
	})
	a.setupTray()
	a.showMini()
	a.followNotch()
	if a.tray != nil || opened != 0 {
		t.Errorf("on a phone: a tray %v, %d windows opened", a.tray != nil, opened)
	}

	done := make(chan struct{})
	go func() {
		a.keepYTDLPCurrent()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("a phone keeps yt-dlp current")
	}
}

// TestRegistersScheme registers mixmusic:// links as MixMusic starts only
// where nothing else does: a copy for Windows or Linux that isn't packaged,
// as a portable one. macOS and phones know them from the app as it
// installs.
func TestRegistersScheme(t *testing.T) {
	for _, c := range []struct {
		goos           string
		packaged, want bool
	}{
		{"windows", false, true},
		{"linux", false, true},
		{"windows", true, false},
		{"linux", true, false},
		{"darwin", false, false},
		{"darwin", true, false},
		{"ios", true, false},
		{"android", true, false},
		{"ios", false, false},
		{"android", false, false},
	} {
		if got := registersScheme(c.goos, c.packaged); got != c.want {
			t.Errorf("registersScheme(%q, packaged %v) = %v, want %v", c.goos, c.packaged, got, c.want)
		}
	}
}

// TestEngineFailure has the engine pause with no error for an output the
// system interrupted, as a phone call does, and tell any other failure.
func TestEngineFailure(t *testing.T) {
	interrupted := fmt.Errorf("output: the phone's audio output stopped: %w", output.ErrInterrupted)
	if err := engineFailure(interrupted); !errors.Is(err, audio.ErrInterrupted) || !errors.Is(err, output.ErrInterrupted) {
		t.Errorf("engineFailure(%v) = %v, want it to wrap audio.ErrInterrupted", interrupted, err)
	}
	lost := errors.New("the device went away")
	if err := engineFailure(lost); err != lost {
		t.Errorf("engineFailure(%v) = %v, want it as it is", lost, err)
	}
}

// TestPhonePlaysOnInTheBackground keeps playing as a phone's app goes to
// the background, which MyGo tells as the computer's sleep (#888): only a
// computer's sleep pauses.
func TestPhonePlaysOnInTheBackground(t *testing.T) {
	for _, phone := range []bool{true, false} {
		t.Run(fmt.Sprintf("phone %v", phone), func(t *testing.T) {
			// Set before the player starts, and put back after the cleanup
			// below, which stops it: its reports read it.
			was := onPhone
			t.Cleanup(func() { onPhone = was })
			onPhone = phone
			a := newPlainApp(t, newFakeHotkeys())
			// No notification: it would wait for MyGo's loop, which doesn't
			// run here, and outlive the test.
			st := a.settings.Get()
			st.Notifications = false
			err := a.settings.Set(st)
			if err != nil {
				t.Fatal(err)
			}
			if a.queue, err = store.Open(filepath.Join(a.opts.DataDir, "queue.json"), player.Saved{}); err != nil {
				t.Fatal(err)
			}
			stream := &quietStream{}
			p := player.New(offlineServices{playerServices{a}}, stream, connectDevice{a}, player.Saved{})
			stream.p.Store(p)
			a.goPlayer.Store(p)
			// The app's Close waits for the queue's write, which the player's
			// doesn't, before the data folder goes.
			t.Cleanup(func() {
				p.Close()
				a.Close()
			})
			playing := func(want bool, within time.Duration) bool {
				for deadline := time.Now().Add(within); p.State().Playing != want; time.Sleep(time.Millisecond) {
					if time.Now().After(deadline) {
						return false
					}
				}
				return true
			}
			p.PlayTracks([]media.Track{{ID: "yt:a", Source: media.SourceYouTube, Title: "a", DurationMs: 200000}}, 0)
			if !playing(true, 5*time.Second) {
				t.Fatal("a never played")
			}

			a.suspended()
			if phone {
				time.Sleep(300 * time.Millisecond)
				if !p.State().Playing {
					t.Error("a phone's app paused as it went to the background")
				}
			} else if !playing(false, 5*time.Second) {
				t.Error("a computer's sleep didn't pause")
			}
		})
	}
}
