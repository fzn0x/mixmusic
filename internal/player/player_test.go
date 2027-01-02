package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
)

func init() {
	failDelay = 20 * time.Millisecond
	reportEvery = 10 * time.Millisecond
	saveEvery = 10 * time.Millisecond
	saveVolumeAfter = 20 * time.Millisecond
	retryWaits = []time.Duration{time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond}
}

// fakeServices is the app, with YouTube tracks that play as streams.
type fakeServices struct {
	mu       sync.Mutex
	settings settings.Settings
	// prepare, when set, finds how a track plays.
	prepare func(media.Track) (Source, error)
	// prepareIn, when set, finds how a track plays in Prepare and
	// PrepareStream, of their context, which tells the audio track chosen
	// for it (ChosenAudioTrack).
	prepareIn func(context.Context, media.Track) (Source, error)
	// streamErr fails PrepareStream, which streamed counts.
	streamErr error
	streamed  int
	failure   string
	radio     []media.Track
	radioErr  error
	// nextEpisode is what NextEpisode answers, and nextEpisodeErr its
	// failure; nextEpisodeNone answers that the show has no newer one.
	nextEpisode     media.Track
	nextEpisodeNone bool
	nextEpisodeErr  error
	played          []string
	reports         []Now
	volumes         []float64
	saved           []Saved
	prepared        []string
	// preparedNow are the tracks prepared to play now (PlaysNow).
	preparedNow []string
	// reportHook, when set, runs in Report, outside the lock, as the app's
	// waits on the main thread; saveHook runs in SaveQueue before it keeps
	// the queue, as a slow disk.
	reportHook func()
	saveHook   func(Saved)
	// disliked holds the tracks the user dislikes, by ID.
	disliked map[string]bool
	// blocked holds the artists the user blocked (nil blocks nobody).
	blocked *media.Blocklist
}

func newServices() *fakeServices {
	s := settings.Default()
	s.Autoplay = false
	s.Crossfade = 0
	return &fakeServices{settings: s}
}

func streamOf(t media.Track) Source { return Source{Mode: ModeStream, URL: "url:" + t.ID, Track: t} }

func (f *fakeServices) Prepare(ctx context.Context, t media.Track) (Source, error) {
	f.mu.Lock()
	f.prepared = append(f.prepared, t.ID)
	if PlaysNow(ctx) {
		f.preparedNow = append(f.preparedNow, t.ID)
	}
	prepare, prepareIn := f.prepare, f.prepareIn
	f.mu.Unlock()
	switch {
	case prepareIn != nil:
		return prepareIn(ctx, t)
	case prepare != nil:
		return prepare(t)
	}
	return streamOf(t), nil
}

func (f *fakeServices) PrepareStream(ctx context.Context, t media.Track) (Source, error) {
	f.mu.Lock()
	f.streamed++
	err, prepareIn := f.streamErr, f.prepareIn
	f.mu.Unlock()
	switch {
	case err != nil:
		return Source{}, err
	case prepareIn != nil:
		return prepareIn(ctx, t)
	}
	return streamOf(t), nil
}

func (f *fakeServices) StreamFailure(media.Track) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failure == "" {
		return nil
	}
	return errors.New(f.failure)
}

func (f *fakeServices) RecordPlay(t media.Track) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.played = append(f.played, t.ID)
}

func (f *fakeServices) NextEpisode(_ context.Context, _ media.Track) (media.Track, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nextEpisode, f.nextEpisode.ID != "" && !f.nextEpisodeNone, f.nextEpisodeErr
}

func (f *fakeServices) Radio(context.Context, media.Track) ([]media.Track, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.radio, f.radioErr
}

// Skip passes over the tracks the user dislikes, while the settings say so,
// as the app's does.
func (f *fakeServices) Skip(t media.Track) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.blocked.Track(t) {
		return SkipBlocked
	}
	if f.settings.SkipDisliked && f.disliked[t.ID] {
		return SkipDisliked
	}
	return ""
}

func (f *fakeServices) Settings() settings.Settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settings
}

// SaveVolume keeps the volume in the settings, as the app's does.
func (f *fakeServices) SaveVolume(v float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.volumes = append(f.volumes, v)
	f.settings.Volume = v
}

func (f *fakeServices) Report(now Now) {
	f.mu.Lock()
	f.reports = append(f.reports, now)
	hook := f.reportHook
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
}

func (f *fakeServices) SaveQueue(s Saved) {
	f.mu.Lock()
	hook := f.saveHook
	f.mu.Unlock()
	if hook != nil {
		hook(s)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, s)
}

func (f *fakeServices) with(fn func(*fakeServices)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

// fakeStream is the engine: it tells the player it plays as the engine
// does, from within Play and Pause, and that a stream it loaded sounds, as
// its time moves just past where it started, once it first plays it.
type fakeStream struct {
	mu     sync.Mutex
	p      *Player
	calls  []string
	paused bool
	url    string
	// fading holds a crossfade, as the engine does while the next track's
	// audio is late, and fadeAsks counts the player's asks whether it does.
	fading   bool
	fadeAsks int
	// from is where the stream loaded last starts, and fresh is set until
	// it first plays, when it loaded to play. The streams of silent URLs,
	// tried again or not, never sound.
	from   time.Duration
	fresh  bool
	silent map[string]bool
	// ahead is the URL the engine's other deck holds, as Preload loaded it,
	// until Load, Crossfade or Stop let go of it.
	ahead string
}

func (s *fakeStream) record(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, fmt.Sprintf(format, args...))
}

// atSpeed is how the calls of the fake stream tell a speed: by nothing at
// a track's own.
func atSpeed(speed float64) string {
	if speed == 1 {
		return ""
	}
	return fmt.Sprintf(" speed %v", speed)
}

func (s *fakeStream) Load(url string, cue audio.Cue) error {
	loop := ""
	if cue.LoopTo > 0 {
		loop = fmt.Sprintf(" loop %v %v", cue.LoopFrom, cue.LoopTo)
	}
	s.record("load %s %v %v%s%s", url, cue.Start, cue.Autoplay, atSpeed(cue.Speed), loop)
	s.mu.Lock()
	s.url, s.paused, s.ahead = url, true, ""
	s.from, s.fresh = cue.Start, cue.Autoplay
	s.mu.Unlock()
	if cue.Autoplay {
		return s.Play()
	}
	return nil
}

// Preload records a preload of a track the engine's other deck doesn't
// hold, as the engine loads one, and how the deck is armed to follow the
// track that plays, while it is.
func (s *fakeStream) Preload(url string, cue audio.Cue) {
	s.mu.Lock()
	held := s.ahead == url
	s.ahead = url
	s.mu.Unlock()
	if !held {
		s.record("preload %s", url)
	}
	if held || cue.Follow {
		speed, glide := cue.Speed, ""
		if speed == 0 {
			speed = 1 // the track's own, as the engine takes it
		}
		if cue.Glide {
			glide = " glide"
		}
		s.record("arm %s %v%s%s", url, cue.Follow, atSpeed(speed), glide)
	}
}

func (s *fakeStream) Crossfade(url string, d time.Duration, cue audio.Cue) error {
	s.record("crossfade %s %v%s", url, d, atSpeed(cue.Speed))
	s.mu.Lock()
	s.ahead = ""
	s.mu.Unlock()
	return nil
}

// Fading tells a crossfade over by its seconds, as the engine does once
// the next track's audio is there at once, unless the test holds it.
func (s *fakeStream) Fading() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fadeAsks++
	return s.fading
}

func (s *fakeStream) SetSpeed(speed float64) { s.record("set speed %v", speed) }

func (s *fakeStream) Play() error {
	s.record("play")
	s.mu.Lock()
	base, _, _ := strings.Cut(s.url, "?")
	was, fresh, silent, from := s.paused, s.fresh, s.silent[base], s.from
	s.paused, s.fresh = false, false
	s.mu.Unlock()
	if was {
		s.p.Playing(true)
	}
	if fresh && !silent {
		s.p.Time(from+time.Millisecond, 0)
	}
	return nil
}

// silence has the streams of the tracks ids, loaded from now on, never
// sound, as ones YouTube holds back, or that fail before their audio comes.
func (s *fakeStream) silence(ids ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.silent == nil {
		s.silent = map[string]bool{}
	}
	for _, id := range ids {
		s.silent["url:yt:"+id] = true
	}
}

func (s *fakeStream) Pause() {
	s.record("pause")
	s.mu.Lock()
	was := s.paused
	s.paused = true
	s.mu.Unlock()
	if !was {
		s.p.Playing(false)
	}
}

func (s *fakeStream) Stop() {
	s.record("stop")
	s.mu.Lock()
	was := s.paused
	s.paused, s.url, s.ahead = true, "", ""
	s.mu.Unlock()
	if !was {
		s.p.Playing(false)
	}
}

func (s *fakeStream) Unload() {
	s.record("unload")
	s.mu.Lock()
	s.url = ""
	s.mu.Unlock()
}

// sounding is the URL the engine plays, or "".
func (s *fakeStream) sounding() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paused {
		return ""
	}
	return s.url
}

func (s *fakeStream) Seek(t time.Duration) { s.record("seek %v", t) }
func (s *fakeStream) SetVolume(v float64)  { s.record("volume %v", v) }
func (s *fakeStream) lastLoad() string     { return s.last("load") }
func (s *fakeStream) has(call string) bool { return slices.Contains(s.copy(), call) }
func (s *fakeStream) count(pre string) int { return len(s.with(pre)) }
func (s *fakeStream) with(pre string) []string {
	var out []string
	for _, c := range s.copy() {
		if strings.HasPrefix(c, pre) {
			out = append(out, c)
		}
	}
	return out
}

func (s *fakeStream) last(pre string) string {
	w := s.with(pre)
	if len(w) == 0 {
		return ""
	}
	return w[len(w)-1]
}

func (s *fakeStream) copy() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// fakeDevice is a Spotify Connect device, which reports what its commands
// made it play, or what the test sets.
type fakeDevice struct {
	mu      sync.Mutex
	calls   []string
	state   *DeviceState
	playErr error
}

func (d *fakeDevice) record(format string, args ...any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls = append(d.calls, fmt.Sprintf(format, args...))
}

func (d *fakeDevice) Play(_ context.Context, t media.Track, at time.Duration) error {
	d.record("play %s %v", t.ID, at)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.playErr == nil {
		d.state = &DeviceState{Playing: true, Progress: at, Track: &t}
	}
	return d.playErr
}

func (d *fakeDevice) Pause(context.Context) error {
	d.record("pause")
	d.change(func(s *DeviceState) { s.Playing = false })
	return nil
}

func (d *fakeDevice) Resume(context.Context) error {
	d.record("resume")
	d.change(func(s *DeviceState) { s.Playing = true })
	return nil
}

