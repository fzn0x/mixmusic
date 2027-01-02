package app

import (
	"context"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/soloist/soloisttest"
)

// TestSoloistAudioOf has Soloist play on the output device chosen, to
// itself with Exclusive mode where the device takes 44.1 kHz so, and with
// Even loudness at Spotify's level
// nearest MixMusic's, where it can: an ASIO driver, an ALSA device, a
// device the system doesn't list, or a Linux without PipeWire leave it on
// the system's default, shared. On Linux it shares PipeWire's device, as
// MixMusic's own player does. Even loudness goes while it plays to itself.
func TestSoloistAudioOf(t *testing.T) {
	const endpoint = "{0.0.0.00000000}.{5e2c3f1a-9b0d-4c1e-8f7a-2d6b4e8c1a3f}"
	// rate48 is a headset's, which takes 48 kHz to itself alone.
	const rate48 = "{0.0.0.00000000}.{headset}"
	of := func(edit func(p *settings.Playback)) settings.Settings {
		s := settings.Default()
		s.Loudness = false
		edit(&s.Playback)
		return s
	}
	pipewire := func() string { return "PipeWire" }
	present := func(string) bool { return true }
	for _, c := range []struct {
		name    string
		s       settings.Settings
		goos    string
		server  func() string
		present func(string) bool
		want    soloist.Audio
	}{
		{"the system's default", of(func(p *settings.Playback) {}), "windows", nil, present, soloist.Audio{}},
		{"a device", of(func(p *settings.Playback) { p.OutputDevice.ID = endpoint }), "windows", nil, present, soloist.Audio{Device: endpoint}},
		{"a device unplugged", of(func(p *settings.Playback) { p.OutputDevice.ID, p.ExclusiveMode = endpoint, true }), "windows", nil,
			func(string) bool { return false }, soloist.Audio{}},
		{"exclusive", of(func(p *settings.Playback) { p.OutputDevice.ID, p.ExclusiveMode = endpoint, true }), "windows", nil, present,
			soloist.Audio{Device: endpoint, Exclusive: settings.ExclusiveModes}},
		{"exclusive on the default", of(func(p *settings.Playback) { p.ExclusiveMode = true }), "windows", nil, present, soloist.Audio{}},
		{"exclusive on a 48 kHz headset", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode, p.Loudness, p.LoudnessLevel = rate48, true, true, -14
		}), "windows", nil, present, soloist.Audio{Device: rate48, Loudness: "normal"}},
		{"asio", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode, p.Loudness, p.LoudnessLevel = "asio:{8a9c1f2e-0000-4000-8000-000000000001}", true, true, -14
		}), "windows", nil, present, soloist.Audio{Loudness: "normal"}},
		{"a Mac's device", of(func(p *settings.Playback) { p.OutputDevice.ID = "AppleUSBAudioEngine:DAC:1" }), "darwin", nil, present,
			soloist.Audio{Device: "AppleUSBAudioEngine:DAC:1"}},
		{"PipeWire's sink, shared", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode = "alsa_output.usb-DAC.analog-stereo", true
		}),
			"linux", pipewire, present, soloist.Audio{Device: "alsa_output.usb-DAC.analog-stereo"}},
		{"PulseAudio's sink", of(func(p *settings.Playback) { p.OutputDevice.ID = "alsa_output.usb-DAC.analog-stereo" }), "linux",
			func() string { return "PulseAudio" }, present, soloist.Audio{}},
		{"no server answered", of(func(p *settings.Playback) { p.OutputDevice.ID = "alsa_output.usb-DAC.analog-stereo" }), "linux",
			func() string { return "" }, present, soloist.Audio{}},
		{"an ALSA device", of(func(p *settings.Playback) { p.OutputDevice.ID, p.ExclusiveMode = "alsa:hw:CARD=DAC,DEV=0", true }), "linux",
			pipewire, present, soloist.Audio{}},
		{"even loudness", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -14 }), "windows", nil, present, soloist.Audio{Loudness: "normal"}},
		{"quieter", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -20 }), "windows", nil, present, soloist.Audio{Loudness: "quiet"}},
		{"louder", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -11 }), "windows", nil, present, soloist.Audio{Loudness: "loud"}},
		{"loudest", of(func(p *settings.Playback) { p.Loudness, p.LoudnessLevel = true, -7 }), "windows", nil, present, soloist.Audio{Loudness: "loud"}},
		{"even loudness set aside", of(func(p *settings.Playback) {
			p.OutputDevice.ID, p.ExclusiveMode, p.Loudness, p.LoudnessLevel = endpoint, true, true, -14
		}), "windows", nil, present, soloist.Audio{Device: endpoint, Exclusive: settings.ExclusiveModes, Loudness: map[bool]string{false: "normal"}[settings.ExclusiveModes]}},
	} {
		takes := func(id string) bool { return id != rate48 }
		if got := soloistAudioOf(c.s, c.goos, c.server, c.present, takes); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestSoloistSoundServer keeps the sound server that answered, and asks
// again while none did: a question that ran out of time tells no server.
func TestSoloistSoundServer(t *testing.T) {
	answers := []string{"", "PipeWire", "PulseAudio"}
	asked := 0
	was := serverName
	serverName = func() string {
		asked++
		return answers[min(asked-1, len(answers)-1)]
	}
	t.Cleanup(func() { serverName = was })
	var st soloistState
	for _, want := range []string{"", "PipeWire", "PipeWire"} {
		if got := st.soundServer(); got != want {
			t.Errorf("the server %q, want %q", got, want)
		}
	}
	if asked != 2 {
		t.Errorf("asked %d times", asked)
	}
}

// TestSoloistAudioWired has the manager start Soloist with the audio of the
// app's settings.
func TestSoloistAudioWired(t *testing.T) {
	a := fileApp(t, "")
	was, wasTakes := soloistDevicePresent, soloistTakesRate
	soloistDevicePresent, soloistTakesRate = func(string) bool { return true }, func(string) bool { return true }
	t.Cleanup(func() { soloistDevicePresent, soloistTakesRate = was, wasTakes })
	const endpoint = "{0.0.0.00000000}.{dac}"
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.OutputDevice.ID, s.Loudness, s.LoudnessLevel, s.ExclusiveMode = endpoint, true, -20, false
	}); err != nil {
		t.Fatal(err)
	}
	want := soloist.Audio{Device: endpoint, Loudness: "quiet"}
	if runtime.GOOS == "linux" {
		want.Device = "" // not on PipeWire's sinks: an endpoint isn't one
	}
	if got := a.soloistState().manager.Audio(); got != want {
		t.Errorf("Soloist starts with %+v, want %+v", got, want)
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
// track plays on it: it pauses it, lets go of it, and the player plays the
// track again, from where it was, on the next, which the manager starts
// anew. The Soloist before fails nothing. While its audio stays, or a
// setting that doesn't decide it changes, it stays.
func TestSoloistAnew(t *testing.T) {
	a := fileApp(t, "")
	failed := soloistFailures(t)
	outdated, asked := outdatedSoloist(t)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used := soloistUsedOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	st := settings.Default()
	d.s.audioChanged(st)
	eventually(t, "asking whether its audio changed", func() bool { return asked.Load() == 1 })
	st.Volume = 0.3
	d.s.audioChanged(st) // not of its audio
	outdated.Store(true)
	st.OutputDevice.ID = "{0.0.0.00000000}.{dac}"
	d.s.audioChanged(st)
	select {
	case why := <-failed:
		if why != nil {
			t.Errorf("the track failed: %v", why)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the track didn't play again")
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("asked %d times whether its audio changed", n)
	}
	eventually(t, "letting go of the Soloist before", func() bool {
		used.mu.Lock()
		defer used.mu.Unlock()
		return used.releases == 1
	})
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Errorf("the Soloist before was sent %q", got)
	}
	select {
	case why := <-failed:
		t.Errorf("the Soloist before failed the track: %v", why)
	case <-time.After(300 * time.Millisecond):
	}
	d.s.mu.Lock()
	fails, client := d.s.fails, d.s.client
	d.s.mu.Unlock()
	if fails != 0 || client != nil {
		t.Errorf("%d failures counted, the connection before kept: %v", fails, client != nil)
	}
}

// TestSoloistAnewWired starts Soloist anew as the app's settings change its
// output device while a track plays on it.
func TestSoloistAnewWired(t *testing.T) {
	if !soloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	a := fileApp(t, "")
	spotifyWay(t, a, settings.SpotifyPlaybackSoloist)
	failed := soloistFailures(t)
	outdated, _ := outdatedSoloist(t)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	soloistOf(t, a, f)
	if err := (ownSpotify{a}).Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	outdated.Store(true)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.OutputDevice.ID = "{0.0.0.00000000}.{dac}" }); err != nil {
		t.Fatal(err)
	}
	select {
	case why := <-failed:
		if why != nil {
			t.Errorf("the track failed: %v", why)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the track didn't play again as the device changed")
	}
}

