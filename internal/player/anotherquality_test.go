package player

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// qualityServices are fake services that find an entry's audio in the quality
// chosen as answer tells, once it returns: each search is told on asked.
type qualityServices struct {
	*fakeServices
	asked  chan string
	answer func(ctx context.Context, plays Source) (Source, bool, error)
}

func (s *qualityServices) AnotherQuality(ctx context.Context, t media.Track, plays Source) (Source, bool, error) {
	s.asked <- t.ID
	return s.answer(ctx, plays)
}

// inQuality is plays in another quality.
func inQuality(plays Source, quality string) Source {
	plays.URL = "url:" + plays.Track.ID + "?quality=" + quality
	return plays
}

// newQualityHarness plays a, before b, whose app answers as answer does.
func newQualityHarness(t *testing.T, answer func(ctx context.Context, plays Source) (Source, bool, error), setup ...func(*fakeServices)) (*harness, *qualityServices) {
	t.Helper()
	settles := qualitySettles
	qualitySettles = 0
	t.Cleanup(func() { qualitySettles = settles })
	q := &qualityServices{asked: make(chan string, 9), answer: answer}
	h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { q.fakeServices = f; return q }, setup...)
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	return h, q
}

// searched waits for a search, and for the player to take in its answer.
func (h *harness) searched(q *qualityServices) {
	h.t.Helper()
	select {
	case <-q.asked:
	case <-time.After(5 * time.Second):
		h.t.Fatal("no search")
	}
	h.wait("the end of the search", func(p *Player) bool { return p.requality.cancel == nil })
}

// found counts the entries whose audio was looked for.
func (h *harness) found() int {
	h.svc.mu.Lock()
	defer h.svc.mu.Unlock()
	return len(h.svc.prepared)
}

// TestQualityChosen has the entry that plays go on in the quality the user
// chose, from where it is, playing or paused as it is, and the next one load
// again (#1619).
func TestQualityChosen(t *testing.T) {
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	})
	h.p.Time(42*time.Second, 200*time.Second)
	h.wait("b loaded ahead", func(*Player) bool { return h.stream.count("preload") == 1 })
	h.p.QualityChosen()
	h.wait("a in High", loadedAt(h, "url:yt:a?quality=best", 42, true))
	h.wait("a's source tells it", func(p *Player) bool { return p.s.Source.URL == "url:yt:a?quality=best" && p.s.Playing })
	h.p.Time(43*time.Second, 200*time.Second)
	h.wait("b loaded again", func(*Player) bool { return h.stream.count("preload") == 2 })

	h.p.Toggle()
	h.wait("a paused", func(p *Player) bool { return !p.s.Playing })
	h.p.Time(50*time.Second, 200*time.Second)
	q.answer = func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "saver"), true, nil
	}
	h.p.QualityChosen()
	h.wait("a in data saver, paused", func(*Player) bool { return h.stream.lastLoad() == "load url:yt:a?quality=saver 50s false" })
	if n := h.notices(); len(n) != 0 {
		t.Errorf("it tells %+v", n)
	}
}

// TestQualityStays leaves the entry that plays as it is when it plays in the
// quality chosen already, when it isn't found in it, which a notice tells, and
// in its last seconds; the next one loads again all the same.
func TestQualityStays(t *testing.T) {
	for _, c := range []struct {
		name  string
		at    time.Duration
		other bool
		err   error
	}{
		{name: "in it already", at: 42 * time.Second},
		{name: "not found", at: 42 * time.Second, err: errors.New("YouTube has none")},
		{name: "about to end", at: 190 * time.Second, other: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
				return inQuality(plays, "best"), c.other, c.err
			})
			h.p.Time(c.at, 200*time.Second)
			h.wait("b loaded ahead", func(*Player) bool { return h.stream.count("preload") == 1 })
			h.p.Await()
			found := h.found()
			h.p.QualityChosen()
			h.searched(q)
			h.p.Await()
			cur, _ := h.p.State().Current()
			if n := h.notices(); (len(n) == 1) != (c.err != nil) || c.err != nil && n[0].Message != locales.PlayerQualityStays(cur.Track.Title) {
				t.Errorf("it tells %+v", n)
			}
			if h.on(func(p *Player) {
				if p.s.Source.URL != "url:yt:a" || !p.s.Playing {
					t.Errorf("it plays from %s, %v", p.s.Source.URL, p.s.Playing)
				}
			}); h.stream.count("load") != 1 {
				t.Errorf("the engine loaded %q", h.stream.lastLoad())
			}
			h.p.Time(c.at+time.Second, 200*time.Second)
			h.wait("b found again", func(*Player) bool { return h.found() == found+1 })
		})
	}
}

