//go:build darwin && !ios && (amd64 || arm64)

package output

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// TestSystemExecutables leaves out macOS's services, and keeps its apps,
// WebKit's processes, the tools a user runs, and the daemon that plays
// the sound of calls.
func TestSystemExecutables(t *testing.T) {
	services := []string{
		"/usr/sbin/systemsoundserverd",
		"/usr/libexec/audiomxd",
		"/System/Library/PrivateFrameworks/HearingCore.framework/heard",
		"/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter",
	}
	others := []string{
		"/System/Applications/Music.app/Contents/MacOS/Music",
		"/Applications/Spotify.app/Contents/MacOS/Spotify",
		"/System/Volumes/Preboot/Cryptexes/App/System/Applications/Safari.app/Contents/MacOS/Safari",
		"/System/Library/Frameworks/WebKit.framework/Versions/A/XPCServices/com.apple.WebKit.GPU.xpc/Contents/MacOS/com.apple.WebKit.GPU",
		"/usr/bin/afplay",
		// FaceTime's and Continuity's calls, though in /usr/libexec.
		"/usr/libexec/avconferenced",
		"",
	}
	for _, path := range services {
		if !systemExecutable(path) {
			t.Errorf("%q isn't one of macOS's services", path)
		}
	}
	for _, path := range others {
		if systemExecutable(path) {
			t.Errorf("%q is one of macOS's services", path)
		}
	}
	self, _ := os.Executable()
	self, _ = filepath.EvalSymlinks(self)
	if got, _ := filepath.EvalSymlinks(executable(uint32(os.Getpid()))); got != self {
		t.Errorf("this process's executable is %q, want %q", got, self)
	}
}

// TestWatchOtherSound has afplay play a silent file at volume 0, as
// another app would, and the reading tell a stream runs while it does,
// leave it out while it is excluded, and tell none once it ends. The
// test's own stream, excluded as MixMusic's are, never counts. It reads
// no sound, so macOS asks for no permission. With MIXMUSIC_AUDIO=1.
func TestWatchOtherSound(t *testing.T) {
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
	if !OtherSoundAvailable() {
		t.Skip("Core Audio doesn't tell which processes run an output stream here")
	}
	afplay, err := exec.LookPath("afplay")
	if err != nil {
		t.Skip(err)
	}
	var (
		r        reading
		mu       sync.Mutex
		excluded = map[uint32]bool{uint32(os.Getpid()): true}
	)
	stop, err := WatchOtherSound(WatchOptions{Changed: r.changed, Exclude: func() map[uint32]bool {
		mu.Lock()
		defer mu.Unlock()
		out := make(map[uint32]bool, len(excluded))
		for pid := range excluded {
			out[pid] = true
		}
		return out
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	own, err := Start(2, func(out []float32, _ int) { clear(out) }, nil)
	if err != nil {
		t.Skip(err)
	}
	defer own.Stop()
	time.Sleep(1500 * time.Millisecond)
	if r.now().Sound {
		t.Skip("another app runs an output stream on this Mac already")
	}
	cmd := exec.Command(afplay, "-v", "0", silentWAV(t, 8))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	took := waitFor(t, "afplay's stream read", 3*time.Second, func() bool { return r.now().Sound })
	t.Logf("afplay's stream read after %v", took.Round(10*time.Millisecond))
	mu.Lock()
	excluded[uint32(cmd.Process.Pid)] = true
	mu.Unlock()
	waitFor(t, "the excluded process left out", 3*time.Second, func() bool { return !r.now().Sound })
	mu.Lock()
	delete(excluded, uint32(cmd.Process.Pid))
	mu.Unlock()
	waitFor(t, "afplay's stream read again", 3*time.Second, func() bool { return r.now().Sound })
	cmd.Process.Kill()
	cmd.Wait()
	took = waitFor(t, "no stream once afplay ends", 3*time.Second, func() bool { return !r.now().Sound })
	t.Logf("afplay's end read after %v", took.Round(10*time.Millisecond))
	r.mu.Lock()
	t.Logf("readings told: %+v", r.seen)
	r.mu.Unlock()
}
