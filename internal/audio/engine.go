package audio

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/volume"
)

// Output is a device stream the engine renders into, as output.Stream.
type Output interface {
	// Stop stops the stream; render is not called after it returns.
	Stop()
	// Delay returns how long what render makes now waits to be heard.
	Delay() time.Duration
}

// OutputStarter starts an output that calls render for each period of the
// device, and failed when it stops of itself. channels is what the engine
// asks for: 6 for 5.1 surround, which the output plays where the device has
// six channels, else 2. render gets the channels of its frames,
// interleaved: 2 or 6, which may change as the default device does.
type OutputStarter func(channels int, render func(out []float32, channels int), failed func(error)) (Output, error)

// maxChannels is the most channels the engine renders: 5.1 surround's.
const maxChannels = 6

// Events are what the engine tells the player, as the web player's engine
// does. They are called from several goroutines, at times at once.
type Events interface {
	// Time tells where the track is, and how long it is, 0 while unknown:
	// as it plays, as its position changes, and once it is ready to play.
	Time(position, duration time.Duration)
	Ended()
	// Error tells why the stream can't play, as the error says it: the
	// player says it in the windows' words.
	Error(err error)
	Playing(playing bool)
	Buffering(buffering bool)
}

const (
	// pauseFade is how long playing and pausing fade, so as not to click.
	pauseFade = 5 * time.Millisecond
	// idleTime is how long the output plays silence before it stops, so
	// that the computer may sleep.
	idleTime = time.Second
	// tick is how often the engine reports the time while it plays, as an
	// audio element's timeupdate.
	tick = 250 * time.Millisecond
)

// ErrNoOutput is why an engine can't play when the output can't start.
var ErrNoOutput = errors.New("no audio output device")

// ErrInterrupted is why an output stopped when the system took the audio
// for a while, as for a phone call on an iPhone: an output's failure that
// wraps it pauses the engine with no error, and the engine plays again,
// on a new output, once asked.
var ErrInterrupted = errors.New("the system interrupted the audio")

// InterruptEvents are the Events of an engine that hear why it paused of
// itself, as the player's: Interrupted tells that the output was
// interrupted (ErrInterrupted), after Playing(false), which a track that
// ends or fails tells too.
type InterruptEvents interface {
	Interrupted()
}

// Engine plays tracks on two decks, so that one can fade into the next,
// each at its speed and at an even loudness, through the preamp,
// equalizer, levelling, volume and analyser of the web player, the API of
// its AudioEngine, with a limiter before the volume. Its methods are safe
// for concurrent use.
type Engine struct {
	open   Opener
	start  OutputOpener
	events Events

	// outMu serializes starting and stopping the output, which mu can't
	// cover: the output calls render, which takes mu.
	outMu sync.Mutex

	mu        sync.Mutex
	out       Output
	decks     [2]*deck
	levels    [2]ramp // fade the decks in and out as they play and pause
	active    int
	fading    bool
	fadeFor   time.Duration // how long a crossfade lasts
	fadeHeld  bool          // whether it holds, as the track fading in has no audio
	paused    bool
	normalize bool
	loudness  bool
	level     float64 // the level Even loudness brings tracks to, in LKFS
	// armed is set while the idle deck follows the active one on its next
	// sample, as Preload's cue asks, and glide while it starts at the
	// loudness of the active one; followed is the deck it followed, until
	// the loop tells of it (follow.go).
	armed, glide bool
	followed     *deck
	// skips are the parts of the tracks the decks pass over, by URL, as
	// SetSkips told (skip.go).
	skips map[string][]Skip
	// silence is what the decks pass over of their tracks' silences, as
	// SetSilence told (silence.go).
	silence Silence
	// mix is the crossfade that waits for its frame, blend the blend of
	// the one under way, and mixed the URL of the track a crossfade that
	// waited started, until the loop tells of it (mix.go).
	mix   *mixCue
	blend blendState
	mixed string
	// surround is whether the output plays six channels where the device
	// has them, for 5.1 surround tracks, rather than two; outChannels is
	// what the output that plays was asked for.
	surround    bool
	outChannels int
	eq          *equalizer
	echo        *echo   // echo.go
	verb        *reverb // reverb.go
	sound       *sound  // the stages after the equalizer (sound.go)
	corr        *correction
	comp        *compressor
	limit       limiter // limiter.go
	master      smoother
	// vol is the volume's position, from 0 to 1, and curve the curve it
	// plays on, whose gain at vol is what master glides to.
	vol   float64
	curve volume.Curve
	// away is the sleep timer's fade, after the volume (fadeaway.go).
	away fadeAway
	// mood is what the engine keeps of the sound moods (mood.go).
	mood moodState
	// exact is set while the engine plays the tracks' samples as they are,
	// for an output that has its device to itself; played is what the
	// output that plays told it plays, and outBits the bits it asked that
	// output for (exact.go).
	exact   bool
	played  Played
	outBits int
	// rate is the rate the engine plays at: the one it asked its output
	// for, or the one the output told it plays at; outRate is the one it
	// asked the output that plays or starts for, 0 while none does; tune
	// is what the decks decode their tracks for; and draining is set while
	// an output that stops for another plays what it holds (rate.go).
	rate     int
	outRate  int
	tune     atomic.Pointer[tuning]
	draining bool
	// The audio thread's buffers: a quantum, the rest of the last one, and
	// each deck's frames. bus is the channels of the quantum, as the output
	// asked for them last.
	quantumBuf [maxChannels * quantum]float32
	pending    []float32
	deckBuf    [2][maxChannels * quantum]float32
	bus        int
	silentFor  int64 // the frames rendered since a deck last played
	// What the audio thread saw, for the event loop.
	underrun   bool
	outFailure error

	an *analyser
	// heard is what played last, for song recognition (heard.go).
	heard  heardRing
	notify chan struct{}
	closed chan struct{}
	wg     sync.WaitGroup
	// reported is what the event loop told the player last.
	reported struct {
		ended, failed *ring
		buffering     bool
		// ready is the deck whose headers it was told of.
		ready *deck
	}
	lastTime atomic.Int64
}

