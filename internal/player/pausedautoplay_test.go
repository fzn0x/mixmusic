package player

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestStreamRetryPausedExhaustedDoesNotAutoplay keeps playback paused on the
// current track when a paused stream breaks and exhausts its retries, instead
// of advancing to and autoplaying the next track.
func TestStreamRetryPausedExhaustedDoesNotAutoplay(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.streamErr = errors.New("stream expired")
	})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.Pause()
	h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })
	h.p.Playing(false)

	h.p.Error(errors.New("the stream failed"))
	h.wait("a errored while paused", func(p *Player) bool { return p.s.Error != "" })
	// Give any stray failDelay timer time to fire.
	time.Sleep(failDelay + 30*time.Millisecond)
	h.on(func(p *Player) {
		if p.s.Index != 0 || !p.paused || p.s.Playing || p.s.Loading {
			t.Errorf("paused failure autoplayed: index=%d paused=%v playing=%v loading=%v", p.s.Index, p.paused, p.s.Playing, p.s.Loading)
		}
	})
	if h.stream.has("load url:yt:b") {
		t.Errorf("next track loaded while paused: %q", h.stream.copy())
	}
	if n := h.notices(); len(n) != 0 {
		t.Errorf("paused failure notified: %+v", n)
	}

	// Pressing Play recovers and plays track a from its saved position.
	h.svc.with(func(f *fakeServices) { f.streamErr = nil })
	h.p.Play()
	h.wait("a playing again", playing("a"))
	if got := h.stream.lastLoad(); got != "load url:yt:a 42s true" {
		t.Errorf("resumed with %q", got)
	}
}

// TestPausedPrepareFailureDoesNotAutoplay keeps playback paused on the current
// track if a paused reload fails during Prepare, even if a stale Playing(true)
// arrives before any stream is loaded.
func TestPausedPrepareFailureDoesNotAutoplay(t *testing.T) {
	asked, release := make(chan struct{}), make(chan struct{})
	fail := true
	var once sync.Once
	var mu sync.Mutex
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(tr media.Track) (Source, error) {
			mu.Lock()
			shouldFail := fail && tr.ID == "yt:a"
			mu.Unlock()
			if shouldFail {
				once.Do(func() { close(asked) })
				<-release
				return Source{}, errors.New("temporary failure")
			}
			return streamOf(tr), nil
		}
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	h.on(func(p *Player) {
		p.s.Queue = p.items(tracks("a", "b"))
		p.playAt(0, 12*time.Second, false)
	})
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("a was not prepared")
	}
	h.p.Playing(true)
	h.on(func(p *Player) {
		if !p.paused {
			t.Error("stale Playing(true) while unloaded cleared paused")
		}
	})
	close(release)
	h.wait("a errored while paused", func(p *Player) bool { return p.s.Error != "" })
	time.Sleep(failDelay + 30*time.Millisecond)
	h.on(func(p *Player) {
		if p.s.Index != 0 || !p.paused || p.s.Playing || p.s.Loading {
			t.Errorf("paused prepare failure autoplayed: index=%d paused=%v playing=%v loading=%v", p.s.Index, p.paused, p.s.Playing, p.s.Loading)
		}
	})
	if h.stream.has("load url:yt:b") {
		t.Errorf("next track loaded while paused: %q", h.stream.copy())
	}

	mu.Lock()
	fail = false
	mu.Unlock()
	h.p.Play()
	h.wait("a playing after retry", playing("a"))
	if got := h.stream.lastLoad(); got != "load url:yt:a 12s true" {
		t.Errorf("resumed with %q", got)
	}
}