// TestQualityLeft drops what a search finds once another quality was chosen,
// another entry plays, or another audio track of the video was chosen.
func TestQualityLeft(t *testing.T) {
	for name, leave := range map[string]func(h *harness, q *qualityServices){
		"another quality chosen": func(h *harness, q *qualityServices) {
			h.p.QualityChosen()
			<-q.asked
		},
		"the next entry": func(h *harness, _ *qualityServices) {
			h.p.Next()
			h.wait("b playing", playing("b"))
		},
		"another audio track": func(h *harness, _ *qualityServices) {
			h.p.SetAudioTrack(dubbedTracks[1])
			h.wait("a in Spanish", loadedAt(h, "url:yt:a.es", 42, true))
		},
	} {
		t.Run(name, func(t *testing.T) {
			answers := make(chan Source)
			ended := make(chan error, 9)
			h, q := newQualityHarness(t, func(ctx context.Context, plays Source) (Source, bool, error) {
				select {
				case src := <-answers:
					return src, true, nil
				case <-ctx.Done():
					ended <- ctx.Err()
					return Source{}, false, ctx.Err()
				}
			}, func(f *fakeServices) { f.prepareIn = dubbedIn(f) })
			h.p.Time(42*time.Second, 200*time.Second)
			h.p.QualityChosen()
			<-q.asked
			leave(h, q)
			select {
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Fatal("the search goes on")
			}
			for range 3 {
				h.on(func(*Player) {})
			}
			if n := h.notices(); len(n) != 0 {
				t.Errorf("it tells %+v", n)
			}
			if name == "another quality chosen" {
				answers <- Source{Mode: ModeStream, URL: "url:yt:a?quality=saver"}
				h.wait("a in the last one", loadedAt(h, "url:yt:a?quality=saver", 42, true))
			}
		})
	}
}

// TestQualityAfterCrossfade lets a crossfade under way play out before the
// entry that comes in goes on in another quality.
func TestQualityAfterCrossfade(t *testing.T) {
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	})
	h.on(func(p *Player) { p.crossfading = true })
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	<-q.asked
	h.wait("the answer", func(*Player) bool { return true })
	time.Sleep(2 * fadeCheck)
	if n := h.stream.count("load"); n != 1 {
		t.Fatalf("it cut the crossfade off with %q", h.stream.lastLoad())
	}
	h.on(func(p *Player) { p.crossfading = false })
	h.wait("a in High", loadedAt(h, "url:yt:a?quality=best", 42, true))

	// The next entry, chosen as the crossfade plays out, drops it.
	h.on(func(p *Player) { p.crossfading = true })
	h.p.QualityChosen()
	<-q.asked
	h.wait("the wait for its end", func(p *Player) bool { return p.requality.cancel != nil })
	h.p.Next()
	h.wait("b playing", playing("b"))
	h.on(func(p *Player) { p.crossfading = false })
	time.Sleep(2 * fadeCheck)
	h.p.Await()
	if last := h.stream.lastLoad(); last != "load url:yt:b 0s true" {
		t.Errorf("after the next entry, the engine loaded %q", last)
	}
}

// TestQualityAsItFails leaves an entry whose stream broke off, as its audio in
// the quality chosen was looked for, to the next try, which finds it in that
// quality.
func TestQualityAsItFails(t *testing.T) {
	longWaits(t, 3)
	answers := make(chan struct{})
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		<-answers
		return inQuality(plays, "best"), true, nil
	})
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	<-q.asked
	h.p.Error(errors.New("the stream failed"))
	h.wait("the wait for the next try", func(p *Player) bool { return !p.loaded && p.retry.n == 1 })
	close(answers)
	h.wait("the end of the search", func(p *Player) bool { return p.requality.cancel == nil })
	h.p.Await()
	if n := h.stream.count("load"); n != 1 {
		t.Errorf("the engine loaded %q", h.stream.lastLoad())
	}
}