// NewEngine returns an engine that opens tracks with open, plays them
// through outputs that start makes, and tells events what happens.
func NewEngine(open Opener, start OutputStarter, events Events) *Engine {
	return NewEngineOf(open, func(o OutputOptions) (Output, error) { return start(o.Channels, o.Render, o.Failed) }, events)
}

// NewEngineOf returns an engine as NewEngine does, whose outputs start
// opens with all the engine asks of them (exact.go).
func NewEngineOf(open Opener, start OutputOpener, events Events) *Engine {
	e := &Engine{
		open:   open,
		start:  start,
		events: events,
		paused: true,
		eq:     newEqualizer(),
		echo:   newEcho(),
		verb:   newReverb(),
		sound:  newSound(),
		corr:   newCorrection(),
		comp:   newCompressor(),
		level:  loudnessTarget,
		master: newSmoother(0.64, glide, Rate), // the gain of the volume 0.8 saved
		vol:    volume.Of(0.8),
		an:     newAnalyser(),
		bus:    2,
		rate:   Rate,
		notify: make(chan struct{}, 1),
		closed: make(chan struct{}),
	}
	e.mood.orbit.rate = Rate
	e.tune.Store(&atRate)
	e.wg.Add(1)
	go e.loop()
	return e
}

// Close stops the engine, its decks and its output.
func (e *Engine) Close() {
	e.Stop()
	close(e.closed)
	e.wg.Wait()
}

// newDeck starts a deck of url at start, looping loop, if not nil, passing
// over its silences as the engine does, at the engine's tuning. Its caller
// holds mu.
func (e *Engine) newDeck(url string, start time.Duration, loop *deckLoop) *deck {
	return newDeckLooping(url, start, e.skips[url], loop, e.silence, e.open, e.wake, &e.tune)
}

func (e *Engine) wake() {
	select {
	case e.notify <- struct{}{}:
	default:
	}
}

// Load plays url on the active deck from cue's Start, at its Speed, or
// holds it there until Play when its Autoplay is false. A track that
// Preload loaded starts at once.
func (e *Engine) Load(url string, cue Cue) error {
	tuned := e.tuneTo(cue.Mood)
	e.mu.Lock()
	stale := []*deck{e.disarm()}
	e.fading = false
	e.callOffMix()
	other := 1 - e.active
	if d := e.decks[other]; d != nil && d.url == url && cue.Start == 0 && d.fresh() {
		// The preloaded track: the decks swap.
		stale = append(stale, e.decks[e.active])
		e.decks[e.active] = nil
		e.active = other
	} else {
		stale = append(stale, e.decks[e.active], e.decks[other])
		e.decks[other] = nil
		e.decks[e.active] = e.newDeck(url, cue.Start, nil)
	}
	d := e.decks[e.active]
	if cue.LoopTo-cue.LoopFrom >= MinLoop {
		d.ab.Store(&abSpan{from: cue.LoopFrom, to: cue.LoopTo}) // from its first end on (abloop.go)
	}
	d.gain = ramp{value: 1, target: 1}
	d.album.Store(cue.Album)
	d.plainly(clampSpeed(cue.Speed))
	e.levels[e.active] = ramp{}
	e.levels[1-e.active] = ramp{}
	d.take(tuned)
	e.reported.ended, e.reported.failed = nil, nil
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	e.wake()
	if cue.Autoplay {
		return e.Play()
	}
	return nil
}

