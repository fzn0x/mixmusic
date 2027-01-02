package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/soloist/soloisttest"
)

// TestSoloistAudioOf has Soloist play on the output device chosen, to
// itself with Exclusive mode, and with Even loudness at Spotify's level
// nearest MixMusic's, where it can: an ASIO driver, an ALSA device, or a
// Linux without PipeWire leave it on the system's default, shared.
// Exclusive mode sets Even loudness aside, as for MixMusic's own player.
func TestSoloistAudioOf(t *testing.T) {
	const endpoint = "{0.0.0.00000000}.{5e2c3f1a-9b0d-4c1e-8f7a-2d6b4e8c1a3f}"
	of := func(edit func(p *settings.Playback)) settings.Settings {
		s := settings.Default()
		s.Loudness = false
		edit(&s.Playback)
		return s
	}
	pipewire := func() string { return "PipeWire" }
	for _, c := range []struct {
		name   string
		s      settings.Settings
		goos   string
		server func() string
		want   soloist.Audio
	}{
		{"the system's default", of(func(p *settings.Playback) {}), "windows", nil, soloist.Audio{}},
		{"a device", of(func(p *settings.Playback) { p.OutputDevice.ID = endpoint }), "windows", nil, soloist.Audio{Device: endpoint}},
		{"exclusive", of(func(p *settings.Playback) { p.OutputDevice.ID, p.ExclusiveMode = endpoint, true }), "windows", nil,
			soloist.Audio{Device: endpoint, Exclusive: settings.ExclusiveModes}},
		{"exclusive on the default", of(func(p *settings.Playback) { p.ExclusiveMode = true }), "windows", nil, soloist.Audio{}},
		{"asio", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode = "asio:{8a9c1f2e-0000-4000-8000-00000000asio}", true
		}), "windows", nil, soloist.Audio{}},
		{"a Mac's device", of(func(p *settings.Playback) { p.OutputDevice.ID = "AppleUSBAudioEngine:DAC:1" }), "darwin", nil, soloist.Audio{Device: "AppleUSBAudioEngine:DAC:1"}},
		{"PipeWire's sink", of(func(p *settings.Playback) { p.OutputDevice.ID = "alsa_output.usb-DAC.analog-stereo" }), "linux", pipewire,
			soloist.Audio{Device: "alsa_output.usb-DAC.analog-stereo"}},
		{"PulseAudio's sink", of(func(p *settings.Playback) { p.OutputDevice.ID = "alsa_output.usb-DAC.analog-stereo" }), "linux",
			func() string { return "PulseAudio" }, soloist.Audio{}},
		{"an ALSA device", of(func(p *settings.Playback) { p.OutputDevice.ID, p.ExclusiveMode = "alsa:hw:CARD=DAC,DEV=0", true }), "linux", pipewire, soloist.Audio{}},
		{"even loudness", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -14 }), "windows", nil, soloist.Audio{Loudness: "normal"}},
		{"quieter", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -20 }), "windows", nil, soloist.Audio{Loudness: "quiet"}},
		{"louder", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -11 }), "windows", nil, soloist.Audio{Loudness: "loud"}},
		{"loudest", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -7 }), "windows", nil, soloist.Audio{Loudness: "loud"}},
		{"even loudness set aside", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode, p.Loudness, p.LoudnessLevel = endpoint, true, true, -14
		}), "windows", nil, soloist.Audio{Device: endpoint, Exclusive: settings.ExclusiveModes, Loudness: map[bool]string{false: "normal"}[settings.ExclusiveModes]}},
	} {
		if got := soloistAudioOf(c.s, c.goos, c.server); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// outdatedSoloist has the test tell whether Soloist's audio changed.
func outdatedSoloist(t *testing.T) (outdated *atomic.Bool, asked *atomic.Int32) {
	t.Helper()
	outdated, asked = &atomic.Bool{}, &atomic.Int32{}
	was := soloistOutdated
	soloistOutdated = func(*App) bool {
		asked.Add(1)
		return outdated.Load()
	}
	t.Cleanup(func() { soloistOutdated = was })
	return outdated, asked
}

// TestSoloistAnew starts Soloist anew once the settings' audio changed as a
// track plays on it: the player plays the track again, from where it was,
// and the end of the Soloist before fails nothing. While its audio stays,
// it stays.
func TestSoloistAnew(t *testing.T) {
	a := fileApp(t, "")
	failed := soloistFailures(t)
	outdated, _ := outdatedSoloist(t)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used := soloistUsedOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	d.s.audioChanged()
	time.Sleep(200 * time.Millisecond)
	if _, restarts := used.counts(); restarts != 0 {
		t.Fatalf("restarted %d times with the same audio", restarts)
	}
	outdated.Store(true)
	d.s.audioChanged()
	select {
	case why := <-failed:
		if why != nil {
			t.Errorf("the track failed: %v", why)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the track didn't play again")
	}
	if _, restarts := used.counts(); restarts != 1 {
		t.Errorf("restarted %d times", restarts)
	}
	select {
	case why := <-failed:
		t.Errorf("the Soloist that ended failed the track: %v", why)
	case <-time.After(300 * time.Millisecond):
	}
	d.s.mu.Lock()
	fails, client := d.s.fails, d.s.client
	d.s.mu.Unlock()
	if fails != 0 || client != nil {
		t.Errorf("%d failures counted, the connection before kept: %v", fails, client != nil)
	}
}

// TestSoloistAnewUnused starts no Soloist anew that the player doesn't
// play on: the next starts with the settings' audio.
func TestSoloistAnewUnused(t *testing.T) {
	a := fileApp(t, "")
	_, asked := outdatedSoloist(t)
	a.soloistPlay.audioChanged()
	time.Sleep(100 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Errorf("asked %d times whether its audio changed", n)
	}
}

// TestListenerHearsSoloist hears Soloist where MixMusic's own Spotify plays
// on it, not the web view, and the new one once it started anew.
func TestListenerHearsSoloist(t *testing.T) {
	var f fakeCaptures
	var pid atomic.Uint32
	pid.Store(10)
	l := listenWith(func(h hearing) uint32 {
		switch h {
		case hearSoloist:
			return pid.Load()
		case hearMixMusic:
			return 42
		}
		return 0
	}, f.start)
	defer l.close()
	var onSoloist atomic.Bool
	onSoloist.Store(true)
	l.onSoloist = onSoloist.Load
	l.follow(spotifyPlays)
	var an audio.Analysis
	l.analyse(&an)
	eventually(t, "hearing Soloist", func() bool { n, _ := f.last(); return n == 1 })
	pid.Store(11)
	l.again()
	eventually(t, "hearing the Soloist started anew", func() bool { n, _ := f.last(); return n == 2 })
	onSoloist.Store(false)
	l.follow(spotifyPlays)
	eventually(t, "hearing the web view", func() bool { n, _ := f.last(); return n == 3 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if want := []uint32{10, 11, 42}; len(f.pids) != 3 || f.pids[0] != want[0] || f.pids[1] != want[1] || f.pids[2] != want[2] {
		t.Errorf("heard %v, want %v", f.pids, want)
	}
}

// TestHeardSoloistProcess finds no process of Soloist while none plays for
// the player.
func TestHeardSoloistProcess(t *testing.T) {
	a := fileApp(t, "")
	if pid := a.heardProcess(hearSoloist); pid != 0 {
		t.Errorf("found %d", pid)
	}
}