// TestQualityInSurround has an entry that plays its 5.1 surround audio play on
// in it, and its stereo audio, once 5.1 is off, in the quality chosen.
func TestQualityInSurround(t *testing.T) {
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	},
		func(f *fakeServices) {
			f.settings.Surround = true
			f.prepare = func(t media.Track) (Source, error) { return surroundOf(t), nil }
		})
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	h.searched(q)
	if n := h.stream.count("load"); n != 1 {
		t.Errorf("the engine loaded %q", h.stream.lastLoad())
	}
	h.setSurround(false)
	h.wait("a in stereo", loadedAt(h, "url:yt:a?quality=best", 42, true))
}

// TestQualityChangesSurround has an entry whose audio in the quality chosen has
// no 5.1 surround beside it, as at data saver, go on in stereo at once, and one
// that gains it go on in it once it's ready.
func TestQualityChangesSurround(t *testing.T) {
	h, _ := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		src := inQuality(plays, "saver")
		src.SurroundURL = ""
		return src, true, nil
	}, func(f *fakeServices) {
		f.settings.Surround = true
		f.prepare = func(t media.Track) (Source, error) { return surroundOf(t), nil }
	})
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	h.wait("a in stereo", loadedAt(h, "url:yt:a?quality=saver", 42, true))

	was := qualitySettles
	defer func() { qualitySettles = was }()
	qualitySettles = 0
	r := &readyServices{ready: map[string]bool{}, ended: make(chan struct{})}
	defer close(r.ended)
	h = newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
		r.fakeServices = f
		return readyInQuality{r}
	}, func(f *fakeServices) { f.settings.Surround = true })
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	h.wait("a in Normal", loadedAt(h, "url:yt:a?quality=normal", 42, true))
	h.p.Time(44*time.Second, 200*time.Second)
	r.call(h, 0, "url:yt:a/5.1").answer <- nil
	h.wait("a in 5.1", loadedAt(h, "url:yt:a/5.1", 44, true))
}

// readyInQuality are readyServices that find 5.1 audio in another quality.
type readyInQuality struct{ *readyServices }

func (readyInQuality) AnotherQuality(_ context.Context, t media.Track, plays Source) (Source, bool, error) {
	src := inQuality(plays, "normal")
	src.SurroundURL = surroundOf(t).SurroundURL
	return src, true, nil
}

// TestQualityAtTheSameAddress loads another file anew that has the address of
// the one that plays, and the next entry again, which the engine let go of.
func TestQualityAtTheSameAddress(t *testing.T) {
	answers := make(chan struct{})
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		<-answers
		return plays, true, nil
	})
	h.p.Time(42*time.Second, 200*time.Second)
	h.wait("b loaded ahead", func(*Player) bool { return h.stream.count("preload") == 1 })
	h.p.QualityChosen()
	<-q.asked
	h.p.Time(43*time.Second, 200*time.Second)
	h.wait("b ready again as the search goes on", func(*Player) bool { return h.stream.count("arm") == 2 })
	close(answers)
	h.wait("a loaded anew", func(*Player) bool { return strings.HasPrefix(h.stream.lastLoad(), "load url:yt:a"+retryMark) })
	h.p.Time(44*time.Second, 200*time.Second)
	h.wait("b loaded ahead after it", func(*Player) bool {
		calls := h.stream.copy()
		return slices.Index(calls, "preload url:yt:b") < slices.Index(calls, h.stream.lastLoad()) && calls[len(calls)-2] == "preload url:yt:b"
	})
}