// TestPausedEndedHoldsNextPaused holds the next track paused at its start when
// Ended arrives while paused, or stops at the end of the queue without
// starting autoplay radio.
func TestPausedEndedHoldsNextPaused(t *testing.T) {
	t.Run("next track", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("b held paused", heldAt("b"))
		h.on(func(p *Player) {
			if p.s.Index != 1 || !p.paused || p.atEnd || p.s.Playing || p.s.Loading {
				t.Errorf("paused Ended state: index=%d paused=%v atEnd=%v playing=%v loading=%v", p.s.Index, p.paused, p.atEnd, p.s.Playing, p.s.Loading)
			}
		})
		if got := h.stream.lastLoad(); got != "load url:yt:b 0s false" {
			t.Errorf("b loaded as %q", got)
		}
		if got := h.stream.sounding(); got != "" {
			t.Errorf("stream sounding while paused: %q", got)
		}

		h.p.Play()
		h.wait("b playing", playing("b"))
	})

	t.Run("end of queue", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.settings.Autoplay = true
			f.radio = tracks("r1")
		})
		h.p.PlayTracks(tracks("a"), 0)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("stopped at end", func(p *Player) bool { return p.atEnd })
		h.on(func(p *Player) {
			if p.s.Index != 0 || !p.paused || p.s.Playing || p.s.Position != 0 || len(p.s.Queue) != 1 {
				t.Errorf("end of queue state: index=%d paused=%v playing=%v pos=%v len=%d", p.s.Index, p.paused, p.s.Playing, p.s.Position, len(p.s.Queue))
			}
		})
		if h.stream.has("load url:yt:r1") {
			t.Errorf("radio loaded while paused: %q", h.stream.copy())
		}

		h.p.Play()
		h.wait("a playing from start", playing("a"))
		if !h.stream.has("seek 0s") {
			t.Errorf("expected seek 0s on replay: %q", h.stream.copy())
		}
	})

	t.Run("repeat all wraps", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 1)
		h.wait("b playing", playing("b"))
		h.on(func(p *Player) { p.s.Repeat = RepeatAll })
		h.p.Pause()
		h.wait("b paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("a held paused", heldAt("a"))
		h.on(func(p *Player) {
			if p.s.Index != 0 || !p.paused || p.atEnd {
				t.Errorf("wrapped state: index=%d paused=%v atEnd=%v", p.s.Index, p.paused, p.atEnd)
			}
		})

		h.p.Play()
		h.wait("a playing", playing("a"))
	})

	t.Run("remaining passed over does not start radio", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.settings.Autoplay = true
			f.settings.HideExplicit = true
			f.radio = tracks("r1")
		})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.on(func(p *Player) {
			q := slices.Clone(p.s.Queue)
			q[1].Track.Explicit = true
			p.s.Queue = q
		})
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("stopped at end", func(p *Player) bool { return p.atEnd })
		h.on(func(p *Player) {
			if p.s.Index != 0 || !p.paused || p.s.Playing || len(p.s.Queue) != 2 {
				t.Errorf("state after skipped rest: index=%d paused=%v playing=%v len=%d", p.s.Index, p.paused, p.s.Playing, len(p.s.Queue))
			}
		})
	})

	t.Run("next track prepare fails", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.prepare = func(tr media.Track) (Source, error) {
				if tr.ID == "yt:b" {
					return Source{}, errors.New("temporary failure")
				}
				return streamOf(tr), nil
			}
		})
		h.p.PlayTracks(tracks("a", "b", "c"), 0)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("b errored while paused", func(p *Player) bool { return p.s.Index == 1 && p.s.Error != "" })
		time.Sleep(failDelay + 30*time.Millisecond)
		h.on(func(p *Player) {
			if p.s.Index != 1 || !p.paused || p.s.Playing || p.s.Loading {
				t.Errorf("state after next prepare failure: index=%d paused=%v playing=%v loading=%v", p.s.Index, p.paused, p.s.Playing, p.s.Loading)
			}
		})
		if h.stream.has("load url:yt:c") {
			t.Errorf("c loaded while paused: %q", h.stream.copy())
		}
	})
}

