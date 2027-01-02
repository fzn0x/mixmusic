package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/aac"
	"github.com/fzn0x/mixmusic/ape"
	"github.com/fzn0x/mixmusic/flac"
	"github.com/fzn0x/mixmusic/mp4"
	"github.com/fzn0x/mixmusic/ogg"
	"github.com/fzn0x/mixmusic/webm"
)

// Source is the file of a track, WebM or MP4, or the packed audio of a live
// stream, as a deck reads it: its bytes as they arrive. A Read that waits
// for bytes returns an error once the interrupted function its Opener got
// returns true; Wake makes such a Read check it again.
type Source interface {
	io.ReadSeeker
	Wake()
	Close() error
}

// Local is a Source that tells whether its audio is on this computer, as
// a file's or a download's: a read of it that fails then, as of a file
// cut short or on a drive unplugged, is the file's failure, not the
// network's.
type Local interface {
	Local() bool
}

// Shortened is a Source that tells whether it lost the end of its audio as
// it played, as a file on this computer cut short meanwhile: the end of the
// file it reads then is a failure of the file, not the end of the track.
type Shortened interface {
	Shortened() bool
}

// Whole is a Source that can keep downloading its track whole, from its
// start, while a deck reads far ahead of it: as a deck that passes over
// parts of its track (skip.go) asks it to, so that the track goes to the
// cache as one played through does.
type Whole interface {
	KeepWhole()
}

// Opener opens the Source of a track's URL, whose reads stop waiting when
// interrupted returns true. Its errors say why in the words of the
// interface, as the player shows them.
type Opener func(ctx context.Context, url string, interrupted func() bool) (Source, error)

// The failures of a deck, as the web player words those of its audio
// element.
var (
	errNetwork     = errors.New("the network failed while loading the audio")
	errDecode      = errors.New("the audio could not be decoded")
	errUnsupported = errors.New("the audio format is not supported")
	// errFile is errNetwork of a Local source, in the words MixMusic
	// has for a file on this computer.
	errFile = errors.New("Can't read the file")
)

// opusHead is what a deck needs of an OpusHead (RFC 7845, section 5.1).
type opusHead struct {
	channels int
	preSkip  int
	gain     int // in 1/256 dB
}

func parseOpusHead(b []byte) (opusHead, error) {
	if len(b) < 19 || string(b[:8]) != "OpusHead" || b[8]>>4 != 0 {
		return opusHead{}, errUnsupported
	}
	h := opusHead{
		channels: int(b[9]),
		preSkip:  int(binary.LittleEndian.Uint16(b[10:])),
		gain:     int(int16(binary.LittleEndian.Uint16(b[16:]))),
	}
	// Mapping family 0 is mono or stereo in one stream; the others, as
	// surround sound, need a multistream decoder.
	if b[18] != 0 || h.channels < 1 || h.channels > 2 {
		return opusHead{}, errUnsupported
	}
	return h, nil
}