// Preload starts loading url on the idle deck, for the next track, to
// play from its start at cue's Speed: armed by its Follow, it follows the
// track that plays on its next sample (follow.go). Preload of the track the
// idle deck holds loads nothing again, and takes cue's Speed, Follow and
// Glide, as the next track's speed changes, or it follows no longer. A
// crossfade under way preloads nothing.
func (e *Engine) Preload(url string, cue Cue) {
	tuned := e.tuneTo(cue.Mood)
	e.mu.Lock()
	other := 1 - e.active
	if e.fading || e.mix != nil {
		e.mu.Unlock()
		return
	}
	var stale *deck
	if d := e.decks[other]; d == nil || d.url != url {
		stale = d
		e.decks[other] = e.newDeck(url, 0, nil)
		e.levels[other] = ramp{}
	}
	e.decks[other].speed = clampSpeed(cue.Speed)
	e.decks[other].album.Store(cue.Album)
	e.decks[other].take(tuned)
	_, hears := e.events.(FollowEvents)
	e.armed = cue.Follow && hears
	e.glide = e.armed && cue.Glide
	e.mu.Unlock()
	closeDecks([]*deck{stale})
}

// Crossfade plays url on the idle deck from cue's Start, at cue's Speed,
// while the active one fades out at its own, over d: the idle deck becomes
// the active one. The fade starts as url's audio comes (followFade), and
// ends as the track fading out faded out or ended. With cue's At, it
// starts as the track that plays reaches At (mix.go), and with its Blend
// it blends the two as that asks.
func (e *Engine) Crossfade(url string, d time.Duration, cue Cue) error {
	tuned := e.tuneTo(cue.Mood)
	var keyed *reels
	if cue.Blend != nil {
		keyed = e.keyReels(cue.Blend.Pitch)
	}
	e.mu.Lock()
	from, to := e.active, 1-e.active
	stale := []*deck{e.disarm(), e.endFade()}
	e.callOffMix()
	_, hears := e.events.(MixEvents)
	at := hears && cue.At > 0 && e.decks[from] != nil && !e.paused
	blend, loop := e.loopsOf(cue, at)
	if dk := e.decks[to]; dk == nil || dk.url != url {
		stale = append(stale, dk)
		e.decks[to] = e.newDeck(url, cue.Start, loop)
	} else if cue.Start != 0 || !dk.fresh() || loop != nil {
		dk.seekWith(cue.Start, loop)
	}
	e.decks[to].plainly(clampSpeed(cue.Speed))
	e.decks[to].album.Store(cue.Album)
	e.decks[to].take(tuned)
	if at {
		// The track that plays plays on, at its level, until At.
		e.decks[to].gain = ramp{}
		e.levels[to] = ramp{}
		e.loopOut(blend, cue.At)
		e.schedule(url, cue.At, d, blend, keyed)
		e.mu.Unlock()
		closeDecks(stale)
		return nil
	}
	if out := e.decks[from]; out != nil {
		out.gain.over(out.gain.value, 0) // until url's audio comes
	}
	e.decks[to].gain = ramp{}
	e.levels[to] = ramp{value: 1, target: 1}
	e.fading = true
	e.fadeFor, e.fadeHeld = d, true
	e.active = to
	e.blendWith(blend, keyed)
	e.reported.ended, e.reported.failed = nil, nil
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	return e.Play()
}

// Fading reports whether the crossfade that Crossfade started plays on:
// until the track fading out faded out or ended. A pause holds it, as a
// track fading in does while its audio hasn't come.
func (e *Engine) Fading() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fading
}

// followFade holds the crossfade while in, the track fading in, has no
// audio, of which it read n frames into a quantum from r: both tracks keep
// their gains, the one fading out at full volume until in's audio first
// comes. As it comes, in fades in from silence, and both fade over the
// fade, or what is left of the track fading out when that is shorter;
// with under lateFade of it left, in starts at full volume. A track that
// failed, or ended, holds nothing, nor does a fade whose track fading out
// is gone. On the audio thread.
func (e *Engine) followFade(in *deck, r *ring, n int) {
	out := e.decks[1-e.active]
	switch {
	case out.faded():
		e.endHold()
		e.endBlend(false)
	case n == 0 && !r.done.Load():
		if !e.fadeHeld {
			e.fadeHeld = true
			in.gain = ramp{}
			out.gain.over(out.gain.value, 0)
		}
	case n > 0 && e.fadeHeld:
		e.fadeHeld = false
		span := framesAt(e.fadeFor, int64(e.rate))
		left, known := out.left()
		if known {
			span = min(span, left)
		}
		in.gain = ramp{}
		switch {
		case known && left < framesAt(lateFade, int64(e.rate)):
			out.gain.over(0, span)
			in.gain = ramp{value: 1, target: 1}
			e.endBlend(true)
		case e.blend.on:
			// The blend shapes the gains from here, a quantum at a time,
			// or goes on from where it was held.
			if !e.blend.started {
				e.startBlend(span)
			}
		default:
			out.gain.over(0, span)
			in.gain.over(1, span)
		}
	}
}