func (d *fakeDevice) Seek(_ context.Context, t time.Duration) error {
	d.record("seek %v", t)
	d.change(func(s *DeviceState) { s.Progress = t })
	return nil
}

// change changes what the device reports, when it plays something.
func (d *fakeDevice) change(fn func(*DeviceState)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state != nil {
		st := *d.state
		fn(&st)
		d.state = &st
	}
}

// set sets what the device reports.
func (d *fakeDevice) set(s *DeviceState) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state = s
}

func (d *fakeDevice) SetVolume(_ context.Context, v float64) error {
	d.record("volume %v", v)
	return nil
}

func (d *fakeDevice) State(context.Context) (*DeviceState, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state, nil
}

func (d *fakeDevice) has(call string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Contains(d.calls, call)
}

type harness struct {
	t      *testing.T
	p      *Player
	svc    *fakeServices
	stream *fakeStream
	device *fakeDevice
	mu     sync.Mutex
	notes  []Notice
}

func newHarness(t *testing.T, saved Saved, setup ...func(*fakeServices)) *harness {
	t.Helper()
	return newHarnessWith(t, saved, func(f *fakeServices) Services { return f }, setup...)
}

// newHarnessWith is newHarness, whose player has the services svc makes of
// the fake ones.
func newHarnessWith(t *testing.T, saved Saved, svc func(*fakeServices) Services, setup ...func(*fakeServices)) *harness {
	t.Helper()
	h := &harness{t: t, svc: newServices(), stream: &fakeStream{}, device: &fakeDevice{}}
	for _, fn := range setup {
		fn(h.svc)
	}
	h.p = New(svc(h.svc), h.stream, h.device, saved)
	h.stream.p = h.p
	h.p.Notices(func(n Notice) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.notes = append(h.notes, n)
	})
	t.Cleanup(h.p.Close)
	return h
}

func (h *harness) notices() []Notice {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.notes)
}

// wait waits until ok, which runs on the player's goroutine.
func (h *harness) wait(what string, ok func(*Player) bool) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		done := make(chan bool)
		h.p.do(func() { done <- ok(h.p) })
		if <-done {
			return
		}
		if time.Now().After(deadline) {
			h.device.mu.Lock()
			device := slices.Clone(h.device.calls)
			h.device.mu.Unlock()
			h.t.Fatalf("%s didn't happen; the stream did %q, the device %q", what, h.stream.copy(), device)
		}
		time.Sleep(time.Millisecond)
	}
}

// on runs fn on the player's goroutine, and waits for it.
func (h *harness) on(fn func(*Player)) {
	done := make(chan struct{})
	h.p.do(func() {
		fn(h.p)
		close(done)
	})
	<-done
}

// published waits until the player published the state that the work
// queued before it left. on returns once its function ran, a moment before
// the player publishes after it, and Flush counts that publish as a change.
func (h *harness) published() {
	h.t.Helper()
	version := func() uint64 {
		h.p.mu.Lock()
		defer h.p.mu.Unlock()
		return h.p.version
	}
	var before uint64
	h.on(func(*Player) { before = version() })
	deadline := time.Now().Add(5 * time.Second)
	for version() <= before {
		if time.Now().After(deadline) {
			h.t.Fatal("the player didn't publish")
		}
		time.Sleep(time.Millisecond)
	}
}

func track(id string, artist ...string) media.Track {
	t := media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: "Song " + id, DurationMs: 200000}
	for _, a := range artist {
		t.Artists = append(t.Artists, media.Ref{Name: a})
	}
	return t
}

func tracks(ids ...string) []media.Track {
	out := make([]media.Track, len(ids))
	for i, id := range ids {
		out[i] = track(id, "Artist "+id)
	}
	return out
}

// playing is the track id playing, once loaded: until then nothing
// plays.
func playing(id string) func(*Player) bool {
	return func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == "yt:"+id && p.s.Playing && !p.s.Buffering &&
			p.s.Source != nil && p.s.Source.Track.ID == cur.Track.ID
	}
}

func TestPlayTracks(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c"), 1)
	h.wait("b playing", playing("b"))
	if got := h.stream.lastLoad(); got != "load url:yt:b 0s true" {
		t.Errorf("loaded %q", got)
	}
	s := h.p.State()
	if len(s.Queue) != 3 || s.Index != 1 || s.Buffering || s.Source == nil || s.Source.URL != "url:yt:b" {
		t.Errorf("state %+v", s)
	}
	h.svc.with(func(f *fakeServices) {
		last := f.reports[len(f.reports)-1]
		if last.Track == nil || last.Track.ID != "yt:b" || !last.Playing {
			t.Errorf("reported %+v", last)
		}
	})
}

func TestTransport(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	h.p.Toggle()
	h.wait("pausing", func(p *Player) bool { return !p.s.Playing })
	h.p.Toggle()
	h.wait("playing again", playing("a"))
	if n := h.stream.count("load"); n != 1 {
		t.Errorf("playing again loaded the track %d times", n)
	}

	h.p.Next()
	h.wait("b playing", playing("b"))
	// Early in a track, Previous goes to the one before.
	h.p.Previous()
	h.wait("a playing", playing("a"))
	// Later in it, to its start.
	h.p.Time(10*time.Second, 200*time.Second)
	h.p.Previous()
	h.wait("a back at 0", func(p *Player) bool { return p.s.Position == 0 })
	if !h.stream.has("seek 0s") {
		t.Error("Previous didn't seek to the start")
	}

	h.p.Seek(500 * time.Second)
	h.wait("seeking to the end", func(p *Player) bool { return p.s.Position == 200*time.Second })
	h.p.Seek(-time.Second)
	h.wait("seeking to 0", func(p *Player) bool { return p.s.Position == 0 })

	// ToggleOnce takes two presses at once as one.
	h.p.ToggleOnce()
	h.p.ToggleOnce()
	h.wait("pausing", func(p *Player) bool { return !p.s.Playing })
	time.Sleep(50 * time.Millisecond)
	h.on(func(p *Player) {
		if p.s.Playing {
			t.Error("the second toggle played again")
		}
	})
}

// TestSwitchSilences stops the track that played as soon as another is
// chosen, while the other's stream is found, and when it can't be.
func TestSwitchSilences(t *testing.T) {
	// b shows its error for failDelay before c plays: 20 ms, less than
	// wait can take between two looks on a busy runner. Restored after the
	// player closes, as cleanups run last registered first.
	delay := failDelay
	failDelay = 500 * time.Millisecond
	t.Cleanup(func() { failDelay = delay })
	found := make(chan struct{})
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(t media.Track) (Source, error) {
			if t.ID == "yt:b" {
				<-found
				return Source{}, errors.New("offline.")
			}
			return streamOf(t), nil
		}
	})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.p.Next()
	h.wait("b chosen", func(p *Player) bool { return p.s.Index == 1 })
	if got := h.stream.sounding(); got != "" {
		close(found)
		t.Fatalf("%s still plays while b is found", got)
	}
	h.on(func(p *Player) {
		if !p.s.Buffering || p.s.Position != 0 {
			t.Errorf("finding b: buffering %v, position %v", p.s.Buffering, p.s.Position)
		}
	})
	close(found)
	h.wait("b failing", func(p *Player) bool { return p.s.Error != "" })
	if got := h.stream.sounding(); got != "" {
		t.Errorf("%s plays under b's error", got)
	}
	h.wait("c playing", playing("c"))
}

// TestLoadingPlays has a track that loads play: it can't be paused or moved
// meanwhile, only left for another track.
func TestLoadingPlays(t *testing.T) {
	// a is found once released.
	loading := func(t *testing.T) (*harness, func()) {
		found := make(chan struct{})
		release := sync.OnceFunc(func() { close(found) })
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.prepare = func(t media.Track) (Source, error) {
				if t.ID == "yt:a" {
					<-found
				}
				return streamOf(t), nil
			}
		})
		t.Cleanup(release)
		h.p.PlayTracks(tracks("a", "b"), 0)
		h.wait("a loading", func(p *Player) bool { return p.s.Index == 0 && p.s.Loading })
		return h, release
	}

	t.Run("no pause", func(t *testing.T) {
		h, release := loading(t)
		h.p.Toggle()
		h.p.Pause()
		h.p.Play()
		h.p.ToggleOnce()
		// Nor does a seek move where it plays from.
		h.p.Seek(30 * time.Second)
		h.on(func(p *Player) {
			if !p.s.Loading || p.s.Index != 0 {
				t.Errorf("after the presses: loading %v, index %d", p.s.Loading, p.s.Index)
			}
		})
		if h.stream.has("pause") {
			t.Errorf("the load was paused: %q", h.stream.copy())
		}
		release()
		h.wait("a playing", playing("a"))
		if got := h.stream.lastLoad(); got != "load url:yt:a 0s true" {
			t.Errorf("loaded %q", got)
		}
		if h.p.State().Loading {
			t.Error("still loading once it plays")
		}
		// Once it plays, it pauses.
		h.p.Toggle()
		h.wait("pausing", func(p *Player) bool { return !p.s.Playing })
	})

	t.Run("another track", func(t *testing.T) {
		h, release := loading(t)
		h.p.Next()
		h.wait("b playing", playing("b"))
		release()
		time.Sleep(20 * time.Millisecond)
		h.on(func(p *Player) {
			if cur, _ := p.s.Current(); cur.Track.ID != "yt:b" || h.stream.lastLoad() != "load url:yt:b 0s true" {
				t.Errorf("a, found late, took over: %q", h.stream.copy())
			}
		})
	})

	t.Run("failing", func(t *testing.T) {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.prepare = func(media.Track) (Source, error) { return Source{}, errors.New("offline.") }
		})
		h.p.PlayTracks(tracks("a"), 0)
		h.wait("a failing", func(p *Player) bool { return p.s.Error != "" })
		if h.p.State().Loading {
			t.Error("still loading once it failed")
		}
	})
}