// TestQualityOnceItEnded has a song that ended, with nothing after it, wait in
// the quality chosen since: only the user plays it again.
func TestQualityOnceItEnded(t *testing.T) {
	h, _ := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	}, func(f *fakeServices) { f.settings.Autoplay = false })
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a alone", func(p *Player) bool { return len(p.s.Queue) == 1 && playing("a")(p) })
	h.p.Time(200*time.Second, 200*time.Second)
	h.p.Playing(false)
	h.p.Ended()
	h.wait("the end", func(p *Player) bool { return p.atEnd })
	h.p.QualityChosen()
	h.wait("a in High, waiting", loadedAt(h, "url:yt:a?quality=best", 0, false))
	h.p.Error(errors.New("YouTube refused it"))
	h.wait("a tried again, waiting", func(*Player) bool { return h.stream.count("load") == 4 })
	h.p.Await()
	if s := h.p.State(); s.Playing || s.Loading || !strings.HasSuffix(h.stream.lastLoad(), " 0s false") {
		t.Errorf("it plays again by itself, after %q", h.stream.lastLoad())
	}
	h.p.Toggle()
	h.wait("a again", playing("a"))
	if n := h.stream.count("load"); n != 4 {
		t.Errorf("played again, the engine loaded %q", h.stream.lastLoad())
	}
}

// TestOtherAudioOnceItEnded has a song that ended, with nothing after it, wait
// in the other audio of its own that it loads since.
func TestOtherAudioOnceItEnded(t *testing.T) {
	ended := func(h *harness) {
		h.p.PlayTracks(tracks("a"), 0)
		h.wait("a playing", playing("a"))
		h.p.Time(200*time.Second, 200*time.Second)
		h.p.Playing(false)
		h.p.Ended()
		h.wait("the end", func(p *Player) bool { return p.atEnd })
	}
	waits := func(h *harness, url string) {
		h.t.Helper()
		h.wait("a in "+url, func(*Player) bool { return strings.HasPrefix(h.stream.lastLoad(), "load "+url+" ") })
		h.p.Await()
		if s := h.p.State(); s.Playing || h.stream.lastLoad() != "load "+url+" 0s false" {
			t.Errorf("it plays again by itself, after %q", h.stream.lastLoad())
		}
	}
	t.Run("5.1 turned off", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.settings.Autoplay, f.settings.Surround = false, true
			f.prepare = func(tr media.Track) (Source, error) { return surroundOf(tr), nil }
		})
		ended(h)
		h.setSurround(false)
		waits(h, "url:yt:a")
	})
	t.Run("a dub", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Autoplay, f.prepareIn = false, dubbedIn(f) })
		ended(h)
		h.p.SetAudioTrack(dubbedTracks[1])
		waits(h, "url:yt:a."+dubbedTracks[1].ID)
	})
	t.Run("5.1 ready later", func(t *testing.T) {
		settles := qualitySettles
		qualitySettles = 0
		defer func() { qualitySettles = settles }()
		r := &readyServices{ready: map[string]bool{}, ended: make(chan struct{})}
		defer close(r.ended)
		h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services { r.fakeServices = f; return readyInQuality{r} },
			func(f *fakeServices) { f.settings.Autoplay, f.settings.Surround = false, true })
		ended(h)
		h.p.QualityChosen()
		h.wait("a in Normal, waiting", loadedAt(h, "url:yt:a?quality=normal", 0, false))
		r.call(h, 0, "url:yt:a/5.1").answer <- nil
		waits(h, "url:yt:a/5.1")
	})
}

// TestOtherAudioOnceInterrupted has a song the system paused, as a phone does
// when a USB DAC is unplugged, wait in the other audio of its own that it loads
// since, and as its stream is tried again: it would play from the speaker.
func TestOtherAudioOnceInterrupted(t *testing.T) {
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	})
	interrupted := func() {
		h.t.Helper()
		h.p.Time(42*time.Second, 200*time.Second)
		h.stream.mu.Lock()
		h.stream.paused = true // the engine did
		h.stream.mu.Unlock()
		h.p.Playing(false)
		h.p.Interrupted()
		h.p.Await()
	}
	interrupted()
	h.p.QualityChosen()
	h.searched(q)
	h.p.Await()
	if got := h.stream.lastLoad(); got != "load url:yt:a?quality=best 42s false" || h.p.State().Playing {
		t.Errorf("it goes on with %q, playing %v", got, h.p.State().Playing)
	}

	// Played again, it plays on, and so does what it loads since.
	h.p.Play()
	h.wait("a playing on", func(p *Player) bool { return p.s.Playing && !p.paused })
	interrupted()
	loads := h.stream.count("load")
	h.p.Error(errors.New("the stream broke off"))
	h.wait("a again", func(*Player) bool { return h.stream.count("load") == loads+1 })
	h.p.Await()
	if got := h.stream.lastLoad(); !strings.HasSuffix(got, " 42s false") || h.p.State().Playing {
		t.Errorf("tried again, it goes on with %q, playing %v", got, h.p.State().Playing)
	}
}