// endHold has the track fading in play at full volume, if the fade held
// it: the track fading out is gone.
func (e *Engine) endHold() {
	if !e.fadeHeld {
		return
	}
	e.fadeHeld = false
	if in := e.decks[e.active]; in != nil {
		in.gain = ramp{value: 1, target: 1}
	}
}

// lateFade is how much of the track fading out must be left as the track
// fading in has its audio for that one to fade in: with less, it starts at
// full volume, as a fade so short sounds like a jump.
const lateFade = 500 * time.Millisecond

// Play plays the active deck, and the one fading out with it.
func (e *Engine) Play() error {
	e.mu.Lock()
	if e.decks[e.active] == nil {
		e.mu.Unlock()
		return nil
	}
	e.levels[e.active].to(1, pauseFade, e.rate)
	if e.fading && e.decks[1-e.active] != nil {
		e.levels[1-e.active].to(1, pauseFade, e.rate)
	}
	wasPaused := e.paused
	e.paused = false
	e.mu.Unlock()
	if err := e.ensureOutput(); err != nil {
		e.mu.Lock()
		e.levels = [2]ramp{}
		e.paused = true
		e.mu.Unlock()
		e.events.Playing(false)
		e.events.Error(err)
		return err
	}
	if wasPaused {
		e.events.Playing(true)
	}
	e.wake()
	return nil
}

// Pause holds the decks where they are.
func (e *Engine) Pause() {
	e.mu.Lock()
	wasPaused := e.paused
	e.paused = true
	for i := range e.levels {
		e.levels[i].to(0, pauseFade, e.rate)
	}
	e.mu.Unlock()
	if !wasPaused {
		e.events.Playing(false)
	}
	e.wake()
}

// Stop silences both decks and forgets their tracks.
func (e *Engine) Stop() {
	e.mu.Lock()
	stale := []*deck{e.decks[0], e.decks[1], e.disarm()}
	e.decks = [2]*deck{}
	e.levels = [2]ramp{}
	e.fading = false
	e.callOffMix()
	wasPaused := e.paused
	e.paused = true
	e.mu.Unlock()
	closeDecks(stale)
	e.stopOutput()
	e.an.silence()
	if !wasPaused {
		e.events.Playing(false)
	}
}

// Unload silences the active deck and forgets its track, as the player
// moves to a track it must find first, which may take a while or fail. A
// track that Preload loaded stays, for Load to take, following nothing.
func (e *Engine) Unload() {
	e.mu.Lock()
	stale := []*deck{e.decks[e.active], e.disarm()}
	e.decks[e.active] = nil
	e.callOffMix()
	if e.fading {
		// The track fading out goes too.
		other := 1 - e.active
		stale = append(stale, e.decks[other])
		e.decks[other] = nil
		e.fading = false
	}
	e.levels = [2]ramp{}
	e.mu.Unlock()
	closeDecks(stale)
}

// Seek moves the active deck to t. A live stream plays on where it is. It
// ends a crossfade under way, the track fading out gone, and calls off one
// that waits for its frame (mix.go).
func (e *Engine) Seek(t time.Duration) {
	e.mu.Lock()
	d := e.decks[e.active]
	if d != nil && d.live.Load() {
		d = nil
	}
	var stale *deck
	if d != nil {
		stale = e.beforeSeek()
	}
	e.mu.Unlock()
	closeDecks([]*deck{stale})
	if d != nil {
		d.seek(t)
		e.lastTime.Store(int64(max(0, t)))
		e.wake()
	}
}

// beforeSeek does what a seek of the active deck asks of the engine, and
// returns the deck of the crossfade it ended, to close. Its caller holds
// mu.
func (e *Engine) beforeSeek() *deck {
	e.reported.ended, e.reported.failed = nil, nil
	// The echo's and the reverb's tails fade out, so that what was heard
	// before doesn't ring on where the track plays from now.
	e.echo.cut, e.verb.cut = true, true
	if e.mix != nil {
		e.letLoopsGo()
	}
	e.mix = nil
	return e.endFade()
}

// SetSpeed plays the active deck's track at speed, from MinSpeed to
// MaxSpeed, at its own pitch: 1 is its own speed. A track fading out keeps
// its speed, and a live stream plays at its own.
func (e *Engine) SetSpeed(speed float64) {
	e.mu.Lock()
	if d := e.decks[e.active]; d != nil {
		d.plainly(clampSpeed(speed))
	}
	e.mu.Unlock()
}