// TestLoadingUntilItSounds has a stream the engine plays load until its time
// moves: the engine tells it plays as soon as it holds the stream, and
// YouTube may hold back its audio for seconds.
func TestLoadingUntilItSounds(t *testing.T) {
	h := newHarness(t, Saved{})
	h.stream.silence("a")
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a in the engine", func(p *Player) bool { return p.loaded && p.s.Playing })
	// The engine tells where the stream opens: it isn't heard yet.
	h.p.Time(0, 200*time.Second)
	h.p.Toggle()
	h.p.Seek(30 * time.Second)
	h.on(func(p *Player) {
		if !p.s.Loading || !p.s.Buffering || !p.s.Playing || p.s.Position != 0 {
			t.Errorf("before it sounds: loading %v, buffering %v, playing %v, at %v", p.s.Loading, p.s.Buffering, p.s.Playing, p.s.Position)
		}
	})
	if h.stream.has("pause") || h.stream.has("seek 30s") {
		t.Errorf("paused or moved before it sounds: %q", h.stream.copy())
	}
	h.svc.with(func(f *fakeServices) {
		if last := f.reports[len(f.reports)-1]; !last.Loading {
			t.Errorf("reported as %+v before it sounds", last)
		}
	})
	h.p.Time(250*time.Millisecond, 200*time.Second)
	h.wait("a sounding", func(p *Player) bool { return p.s.Playing && !p.s.Loading && !p.s.Buffering })
	h.svc.with(func(f *fakeServices) {
		if last := f.reports[len(f.reports)-1]; !last.Playing || last.Loading {
			t.Errorf("reported as %+v once it sounds", last)
		}
	})
	h.p.Seek(30 * time.Second)
	h.wait("moved", func(*Player) bool { return h.stream.has("seek 30s") })
	h.p.Toggle()
	h.wait("pausing", func(p *Player) bool { return !p.s.Playing })
}

func TestEnd(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Ended()
	h.wait("b playing", playing("b"))
	// The end of the queue stops there.
	h.p.Ended()
	h.wait("stopping", func(p *Player) bool { return !p.s.Playing && p.s.Position == 0 && p.s.Index == 1 })
	// Play then plays that track again, from its start, which the engine,
	// having ended it, goes to once seeked.
	h.p.Play()
	h.wait("b again from its start", func(*Player) bool {
		calls := h.stream.copy()
		n := len(calls)
		return n >= 2 && calls[n-2] == "seek 0s" && calls[n-1] == "play"
	})

	h.on(func(p *Player) { p.s.Repeat = RepeatAll })
	h.p.Ended()
	h.wait("a playing again", playing("a"))

	h.on(func(p *Player) { p.s.Repeat = RepeatOne })
	loads := h.stream.count("load")
	h.p.Ended()
	h.wait("a once more", func(p *Player) bool { return h.stream.count("load") == loads+1 })
	h.on(func(p *Player) {
		if p.s.Index != 0 {
			t.Errorf("repeat one moved to %d", p.s.Index)
		}
	})
	// A skip moves on even when repeating one.
	h.p.Next()
	h.wait("b playing", playing("b"))
}

// TestEndReportsLoading tells the app of the next track as loading, not
// paused, when one ends: the engine pauses at the end of a track before it
// tells of the end.
func TestEndReportsLoading(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Playing(false)
	h.p.Ended()
	h.wait("b playing", playing("b"))
	h.svc.with(func(f *fakeServices) {
		var b []Now
		for _, r := range f.reports {
			if r.Track != nil && r.Track.ID == "yt:b" {
				b = append(b, r)
			}
		}
		if len(b) < 2 || b[0].Playing || !b[0].Loading {
			t.Fatalf("b was reported as %+v", b)
		}
		if last := b[len(b)-1]; !last.Playing || last.Loading {
			t.Errorf("b playing was reported as %+v", last)
		}
	})
}

// TestFailureReports tells the app that a track that failed doesn't load
// any more.
func TestFailureReports(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(media.Track) (Source, error) { return Source{}, errors.New("offline.") }
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a failing", func(p *Player) bool { return p.s.Error != "" })
	h.svc.with(func(f *fakeServices) {
		n := len(f.reports)
		if n < 2 || !f.reports[n-2].Loading {
			t.Fatalf("a loading wasn't reported: %+v", f.reports)
		}
		if last := f.reports[n-1]; last.Track == nil || last.Track.ID != "yt:a" || last.Playing || last.Loading {
			t.Errorf("a failing was reported as %+v", last)
		}
	})
}

// TestPlayID plays the entry of the queue a deep link names, and tells
// why one the queue doesn't hold doesn't play.
func TestPlayID(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.PlayID("yt:b")
	h.wait("b playing", playing("b"))
	h.p.PlayID("yt:z")
	h.wait("the notice", func(*Player) bool {
		n := h.notices()
		return len(n) == 1 && strings.Contains(n[0].Message, "album or playlist")
	})
}

func TestRepeatAllPrevious(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	h.p.CycleRepeat()
	h.p.Previous()
	h.wait("c playing", playing("c"))
	h.p.CycleRepeat()
	h.p.CycleRepeat()
	h.wait("repeat off", func(p *Player) bool { return p.s.Repeat == RepeatOff })
}

func TestAutoplay(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.settings.Autoplay = true
		f.radio = []media.Track{
			track("a", "Artist a"), // queued
			{ID: "yt:av", Title: "Song a (Official Video)", Artists: []media.Ref{{Name: "Artist a"}}, Video: true}, // the same song
			track("x", "X"),
			{ID: "yt:xv", Title: "Song x [Official Music Video]", Artists: []media.Ref{{Name: "X"}}, Video: true},
			track("y", "Y"),
		}
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Ended()
	h.wait("x playing", playing("x"))
	s := h.p.State()
	var ids []string
	for _, it := range s.Queue {
		ids = append(ids, it.Track.ID)
		if it.Track.ID != "yt:a" && !it.Radio {
			t.Errorf("%s isn't marked as the radio's", it.Track.ID)
		}
	}
	if !slices.Equal(ids, []string{"yt:a", "yt:x", "yt:y"}) {
		t.Errorf("queue %v", ids)
	}
	// Enqueued tracks go before the radio's.
	h.p.Enqueue(tracks("e"))
	h.wait("e queued", func(p *Player) bool { return len(p.s.Queue) == 4 })
	if s := h.p.State(); s.Queue[2].Track.ID != "yt:e" {
		t.Errorf("enqueued at %v", s.Queue)
	}
}

func TestRadioTracks(t *testing.T) {
	queued := []media.Track{{ID: "yt:1", Title: "Blue", Artists: []media.Ref{{Name: "Ann"}}}}
	found := []media.Track{
		{ID: "yt:1", Title: "Blue", Artists: []media.Ref{{Name: "Ann"}}},
		{ID: "yt:2", Title: "Blue (Lyrics)", Artists: []media.Ref{{Name: "ANN"}}},
		{ID: "yt:3v", Title: "Red (Official Video)", Artists: []media.Ref{{Name: "Bo"}}, Video: true},
		{ID: "yt:3", Title: "Red", Artists: []media.Ref{{Name: "Bo"}}},
		{ID: "yt:4", Title: "Green (Live)", Artists: []media.Ref{{Name: "Cy"}}},
		// An upload with no song, as a type beat or a cover.
		{ID: "yt:5v", Title: `Indie Pop Type Beat - "Nighttime"`, Artists: []media.Ref{{Name: "Pacific"}}, Video: true},
	}
	ids := func(ts []media.Track) []string {
		var out []string
		for _, tr := range ts {
			out = append(out, tr.ID)
		}
		return out
	}
	// The song over its video, in the radio's order; a live version stays,
	// and no video does.
	if got := ids(RadioTracks(found, queued)); !slices.Equal(got, []string{"yt:3", "yt:4"}) {
		t.Errorf("kept %v", got)
	}
	if a, b := SongKey(found[0]), SongKey(found[1]); a != b {
		t.Errorf("song keys %q and %q", a, b)
	}
	// A radio of videos only: its videos, but those of songs queued.
	videos := []media.Track{
		{ID: "yt:6v", Title: "Blue (Official Video)", Artists: []media.Ref{{Name: "Ann"}}, Video: true},
		{ID: "yt:7v", Title: "Grey (Official Video)", Artists: []media.Ref{{Name: "Di"}}, Video: true},
		{ID: "yt:7w", Title: "Grey (Lyric Video)", Artists: []media.Ref{{Name: "Di"}}, Video: true},
	}
	if got := ids(RadioTracks(videos, queued)); !slices.Equal(got, []string{"yt:7v"}) {
		t.Errorf("of videos only, kept %v", got)
	}
	// A radio whose songs are all queued: its videos, rather than nothing.
	if got := ids(RadioTracks(append(found[:2:2], videos...), queued)); !slices.Equal(got, []string{"yt:7v"}) {
		t.Errorf("with its songs queued, kept %v", got)
	}
}

func TestStreamError(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.failure = "YouTube refused it" })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(42*time.Second, 200*time.Second)
	h.stream.silence("a")
	// Each error plays the stream again where it was, as many times as
	// there are waits, while it doesn't hold.
	useRetries(t, h, "a", 0)
	if got := h.stream.lastLoad(); !strings.HasSuffix(got, " 42s true") {
		t.Errorf("retried with %q", got)
	}
	// The next fails, with why the stream tells, and moves on.
	h.p.Error(errors.New("the stream failed"))
	h.wait("b playing", playing("b"))
	n := h.notices()
	if len(n) != 1 || n[0].Message != "Couldn't play Song a: YouTube refused it" || !n[0].Error {
		t.Errorf("notices %+v", n)
	}
}

func TestFailuresStop(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(media.Track) (Source, error) { return Source{}, errors.New("offline.") }
	})
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	h.wait("three failures", func(p *Player) bool { return p.failures == maxFailures })
	time.Sleep(10 * failDelay)
	h.on(func(p *Player) {
		if p.s.Index != 2 || p.s.Playing || p.s.Error != "offline." {
			t.Errorf("after three failures: index %d, playing %v, error %q", p.s.Index, p.s.Playing, p.s.Error)
		}
	})
	n := h.notices()
	if len(n) != 3 || n[2].Message != "Couldn't play Song c: offline. Stopped, as 3 tracks in a row couldn't play" {
		t.Errorf("notices %+v", n)
	}
	// Play tries the track again.
	h.svc.with(func(f *fakeServices) { f.prepare = nil })
	h.p.Play()
	h.wait("c playing", playing("c"))
}

// TestFailuresStopInTheEngine stops after maxFailures tracks whose streams
// failed in the engine, which tells the time while a stream opens.
func TestFailuresStopInTheEngine(t *testing.T) {
	h := newHarness(t, Saved{})
	h.stream.silence("a", "b", "c")
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	for i, id := range []string{"a", "b", "c"} {
		h.wait(id+" loaded", func(p *Player) bool { return p.s.Index == i && p.loaded && p.s.Error == "" })
		h.p.Time(0, 0)
		h.p.Error(errors.New("the stream failed"))
		h.wait(id+" tried", func(p *Player) bool { return h.stream.count("load url:yt:"+id+"?retry=") == 1 && p.loaded })
		h.p.Time(0, 0)
		h.p.Error(errors.New("the stream failed"))
	}
	h.wait("three failures", func(p *Player) bool { return p.failures == maxFailures })
	time.Sleep(10 * failDelay)
	h.on(func(p *Player) {
		if p.s.Index != 2 || p.s.Playing {
			t.Errorf("after three failures: index %d, playing %v", p.s.Index, p.s.Playing)
		}
	})
}