// deck plays one track: its goroutine reads the track's file, decodes it,
// and fills the ring the audio thread plays from.
type deck struct {
	url string
	// ring is the ring of the current position: a new one at each seek,
	// which drops at once what the old one held. Its frames are of the
	// track's channels, once the deck read them, else stereo.
	ring atomic.Pointer[ring]
	// downmix is the stereo downmix of a surround track, as its stream
	// asks for it, once the deck decoded a frame of it: the audio thread
	// mixes its six channels down with it when the output plays two.
	downmix atomic.Pointer[[2][6]float32]
	// gain is the deck's gain, a ramp for crossfades: the audio thread's.
	gain ramp
	// playing is whether the deck plays, or holds at its position.
	playing atomic.Bool
	// live is set once the deck opened a live stream, which can't seek.
	live atomic.Bool
	// lkfs is the loudness of the track, in LKFS, as the bits of a
	// float64: NaN until the deck opened a Measured source, which it does
	// before it decodes a frame.
	lkfs atomic.Uint64
	// albumLKFS is the loudness of the track's album, likewise, which the
	// track is brought to its level from while album is set: the Cue had
	// it play within its album (albumloudness.go). late is set when
	// SetMeasure told them after the deck opened its track.
	albumLKFS atomic.Uint64
	album     atomic.Bool
	late      atomic.Bool
	// trim turns a loud track down to an even loudness, and trimmed tells
	// that it took its level, with the deck's first frames: the audio
	// thread's.
	trim    smoother
	trimmed bool
	// speed is the speed the deck plays at, from MinSpeed to MaxSpeed, at
	// its track's own pitch, and stretch what plays it so: the audio
	// thread's.
	speed   float64
	stretch stretcher
	// base is the speed the deck plays at once a blend that matched it to
	// another's beats ended, glide its way back to it, and fx its filters
	// through a blend (mix.go): the audio thread's.
	base  float64
	glide speedGlide
	fx    deckFilter
	// pitched is the reels the deck's tape plays on through a blend that
	// moves its pitch, at its tempo (pitch.go): nil for none. Engine.mu
	// guards it, as it does speed.
	pitched *reels
	// loop is the loop the deck plays of its track, as a loop mix asks
	// (loop.go): nil for none.
	loop atomic.Pointer[deckLoop]
	// plan is what the deck passes over of its track (skip.go), once it
	// knows the track's length: nil for nothing. jump is the part of it
	// the audio thread found the deck in, until the engine's loop moves it
	// past, and cut is set once it reached the one that ends the track,
	// where it holds silent, ended, until a seek.
	plan atomic.Pointer[skipPlan]
	jump atomic.Pointer[skipSpan]
	cut  atomic.Bool
	// abState is the part of its track the deck repeats (abloop.go).
	abState
	// sought is set once the deck was sought.
	sought atomic.Bool
	// silence is what the deck passes over of its track's silences, a
	// Silence, as SetSilence said, and ahead its reads ahead in one
	// (silence.go).
	silence atomic.Int32
	ahead   aheadState
	// mood is the sound mood the deck plays its track in (mood.go), and
	// reels its tape's, which tape fades to: Engine.mu guards them, as it
	// does speed, and tape is the audio thread's.
	mood  Mood
	reels *reels
	tape  tape
	// slow is how much slower than its speed the deck's stretch plays, as
	// its tape plays the pitch set at its tempo (mood.go): 1, or 0, for
	// none. keyed is the reels of the pitch alone, which the tape of a
	// live stream plays on, at its own speed: nil for none. Engine.mu
	// guards them, as it does speed.
	slow  float64
	keyed *reels

	cancel context.CancelFunc
	done   chan struct{}
	// changed wakes the goroutine for a seek.
	changed chan struct{}

	// tune is the engine's tuning (rate.go), which tells the rate the deck
	// decodes its track at: nil for Rate. known is what its file holds,
	// once it read its headers, for the audio thread.
	tune  *atomic.Pointer[tuning]
	known atomic.Pointer[Format]

	mu       sync.Mutex
	channels int           // of the track, once its headers were read: 2 before
	hz       int           // the rate of the frames of the rings it makes
	seekTo   time.Duration // a seek asked for, or -1
	gen      int64         // the seeks asked for, which a loop is of one of
	src      Source        // the open source, to wake for seeks
	err      error         // why the deck failed
	duration time.Duration
	ready    bool // whether the headers were read
	// holds is what the track holds, once they were.
	holds Format
	// skips are the parts of the track the deck passes over, as the
	// engine was told, and passes those it passed over that the engine's
	// loop hasn't told of yet.
	skips, passes []Skip
}

// newDeck starts a deck of url at start, at Rate. notify is called, from
// the deck's goroutine, when its state changes.
func newDeck(url string, start time.Duration, open Opener, notify func()) *deck {
	return newDeckSkipping(url, start, nil, open, notify)
}

// newDeckSkipping is newDeck of a deck that passes over skips of its
// track: from the end of the one it starts in, if any.
func newDeckSkipping(url string, start time.Duration, skips []Skip, open Opener, notify func()) *deck {
	return newDeckSilent(url, start, skips, SilenceKept, open, notify)
}

// newDeckSilent is newDeckSkipping of a deck that passes over the
// silences of its track as silence says, from its first frame
// (silence.go).
func newDeckSilent(url string, start time.Duration, skips []Skip, silence Silence, open Opener, notify func()) *deck {
	return newDeckLooping(url, start, skips, nil, silence, open, notify, nil)
}