// SetVolume sets the volume, from 0 to 1, on the curve SetVolumeCurve
// chose: Natural's at first, where each tenth of it is 6 dB. An output
// that plays it on its device gets it there (exact.go).
func (e *Engine) SetVolume(v float64) {
	e.mu.Lock()
	e.vol = v
	e.volumeTo(e.curve.Gain(v))
	e.mu.Unlock()
}

// SetEqualizer sets the gains of the bands of Bands and the preamp, in dB,
// or makes the equalizer flat when it is off.
func (e *Engine) SetEqualizer(enabled bool, gains [len(Bands)]float64, preamp float64) {
	e.mu.Lock()
	e.eq.set(enabled, gains, preamp)
	e.mu.Unlock()
}

// SetNormalize turns the levelling of the volume on or off.
func (e *Engine) SetNormalize(on bool) {
	e.mu.Lock()
	if on && !e.normalize {
		e.comp.reset()
	}
	e.normalize = on
	e.mu.Unlock()
}

// SetLoudness turns Even loudness on or off: each track plays brought to
// the level (SetLoudnessLevel), as its Measured source tells, turned down
// when it is louder and up, by 6 dB at most, when it is quieter.
func (e *Engine) SetLoudness(on bool) {
	e.mu.Lock()
	e.loudness = on
	e.mu.Unlock()
}

// SetLoudnessLevel sets the level, in LKFS, that Even loudness brings
// tracks to, -14 at first. A track that plays glides to its new trim, as
// it does when Even loudness turns on.
func (e *Engine) SetLoudnessLevel(lkfs float64) {
	e.mu.Lock()
	e.level = lkfs
	e.mu.Unlock()
}

// SetSurround has the output play six channels where the device has them,
// for 5.1 surround tracks, or two: an output that plays starts again with
// them. Surround tracks are mixed down to stereo, as their streams ask, on
// two channels; stereo tracks play on the front left and right of six.
func (e *Engine) SetSurround(on bool) {
	e.mu.Lock()
	changed := e.surround != on
	e.surround = on
	e.mu.Unlock()
	if changed {
		e.restartOutput(false)
	}
}

// outputChannels is the channels the engine asks an output for.
func (e *Engine) outputChannels() int {
	if e.surround {
		return maxChannels
	}
	return 2
}

// trimOf returns the trim of deck d, toward its target: the gain that
// brings its track to an even loudness, while Even loudness is on and the
// track's loudness is known, else 1: its album's, while it plays within
// its album (albumloudness.go). A deck takes its trim at once with its
// first frames, so a track starts at its level; after, the trim glides to
// a new target, as the volume does, and over seconds to one a measure
// told late. On the audio thread.
func (e *Engine) trimOf(d *deck, frames bool) *smoother {
	target := 1.0
	if lkfs := d.loudness(); e.loudness && !e.exact && !math.IsNaN(lkfs) {
		target = math.Pow(10, loudnessTrim(lkfs, e.level)/20)
	}
	switch {
	case d.trimmed:
		if d.late.Swap(false) {
			d.trim = newSmoother(d.trim.value, albumGlide, e.rate)
		}
		d.trim.target = target
		d.trim.settled()
	case frames:
		d.trim = newSmoother(target, glide, e.rate)
		d.trimmed = true
	}
	return &d.trim
}

// Analyse writes what the analyser gives now into out.
func (e *Engine) Analyse(out *Analysis) {
	e.an.analyse(out)
}

// Position returns the time of the active deck's track that is heard now.
func (e *Engine) Position() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.position()
}

func (e *Engine) position() time.Duration {
	d := e.decks[e.active]
	if d == nil {
		return 0
	}
	pos := d.ring.Load().time(d.heard())
	if e.out != nil && !e.paused {
		// What waits to be heard plays the track at the deck's rate.
		pos -= time.Duration(float64(e.out.Delay()) * d.rate())
	}
	return max(0, pos)
}

func closeDecks(decks []*deck) {
	for _, d := range decks {
		if d != nil {
			go d.close()
		}
	}
}

// ensureOutput starts the output if it doesn't play.
func (e *Engine) ensureOutput() error {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	running := e.out != nil
	e.silentFor = 0
	e.outFailure = nil
	e.mu.Unlock()
	if running {
		return nil
	}
	e.awaitFormat()
	e.mu.Lock()
	e.unplayed()
	o := e.outputOptions()
	e.asking(o)
	e.mu.Unlock()
	out, err := e.start(o)
	if err != nil {
		e.mu.Lock()
		e.outRate = 0
		e.mu.Unlock()
		return err
	}
	e.mu.Lock()
	e.out, e.outChannels, e.outBits = out, o.Channels, o.Bits
	e.toDevice()
	// The output stopped, as playback stopped or a pause lasted: the
	// echo's and the reverb's tails are gone, and don't sound again, nor
	// does a cut of the limiter hold the next sound down.
	e.echo.stale, e.verb.stale = true, true
	e.limit.reset()
	e.mu.Unlock()
	return nil
}