func TestProgress(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Crossfade = 5 })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(p *Player) bool { return h.stream.has("preload url:yt:b") })
	played := func() []string {
		var out []string
		h.svc.with(func(f *fakeServices) { out = slices.Clone(f.played) })
		return out
	}
	h.p.Time(31*time.Second, 200*time.Second)
	h.wait("a counted", func(p *Player) bool { return slices.Equal(played(), []string{"yt:a"}) })
	// Once.
	h.p.Time(35*time.Second, 200*time.Second)
	h.on(func(*Player) {})
	time.Sleep(20 * time.Millisecond)
	if got := played(); !slices.Equal(got, []string{"yt:a"}) {
		t.Errorf("played %v", got)
	}
	h.p.Time(196*time.Second, 200*time.Second)
	h.wait("b crossfading in", playing("b"))
	if got := h.stream.last("crossfade"); got != "crossfade url:yt:b 5s" {
		t.Errorf("crossfaded %q", got)
	}
	if got := h.stream.count("load"); got != 1 {
		t.Errorf("%d loads", got)
	}
}

func TestNextTrackFoundAtStart(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	prepared := func() []string {
		var out []string
		h.svc.with(func(f *fakeServices) { out = slices.Clone(f.prepared) })
		return out
	}
	h.p.Time(1500*time.Millisecond, 200*time.Second)
	h.wait("b prepared", func(*Player) bool { return slices.Contains(prepared(), "yt:b") })
	// Once, and without its audio yet.
	h.p.Time(2500*time.Millisecond, 200*time.Second)
	h.on(func(*Player) {})
	if got := prepared(); !slices.Equal(got, []string{"yt:a", "yt:b"}) || h.stream.count("preload") != 0 {
		t.Errorf("prepared %v, %d preloads", got, h.stream.count("preload"))
	}
	h.p.Time(11*time.Second, 200*time.Second)
	h.wait("b preloaded", func(*Player) bool { return h.stream.has("preload url:yt:b") })
}

func TestSlowStartLogged(t *testing.T) {
	var logs strings.Builder
	var mu sync.Mutex
	log.SetOutput(writerFunc(func(b []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logs.Write(b)
	}))
	// The quick start takes the harness's polls too, which can last a tenth
	// of a second on a busy machine: slowStart leaves it room.
	saved := slowStart
	slowStart = 500 * time.Millisecond
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		slowStart = saved
	})
	logged := func() string {
		mu.Lock()
		defer mu.Unlock()
		return logs.String()
	}

	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.prepare = func(t media.Track) (Source, error) {
			if t.ID == "yt:a" {
				time.Sleep(600 * time.Millisecond)
			}
			return streamOf(t), nil
		}
	})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Time(250*time.Millisecond, 200*time.Second)
	h.p.Time(500*time.Millisecond, 200*time.Second)
	h.on(func(*Player) {})
	if got := logged(); strings.Count(got, "yt:a started") != 1 || !strings.Contains(got, "after it was asked to play") {
		t.Errorf("log:\n%s", got)
	}
	h.p.Next()
	h.wait("b playing", playing("b"))
	h.p.Time(250*time.Millisecond, 200*time.Second)
	h.on(func(*Player) {})
	if got := logged(); strings.Contains(got, "yt:b") {
		t.Errorf("a quick start logged:\n%s", got)
	}
}

// writerFunc is an io.Writer of a function.
type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }

func TestShortTrackCounts(t *testing.T) {
	h := newHarness(t, Saved{})
	short := track("s", "S")
	short.DurationMs = 40000
	h.p.PlayTracks([]media.Track{short}, 0)
	h.wait("s playing", playing("s"))
	h.p.Time(21*time.Second, 40*time.Second)
	h.wait("s counted", func(p *Player) bool { return p.counted != "" })
}

func TestQueue(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b", "c"), 1)
	h.wait("b playing", playing("b"))
	ids := func() []string {
		var out []string
		for _, it := range h.p.State().Queue {
			out = append(out, strings.TrimPrefix(it.Track.ID, "yt:"))
		}
		return out
	}
	h.p.PlayNext(tracks("n"))
	h.p.Enqueue(tracks("e"))
	h.on(func(*Player) {})
	if got := ids(); !slices.Equal(got, []string{"a", "b", "n", "c", "e"}) {
		t.Fatalf("queue %v", got)
	}
	h.p.RemoveAt(1) // the current one stays
	h.p.RemoveAt(0)
	h.on(func(p *Player) {
		if p.s.Index != 0 {
			t.Errorf("index %d after removing the one before", p.s.Index)
		}
	})
	if got := ids(); !slices.Equal(got, []string{"b", "n", "c", "e"}) {
		t.Fatalf("queue %v", got)
	}
	h.p.Move(0, 3)
	h.on(func(p *Player) {
		if p.s.Index != 3 {
			t.Errorf("the current track moved to %d", p.s.Index)
		}
	})
	if got := ids(); !slices.Equal(got, []string{"n", "c", "e", "b"}) {
		t.Fatalf("queue %v", got)
	}
	h.p.Move(3, 1)
	h.p.ClearUpcoming()
	h.on(func(*Player) {})
	if got := ids(); !slices.Equal(got, []string{"n", "b"}) {
		t.Fatalf("queue %v", got)
	}
}

// sameSet reports whether a and b hold the same ids, in any order.
func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func TestShuffle(t *testing.T) {
	h := newHarness(t, Saved{})
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	h.p.PlayTracks(tracks(ids...), 2)
	h.wait("c playing", playing("c"))
	order := func() []string {
		var out []string
		for _, it := range h.p.State().Queue {
			out = append(out, strings.TrimPrefix(it.Track.ID, "yt:"))
		}
		return out
	}
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	// a and b haven't played: they are shuffled in after c.
	got := order()
	if got[0] != "c" || !sameSet(got[1:], []string{"a", "b", "d", "e", "f", "g", "h"}) {
		t.Errorf("shuffled %v", got)
	}
	h.p.Enqueue(tracks("z"))
	h.p.SetShuffle(false)
	h.on(func(p *Player) {
		if cur, _ := p.s.Current(); cur.Track.ID != "yt:c" {
			t.Errorf("unshuffling moved the current track to %d", p.s.Index)
		}
	})
	// The order comes back, with what was added since at its end.
	if got := order(); !slices.Equal(got, append(slices.Clone(ids), "z")) {
		t.Errorf("unshuffled %v", got)
	}
	// A list played shuffled starts with its chosen track.
	h.p.SetShuffle(true)
	h.p.PlayTracks(tracks(ids...), 5)
	h.wait("f playing", playing("f"))
	if got := order(); got[0] != "f" || len(got) != len(ids) {
		t.Errorf("played shuffled: %v", got)
	}
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	if got := order(); !slices.Equal(got, ids) {
		t.Errorf("unshuffled %v", got)
	}
}

// queueIDs is the ids of the queue, without "yt:"; the radio's end in "*".
func queueIDs(s State) []string {
	var out []string
	for _, it := range s.Queue {
		id := strings.TrimPrefix(it.Track.ID, "yt:")
		if it.Radio {
			id += "*"
		}
		out = append(out, id)
	}
	return out
}

// current is the id of the current track, without "yt:".
func current(s State) string {
	cur, _ := s.Current()
	return strings.TrimPrefix(cur.Track.ID, "yt:")
}

// next skips to the next track and waits for it to play.
func (h *harness) next() {
	h.t.Helper()
	h.p.Next()
	h.on(func(*Player) {})
	h.wait("the next track playing", playing(current(h.p.State())))
}

// TestShuffleMidList shuffles a list started in its middle: what comes
// before the chosen track hasn't played, and is shuffled in.
func TestShuffleMidList(t *testing.T) {
	h := newHarness(t, Saved{})
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	h.p.PlayTracks(tracks(ids...), 5)
	h.wait("f playing", playing("f"))
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	s := h.p.State()
	got := queueIDs(s)
	if s.Index != 0 || got[0] != "f" || !sameSet(got[1:], []string{"a", "b", "c", "d", "e", "g", "h", "i", "j"}) {
		t.Fatalf("shuffled %v at %d", got, s.Index)
	}
	// The current track comes first now: Previous starts it again, where it
	// played the list's track before it.
	h.p.Previous()
	h.on(func(p *Player) {
		if current(p.s) != "f" || !h.stream.has("seek 0s") {
			t.Errorf("Previous went to %s: %q", current(p.s), h.stream.copy())
		}
	})
	// Played to its end, the queue plays every track once.
	heard := []string{"f"}
	for range 9 {
		h.next()
		heard = append(heard, current(h.p.State()))
	}
	if !sameSet(heard, ids) {
		t.Errorf("heard %v", heard)
	}
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	if s := h.p.State(); !slices.Equal(queueIDs(s), ids) || current(s) != heard[9] {
		t.Errorf("unshuffled %v, on %s", queueIDs(s), current(s))
	}
}

// TestShuffleKeepsWhatPlayed keeps what played before the current track,
// for Previous, and shuffles the rest after it.
func TestShuffleKeepsWhatPlayed(t *testing.T) {
	h := newHarness(t, Saved{})
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	h.p.PlayTracks(tracks(ids...), 0)
	h.wait("a playing", playing("a"))
	h.next()
	h.next()
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	s := h.p.State()
	got := queueIDs(s)
	if s.Index != 2 || !slices.Equal(got[:3], []string{"a", "b", "c"}) || !sameSet(got[3:], ids[3:]) {
		t.Fatalf("shuffled %v at %d", got, s.Index)
	}
	h.p.Previous()
	h.wait("b playing", playing("b"))
}

// TestShuffleRadioLast shuffles the user's own tracks before the radio's,
// keeps what they add while shuffled before the radio's too, and puts it
// all back where it was added when shuffle turns off.
func TestShuffleRadioLast(t *testing.T) {
	radio := []string{"r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8"}
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.settings.Autoplay = true
		for _, id := range radio {
			f.radio = append(f.radio, track(id, "Radio "+id))
		}
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.p.Ended()
	h.wait("r1 playing", playing("r1"))
	h.p.Enqueue(tracks("e1", "e2", "e3"))
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	got := queueIDs(h.p.State())
	if !slices.Equal(got[:2], []string{"a", "r1*"}) || !sameSet(got[2:5], []string{"e1", "e2", "e3"}) ||
		!sameSet(got[5:], []string{"r2*", "r3*", "r4*", "r5*", "r6*", "r7*", "r8*"}) {
		t.Fatalf("shuffled %v", got)
	}
	h.p.Enqueue(tracks("z"))
	h.p.PlayNext(tracks("n"))
	h.on(func(*Player) {})
	got = queueIDs(h.p.State())
	if got[2] != "n" || got[6] != "z" {
		t.Errorf("added while shuffled: %v", got)
	}
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	want := []string{"a", "r1*", "n", "e1", "e2", "e3", "z", "r2*", "r3*", "r4*", "r5*", "r6*", "r7*", "r8*"}
	if s := h.p.State(); !slices.Equal(queueIDs(s), want) || current(s) != "r1" {
		t.Errorf("unshuffled %v, on %s", queueIDs(s), current(s))
	}
}