// newDeckLooping is newDeckSilent of a deck that plays loop of its track,
// if not nil (loop.go), at the rate tune tells (rate.go), Rate for nil.
func newDeckLooping(url string, start time.Duration, skips []Skip, loop *deckLoop, silence Silence, open Opener,
	notify func(), tune *atomic.Pointer[tuning]) *deck {
	ctx, cancel := context.WithCancel(context.Background())
	rate := tuned(tune).plays
	d := &deck{
		url:      url,
		gain:     ramp{value: 1, target: 1},
		trim:     newSmoother(1, glide, rate),
		speed:    1,
		base:     1,
		cancel:   cancel,
		done:     make(chan struct{}),
		changed:  make(chan struct{}, 1),
		seekTo:   -1,
		channels: 2,
		hz:       rate,
		skips:    skips,
		tune:     tune,
	}
	d.lkfs.Store(math.Float64bits(math.NaN()))
	d.albumLKFS.Store(math.Float64bits(math.NaN()))
	d.ring.Store(newRingAt(framesAt(start, int64(rate)), 2, rate))
	d.stretch.sized(rate)
	d.loop.Store(loop)
	d.silence.Store(int32(silence))
	go func() {
		defer close(d.done)
		cur := d.ring.Load()
		err := d.play(ctx, start, &cur, open, notify)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			d.mu.Lock()
			d.err = err
			d.mu.Unlock()
		}
		cur.done.Store(true)
		notify()
	}()
	return d
}

// close stops the deck's goroutine, and waits for it.
func (d *deck) close() {
	d.cancel()
	d.wake()
	<-d.done
}

// seek moves the deck to t: a new ring starts there, which the deck's
// goroutine fills. A live stream stays where it is. The deck's loop goes.
func (d *deck) seek(t time.Duration) { d.seekWith(t, nil) }

// seekWith is seek, the deck looping loop from t on, if not nil.
func (d *deck) seekWith(t time.Duration, loop *deckLoop) {
	if d.live.Load() {
		return
	}
	t = max(0, t)
	// A seek once the track ended plays it again, its parts passed over
	// again; one into a part passed over plays it.
	if r := d.ring.Load(); d.cut.Load() || r.done.Load() && r.readable() == 0 {
		d.replay()
	}
	d.sought.Store(true)
	d.mu.Lock()
	d.seekTo = t
	d.ring.Store(newRingAt(framesAt(t, int64(d.hz)), d.channels, d.hz))
	d.gen++
	if loop != nil {
		loop.gen = d.gen
	}
	d.loop.Store(loop)
	d.mu.Unlock()
	// A part the deck held at gives way once the new ring is there.
	d.jump.Store(nil)
	d.cut.Store(false)
	d.back.Store(false)
	d.wake()
}

func (d *deck) wake() {
	d.mu.Lock()
	src := d.src
	d.mu.Unlock()
	if src != nil {
		src.Wake()
	}
	select {
	case d.changed <- struct{}{}:
	default:
	}
}

func (d *deck) seekPending() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.seekTo >= 0
}

// takeSeek returns the seek asked for, if any, with its ring and the
// count of seeks it is: the goroutine fills that ring, not a later
// seek's.
func (d *deck) takeSeek() (time.Duration, *ring, int64, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := d.seekTo
	if t < 0 {
		return 0, nil, 0, false
	}
	d.seekTo = -1
	return t, d.ring.Load(), d.gen, true
}

// position returns the frame of the track the deck reads from its ring.
func (d *deck) position() int64 { return d.ring.Load().position() }

// read moves up to len(out)/r.channels frames of r, at the deck's rate,
// into out, and returns how many: on the audio thread.
func (d *deck) read(r *ring, out []float32) int {
	return d.tape.read(&d.stretch, r, out, d.tempo(), d.wanted())
}

// rate is the speed the deck plays at, as it is heard: its tempo on the
// tape it asks for. Engine.mu guards it, as it does speed.
func (d *deck) rate() float64 {
	if r := d.wanted(); r != nil {
		return d.tempo() * r.shift
	}
	return d.tempo()
}

