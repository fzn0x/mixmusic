package player

import (
	"context"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// zeroHarness plays a, b and c with Pause at volume 0 on.
func zeroHarness(t *testing.T, setup ...func(*fakeHearing)) *harness {
	t.Helper()
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		fh := &fakeHearing{fakeServices: f}
		for _, fn := range setup {
			fn(fh)
		}
		return fh
	}, func(f *fakeServices) { f.settings.PauseAtZero = true })
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	return h
}

func stopped(p *Player) bool { return !p.s.Playing && !p.s.Loading }

// TestPauseAtZero pauses as the volume comes to 0, once, and plays the
// same track on as it is turned up, without loading it again.
func TestPauseAtZero(t *testing.T) {
	h := zeroHarness(t)
	h.p.SetVolume(0.2)
	h.on(func(p *Player) {
		if !p.s.Playing {
			t.Error("a low volume paused the music")
		}
	})
	h.p.SetVolume(0)
	h.p.SetVolume(0)
	h.wait("paused", stopped)
	h.p.SetVolume(0.1)
	h.wait("played on", playing("a"))
	h.p.SetVolume(0.2)
	if got := h.stream.count("load"); got != 1 {
		t.Errorf("the track loaded %d times: %q", got, h.stream.copy())
	}
}

// TestPauseAtZeroSteps turns the volume up and down by the keys' and the
// wheel's steps, which add up to a hair above 0 at the foot: it is 0 there,
// and pauses the music.
func TestPauseAtZeroSteps(t *testing.T) {
	h := zeroHarness(t)
	for n := 1; n <= 20; n++ {
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		for range n {
			h.p.ChangeVolume(0.05)
		}
		h.wait("played on", playing("a"))
		for range n {
			h.p.ChangeVolume(-0.05)
		}
		h.on(func(p *Player) {
			if p.s.Volume != 0 {
				t.Errorf("%d steps up and down, the volume is %v", n, p.s.Volume)
			}
		})
		h.wait("paused by the steps", stopped)
	}
}

// slowStream is an engine that takes a while to play on, as one whose
// output closed meanwhile.
type slowStream struct {
	*fakeStream
	takes time.Duration
}

func (s slowStream) Play() error {
	time.Sleep(s.takes)
	return s.fakeStream.Play()
}

// TestPauseAtZeroAtOnce turns the volume to 0 and up faster than the
// engine tells what it does: the music does as the last of them says, and
// plays on as the volume goes up.
func TestPauseAtZeroAtOnce(t *testing.T) {
	set := func(h *harness, vs ...float64) {
		h.on(func(p *Player) {
			for _, v := range vs {
				p.setVolume(v)
			}
		})
		time.Sleep(50 * time.Millisecond)
	}
	t.Run("up", func(t *testing.T) {
		h := zeroHarness(t)
		set(h, 0, 0.5)
		h.wait("playing", func(p *Player) bool { return playing("a")(p) && !p.paused })
	})
	t.Run("up and down", func(t *testing.T) {
		h := zeroHarness(t)
		set(h, 0, 0.1, 0)
		h.wait("paused", stopped)
		set(h, 0.5)
		h.wait("played on", playing("a"))
	})
	t.Run("a slow output", func(t *testing.T) {
		st, svc := &fakeStream{}, newServices()
		svc.settings.PauseAtZero = true
		h := &harness{t: t, svc: svc, stream: st, device: &fakeDevice{}}
		h.p = New(&fakeHearing{fakeServices: svc}, slowStream{st, 40 * time.Millisecond}, h.device, Saved{})
		st.p = h.p
		t.Cleanup(h.p.Close)
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.SetVolume(0.05)
		h.p.SetVolume(0)
		time.Sleep(100 * time.Millisecond)
		h.wait("paused again", stopped)
		h.p.SetVolume(0.5)
		h.wait("played on", playing("a"))
	})
}