// TestQualityInALoop has the part of the song that repeats repeat on, from where
// the song is.
func TestQualityInALoop(t *testing.T) {
	h, _ := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		return inQuality(plays, "best"), true, nil
	})
	h.wait("a sounds", func(p *Player) bool { return p.s.LoopBlock() == LoopAllowed })
	h.p.SetLoop(40*time.Second, 50*time.Second)
	h.wait("the loop", func(*Player) bool { return h.stream.count("loop 40s 50s") == 1 })
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	h.wait("a in High", func(*Player) bool { return h.stream.lastLoad() == "load url:yt:a?quality=best 42s true loop 40s 50s" })
	if s := h.p.State(); !s.Loop.Active() || s.Position.Truncate(time.Second) != 42*time.Second {
		t.Errorf("the loop is %+v, at %v", s.Loop, s.Position)
	}
}

// TestQualityOnADevice leaves a song alone that a cast device took over as its
// audio was looked for.
func TestQualityOnADevice(t *testing.T) {
	answers := make(chan struct{})
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		<-answers
		return inQuality(plays, "best"), true, nil
	})
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	<-q.asked
	h.on(func(p *Player) { p.s.Remote = true })
	close(answers)
	h.wait("the end of the search", func(p *Player) bool { return p.requality.cancel == nil })
	if n := h.stream.count("load"); n != 1 {
		t.Errorf("the device loaded %q", h.stream.lastLoad())
	}
}

// TestQualityAndSurroundTold keeps the 5.1 surround audio YouTube told of as the
// song's audio was looked for.
func TestQualityAndSurroundTold(t *testing.T) {
	answers := make(chan struct{})
	h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) {
		<-answers
		return inQuality(plays, "best"), true, nil
	}, func(f *fakeServices) { f.settings.Surround = true })
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.QualityChosen()
	<-q.asked
	h.p.SurroundFound("url:yt:a", "url:yt:a/5.1")
	h.wait("a in 5.1", loadedAt(h, "url:yt:a/5.1", 42, true))
	close(answers)
	h.wait("a's stereo in High", func(p *Player) bool { return p.s.Source.URL == "url:yt:a?quality=best" })
	h.on(func(p *Player) {
		if p.s.Source.SurroundURL != "url:yt:a/5.1" || !p.inSurround || h.stream.lastLoad() != "load url:yt:a/5.1 42s true" {
			t.Errorf("it plays %+v, after %q", p.s.Source, h.stream.lastLoad())
		}
	})
}

// TestQualityOfOthers searches nothing for what has no other quality: a live
// stream, and what a Spotify device plays.
func TestQualityOfOthers(t *testing.T) {
	for name, prepare := range map[string]func(media.Track) (Source, error){
		"a live stream": func(t media.Track) (Source, error) {
			return Source{Mode: ModeStream, URL: "url:" + t.ID, Live: true, Track: t}, nil
		},
		"a device": func(t media.Track) (Source, error) { return Source{Mode: ModeConnect, Track: t}, nil },
	} {
		t.Run(name, func(t *testing.T) {
			h, q := newQualityHarness(t, func(_ context.Context, plays Source) (Source, bool, error) { return plays, true, nil },
				func(f *fakeServices) { f.prepare = prepare })
			h.p.QualityChosen()
			h.on(func(p *Player) {
				if p.qualitySeq != 0 {
					t.Error("it searches")
				}
			})
			if len(q.asked) > 0 {
				t.Error("it asks for one")
			}
		})
	}
}