// tempo is the speed the deck's stretch plays at, at its track's own
// pitch: its speed, slower by the pitch its tape plays it at, and slowed
// so that its tape plays no faster than MaxSpeed, but a live stream's
// own, as it comes only as fast as it is broadcast, slower only by its
// pitch. Engine.mu guards it, as it does speed.
func (d *deck) tempo() float64 {
	if d.live.Load() {
		if k := d.keyed; k != nil {
			return 1 / k.shift
		}
		return 1
	}
	speed := d.speed
	if d.slow > 0 && d.slow != 1 {
		speed /= d.slow
	}
	if p := d.pitched; p != nil {
		// The stretch plays slower by the pitch as the tape plays faster
		// by it: the track keeps the rate heard on its mood's tape.
		speed *= d.moodShift() / p.shift
	}
	speed = min(max(speed, minStretch), maxStretch)
	if r := d.wanted(); r != nil {
		return min(speed, MaxSpeed/r.shift)
	}
	return speed
}

// wanted is the reels the deck's tape plays on: those of a blend that
// moves its pitch, else its mood's; a live stream's, those of its pitch
// alone.
func (d *deck) wanted() *reels {
	if d.live.Load() {
		return d.keyed
	}
	if d.pitched != nil {
		return d.pitched
	}
	return d.reels
}

// heard returns the frame of the track the deck plays next, which the
// stretch may hold back from what it read, past the silence dropped before
// it (silence.go). Through a loop's passes, it is the frame of the loop that
// plays: on the audio thread.
func (d *deck) heard() int64 { return d.heardLoop().track(d.playsAt()) }

// playsAt returns the deck's own frame it plays next: its track's, past
// the silence dropped before it, but for the passes of a loop after its
// first, which count on (loop.go). On the audio thread.
func (d *deck) playsAt() int64 {
	r := d.ring.Load()
	return r.track(d.heardAt(r))
}

// heardAt returns the frame of r, from its start, the deck plays next: on
// the audio thread.
func (d *deck) heardAt(r *ring) int64 {
	p := d.stretch.position(r)
	if held := d.tape.held(r); held > 0 {
		// What the tape holds plays after it.
		p = max(0, p-int64(math.Round(held*d.tempo())))
	}
	return p
}

// pending reports whether the deck has more of r to play than r holds: on
// the audio thread.
func (d *deck) pending(r *ring) bool { return d.stretch.pending(r) || d.tape.pending(r) }

// left returns the frames heard, at the deck's rate, of its track left to
// play, and whether it knows them: from the end of its ring, once that
// holds the rest of the track, the silence it passed over left out, else
// from the track's duration. On the audio thread.
func (d *deck) left() (int64, bool) {
	r := d.ring.Load()
	at := d.heardAt(r)
	var n int64
	if r.done.Load() {
		n = r.write.Load() - at
	} else if total, ready := d.info(); ready && total > 0 {
		n = d.heardLoop().deckFrame(r.span(total)) - d.playsAt()
	} else {
		return 0, false
	}
	return int64(float64(max(0, n)) / d.rate()), true
}

// faded reports whether the deck, as it fades out, is silent for good: its
// gain reached 0, or its track ended, or failed, or there is no deck. On
// the audio thread.
func (d *deck) faded() bool {
	if d == nil || d.cut.Load() {
		return true
	}
	r := d.ring.Load()
	return d.gain.value == 0 && d.gain.target == 0 || r.done.Load() && r.readable() == 0 && !d.pending(r)
}

// failure returns why the deck failed, or nil.
func (d *deck) failure() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// info returns the track's duration, and whether the deck read it yet.
func (d *deck) info() (time.Duration, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.duration, d.ready
}

