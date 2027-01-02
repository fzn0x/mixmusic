package soloist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// argsOf returns the arguments the Soloist of m last started with.
func argsOf(t *testing.T, m *Manager) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(m.data(), "args"))
	if err != nil {
		t.Fatal(err)
	}
	var argv []string
	if err := json.Unmarshal(data, &argv); err != nil {
		t.Fatal(err)
	}
	return strings.Join(argv, " ")
}

// TestUseAudio starts Soloist with the output device, exclusive mode and
// loudness normalization of MixMusic's player, and anew as it is next used
// once they changed: one that used it meanwhile sees it end.
func TestUseAudio(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	var mu sync.Mutex
	audio := Audio{Device: "{0.0.0.00000000}.{speakers}", Exclusive: true, Loudness: LoudnessLoud}
	m.Audio = func() Audio {
		mu.Lock()
		defer mu.Unlock()
		return audio
	}
	a := use(t, m)
	if got := argsOf(t, m); !strings.Contains(got, "--audio-device {0.0.0.00000000}.{speakers} --exclusive --volume-normalization loud") {
		t.Errorf("started with %q", got)
	}
	if m.Outdated() {
		t.Error("outdated as it started")
	}
	b := use(t, m)
	if b.p != a.p {
		t.Error("started anew with the same audio")
	}
	b.Release()

	mu.Lock()
	audio = Audio{}
	mu.Unlock()
	if !m.Outdated() {
		t.Error("not outdated once the audio changed")
	}
	c := use(t, m)
	ended(t, a)
	if c.p == a.p {
		t.Fatal("used again with the audio before")
	}
	if got := argsOf(t, m); strings.Contains(got, "--audio-device") || strings.Contains(got, "--exclusive") || !strings.Contains(got, "--volume-normalization off") {
		t.Errorf("started anew with %q", got)
	}
	if m.Outdated() {
		t.Error("outdated as it started anew")
	}
	a.Release()
	c.Release()
}

// TestUseNoAudio leaves Soloist's audio to itself where the manager has no
// Audio.
func TestUseNoAudio(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	a := use(t, m)
	defer a.Release()
	if got := argsOf(t, m); strings.Contains(got, "--audio-device") || strings.Contains(got, "--exclusive") || strings.Contains(got, "--volume-normalization") {
		t.Errorf("started with %q", got)
	}
	if m.Outdated() {
		t.Error("outdated without Audio")
	}
}

// TestReleaseExclusive stops Soloist at once after its last use while it
// holds its device to itself, for MixMusic's own player to take it.
func TestReleaseExclusive(t *testing.T) {
	m, s := newManager(t)
	s.has(`"one"`, fake{Version: "1", Built: daysOld(1)})
	install(t, m)
	m.Audio = func() Audio { return Audio{Device: "{0.0.0.00000000}.{dac}", Exclusive: true} }
	a := use(t, m)
	a.Release()
	ended(t, a) // idleStop is a minute in these tests
}