// TestShuffleRepeatAll repeats a list started in its middle and shuffled:
// all of it plays in that order, pass after pass, and what came before the
// chosen track doesn't come back in the list's order.
func TestShuffleRepeatAll(t *testing.T) {
	h := newHarness(t, Saved{})
	ids := []string{"a", "b", "c", "d", "e", "f"}
	h.p.PlayTracks(tracks(ids...), 3)
	h.wait("d playing", playing("d"))
	h.p.CycleRepeat()
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	order := queueIDs(h.p.State())
	var heard []string
	for range 2 * len(ids) {
		heard = append(heard, current(h.p.State()))
		h.p.Ended()
		h.on(func(*Player) {})
		h.wait("the next track playing", playing(current(h.p.State())))
	}
	if order[0] != "d" || !slices.Equal(heard[:6], order) || !slices.Equal(heard[6:], order) {
		t.Errorf("queue %v, heard %v", order, heard)
	}
}

// TestShuffleRestart keeps the order to put back, the radio's tracks and
// what hasn't played across a restart.
func TestShuffleRestart(t *testing.T) {
	h := newHarness(t, Saved{})
	ids := []string{"a", "b", "c", "d", "e", "f"}
	h.p.PlayTracks(tracks(ids...), 3)
	h.wait("d playing", playing("d"))
	h.p.SetShuffle(true)
	var saved Saved
	h.wait("the queue saved shuffled", func(*Player) bool {
		saved = h.lastSaved()
		return saved.Shuffle && len(saved.Order) == len(ids)
	})
	// Through queue.json.
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var back Saved
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back.Radio = []int{len(back.Tracks) - 1} // as if the last were the radio's
	r := newHarness(t, back)
	s := r.p.State()
	if !s.Shuffle || current(s) != "d" || !s.Queue[len(s.Queue)-1].Radio {
		t.Fatalf("restored %v, shuffle %v", queueIDs(s), s.Shuffle)
	}
	r.p.SetShuffle(false)
	r.on(func(*Player) {})
	s = r.p.State()
	plain := make([]string, len(s.Queue))
	for i, it := range s.Queue {
		plain[i] = strings.TrimPrefix(it.Track.ID, "yt:")
	}
	if !slices.Equal(plain, ids) || current(s) != "d" {
		t.Errorf("unshuffled after a restart: %v, on %s", queueIDs(s), current(s))
	}

	// A list started in its middle and kept unshuffled: what came before
	// its track hasn't played, after a restart too.
	u := newHarness(t, Saved{})
	u.p.PlayTracks(tracks(ids...), 3)
	u.wait("d playing", playing("d"))
	var kept Saved
	u.wait("the queue saved", func(*Player) bool {
		kept = u.lastSaved()
		return kept.Index == 3
	})
	if !slices.Equal(kept.Unplayed, []int{0, 1, 2}) || kept.Order != nil {
		t.Fatalf("unplayed %v, order %v", kept.Unplayed, kept.Order)
	}
	v := newHarness(t, kept)
	v.p.SetShuffle(true)
	v.on(func(*Player) {})
	if got := queueIDs(v.p.State()); got[0] != "d" || !sameSet(got[1:], []string{"a", "b", "c", "e", "f"}) {
		t.Errorf("shuffled after a restart: %v", got)
	}
}

// TestShuffleLongQueue keeps the own order of what a queue past savedMax
// keeps, around its current track.
func TestShuffleLongQueue(t *testing.T) {
	ids := longQueue(800)
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks(ids...), 650)
	h.wait("t650 playing", playing("t650"))
	var kept Saved
	h.wait("the queue saved", func(*Player) bool {
		kept = h.lastSaved()
		return kept.Index == 350 && len(kept.Unplayed) == 350
	})
	h.p.SetShuffle(true)
	h.wait("the queue saved shuffled", func(*Player) bool {
		kept = h.lastSaved()
		return kept.Shuffle && len(kept.Order) == savedMax
	})
	if kept.Index != 0 || kept.Tracks[0].ID != "yt:t650" || kept.Unplayed != nil {
		t.Fatalf("saved shuffled from %s at %d, unplayed %v", kept.Tracks[0].ID, kept.Index, kept.Unplayed)
	}
	r := newHarness(t, kept)
	r.p.SetShuffle(false)
	r.on(func(*Player) {})
	s := r.p.State()
	got := queueIDs(s)
	if len(got) != savedMax || current(s) != "t650" || !slices.IsSorted(got) {
		t.Errorf("unshuffled %d tracks, on %s, sorted %v", len(got), current(s), slices.IsSorted(got))
	}
}

// TestShuffleOldQueue restores a queue.json of an earlier version: what
// comes before the current track played, and turning shuffle off keeps the
// order, as before.
func TestShuffleOldQueue(t *testing.T) {
	var old Saved
	raw := `{"tracks":[{"id":"yt:a"},{"id":"yt:b"},{"id":"yt:c"},{"id":"yt:d"}],"index":2,"position":0,"shuffle":true,"repeat":"off"}`
	if err := json.Unmarshal([]byte(raw), &old); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, old)
	h.p.SetShuffle(false)
	h.on(func(*Player) {})
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("unshuffled %v", got)
	}
	h.p.SetShuffle(true)
	h.on(func(*Player) {})
	if got := queueIDs(h.p.State()); !slices.Equal(got[:3], []string{"a", "b", "c"}) {
		t.Errorf("shuffled %v", got)
	}
}

// TestRestoreRadio keeps the radio's marks across a restart: Add to queue
// still goes before the radio's tracks.
func TestRestoreRadio(t *testing.T) {
	h := newHarness(t, Saved{Tracks: tracks("a", "r1", "r2"), Index: 1, Radio: []int{1, 2}})
	h.p.Enqueue(tracks("z"))
	h.on(func(*Player) {})
	if got := queueIDs(h.p.State()); !slices.Equal(got, []string{"a", "r1*", "z", "r2*"}) {
		t.Errorf("enqueued after a restart: %v", got)
	}
	h.wait("the queue saved", func(*Player) bool {
		last := h.lastSaved()
		return len(last.Tracks) == 4 && slices.Equal(last.Radio, []int{1, 3})
	})
}

func TestVolume(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.SetVolume(0.5)
	h.p.SetVolume(2)
	h.wait("the volume saved", func(*Player) bool {
		var v []float64
		h.svc.with(func(f *fakeServices) { v = slices.Clone(f.volumes) })
		return slices.Equal(v, []float64{1})
	})
	h.p.ToggleMute()
	h.wait("muted", func(p *Player) bool { return p.s.Muted })
	if got := h.stream.last("volume"); got != "volume 0" {
		t.Errorf("muted: %q", got)
	}
	h.p.SetVolume(0.25)
	h.wait("unmuted", func(p *Player) bool { return !p.s.Muted })
	if got := h.stream.last("volume"); got != "volume 0.25" {
		t.Errorf("unmuted: %q", got)
	}
}

// TestChangeVolume steps the volume from where the player has it, within
// its range, and unmutes; steps that come at once each count.
func TestChangeVolume(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.SetVolume(0.98)
	h.p.ToggleMute()
	h.p.ChangeVolume(0.05)
	h.wait("the volume up", func(p *Player) bool { return p.s.Volume == 1 && !p.s.Muted })
	h.p.SetVolume(0.02)
	h.p.ChangeVolume(-0.05)
	h.wait("the volume down", func(p *Player) bool { return p.s.Volume == 0 })
	h.p.SetVolume(0.5)
	h.p.ChangeVolume(0.1)
	h.p.ChangeVolume(0.1)
	h.wait("two steps", func(p *Player) bool { return math.Abs(p.s.Volume-0.7) < 1e-9 })
	h.p.ChangeVolume(math.NaN())
	h.wait("a step that isn't a number", func(p *Player) bool { return math.Abs(p.s.Volume-0.7) < 1e-9 })
}

// TestVolumeKept starts from the volume settings.json keeps, on volume's
// curve, and keeps it there as it was kept: as loud for every version.
func TestVolumeKept(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Volume = 0.5 })
	if got, want := h.p.State().Volume, volume.Of(0.5); got != want {
		t.Errorf("started at %v, want %v", got, want)
	}
	h.p.SetVolume(0.9)
	h.wait("the volume saved", func(*Player) bool {
		var v []float64
		h.svc.with(func(f *fakeServices) { v = slices.Clone(f.volumes) })
		return slices.Equal(v, []float64{volume.Saved(0.9)})
	})
	// A volume that isn't a number changes nothing.
	h.p.SetVolume(math.NaN())
	h.p.SetVolume(0.7)
	h.wait("0.7", func(p *Player) bool { return p.s.Volume == 0.7 })
	if got := h.stream.last("volume"); got != "volume 0.7" {
		t.Errorf("after NaN: %q", got)
	}
}

// TestVolumeFromSettings sets the volume settings.json keeps, as an edit
// of it does: back from its position a hair off, it isn't saved again.
func TestVolumeFromSettings(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.settings.Volume = 0.8 })
	h.svc.with(func(f *fakeServices) { f.settings.Volume = 0.37 })
	h.p.SetVolume(volume.Of(0.37))
	h.wait("the volume set", func(p *Player) bool { return p.s.Volume == volume.Of(0.37) })
	h.p.Flush()
	var v []float64
	h.svc.with(func(f *fakeServices) { v = slices.Clone(f.volumes) })
	if len(v) != 0 {
		t.Errorf("saved %v, want nothing", v)
	}
}

func TestRestore(t *testing.T) {
	saved := Saved{Tracks: tracks("a", "b"), Index: 1, Position: 42000, Shuffle: true, Repeat: RepeatOne}
	h := newHarness(t, saved)
	s := h.p.State()
	if len(s.Queue) != 2 || s.Index != 1 || s.Position != 42*time.Second || !s.Shuffle || s.Repeat != RepeatOne || s.Playing {
		t.Fatalf("restored %+v", s)
	}
	// Seeking with nothing loaded holds the track there; Play plays it.
	h.p.Seek(50 * time.Second)
	h.wait("b held", func(p *Player) bool { return h.stream.lastLoad() == "load url:yt:b 50s false" })
	h.p.Play()
	h.wait("b playing", playing("b"))
	h.wait("the queue saved", func(*Player) bool {
		var last Saved
		h.svc.with(func(f *fakeServices) {
			if len(f.saved) > 0 {
				last = f.saved[len(f.saved)-1]
			}
		})
		return len(last.Tracks) == 2 && last.Index == 1 && last.Position == 50000 && last.Repeat == RepeatOne
	})
}