// TestPauseAtZeroLoading turns the volume to 0 while the track loads: it
// loads paused, and plays once the volume is up, whichever comes first.
func TestPauseAtZeroLoading(t *testing.T) {
	for _, loaded := range []bool{true, false} {
		gate := make(chan struct{})
		h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { return &fakeHearing{fakeServices: f} }, func(f *fakeServices) {
			f.settings.PauseAtZero = true
			f.prepare = func(tr media.Track) (Source, error) { <-gate; return streamOf(tr), nil }
		})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a loading", func(p *Player) bool { return p.s.Loading })
		h.p.SetVolume(0)
		if loaded {
			close(gate)
			h.wait("a loaded, paused", func(p *Player) bool { return p.loaded && stopped(p) })
			h.p.SetVolume(0.5)
		} else {
			h.p.SetVolume(0.5)
			close(gate)
		}
		h.wait("a playing", playing("a"))
	}
}

// slowDevice is a Spotify Connect device that takes a command once a gate
// it has for it is closed.
type slowDevice struct {
	*fakeDevice
	play, pause, resume chan struct{}
}

func opens(gate chan struct{}) {
	if gate != nil {
		<-gate
	}
}

func (d slowDevice) Play(ctx context.Context, tr media.Track, at time.Duration) error {
	opens(d.play)
	return d.fakeDevice.Play(ctx, tr, at)
}

func (d slowDevice) Pause(ctx context.Context) error {
	opens(d.pause)
	return d.fakeDevice.Pause(ctx)
}

func (d slowDevice) Resume(ctx context.Context) error {
	opens(d.resume)
	return d.fakeDevice.Resume(ctx)
}

// elsewhere has what plays on Spotify Connect play elsewhere, as the app
// tells it.
type elsewhere struct{ *fakeHearing }

func (elsewhere) PlaysHere(st State) bool { return st.Source == nil || st.Source.Mode != ModeConnect }

// zeroConnect plays a on device, over Spotify Connect, with Pause at
// volume 0 on.
func zeroConnect(t *testing.T, fd *fakeDevice, d Device, services func(*fakeHearing) Services) *harness {
	t.Helper()
	svc := newServices()
	svc.settings.PauseAtZero = true
	svc.settings.SpotifyPlayback = settings.SpotifyPlaybackConnect
	svc.prepare = func(tr media.Track) (Source, error) { return Source{Mode: ModeConnect, Track: tr}, nil }
	st := &fakeStream{}
	h := &harness{t: t, svc: svc, stream: st, device: fd}
	h.p = New(services(&fakeHearing{fakeServices: svc}), st, d, Saved{})
	st.p = h.p
	t.Cleanup(h.p.Close)
	ts := tracks("a", "b")
	for i := range ts {
		ts[i].Source = media.SourceSpotify
	}
	h.p.PlayTracks(ts, 0)
	return h
}

// TestPauseAtZeroConnect leaves a Spotify Connect device elsewhere alone,
// also while it takes a track, and pauses this computer's own Spotify,
// whose late word that it still plays isn't the listener's.
func TestPauseAtZeroConnect(t *testing.T) {
	t.Run("elsewhere, loading", func(t *testing.T) {
		fd := &fakeDevice{}
		d := slowDevice{fakeDevice: fd, play: make(chan struct{})}
		h := zeroConnect(t, fd, d, func(f *fakeHearing) Services { return elsewhere{f} })
		h.wait("a loading", func(p *Player) bool { return p.s.Loading })
		h.p.SetVolume(0)
		close(d.play)
		h.wait("a playing at 0", playing("a"))
	})
	t.Run("here, told late", func(t *testing.T) {
		connectTick, connectAskEvery, connectSettle = 5*time.Millisecond, 10*time.Millisecond, 0
		t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
		fd := &fakeDevice{}
		h := zeroConnect(t, fd, fd, func(f *fakeHearing) Services { return f })
		h.wait("a playing", playing("a"))
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		fd.change(func(s *DeviceState) { s.Playing, s.Progress = true, 10*time.Second })
		h.wait("told it plays", playing("a"))
		fd.change(func(s *DeviceState) { s.Playing, s.Progress = false, 10*time.Second })
		h.wait("told it paused", stopped)
		h.p.SetVolume(0.5)
		h.wait("played on", playing("a"))
	})
}