// restartOutput starts the output that plays again, when it was asked for
// other channels than the engine asks for now, or always: the one that
// plays plays what it holds first (drain). One that fails to start fails
// as one that stops of itself does.
func (e *Engine) restartOutput(always bool) {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	out := e.out
	if out == nil || !always && e.outChannels == e.outputChannels() {
		e.mu.Unlock()
		return
	}
	e.out = nil
	e.mu.Unlock()
	e.drain(out)
	e.mu.Lock()
	e.unplayed()
	e.silentFor = 0
	// What to ask of the next is known once the one before played out:
	// the track that plays may have changed meanwhile.
	o := e.outputOptions()
	e.asking(o)
	e.mu.Unlock()
	next, err := e.start(o)
	if err != nil {
		e.mu.Lock()
		e.outRate = 0
		e.mu.Unlock()
		e.outputFailed(err)
		return
	}
	e.mu.Lock()
	e.out, e.outChannels, e.outBits = next, o.Channels, o.Bits
	e.toDevice()
	e.mu.Unlock()
}

// asking readies the engine for an output asked for as o, before it
// starts: the engine plays at the rate asked until the output tells
// another, and the decks decode for it. Its caller holds mu.
func (e *Engine) asking(o OutputOptions) {
	e.outRate = o.Rate
	e.setRate(o.Rate)
	e.retune()
}

// stopOutput stops the output, if it plays.
func (e *Engine) stopOutput() {
	e.outMu.Lock()
	defer e.outMu.Unlock()
	e.mu.Lock()
	out := e.out
	e.out, e.outRate = nil, 0
	e.mu.Unlock()
	if out != nil {
		out.Stop()
	}
}

// outputFailed is called by an output that stopped of itself.
func (e *Engine) outputFailed(err error) {
	e.mu.Lock()
	e.outFailure = err
	e.mu.Unlock()
	e.wake()
}