// lastSaved is the queue kept last.
func (h *harness) lastSaved() Saved {
	var last Saved
	h.svc.with(func(f *fakeServices) {
		if len(f.saved) > 0 {
			last = f.saved[len(f.saved)-1]
		}
	})
	return last
}

// longQueue is the ids of a queue of n tracks, t000 on.
func longQueue(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("t%03d", i)
	}
	return ids
}

func TestSavedWindow(t *testing.T) {
	for _, c := range []struct{ n, index, from, to int }{
		{0, -1, 0, 0},
		{10, 3, 0, 10},
		{500, 499, 0, 500},
		{501, -1, 0, 500},
		{501, 0, 0, 500},
		{501, 500, 1, 501},
		{800, 10, 0, 500},
		{800, 650, 300, 800},
		{5000, 100, 50, 550},
		{5000, 4999, 4500, 5000},
	} {
		if from, to := savedWindow(c.n, c.index); from != c.from || to != c.to {
			t.Errorf("savedWindow(%d, %d) = %d, %d; want %d, %d", c.n, c.index, from, to, c.from, c.to)
		}
	}
	// Whatever the queue, what is kept holds the current entry, and as many
	// after it as fit beside savedBefore before it.
	for _, n := range []int{1, 499, 500, 501, 549, 550, 551, 1000, 3000} {
		for index := -1; index < n; index++ {
			from, to := savedWindow(n, index)
			if to-from != min(n, savedMax) {
				t.Fatalf("savedWindow(%d, %d) keeps %d", n, index, to-from)
			}
			if index < 0 {
				if from != 0 {
					t.Fatalf("savedWindow(%d, -1) starts at %d", n, from)
				}
				continue
			}
			if index < from || index >= to {
				t.Fatalf("savedWindow(%d, %d) = %d, %d leaves out the current entry", n, index, from, to)
			}
			before, after := index-from, to-index-1
			if want := min(n-index-1, savedMax-1-min(index, savedBefore)); after < want {
				t.Fatalf("savedWindow(%d, %d) keeps %d after, not %d", n, index, after, want)
			}
			if before < min(index, savedBefore) {
				t.Fatalf("savedWindow(%d, %d) keeps %d before", n, index, before)
			}
		}
	}
}

// TestRestoreLongQueue keeps a queue past savedMax around its current
// track, which plays where it was after a restart.
func TestRestoreLongQueue(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks(longQueue(800)...), 650)
	h.wait("t650 playing", playing("t650"))
	// The engine tells where the track is, which saves the queue.
	h.p.Time(95*time.Second, 200*time.Second)
	var got Saved
	h.on(func(p *Player) { got = savedOf(p.s, p.unshuffled, p.played) })
	if len(got.Tracks) != savedMax || got.Index != 350 || got.Tracks[got.Index].ID != "yt:t650" ||
		got.Tracks[0].ID != "yt:t300" || got.Tracks[len(got.Tracks)-1].ID != "yt:t799" || got.Position != 95000 {
		t.Fatalf("saved %d tracks from %s, index %d, position %d", len(got.Tracks), got.Tracks[0].ID, got.Index, got.Position)
	}
	h.wait("the queue saved", func(*Player) bool {
		last := h.lastSaved()
		return len(last.Tracks) == savedMax && last.Index == 350 && last.Position == 95000
	})

	r := newHarness(t, got)
	if s := r.p.State(); s.Index != 350 || s.Position != 95*time.Second {
		t.Fatalf("restored %d at %v", s.Index, s.Position)
	}
	// Starting saves the queue at once, as it was.
	r.wait("the queue saved again", func(*Player) bool { return len(r.lastSaved().Tracks) > 0 })
	if last := r.lastSaved(); len(last.Tracks) != savedMax || last.Index != 350 || last.Tracks[350].ID != "yt:t650" || last.Position != 95000 {
		t.Errorf("saved %d tracks again, index %d, position %d", len(last.Tracks), last.Index, last.Position)
	}
	r.p.Play()
	r.wait("t650 playing", playing("t650"))
	if got := r.stream.lastLoad(); got != "load url:yt:t650 1m35s true" {
		t.Errorf("played %q", got)
	}
}

// TestRestorePastSavedTracks restores a queue kept by an earlier version,
// whose index is past its tracks: it holds its last track from its start,
// as the position was another track's.
func TestRestorePastSavedTracks(t *testing.T) {
	h := newHarness(t, Saved{Tracks: tracks(longQueue(savedMax)...), Index: 650, Position: 95000})
	s := h.p.State()
	if cur, _ := s.Current(); cur.Track.ID != "yt:t499" || s.Position != 0 {
		t.Fatalf("restored %s at %v", cur.Track.ID, s.Position)
	}
	h.wait("the queue saved", func(*Player) bool {
		last := h.lastSaved()
		return len(last.Tracks) == savedMax && last.Index == 499 && last.Position == 0
	})
	// A queue with nothing current has no position either.
	h = newHarness(t, Saved{Tracks: tracks("a", "b"), Index: -1, Position: 42000})
	if s := h.p.State(); s.Index != 0 || s.Position != 0 {
		t.Errorf("restored %d at %v", s.Index, s.Position)
	}
}

// savedIDs is the ids of the tracks a queue kept, without "yt:".
func savedIDs(s Saved) []string {
	ids := make([]string, len(s.Tracks))
	for i, t := range s.Tracks {
		ids[i] = strings.TrimPrefix(t.ID, "yt:")
	}
	return ids
}

// kept is whether the queue kept last holds the tracks ids.
func (h *harness) kept(ids ...string) func(*Player) bool {
	return func(*Player) bool { return slices.Equal(savedIDs(h.lastSaved()), ids) }
}

// saves is how many times the queue was kept.
func (h *harness) saves() int {
	n := 0
	h.svc.with(func(f *fakeServices) { n = len(f.saved) })
	return n
}

// TestQueueEditsSaved edits the queue while paused, when nothing plays to
// report it: each edit is kept.
func TestQueueEditsSaved(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Pause()
	h.wait("paused", func(p *Player) bool { return !p.s.Playing })
	// Past the save the pause asked for, which would keep an edit made
	// right after it.
	time.Sleep(10 * saveEvery)
	h.p.Enqueue(tracks("c"))
	h.wait("c kept", h.kept("a", "b", "c"))
	h.p.PlayNext(tracks("d"))
	h.wait("d kept", h.kept("a", "d", "b", "c"))
	h.p.Move(3, 1)
	h.wait("the move kept", h.kept("a", "c", "d", "b"))
	h.p.RemoveAt(2)
	h.wait("the removal kept", h.kept("a", "c", "b"))
	h.p.ClearUpcoming()
	h.wait("the clearing kept", h.kept("a"))

	// A queue kept from the last run is kept as it is edited before it
	// plays.
	r := newHarness(t, Saved{Tracks: tracks("a", "b"), Index: 0})
	r.wait("the queue saved at start", r.kept("a", "b"))
	time.Sleep(10 * saveEvery)
	r.p.Enqueue(tracks("c"))
	r.wait("c kept", r.kept("a", "b", "c"))
}

// TestFlush keeps at once what the throttle and the volume's delay hold
// back, and writes the queue again only once the player changed.
func TestFlush(t *testing.T) {
	save, still := saveEvery, saveVolumeAfter
	saveEvery, saveVolumeAfter = time.Hour, time.Hour
	t.Cleanup(func() { saveEvery, saveVolumeAfter = save, still })
	h := newHarness(t, Saved{})
	h.wait("the first save", func(*Player) bool { return h.saves() == 1 })
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Enqueue(tracks("c"))
	h.p.CycleRepeat()
	h.p.SetVolume(0.3)
	// Nothing publishes between the two Flushes below.
	h.published()
	if n := h.saves(); n != 1 {
		t.Fatalf("%d saves before Flush, want the throttle to hold them", n)
	}
	h.p.Flush()
	if last := h.lastSaved(); !slices.Equal(savedIDs(last), []string{"a", "b", "c"}) || last.Index != 0 || last.Repeat != RepeatAll {
		t.Errorf("flushed %v %+v", savedIDs(last), last)
	}
	var volumes []float64
	h.svc.with(func(f *fakeServices) { volumes = slices.Clone(f.volumes) })
	if !slices.Equal(volumes, []float64{volume.Saved(0.3)}) {
		t.Errorf("volumes kept %v, want [%v]", volumes, volume.Saved(0.3))
	}
	h.p.Flush()
	if n := h.saves(); n != 2 {
		t.Errorf("%d saves after a second Flush, want 2", n)
	}
	h.p.Next()
	h.wait("b playing", playing("b"))
	h.p.Flush()
	if last := h.lastSaved(); h.saves() != 3 || last.Index != 1 {
		t.Errorf("%d saves, the last at %d, after Next and Flush", h.saves(), last.Index)
	}
}

// TestFlushWhileReportWaits flushes while the player's goroutine waits in
// Report, as the app's waits on the main thread for the tray: Flush keeps
// the state last published, without waiting.
func TestFlushWhileReportWaits(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Enqueue(tracks("c"))
	h.wait("c published", func(p *Player) bool { return len(p.s.Queue) == 3 })
	release, waiting := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h.svc.with(func(f *fakeServices) {
		f.reportHook = func() {
			once.Do(func() { close(waiting) })
			<-release
		}
	})
	h.p.Next()
	<-waiting
	done := make(chan struct{})
	go func() {
		h.p.Flush()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Flush waited on the player's goroutine")
	}
	h.svc.with(func(f *fakeServices) { f.reportHook = nil })
	close(release)
	<-done
	if got := savedIDs(h.lastSaved()); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("flushed %v", got)
	}
}

// TestFlushAfterSlowWrite flushes while a write started before waits on
// the disk: the older queue doesn't land over the newer one.
func TestFlushAfterSlowWrite(t *testing.T) {
	h := newHarness(t, Saved{})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	h.wait("a kept", h.kept("a"))
	time.Sleep(2 * saveEvery) // the next save starts at once
	release, slow := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h.svc.with(func(f *fakeServices) {
		f.saveHook = func(Saved) {
			once.Do(func() {
				close(slow)
				<-release
			})
		}
	})
	h.p.CycleRepeat()
	<-slow
	h.p.Enqueue(tracks("b"))
	h.wait("b published", func(p *Player) bool { return len(p.s.Queue) == 2 })
	done := make(chan struct{})
	go func() {
		h.p.Flush()
		close(done)
	}()
	close(release)
	<-done
	if last := h.lastSaved(); !slices.Equal(savedIDs(last), []string{"a", "b"}) || last.Repeat != RepeatAll {
		t.Errorf("flushed %v %+v", savedIDs(last), last)
	}
	time.Sleep(10 * saveEvery) // the saves held meanwhile land
	if last := h.lastSaved(); !slices.Equal(savedIDs(last), []string{"a", "b"}) || last.Repeat != RepeatAll {
		t.Errorf("kept last %v %+v", savedIDs(last), last)
	}
}