// TestPauseAtZeroSlowSpotify turns the volume to 0 before Spotify answers
// the listener's own Pause or Play: what they asked counts, not what
// Spotify still does.
func TestPauseAtZeroSlowSpotify(t *testing.T) {
	here := func(f *fakeHearing) Services { return f }
	t.Run("paused", func(t *testing.T) {
		fd := &fakeDevice{}
		d := slowDevice{fakeDevice: fd, pause: make(chan struct{})}
		h := zeroConnect(t, fd, d, here)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.p.SetVolume(0)
		close(d.pause)
		h.wait("paused", stopped)
		h.p.SetVolume(0.5)
		time.Sleep(50 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("played", func(t *testing.T) {
		fd := &fakeDevice{}
		d := slowDevice{fakeDevice: fd, resume: make(chan struct{})}
		h := zeroConnect(t, fd, d, here)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("paused", stopped)
		h.p.Play()
		h.p.SetVolume(0)
		h.on(func(p *Player) {
			if cur, _ := p.s.Current(); p.zero.uid != cur.UID {
				t.Error("what the listener played doesn't wait for the volume")
			}
		})
		close(d.resume)
	})
	// Once Spotify answered, what it does counts again.
	t.Run("paused in Spotify's app", func(t *testing.T) {
		connectTick, connectAskEvery, connectSettle = 5*time.Millisecond, 10*time.Millisecond, 0
		t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
		fd := &fakeDevice{}
		h := zeroConnect(t, fd, fd, here)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("paused", stopped)
		h.p.Play()
		h.wait("a playing again", playing("a"))
		fd.change(func(s *DeviceState) { s.Playing, s.Progress = false, 10*time.Second })
		h.wait("paused there", stopped)
		h.p.SetVolume(0)
		h.p.SetVolume(0.5)
		time.Sleep(50 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused in Spotify's app")
		}
	})
}

// TestPauseAtZeroLoadingPause presses Pause while the track loads, which
// changes nothing, then turns the volume to 0 as it plays: it pauses.
func TestPauseAtZeroLoadingPause(t *testing.T) {
	gate := make(chan struct{})
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { return &fakeHearing{fakeServices: f} }, func(f *fakeServices) {
		f.settings.PauseAtZero = true
		f.prepare = func(tr media.Track) (Source, error) { <-gate; return streamOf(tr), nil }
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a loading", func(p *Player) bool { return p.s.Loading })
	h.p.Pause()
	close(gate)
	h.wait("a playing", playing("a"))
	h.p.SetVolume(0)
	h.wait("paused", stopped)
}

// TestPauseAtZeroLabel turns the volume to 0 while the next track's label
// is checked: the skip stands, and the track before isn't loaded again.
func TestPauseAtZeroLabel(t *testing.T) {
	h, l := newLabeled(t, Saved{}, nil, func(f *fakeServices) { f.settings.PauseAtZero = true })
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	gate := make(chan struct{})
	l.lmu.Lock()
	l.gate = gate
	delete(l.known, "yt:b")
	l.lmu.Unlock()
	h.p.Next()
	h.wait("b checked", func(p *Player) bool { return p.passing.gate != nil })
	h.p.SetVolume(0)
	close(gate)
	h.wait("b playing", playing("b"))
}

// TestPauseAtZeroSleep plays nothing once the sleep timer ran out over
// music paused at volume 0: the volume goes up in the morning.
func TestPauseAtZeroSleep(t *testing.T) {
	quickSleep(t)
	h := zeroHarness(t)
	h.p.SetVolume(0)
	h.wait("paused", stopped)
	h.p.StartSleep(SleepTimer{Mode: SleepMinutes, N: 1})
	h.wait("the timer over", func(p *Player) bool { return h.told("The sleep timer ran out with nothing playing") && noSleep(p) })
	h.p.SetVolume(0.5)
	time.Sleep(30 * time.Millisecond)
	if !h.paused() {
		t.Error("the volume played on after the sleep timer")
	}
}

// TestPauseAtZeroSleepOther plays nothing either once another app is quiet,
// where the music waited for it and for the volume as the timer ran out.
func TestPauseAtZeroSleepOther(t *testing.T) {
	quickSleep(t)
	h, f := otherHarness(t, func(o *settings.OtherApps) { o.Resume = true }, func(f *fakeHearing) { f.settings.PauseAtZero = true })
	f.hear(Heard{Sound: true})
	h.wait("paused", stopped)
	h.p.SetVolume(0)
	h.p.StartSleep(SleepTimer{Mode: SleepMinutes, N: 1})
	h.wait("the timer over", func(p *Player) bool { return h.told("The sleep timer ran out with nothing playing") && noSleep(p) })
	f.hear(Heard{})
	time.Sleep(otherQuietFor + 80*time.Millisecond)
	if !h.paused() {
		t.Error("the music played on after the sleep timer")
	}
}

// TestPauseAtZeroOther turns the volume to 0 while the music is paused for
// another app: it plays once both the other app is quiet and the volume is
// up, whichever comes first.
func TestPauseAtZeroOther(t *testing.T) {
	for _, quietFirst := range []bool{true, false} {
		h, f := otherHarness(t, func(o *settings.OtherApps) { o.Resume = true }, func(f *fakeHearing) { f.settings.PauseAtZero = true })
		f.hear(Heard{Sound: true})
		h.wait("paused", stopped)
		h.p.SetVolume(0)
		first, then := func() { f.hear(Heard{}) }, func() { h.p.SetVolume(0.5) }
		if !quietFirst {
			first, then = then, first
		}
		first()
		time.Sleep(otherQuietFor + 80*time.Millisecond)
		if !h.paused() {
			t.Errorf("quiet first %v: played on at the first", quietFirst)
		}
		then()
		h.wait("played on", playing("a"))
	}
}

// TestPauseAtZeroLeaves leaves the music as it is where it isn't to pause:
// with the switch off, muted, or while it plays elsewhere.
func TestPauseAtZeroLeaves(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(h *harness)
	}{
		{"off", func(h *harness) {
			h.on(func(p *Player) { p.zeroSettings(settings.Settings{}) })
			h.p.SetVolume(0)
		}},
		{"muted", func(h *harness) { h.p.ToggleMute() }},
		{"muted by another computer", func(h *harness) { h.p.SetMuted(true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := zeroHarness(t)
			c.do(h)
			time.Sleep(30 * time.Millisecond)
			if h.paused() {
				t.Error("the music paused")
			}
		})
	}
	t.Run("elsewhere", func(t *testing.T) {
		h := zeroHarness(t, func(f *fakeHearing) { f.notHere = true })
		h.p.SetVolume(0)
		time.Sleep(30 * time.Millisecond)
		if h.paused() {
			t.Error("the music paused")
		}
	})
}

// TestPauseAtZeroIsTheListeners plays nothing again that the listener
// paused, played at volume 0, or left for another track.
func TestPauseAtZeroIsTheListeners(t *testing.T) {
	t.Run("paused before", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.Pause()
		h.wait("paused", stopped)
		h.p.SetVolume(0)
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("paused at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Pause()
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("played at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Play()
		h.wait("playing at 0", playing("a"))
		h.p.Pause()
		h.wait("paused again", stopped)
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("the volume played what the listener paused")
		}
	})
	t.Run("another track", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.p.Next()
		h.wait("b playing at 0", playing("b"))
		h.on(func(p *Player) {
			if p.zero.uid != "" {
				t.Errorf("%q still waits for the volume", p.zero.uid)
			}
		})
	})
	t.Run("switched off at 0", func(t *testing.T) {
		h := zeroHarness(t)
		h.p.SetVolume(0)
		h.wait("paused", stopped)
		h.on(func(p *Player) { p.zeroSettings(settings.Settings{}) })
		h.p.SetVolume(0.5)
		time.Sleep(30 * time.Millisecond)
		if !h.paused() {
			t.Error("switched off, the volume plays")
		}
	})
}

// TestPauseAtZeroSeek plays on from where the listener moved the track
// while it was paused at volume 0.
func TestPauseAtZeroSeek(t *testing.T) {
	h := zeroHarness(t)
	h.p.SetVolume(0)
	h.wait("paused", stopped)
	h.p.Seek(30 * time.Second)
	h.p.SetVolume(0.5)
	h.wait("played on", func(p *Player) bool { return playing("a")(p) && p.s.Position >= 30*time.Second })
}