// render fills out, of frames of channels interleaved, 2 or 6, with what
// the decks play: the output's callback, on the audio thread.
func (e *Engine) render(out []float32, channels int) {
	if channels != maxChannels {
		channels = 2
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.draining {
		// The output plays what it holds before it stops: nothing more.
		clear(out)
		return
	}
	if channels != e.bus {
		// The device changed: the rest of the last quantum, of the other
		// channels, is dropped, and the filters forget the channels it
		// had beyond those both have.
		e.pending = nil
		e.eq.forget(min(e.bus, channels))
		e.echo.stale, e.verb.stale = true, true
		e.sound.forget()
		e.corr.forget(min(e.bus, channels))
		e.comp.forget(min(e.bus, channels))
		e.bus = channels
	}
	for len(out) > 0 {
		if len(e.pending) == 0 {
			e.renderQuantum()
			e.pending = e.quantumBuf[:channels*quantum]
		}
		n := copy(out, e.pending)
		out = out[n:]
		e.pending = e.pending[n:]
	}
}

// renderQuantum renders a quantum of the bus's channels into quantumBuf:
// the decks mixed, each at its loudness, then shaped (shape). A stereo
// deck plays on the front left and right of six channels; a surround deck
// is mixed down to two as its stream asks.
func (e *Engine) renderQuantum() {
	ch := e.bus
	buf := e.quantumBuf[:ch*quantum]
	clear(buf)
	sounding := false
	// Each deck that plays reads its frames, the active one first: a
	// crossfade into it holds while it has none, before either deck plays,
	// and the deck armed to follow it takes over once its track ended, for
	// the rest of the quantum (follow.go). They mix in their own order, by
	// which a fused multiply-add rounds their sum.
	// A crossfade that waits for its frame starts with the quantum that
	// reaches it (mix.go).
	if e.mix != nil && !e.paused {
		e.checkMix()
	}
	// A loop mix sets the decks' speeds for the quantum (loopmix.go).
	if e.looping() && !e.paused {
		e.loopTempo()
	}
	for _, d := range e.decks {
		if d != nil {
			d.stepGlide()
		}
	}
	decks, active := e.decks, e.active
	var reads [2]deckRead
	for _, i := range [2]int{active, 1 - active} {
		d, level := decks[i], e.levels[i]
		if d == nil || (level.value == 0 && level.target == 0) || reads[i].r != nil {
			continue
		}
		// A deck of frames at another rate than the engine plays, or of a
		// track the output opens again for, holds silent where it is, and
		// isn't late (rate.go).
		if !e.fits(d, d.ring.Load()) {
			if i == active {
				e.underrun = false
			}
			continue
		}
		// The track a loop mix fades in waits for its bar line.
		if i == active && e.looping() && !e.blend.loops.entered {
			if e.blend.loops.enter >= 0 {
				e.enterLoops(d, &reads[i])
			}
			continue
		}
		// A part the deck passes over isn't heard: it holds silent until
		// the loop moves it past. One that ends the active deck's track
		// ends it there.
		if d.holdsStill() {
			e.wake()
			if i == active && e.armed && d.endsAtPart() {
				e.follow(d, 0, &reads)
			}
			continue
		}
		// At the deck's speed, of its ring's channels: what follows, the
		// equalizer and the analyser too, takes what is heard.
		r := d.ring.Load()
		reads[i] = deckRead{r: r, n: d.read(r, e.deckBuf[i][:r.channels*quantum])}
		if i == active && e.fading && !e.looping() {
			e.followFade(d, r, reads[i].n)
		}
		if i == active && e.armed && d.played(r) {
			e.follow(d, reads[i].n, &reads)
		}
	}
	switch {
	case e.looping():
		e.stepLoops(decks[active], decks[1-active])
	case e.fading && e.blend.on && e.blend.started && !e.fadeHeld:
		e.stepBlend(decks[active], decks[1-active], reads[active].n)
	}
	for i, d := range decks {
		r, n, from := reads[i].r, reads[i].n, reads[i].from
		if r == nil {
			continue
		}
		sounding = true
		level := &e.levels[i]
		dch := r.channels
		if fx := &d.fx; fx.on() && n > from && !e.exact {
			fx.process(e.deckBuf[i][dch*from:dch*n], dch, e.rate)
		}
		trim := e.trimOf(d, n > from)
		var m *[2][6]float32
		if dch > ch {
			if m = d.downmix.Load(); m == nil {
				m = &defaultDownmix
			}
		}
		for f := range quantum {
			g := float32(d.gain.next() * level.next() * trim.next())
			if f < from || f >= n {
				continue
			}
			src, dst := e.deckBuf[i][dch*f:dch*f+dch], buf[ch*f:ch*f+ch]
			switch {
			case dch == ch:
				for c, v := range src {
					dst[c] += v * g
				}
			case m != nil:
				var l, r float32
				for c, v := range src {
					l += m[0][c] * v
					r += m[1][c] * v
				}
				dst[0] += l * g
				dst[1] += r * g
			default:
				dst[0] += src[0] * g
				dst[1] += src[1] * g
			}
		}
		if i == e.active {
			// A deck that crosses a silence it passes over runs dry, but
			// doesn't wait for the network (silence.go).
			e.underrun = n < quantum && !r.done.Load() && level.target > 0 && !r.crossing.Load()
			if n < quantum && r.done.Load() {
				e.wake() // the end, or a failure
			}
		}
	}
	e.shape(buf, ch)
	// The output stays on while the echo's or the reverb's tail sounds,
	// which exact playback sets aside.
	if sounding || !e.exact && (e.echo.ringing() || e.verb.ringing()) {
		e.silentFor = 0
	} else {
		e.silentFor += quantum
	}
}

// shape runs a quantum of the decks' mix, of ch channels interleaved,
// through the equalizer, the echo, the reverb and the stages after them
// (sound.go), the correction of headphones, the compressor, the limiter,
// which holds back the peaks any of them, Even loudness or a crossfade
// adds (limiter.go), the ring of what played last (heard.go), the
// volume, and into the analyser.
func (e *Engine) shape(buf []float32, ch int) {
	if e.exact {
		e.plainly(buf, ch)
		return
	}
	e.eq.process(buf, ch)
	e.echo.process(buf, ch)
	e.moods(buf, ch)
	e.verb.process(buf, ch)
	e.sound.process(buf, ch)
	e.corr.process(buf, ch)
	if e.normalize {
		e.comp.process(buf, ch, levelThreshold, levelKnee, levelRatio, levelAttack, levelRelease)
	}
	e.limit.process(buf, ch)
	e.heard.write(buf, ch)
	for i := 0; i < len(buf); i += ch {
		g := float32(e.master.next() * e.away.gain())
		for c := range ch {
			buf[i+c] *= g
		}
	}
	e.an.writeInput(buf, ch)
}

// defaultDownmix mixes 5.1 down to stereo as the standard does at its
// default levels, the center and surrounds at -3 dB, scaled down so that
// neither side can overload: for a surround deck whose stream told no
// downmix yet.
var defaultDownmix = func() [2][6]float32 {
	const c = 0.70710677
	const scale = 1 / (1 + 2*c)
	return [2][6]float32{
		{scale, 0, c * scale, 0, c * scale, 0},
		{0, scale, c * scale, 0, 0, c * scale},
	}
}()

// loop reports the engine's state to events, and stops the output when it
// has played silence for idleTime.
func (e *Engine) loop() {
	defer e.wg.Done()
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-e.closed:
			return
		case <-t.C:
		case <-e.notify:
		}
		e.report()
	}
}