func spotifyTrack(id string) media.Track {
	return media.Track{ID: "spotify:" + id, Source: media.SourceSpotify, Title: "Spotify " + id,
		Artists: []media.Ref{{Name: "Sp"}}, DurationMs: 200000}
}

func onDevice(t media.Track) (Source, error) {
	if t.Source == media.SourceSpotify {
		return Source{Mode: ModeConnect, Track: t}, nil
	}
	return streamOf(t), nil
}

func TestConnect(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = 5*time.Millisecond, 10*time.Millisecond, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = onDevice })
	sp := spotifyTrack("1")
	h.p.PlayTracks([]media.Track{sp, track("b", "B")}, 0)
	h.wait("the device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	if !h.device.has("play spotify:1 0s") || !h.stream.has("stop") {
		t.Errorf("device %v, stream %v", h.device.calls, h.stream.copy())
	}
	// The device reports its progress; a relinked copy is the same track.
	relinked := sp
	relinked.ID = "spotify:relinked"
	h.device.set(&DeviceState{Playing: true, Progress: 100 * time.Second, Track: &relinked})
	h.wait("following the device", func(p *Player) bool { return p.s.Position >= 100*time.Second })
	h.p.Pause()
	h.wait("pausing", func(p *Player) bool { return !p.s.Playing && h.device.has("pause") })
	h.p.Seek(197 * time.Second)
	h.wait("seeking", func(p *Player) bool { return h.device.has("seek 3m17s") })
	h.p.Play()
	h.wait("resuming", func(p *Player) bool { return p.s.Playing && h.device.has("resume") })
	// Near its end, the device moving on ends the track.
	h.wait("ending", func(p *Player) bool { return p.connect.ending })
	h.device.set(&DeviceState{Playing: true, Progress: time.Second, Track: &media.Track{ID: "spotify:other"}})
	h.wait("b playing", playing("b"))
	if h.p.connect.active() {
		t.Error("the device is still followed")
	}
}

func TestConnectLost(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = 5*time.Millisecond, 10*time.Millisecond, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = onDevice })
	h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
	h.wait("the device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	// Someone plays something else on it, mid-track: twice, it's lost.
	h.device.set(&DeviceState{Playing: true, Progress: 50 * time.Second, Track: &media.Track{ID: "spotify:other"}})
	h.wait("losing the device", func(p *Player) bool { return p.connect.lost && !p.s.Playing })
	// Playing again plays the track there again.
	h.p.Play()
	h.wait("playing it again", func(p *Player) bool { return !p.connect.lost && p.s.Playing })
}

func TestConnectFallsBack(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = onDevice })
	h.device.playErr = errors.New("no Spotify device is active.")
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2")}, 0)
	h.wait("a stream instead", func(p *Player) bool { return h.stream.lastLoad() == "load url:spotify:1 0s true" })
	h.p.Next()
	h.wait("the next one too", func(p *Player) bool { return h.stream.lastLoad() == "load url:spotify:2 0s true" })
	// Told once.
	n := h.notices()
	if len(n) != 1 || n[0].Message != "No Spotify device is active - playing it from YouTube Music instead" || !n[0].Settings {
		t.Errorf("notices %+v", n)
	}
}

// here plays Spotify tracks in MixMusic itself, and the others from their
// stream.
func here(t media.Track) (Source, error) {
	if t.Source == media.SourceSpotify {
		return Source{Mode: ModeSpotify, Track: t}, nil
	}
	return streamOf(t), nil
}

// TestSpotifyHereNowhere plays a Spotify track in MixMusic, where it
// can't: from YouTube Music.
func TestSpotifyHereNowhere(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	h.p.PlayTracks([]media.Track{spotifyTrack("1")}, 0)
	h.wait("a stream instead", func(p *Player) bool { return h.stream.lastLoad() == "load url:spotify:1 0s true" })
	if n := h.notices(); len(n) != 1 || !strings.Contains(n[0].Message, "can't play inside MixMusic") {
		t.Errorf("notices %+v", n)
	}
}

// TestSpotifyHere plays a Spotify track on MixMusic's own device, then
// leaves it in the middle for a stream, which pauses it.
func TestSpotifyHere(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = 5*time.Millisecond, 10*time.Millisecond, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &fakeDevice{}
	h.p.SpotifyHere(own)
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), track("b", "B")}, 0)
	h.wait("MixMusic's device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	if !own.has("play spotify:1 0s") || h.device.has("play spotify:1 0s") {
		t.Errorf("MixMusic's device %v, Spotify Connect's %v", own.calls, h.device.calls)
	}
	h.p.Next()
	h.wait("b playing", playing("b"))
	h.wait("MixMusic's device paused", func(p *Player) bool { return own.has("pause") })
	if h.device.has("pause") {
		t.Errorf("Spotify Connect's device was paused: %v", h.device.calls)
	}
}

// TestSpotifyHereFails plays a Spotify track again on MixMusic's own device
// from where it was, as the device failed under it, and from YouTube Music
// from there, with a notice, once the device gave up.
func TestSpotifyHereFails(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &fakeDevice{}
	h.p.SpotifyHere(own)
	sp1 := spotifyTrack("1")
	h.p.PlayTracks([]media.Track{sp1}, 0)
	h.wait("MixMusic's device playing", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	own.set(&DeviceState{Playing: true, Progress: 40 * time.Second, Track: &sp1})
	h.p.HereChanged()
	h.wait("40 s in", func(p *Player) bool { return p.connect.progress == 40*time.Second })
	h.p.HereFailed(nil)
	h.wait("played again from there", func(p *Player) bool {
		return own.has("play spotify:1 40s") && p.connect.active() && p.s.Playing && !p.s.Loading
	})
	if n := h.notices(); len(n) != 0 {
		t.Errorf("notices as it plays again: %+v", n)
	}
	h.p.HereFailed(errors.New("it stopped playing the track"))
	h.wait("a stream from there", func(p *Player) bool { return h.stream.lastLoad() == "load url:spotify:1 40s true" })
	if n := h.notices(); len(n) != 1 || !strings.Contains(n[0].Message, "It stopped playing the track") {
		t.Errorf("notices %+v", n)
	}
	// A device that plays nothing of the player's has nothing to fail.
	h.p.HereFailed(nil)
	time.Sleep(50 * time.Millisecond)
	if plays := own.with("play"); len(plays) != 2 {
		t.Errorf("the device was told to play %v", plays)
	}
}

// aheadDevice is MixMusic's own Spotify device, which plays the tracks
// after the one it's asked to by itself.
type aheadDevice struct{ fakeDevice }

func (d *aheadDevice) PlayAhead(_ context.Context, t media.Track, at time.Duration, ahead []media.Track) error {
	ids := make([]string, len(ahead))
	for i, a := range ahead {
		ids[i] = a.ID
	}
	d.record("play %s %v then %s", t.ID, at, strings.Join(ids, " "))
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state = &DeviceState{Playing: true, Progress: at, Track: &t}
	return nil
}

func (d *aheadDevice) Hush(context.Context) error {
	d.record("hush")
	d.change(func(s *DeviceState) { s.Playing = false })
	return nil
}

// calls returns the device's calls that start with pre.
func (d *fakeDevice) with(pre string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, c := range d.calls {
		if strings.HasPrefix(c, pre) {
			out = append(out, c)
		}
	}
	return out
}

// goesOn has the device go on by itself to t, and tell that it did.
func goesOn(h *harness, d *aheadDevice, t media.Track, at time.Duration, playing bool) {
	d.set(&DeviceState{Playing: playing, Progress: at, Track: &t})
	h.p.HereChanged()
}

// TestSpotifyGapless has MixMusic's own device play the Spotify tracks
// after the current one by itself: the player follows it to each, without
// telling it to play them, and the stream after them plays once the last
// ends. The device tells when what it plays changes: nothing else asks it.
func TestSpotifyGapless(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &aheadDevice{}
	h.p.SpotifyHere(own)
	sp1, sp2, sp3 := spotifyTrack("1"), spotifyTrack("2"), spotifyTrack("3")
	h.p.PlayTracks([]media.Track{sp1, sp2, sp3, track("b", "B")}, 0)
	h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
	if !own.has("play spotify:1 0s then spotify:2 spotify:3") {
		t.Errorf("the device was told %v", own.calls)
	}
	goesOn(h, own, sp2, 300*time.Millisecond, true)
	h.wait("2 followed", func(p *Player) bool {
		return current(p.s) == "spotify:2" && p.s.Playing && !p.s.Loading && p.connect.active() && p.s.Position == 300*time.Millisecond
	})
	goesOn(h, own, sp3, 200*time.Millisecond, true)
	h.wait("3 followed", func(p *Player) bool { return current(p.s) == "spotify:3" && p.connect.active() })
	if plays := own.with("play"); len(plays) != 1 {
		t.Errorf("the device was told to play %v", plays)
	}
	// 3, the last it was given, ends.
	goesOn(h, own, sp3, 197*time.Second, true)
	h.wait("3 ending", func(p *Player) bool { return p.connect.ending })
	goesOn(h, own, sp3, 0, false)
	h.wait("b playing", playing("b"))
}

// tells has the device tell it now plays s, nothing when nil, and waits
// until the player asked it and took it in.
func tells(h *harness, d *aheadDevice, s *DeviceState) {
	h.t.Helper()
	d.set(s)
	h.p.HereChanged()
	h.wait("the device asked", func(p *Player) bool { return !p.connect.asking })
}

// TestSpotifyGaplessAfterSeek seeks into the last seconds of a Spotify
// track, the next of which the device then didn't load ahead: at the end,
// it stops on the track a moment, or tells nothing, before it goes on by
// itself. The player waits for it, and follows it there, rather than
// telling it to play the next track, which Spotify started again late, or
// went on past (#273).
func TestSpotifyGaplessAfterSeek(t *testing.T) {
	sp1, sp2, sp3 := spotifyTrack("1"), spotifyTrack("2"), spotifyTrack("3")
	for name, between := range map[string]*DeviceState{
		"stopped at its start": {Playing: false, Progress: 0, Track: &sp1},
		"stopped at its end":   {Playing: false, Progress: 200 * time.Second, Track: &sp1},
		"telling nothing":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			connectTick, connectAskEvery, connectSettle, connectGoOn = time.Hour, time.Hour, 0, time.Hour
			t.Cleanup(func() {
				connectTick, connectAskEvery, connectSettle, connectGoOn = time.Second, 3*time.Second, 5*time.Second, 2*time.Second
			})
			h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
			own := &aheadDevice{}
			h.p.SpotifyHere(own)
			h.p.PlayTracks([]media.Track{sp1, sp2, sp3}, 0)
			h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
			h.p.Seek(193 * time.Second)
			h.wait("1 seeked", func(p *Player) bool { return p.connect.progress == 193*time.Second })
			tells(h, own, &DeviceState{Playing: true, Progress: 197 * time.Second, Track: &sp1})
			tells(h, own, between)
			goesOn(h, own, sp2, 200*time.Millisecond, true)
			h.wait("2 followed", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() })
			if plays := own.with("play"); len(plays) != 1 {
				t.Errorf("the device was told to play %v", plays)
			}
			h.wait("2 where the device plays it", func(p *Player) bool { return p.s.Position == 200*time.Millisecond })
			// The tracks after it are still the device's to go on to.
			goesOn(h, own, sp3, 100*time.Millisecond, true)
			h.wait("3 followed", func(p *Player) bool { return current(p.s) == "spotify:3" && p.s.Index == 2 })
			if plays := own.with("play"); len(plays) != 1 {
				t.Errorf("the device was told to play %v", plays)
			}
		})
	}
}