// TestPausedEndedRepeatOneAndSleep runs the usual sleep-timer and repeat-one
// end-of-track handling when Ended arrives while paused, without starting
// playback.
func TestPausedEndedRepeatOneAndSleep(t *testing.T) {
	t.Run("repeat one", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.on(func(p *Player) { p.s.Repeat = RepeatOne })
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		loads := h.stream.count("load")
		h.p.Ended()
		h.wait("a held paused at start", func(p *Player) bool { return h.stream.count("load") == loads+1 && heldAt("a")(p) })
		h.on(func(p *Player) {
			if p.s.Index != 0 || !p.paused || p.atEnd {
				t.Errorf("repeat one state: index=%d paused=%v atEnd=%v", p.s.Index, p.paused, p.atEnd)
			}
		})
		if got := h.stream.lastLoad(); got != "load url:yt:a 0s false" {
			t.Errorf("a loaded as %q", got)
		}
		if h.stream.has("load url:yt:b") {
			t.Errorf("b loaded on repeat one: %q", h.stream.copy())
		}

		h.p.Play()
		h.wait("a playing", playing("a"))
	})

	t.Run("sleep timer tracks", func(t *testing.T) {
		h := sleepHarness(t, 0, false)
		h.p.PlayTracks(tracks("a", "b", "c"), 0)
		h.wait("a playing", playing("a"))
		h.p.StartSleep(SleepTimer{Mode: SleepTracks, N: 2})
		h.wait("timer on", func(p *Player) bool { return p.s.Sleep != nil && p.s.Sleep.Tracks == 2 })
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Ended()
		h.wait("b held paused", heldAt("b"))
		h.on(func(p *Player) {
			if !p.paused || p.atEnd || p.s.Sleep == nil || p.s.Sleep.Tracks != 1 {
				t.Errorf("after first paused end: paused=%v atEnd=%v sleep=%+v", p.paused, p.atEnd, p.s.Sleep)
			}
		})

		h.p.Ended()
		h.wait("c held paused", heldAt("c"))
		h.on(func(p *Player) {
			if !p.paused || p.atEnd || !noSleep(p) {
				t.Errorf("after last paused end: paused=%v atEnd=%v sleep=%+v", p.paused, p.atEnd, p.s.Sleep)
			}
		})
		if !h.told("The sleep timer paused the music") {
			t.Errorf("notices %+v", h.notices())
		}

		h.p.Play()
		h.wait("c playing", playing("c"))
	})

	t.Run("sleep timer with repeat one", func(t *testing.T) {
		h := sleepHarness(t, 0, false)
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.on(func(p *Player) { p.s.Repeat = RepeatOne })
		h.p.StartSleep(SleepTimer{Mode: SleepTracks, N: 2})
		h.wait("timer on", func(p *Player) bool { return p.s.Sleep != nil && p.s.Sleep.Tracks == 2 })
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		loads := h.stream.count("load")
		h.p.Ended()
		h.wait("a held paused", func(p *Player) bool { return h.stream.count("load") == loads+1 && heldAt("a")(p) })
		h.on(func(p *Player) {
			if !p.paused || p.s.Sleep == nil || p.s.Sleep.Tracks != 1 {
				t.Errorf("after first paused end: paused=%v sleep=%+v", p.paused, p.s.Sleep)
			}
		})

		h.p.Ended()
		h.wait("a stopped at timer end", func(p *Player) bool { return noSleep(p) && p.atEnd })
		h.on(func(p *Player) {
			if p.s.Index != 0 || !p.paused || p.s.Playing {
				t.Errorf("after second paused end: index=%d paused=%v playing=%v", p.s.Index, p.paused, p.s.Playing)
			}
		})
	})
}

// TestPausedEndedAfterRemoteResumeAdvances clears paused when an output reports
// it resumed on its own (such as a cast device resumed from its remote), so
// the queue keeps advancing when the track ends or fails.
func TestPausedEndedAfterRemoteResumeAdvances(t *testing.T) {
	t.Run("after pause settles", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Playing(true)
		h.p.Ended()
		h.wait("b playing", playing("b"))
		h.on(func(p *Player) {
			if p.s.Index != 1 || p.atEnd || p.paused {
				t.Errorf("after remote resume end: index=%d atEnd=%v paused=%v", p.s.Index, p.atEnd, p.paused)
			}
		})
	})

	t.Run("without waiting for pause event", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))

		h.p.Pause()
		h.p.Playing(true)
		h.p.Ended()
		h.wait("b playing", playing("b"))
		h.on(func(p *Player) {
			if p.s.Index != 1 || p.atEnd || p.paused {
				t.Errorf("after remote resume end: index=%d atEnd=%v paused=%v", p.s.Index, p.atEnd, p.paused)
			}
		})
	})

	t.Run("with playing false before end", func(t *testing.T) {
		h := newHarness(t, Saved{})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Playing(true)
		h.wait("a resumed", func(p *Player) bool { return p.s.Playing && !p.paused })
		h.ends()
		h.wait("b playing", playing("b"))
	})

	t.Run("stream failure after remote resume", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.streamErr = errors.New("stream expired")
		})
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a playing", playing("a"))
		h.p.Time(42*time.Second, 200*time.Second)
		h.p.Pause()
		h.wait("a paused", func(p *Player) bool { return p.paused && !p.s.Playing })

		h.p.Playing(true)
		h.wait("a resumed", func(p *Player) bool { return p.s.Playing && !p.paused })
		h.p.Error(errors.New("the stream failed"))
		h.wait("b playing", playing("b"))
	})
}