func (e *Engine) report() {
	// A deck that reached a part it passes over goes past it, outside mu:
	// the audio thread doesn't wait for the seek.
	e.mu.Lock()
	decks := e.decks
	e.mu.Unlock()
	for _, d := range decks {
		if d != nil {
			d.passOver()
		}
	}
	e.mu.Lock()
	var stale *deck
	// The deck the active one followed, as its track ended (follow.go).
	followed := e.followed
	e.followed = nil
	// A crossfade ends as the track fading out faded out or ended, which a
	// pause holds, as followFade does a track fading in that has no audio.
	if other := 1 - e.active; e.fading && e.decks[other].faded() {
		e.fading = false
		stale, e.decks[other] = e.decks[other], nil
		e.levels[other] = ramp{}
		e.endHold()
		e.endBlend(false)
	}
	// The crossfade that waited for its frame started: the player hears
	// of that before anything of the track it fades into (mix.go).
	mixed := e.mixed
	e.mixed = ""
	d := e.decks[e.active]
	var (
		position, total time.Duration
		ended, failed   bool
		failure         error
		passes          []Skip
		outFailure      = e.outFailure
		buffering       = e.underrun && !e.paused
		idle            = e.out != nil && e.silentFor >= framesAt(idleTime, int64(e.rate)) && !e.fading
		playing         = !e.paused
		refit           = e.refits(d)
		// readied is set once the active deck read its headers: its length
		// is known then, though it may wait paused.
		readied bool
	)
	e.outFailure = nil
	if d == nil {
		e.reported.ready = nil
	} else {
		position = e.position()
		var ready bool
		if total, ready = d.info(); ready && e.reported.ready != d {
			e.reported.ready, readied = d, true
		}
		passes = d.passed()
		r := d.ring.Load()
		// A stretch plays what it holds after the ring ran out; a deck cut
		// at a part that ends its track ends there. One that repeats a part
		// up to its track's end doesn't, when its ring ran dry after
		// passOver looked: the next report seeks it back to the part's start.
		if cut := d.cut.Load(); cut || r.done.Load() && r.readable() == 0 && !d.pending(r) && !d.endsInLoop() {
			if failure = d.failure(); failure != nil && !cut {
				failed = e.reported.failed != r
				e.reported.failed = r
			} else {
				ended = e.reported.ended != r && !e.fading && !e.follows(d) && e.mix == nil
				if ended {
					e.reported.ended = r
				}
			}
		}
	}
	reportBuffering := buffering != e.reported.buffering
	e.reported.buffering = buffering
	if ended || failed || outFailure != nil {
		e.paused = true
		e.levels = [2]ramp{}
	}
	e.mu.Unlock()
	closeDecks([]*deck{stale})
	// What plays now followed what ended: the player hears of that before
	// anything of it.
	if followed != nil {
		e.tellFollowed(followed, d)
	}
	if m, ok := e.events.(MixEvents); ok && mixed != "" {
		m.Mixed(mixed)
	}

	if outFailure != nil {
		e.stopOutput()
		e.events.Playing(false)
		if !errors.Is(outFailure, ErrInterrupted) {
			e.events.Error(ErrNoOutput)
		} else if i, ok := e.events.(InterruptEvents); ok {
			i.Interrupted()
		}
		return
	}
	if refit {
		// The track that plays wants samples the output wasn't opened for:
		// it opens again for them.
		e.restartOutput(true)
	}
	if d != nil && (playing || ended || readied || time.Duration(e.lastTime.Load()) != position) {
		e.lastTime.Store(int64(position))
		e.events.Time(position, total)
	}
	if reportBuffering {
		e.events.Buffering(buffering)
	}
	if s, ok := e.events.(SkipEvents); ok {
		for _, p := range passes {
			s.Skipped(d.url, p.From, p.To)
		}
	}
	switch {
	case failed:
		e.events.Playing(false)
		e.events.Error(failure)
	case ended:
		e.events.Playing(false)
		e.events.Ended()
	}
	if idle {
		e.outMu.Lock()
		e.mu.Lock()
		still := e.out != nil && e.silentFor >= framesAt(idleTime, int64(e.rate)) && !e.fading
		out := e.out
		if still {
			e.out, e.outRate = nil, 0
		}
		e.mu.Unlock()
		if still {
			out.Stop()
		}
		e.outMu.Unlock()
	}
}