// TestSpotifyAheadNotGoneOn has the device stop at the end of a track
// without going on to the one it was given after it: once it had the time
// to, the player has it play that one.
func TestSpotifyAheadNotGoneOn(t *testing.T) {
	connectTick, connectAskEvery, connectSettle, connectGoOn = time.Hour, time.Hour, 0, 20*time.Millisecond
	t.Cleanup(func() {
		connectTick, connectAskEvery, connectSettle, connectGoOn = time.Second, 3*time.Second, 5*time.Second, 2*time.Second
	})
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &aheadDevice{}
	h.p.SpotifyHere(own)
	sp1, sp2 := spotifyTrack("1"), spotifyTrack("2")
	h.p.PlayTracks([]media.Track{sp1, sp2}, 0)
	h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
	tells(h, own, &DeviceState{Playing: true, Progress: 197 * time.Second, Track: &sp1})
	tells(h, own, &DeviceState{Playing: false, Progress: 0, Track: &sp1})
	h.wait("2 playing", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() && p.s.Playing })
	if !own.has("play spotify:2 0s") {
		t.Errorf("the device was told %v", own.calls)
	}
}

// TestSpotifyGaplessOnAtOnce has the device tell, right after the end of a
// track, that it plays the one it was given after it: the player follows
// it there at once, without telling it to play it, also when that one
// shares the track's title, artist and length, as a re-release does.
func TestSpotifyGaplessOnAtOnce(t *testing.T) {
	sp1 := spotifyTrack("1")
	again := sp1
	again.ID = "spotify:1-again"
	for name, next := range map[string]media.Track{"another song": spotifyTrack("2"), "a song of the same name": again} {
		t.Run(name, func(t *testing.T) {
			connectTick, connectAskEvery, connectSettle, connectGoOn = time.Hour, time.Hour, 0, time.Hour
			t.Cleanup(func() {
				connectTick, connectAskEvery, connectSettle, connectGoOn = time.Second, 3*time.Second, 5*time.Second, 2*time.Second
			})
			h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
			own := &aheadDevice{}
			h.p.SpotifyHere(own)
			h.p.PlayTracks([]media.Track{sp1, next, spotifyTrack("3")}, 0)
			h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
			tells(h, own, &DeviceState{Playing: true, Progress: 197 * time.Second, Track: &sp1})
			goesOn(h, own, next, 300*time.Millisecond, true)
			h.wait("the next followed", func(p *Player) bool {
				return current(p.s) == next.ID && p.s.Index == 1 && p.connect.active() && p.s.Position == 300*time.Millisecond
			})
			if plays := own.with("play"); len(plays) != 1 {
				t.Errorf("the device was told to play %v", plays)
			}
		})
	}
}

// TestSpotifyEndedElsewhere has the device, at the end of a track, play
// something other than the track it was given after it: it isn't going on
// to that one, and the player plays it at once.
func TestSpotifyEndedElsewhere(t *testing.T) {
	sp1, sp2, sp9 := spotifyTrack("1"), spotifyTrack("2"), spotifyTrack("9")
	for name, after := range map[string]*DeviceState{
		"another track":            {Playing: true, Progress: 300 * time.Millisecond, Track: &sp9},
		"the track from its start": {Playing: true, Progress: 300 * time.Millisecond, Track: &sp1},
	} {
		t.Run(name, func(t *testing.T) {
			connectTick, connectAskEvery, connectSettle, connectGoOn = time.Hour, time.Hour, 0, time.Hour
			t.Cleanup(func() {
				connectTick, connectAskEvery, connectSettle, connectGoOn = time.Second, 3*time.Second, 5*time.Second, 2*time.Second
			})
			h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
			own := &aheadDevice{}
			h.p.SpotifyHere(own)
			h.p.PlayTracks([]media.Track{sp1, sp2, spotifyTrack("3")}, 0)
			h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
			tells(h, own, &DeviceState{Playing: true, Progress: 197 * time.Second, Track: &sp1})
			tells(h, own, after)
			h.wait("2 playing", func(p *Player) bool { return current(p.s) == "spotify:2" && p.connect.active() && p.s.Playing })
			if !own.has("play spotify:2 0s then spotify:3") {
				t.Errorf("the device was told %v", own.calls)
			}
		})
	}
}

// TestSpotifyRepeatOneSeekToEnd repeats one Spotify track, sought into its
// last second: the device ends it before it tells where it is, and stops
// on it at its start. The player takes that for its end, and plays it
// again, rather than telling the device to play on, as for a track it was
// slow to start.
func TestSpotifyRepeatOneSeekToEnd(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &aheadDevice{}
	h.p.SpotifyHere(own)
	sp1, sp2 := spotifyTrack("1"), spotifyTrack("2")
	h.on(func(p *Player) { p.s.Repeat = RepeatOne })
	h.p.PlayTracks([]media.Track{sp1, sp2}, 0)
	h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
	h.p.Seek(199500 * time.Millisecond)
	h.wait("1 seeked", func(p *Player) bool { return p.connect.progress == 199500*time.Millisecond })
	tells(h, own, &DeviceState{Playing: false, Progress: 0, Track: &sp1})
	h.wait("1 played again", func(p *Player) bool { return len(own.with("play spotify:1 0s")) == 2 })
	if own.has("resume") {
		t.Errorf("the device was told %v", own.calls)
	}
	h.wait("1 playing again", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() && p.s.Playing })
}

// TestSpotifyGaplessQueueChanged has the player play its own next entry
// when the device went on by itself to one the queue no longer moves on
// to, as another was played next meanwhile: what the device went on to is
// hushed first.
func TestSpotifyGaplessQueueChanged(t *testing.T) {
	connectTick, connectAskEvery, connectSettle = time.Hour, time.Hour, 0
	t.Cleanup(func() { connectTick, connectAskEvery, connectSettle = time.Second, 3*time.Second, 5*time.Second })
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	own := &aheadDevice{}
	h.p.SpotifyHere(own)
	sp1, sp2, sp9 := spotifyTrack("1"), spotifyTrack("2"), spotifyTrack("9")
	h.p.PlayTracks([]media.Track{sp1, sp2}, 0)
	h.wait("1 playing", func(p *Player) bool { return current(p.s) == "spotify:1" && p.connect.active() })
	h.p.PlayNext([]media.Track{sp9})
	h.wait("9 next", func(p *Player) bool { next, _ := p.s.UpNext(); return next.Track.ID == "spotify:9" })
	goesOn(h, own, sp2, 300*time.Millisecond, true)
	h.wait("9 playing", func(p *Player) bool { return current(p.s) == "spotify:9" && p.connect.active() && p.s.Playing })
	own.mu.Lock()
	calls := slices.Clone(own.calls)
	own.mu.Unlock()
	hush, play := slices.Index(calls, "hush"), slices.Index(calls, "play spotify:9 0s then spotify:2")
	if hush < 0 || play < hush {
		t.Errorf("the device was told %v", calls)
	}
}

// TestAheadOnDevice gives the device the Spotify tracks right after the
// current one, up to the first that isn't one or that the queue passes
// over, and none when repeating one.
func TestAheadOnDevice(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) { f.prepare = here })
	h.p.SpotifyHere(&aheadDevice{})
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2"), track("a", "A"), spotifyTrack("3")}, 0)
	h.wait("1 current", func(p *Player) bool { return current(p.s) == "spotify:1" })
	ids := func(items []Item) (out []string) {
		for _, it := range items {
			out = append(out, it.Track.ID)
		}
		return out
	}
	h.on(func(p *Player) {
		if got := ids(p.aheadOnDevice()); !slices.Equal(got, []string{"spotify:2"}) {
			t.Errorf("ahead of 1: %v", got)
		}
		p.s.Queue[1].Skip = SkipDisliked
		if got := p.aheadOnDevice(); len(got) != 0 {
			t.Errorf("ahead of 1, with 2 passed over: %v", ids(got))
		}
		p.s.Queue[1].Skip = ""
		p.s.Repeat = RepeatOne
		if got := p.aheadOnDevice(); len(got) != 0 {
			t.Errorf("ahead of 1, repeating it: %v", ids(got))
		}
		p.s.Repeat = RepeatOff
	})
	var many []media.Track
	for i := range maxAhead + 5 {
		many = append(many, spotifyTrack(strconv.Itoa(i)))
	}
	h.p.PlayTracks(many, 0)
	h.wait("0 current", func(p *Player) bool { return current(p.s) == "spotify:0" })
	h.on(func(p *Player) {
		if got := p.aheadOnDevice(); len(got) != maxAhead || got[0].Track.ID != "spotify:1" {
			t.Errorf("ahead of 0 in a long queue: %v", ids(got))
		}
	})
}

func TestSubscribe(t *testing.T) {
	h := newHarness(t, Saved{})
	var mu sync.Mutex
	var got []Event
	cancel := h.p.Subscribe(func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, e)
	})
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a playing", playing("a"))
	cancel()
	h.p.Pause()
	h.wait("pausing", func(p *Player) bool { return !p.s.Playing })
	mu.Lock()
	defer mu.Unlock()
	for _, want := range []Event{QueueChange, TrackChange, StateChange} {
		if !slices.Contains(got, want) {
			t.Errorf("no event %v in %v", want, got)
		}
	}
	if n := len(got); got[n-1] != StateChange {
		t.Errorf("events after cancel: %v", got)
	}
}