// TestSoloistAnewUnused starts no Soloist anew that the player doesn't
// play on: the next starts with the settings' audio.
func TestSoloistAnewUnused(t *testing.T) {
	a := fileApp(t, "")
	_, asked := outdatedSoloist(t)
	st := settings.Default()
	st.OutputDevice.ID = "{0.0.0.00000000}.{dac}"
	a.soloistPlay.audioChanged(st)
	time.Sleep(100 * time.Millisecond)
	if n := asked.Load(); n != 0 {
		t.Errorf("asked %d times whether its audio changed", n)
	}
}

// TestSoloistYields pauses Soloist, which plays on a device it has to
// itself, as MixMusic's own player loads a track, and the load goes on once
// Soloist told it paused: paused, it lets go of the device. Soloist stays,
// for the next Spotify track. One that shares its device isn't paused.
func TestSoloistYields(t *testing.T) {
	a := fileApp(t, "")
	playing := soloistPlaying("")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		if cmd["command"] == "pause" {
			return []string{soloisttest.Result("pause"), `{"type":"playback_changed","status":"paused"}`}
		}
		return playing(cmd)
	})
	d := soloistOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	var holds atomic.Bool
	was := soloistHolds
	soloistHolds = func(*App) (<-chan struct{}, bool) { return nil, holds.Load() }
	t.Cleanup(func() { soloistHolds = was })
	a.soloistPlay.yield()
	if got := f.Names(); got[len(got)-1] == "pause" {
		t.Errorf("paused Soloist, which shares its device: %q", got)
	}
	holds.Store(true)
	yielded := make(chan struct{})
	go func() {
		a.soloistPlay.yield()
		close(yielded)
	}()
	select {
	case <-yielded:
	case <-time.After(time.Second):
		t.Fatal("the load didn't go on once Soloist told it paused")
	}
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Errorf("as the load came, Soloist was sent %q", got)
	}
	c := a.soloistPlay.open()
	if c == nil {
		t.Fatal("let go of Soloist")
	}
	if sounds(c.State()) {
		t.Error("Soloist plays on")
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
	// Read as the visualizer does, at each frame.
	heard := func(n int) func() bool {
		return func() bool {
			l.analyse(&an)
			got, _ := f.last()
			return got == n
		}
	}
	eventually(t, "hearing Soloist", heard(1))
	pid.Store(11)
	l.again()
	eventually(t, "hearing the Soloist started anew", heard(2))
	onSoloist.Store(false)
	l.follow(spotifyPlays)
	eventually(t, "hearing the web view", heard(3))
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

// TestListenerWired has the app's player's listener hear Soloist's process
// where MixMusic's own Spotify plays on Soloist.
func TestListenerWired(t *testing.T) {
	a := fileApp(t, "")
	l := a.newListener()
	defer l.close()
	a.ownOn.Store(ownSoloist)
	if !l.onSoloist() {
		t.Error("doesn't hear Soloist where Spotify plays on it")
	}
	a.ownOn.Store(ownHere)
	if l.onSoloist() {
		t.Error("hears Soloist where Spotify plays on its page")
	}
	if runtime.GOOS != "windows" {
		return // only Windows lists the test's own process among those it hears
	}
	a.soloistPlay.mu.Lock()
	a.soloistPlay.use = &soloistUsed{pid: uint32(os.Getpid())}
	a.soloistPlay.mu.Unlock()
	t.Cleanup(func() {
		a.soloistPlay.mu.Lock()
		a.soloistPlay.use = nil
		a.soloistPlay.mu.Unlock()
	})
	if got := l.find(hearSoloist); got != uint32(os.Getpid()) {
		t.Errorf("found %d, want Soloist's %d", got, os.Getpid())
	}
}