// play opens the track and decodes it from start into *cur, the ring of
// the position it plays, following seeks, until the deck closes: it
// returns nil then, or why it failed.
func (d *deck) play(ctx context.Context, start time.Duration, cur **ring, open Opener, notify func()) (err error) {
	interrupted := func() bool { return ctx.Err() != nil || d.seekPending() }
	src, err := open(ctx, d.url, interrupted)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	// A file on this computer that can't be read isn't the network failing.
	defer func() {
		if l, ok := src.(Local); ok && err == errNetwork && l.Local() {
			err = errFile
		}
	}()
	// Before any frame: the audio thread sees the loudness with the first
	// frames the ring gives it.
	d.measured(src)
	d.mu.Lock()
	d.src = src
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.src = nil
		d.mu.Unlock()
		src.Close()
	}()

	var tr track
	var tm timing
	// gen is the seek the decoding is of, and loop what it keeps of the
	// deck's loop (loop.go).
	var gen int64
	var loop loopWriter
	for {
		tr, tm, err = openTrack(src)
		if err == nil || !interrupted() {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		// A seek before the headers came: the decoding starts there, and
		// the headers are read again.
		start, *cur, gen, _ = d.takeSeek()
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return errNetwork
		}
	}
	if err != nil {
		return err
	}
	delay := tm.delay
	ch := tr.channels()
	d.live.Store(tm.live)
	d.mu.Lock()
	if tm.total > delay {
		d.duration = tm.total - delay
	}
	d.ready = true
	d.holds = describe(tr)
	d.holds.Duration = d.duration
	f := d.holds
	d.known.Store(&f)
	// The rings from now on hold frames of the track's channels, at the
	// rate the engine's tuning has the track play at: the one the audio
	// thread reads takes them before it got a frame, as the one a seek
	// asked for meanwhile, which the loop below takes.
	d.channels = ch
	d.hz = tuned(d.tune).rateFor(f.SampleRate)
	rate := d.hz
	if r := d.ring.Load(); r.channels != ch || r.rate != rate {
		nr := newRingAt(framesAt(r.time(r.start), int64(rate)), ch, rate)
		d.ring.Store(nr)
		if *cur == r {
			*cur = nr
		}
	}
	// Its length tells what the deck passes over of it: a part it starts
	// in, it starts at the end of, unless a seek came meanwhile.
	d.replan()
	if r := d.ring.Load(); r == *cur && d.seekTo < 0 {
		if past := d.passStart(start); past != start {
			start = past
			nr := newRingAt(framesAt(start, int64(rate)), ch, rate)
			d.ring.Store(nr)
			*cur = nr
		}
	}
	d.mu.Unlock()
	// The track decodes at Rate as it opens: at another rate, its
	// converter converts to that.
	if rate != Rate {
		if err := tr.retune(rate); err != nil {
			return err
		}
	}
	notify()

	// next is the frame of the stream, codec delay included, of the next
	// sample decoded, once known, at rate; skip is the frame to play from.
	var next, skip int64
	seekTo := func(t time.Duration) error {
		target := t + delay
		if err := tr.seek(max(0, target-tm.preRoll)); err != nil {
			return err
		}
		next, skip = -1, framesAt(target, int64(rate))
		return nil
	}
	// wait waits for space in the ring, unless a seek or the end comes.
	wait := func(space <-chan struct{}) bool {
		for !interrupted() {
			select {
			case <-space:
				return true
			case <-d.changed:
			case <-ctx.Done():
			}
		}
		return false
	}
	// atEnd waits at the end of the track for a seek, or for the end of
	// the deck.
	atEnd := func() bool {
		for !interrupted() {
			select {
			case <-d.changed:
			case <-ctx.Done():
			}
		}
		return ctx.Err() == nil
	}
	// write plays the frames of pcm, which follow those decoded before,
	// from from to to and from skip on, through the gate that passes over
	// silence (silence.go).
	gate := newSilenceGate(d, ctx, src, ch, tm.live)
	defer gate.stop()
	gate.put = func(r *ring, pcm []float32, wait func(<-chan struct{}) bool) {
		d.put(&loop, r, gen, pcm, wait)
	}
	gate.looped = func() bool {
		l := d.loop.Load()
		return l != nil && l.gen == gen && !l.failed.Load()
	}
	write := func(pcm []float32, from, to int64) {
		if next < skip {
			from = max(from, min(skip-next, to))
		}
		next += int64(len(pcm) / ch)
		if from < to {
			gate.write(*cur, pcm[int64(ch)*from:int64(ch)*to], wait)
		}
	}
	gate.reset(start, rate)
	if err := seekTo(start); err != nil {
		if !interrupted() {
			return readError(err)
		}
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		if t, r, g, ok := d.takeSeek(); ok {
			*cur, gen = r, g
			// A ring of another rate, as the engine's changed: the track
			// decodes at it from the seek on.
			if r.rate != rate {
				if err := tr.retune(r.rate); err != nil {
					return err
				}
				rate = r.rate
			}
			gate.reset(t, rate)
			notify()
			if err := seekTo(t); err != nil {
				if interrupted() {
					continue
				}
				return readError(err)
			}
		}
		err := tr.read()
		if err != nil && err != io.EOF && !interrupted() && d.brokeNearEnd(err, next, skip, delay, rate) {
			err = io.EOF // what's left is less than loading it again costs
		}
		if err == io.EOF {
			// A file cut short as it played ends at the cut, as a whole one
			// ends at its end: only the file tells them apart.
			if s, ok := src.(Shortened); ok && s.Shortened() {
				return errFile
			}
			if pcm := tr.end(); len(pcm) > 0 {
				write(pcm, 0, int64(len(pcm)/ch))
			}
			gate.end(*cur, wait)
			d.loopEnded(&loop, *cur, gen, wait)
			(*cur).done.Store(true)
			notify()
			if !atEnd() {
				return nil
			}
			continue
		}
		if err != nil {
			if interrupted() {
				continue // a seek, or the end of the deck
			}
			return readError(err)
		}
		p, err := tr.decode()
		if err != nil {
			return err
		}
		if next < 0 {
			next = p.at
		}
		if p.downmix != nil && p.downmix != d.downmix.Load() {
			d.downmix.Store(p.downmix) // before the frames it mixes down
		}
		write(p.pcm, int64(p.from), int64(p.to))
	}
}

// readError words a failure of the reader for the player.
func readError(err error) error {
	if errors.Is(err, webm.ErrFormat) || errors.Is(err, errors.ErrUnsupported) || errors.Is(err, webm.ErrNoAudio) ||
		errors.Is(err, mp4.ErrFormat) || errors.Is(err, mp4.ErrNoAudio) || errors.Is(err, aac.ErrFormat) ||
		errors.Is(err, flac.ErrFormat) || errors.Is(err, ape.ErrFormat) || errors.Is(err, ogg.ErrFormat) || errors.Is(err, errWAV) || errors.Is(err, errAIFF) || errors.Is(err, errMP3) {
		return fmt.Errorf("%w (%v)", errUnsupported, err)
	}
	return errNetwork
}

// endSlack is how close to its end a track whose stream breaks off ends
// there, rather than failing: loading it again for the moment left costs
// more silence than the moment holds.
const endSlack = time.Second

// brokeNearEnd reports whether err, a read that failed with the track
// decoded up to frame next of the stream (codec delay included), or from
// frame skip on before the first packet after a seek, frames at rate, is
// the stream breaking off within endSlack of the track's end. A track
// whose duration the file doesn't tell has no end to be near.
func (d *deck) brokeNearEnd(err error, next, skip int64, delay time.Duration, rate int) bool {
	if readError(err) != errNetwork {
		return false // a file it can't read, not a break
	}
	total, _ := d.info()
	at := next
	if at < 0 {
		at = skip
	}
	return total > 0 && durationAt(at, int64(rate))-delay >= total-endSlack
}

// ramp moves a gain linearly, as linearRampToValueAtTime does.
type ramp struct {
	value, target float64
	step          float64 // per frame
}

// to starts a ramp to target over d, of frames at rate; at once when d is
// 0.
func (r *ramp) to(target float64, d time.Duration, rate int) {
	r.over(target, framesAt(d, int64(rate)))
}

// rated has a ramp under way of frames at from go on over as long at to.
func (r *ramp) rated(from, to int) { r.step *= float64(from) / float64(to) }

// over starts a ramp to target over n frames; at once when n is 0.
func (r *ramp) over(target float64, n int64) {
	r.target = target
	if n > 0 {
		r.step = (target - r.value) / float64(n)
		return
	}
	r.value, r.step = target, 0
}

// next returns the gain of the next frame.
func (r *ramp) next() float64 {
	if r.value != r.target {
		r.value += r.step
		if r.step == 0 || (r.step > 0) == (r.value >= r.target) {
			r.value, r.step = r.target, 0
		}
	}
	return r.value
}
