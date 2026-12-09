package audio

// Skip silence (#552): a deck passes over the silences of its track as
// SetSilence asks, as it decodes it, before its speed, Even loudness, the
// equalizer and the volume, so that neither the volume nor the effects
// change what is silence. A stretch is silent while every channel's peak
// stays under automix.SilentLevel, -50 dBFS, the level under which Automix
// takes the ends of songs for silence (#551): frame by frame, so that no
// frame above it is ever dropped. Of a silence of automix.SilentFor, a
// second, or longer, in the track's own time, silenceKeep plays at each
// side, and the rest is dropped, the two sides joined by an equal-power
// crossfade of silenceJoin so that the join can't click: a gap of any
// length sounds as half a second, and the shorter silences, rests and
// breaths, play as recorded.
//
// The deck crosses what it drops as fast as it decodes, while its ring
// plays what it holds, and the engine shows no buffering as the ring runs
// dry meanwhile (ring.crossing). The ring keeps where frames were dropped
// from it (ring.drops), so that where the deck is heard (heard), which the
// clock, the seek bar, synced lyrics and a podcast's resume take, stays in
// the track's own time and jumps forward over a cut; the frames read from
// it (position), which tell whether a preloaded track played yet, don't.
//
// SilenceAtEnds passes over only the silence before a track's first sound
// and the one after its last. A deck that decodes its track from its start
// holds the first back as any. Of a later one, it reads ahead in what is on
// this computer of the track's audio (Ahead), never past it, as a read past
// what came would move its download there: once it finds that the silence
// lasts to the end, it passes over the rest of it. Until then, as while
// that audio hasn't come, the silence plays as recorded.

import (
	"context"
	"errors"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/automix"
)

// Silence is what the engine passes over of the silences of the tracks it
// plays (SetSilence).
type Silence int32

const (
	// SilenceKept plays every silence as recorded, as at first.
	SilenceKept Silence = iota
	// SilenceSkipped passes over every silence of automix.SilentFor or
	// longer, wherever it is in a track.
	SilenceSkipped
	// SilenceAtEnds passes over only the silence before a track's first
	// sound and the one after its last.
	SilenceAtEnds
)

const (
	// silenceKeep is what plays of each side of a silence passed over, and
	// silenceJoin the crossfade that joins them.
	silenceKeep = 250 * time.Millisecond
	silenceJoin = 10 * time.Millisecond
	// aheadAgain is how much more of a silence a deck plays before it reads
	// ahead in it again, when what it read ahead in hadn't come.
	aheadAgain = 2 * time.Second
	// aheadTo is as far as a read ahead goes: past the end of any track.
	aheadTo = 24 * time.Hour
)

// The frames of silenceKeep, silenceJoin and automix.SilentFor at Rate: a
// gate counts them at the rate of the ring it fills (silenceGate.rated).
const (
	keepFrames   = int64(silenceKeep) * Rate / int64(time.Second)
	joinFrames   = int64(silenceJoin) * Rate / int64(time.Second)
	silentFrames = int64(automix.SilentFor) * Rate / int64(time.Second)
)

// silentPeak is automix.SilentLevel as a sample's magnitude: a frame is
// silent while every channel is under it.
var silentPeak = float32(math.Pow(10, float64(automix.SilentLevel)/20))

// errStale is why a read ahead stopped: the deck left the silence it read
// ahead in.
var errStale = errors.New("the silence read ahead in was left")

// SetSilence has the decks pass over the silences of their tracks as s
// says, from now on: those that play now, from the frames they decode
// next, and those that Load, Preload and Crossfade make later. A live
// stream plays every sample.
func (e *Engine) SetSilence(s Silence) {
	e.mu.Lock()
	e.silence = s
	decks := e.decks
	e.mu.Unlock()
	for _, d := range decks {
		if d != nil {
			d.silence.Store(int32(s))
		}
	}
}

// Ahead is a Source that reads ahead of a deck in what is on this computer
// of its audio: a deck of SilenceAtEnds reads ahead in a silence to find
// whether it lasts to the end of the track.
type Ahead interface {
	// Ahead returns a reader of the source's audio, from its start, apart
	// from the source's own reads, that reads only what is on this
	// computer: a read of a byte that isn't fails at once, rather than
	// download it, as that would move the source's download there.
	Ahead() (io.ReadSeekCloser, error)
}

// aheadState is what a deck keeps of its reads ahead in silences, which run
// one at a time, beside its goroutine.
type aheadState struct {
	// run is the number of the silence the deck decodes, which a read
	// ahead of another one stops at; quiet is the one a read ahead found
	// to last to the end of the track, and loud one it found not to.
	run, quiet, loud atomic.Int64
	busy             atomic.Bool
	wg               sync.WaitGroup
}

// ringDrop is where frames of a silence were dropped from a ring: from its
// frame at on, its frames are total frames further into the track, all
// those dropped before them.
type ringDrop struct{ at, total int64 }

// dropped returns how many frames of the track were dropped from the ring
// before its frame i, on any goroutine, allocating nothing.
func (r *ring) dropped(i int64) int64 {
	p := r.drops.Load()
	if p == nil {
		return 0
	}
	drops := *p
	for k := len(drops) - 1; k >= 0; k-- {
		if drops[k].at <= i {
			return drops[k].total
		}
	}
	return 0
}

// track returns the frame of the track of the ring's frame i, counted
// from its start: past the silence dropped before it.
func (r *ring) track(i int64) int64 { return r.start + i + r.dropped(i) }

// drop tells that the frames the writer writes next come n frames of the
// track after those it wrote last: before it writes them. The writer's.
func (r *ring) drop(n int64) {
	var drops []ringDrop
	if p := r.drops.Load(); p != nil {
		drops = *p
	}
	total := n
	if len(drops) > 0 {
		total += drops[len(drops)-1].total
	}
	// A new slice, as the reader may hold the old one.
	next := append(drops[:len(drops):len(drops)], ringDrop{at: r.write.Load(), total: total})
	r.drops.Store(&next)
}

// silenceGate takes the frames a deck decodes of its track into its ring,
// passing over its silences as the deck's silence says: the deck's
// goroutine's.
type silenceGate struct {
	d    *deck
	ctx  context.Context
	src  Source
	ch   int
	live bool
	// put writes frames into the ring, as the deck's loop has it
	// (loop.go), and looped tells whether the deck plays a loop of the
	// track it decodes: the gate passes over nothing then, as the frames
	// the loop keeps count the track's own.
	put    func(r *ring, pcm []float32, wait func(<-chan struct{}) bool)
	looped func() bool
	// at is the frame of the track of the next frame the gate takes.
	at int64
	// quiet is set while the frames the gate takes are silent, run is how
	// many it took of the silence under way, and runs counts the
	// silences; leading is set while the deck, which decoded its track
	// from its start, heard no sound of it yet.
	quiet   bool
	run     int64
	runs    int64
	leading bool
	// held are the frames of the silence under way held back past its
	// head, while holding, until it lasted silentN.
	held    []float32
	holding bool
	// cutting is set while the gate passes over the silence under way:
	// the frames after those played go to fade, the side the join fades
	// out of, then the last keepN of them to tail, a ring of them,
	// which drops the older ones, dropped counting them. fadeN and tailN
	// are the frames that went to each.
	cutting      bool
	fade, tail   []float32
	fadeN, tailN int64
	dropped      int64
	// aheadAt is how long the silence under way is to be when the deck
	// may read ahead in it again.
	aheadAt int64
	// join holds the frames of a join as they're written.
	join []float32
	// rate is the rate of the frames the gate takes, which it counts
	// silenceKeep, silenceJoin and automix.SilentFor in: keepN, joinN and
	// silentN frames, so that a silence lasts as long at any rate (#657).
	rate                  int
	keepN, joinN, silentN int64
}

func newSilenceGate(d *deck, ctx context.Context, src Source, ch int, live bool) *silenceGate {
	g := &silenceGate{d: d, ctx: ctx, src: src, ch: ch, live: live,
		put: func(r *ring, pcm []float32, wait func(<-chan struct{}) bool) { r.writeFrom(pcm, wait) }}
	g.rated(Rate)
	return g
}

// rated has the gate take frames at rate, as the deck decodes its track
// at it: the frames of what it keeps of a silence, of its join and of a
// silence long enough to pass over are as long in time.
func (g *silenceGate) rated(rate int) {
	if rate == g.rate {
		return
	}
	r := int64(rate)
	g.rate = rate
	g.keepN, g.joinN, g.silentN = framesAt(silenceKeep, r), framesAt(silenceJoin, r), framesAt(automix.SilentFor, r)
	g.fade, g.tail = nil, nil
}

// mode returns what the gate passes over now: nothing of a live stream,
// which plays as it's broadcast, nor of a track the deck loops.
func (g *silenceGate) mode() Silence {
	if g.live || g.looped != nil && g.looped() {
		return SilenceKept
	}
	return Silence(g.d.silence.Load())
}

// out writes pcm into r through put.
func (g *silenceGate) out(r *ring, pcm []float32, wait func(<-chan struct{}) bool) {
	g.put(r, pcm, wait)
}

// reset starts the gate over at start, as the deck seeks there, of frames
// at rate: what it held of where the deck was goes with that.
func (g *silenceGate) reset(start time.Duration, rate int) {
	g.rated(rate)
	g.at = framesAt(start, int64(rate))
	g.quiet, g.run, g.holding, g.cutting = false, 0, false, false
	g.held = g.held[:0]
	g.fadeN, g.tailN, g.dropped = 0, 0, 0
	g.leading = start == 0
	g.newRun()
}

// newRun numbers a new silence, which a read ahead in the one before stops
// at.
func (g *silenceGate) newRun() {
	g.runs++
	g.d.ahead.run.Store(g.runs)
}

// stop stops the read ahead under way, and waits for it, as the deck's
// goroutine ends.
func (g *silenceGate) stop() {
	g.newRun()
	g.d.ahead.wg.Wait()
}

// write takes the frames of pcm, which follow those taken before, into r,
// as wait allows.
func (g *silenceGate) write(r *ring, pcm []float32, wait func(<-chan struct{}) bool) {
	ch := g.ch
	for len(pcm) > 0 {
		n := len(pcm) / ch
		if !g.quiet {
			i := firstSilent(pcm, ch)
			if i > 0 {
				g.leading = false
				g.at += int64(i)
				g.out(r, pcm[:ch*i], wait)
				pcm = pcm[ch*i:]
				continue
			}
			g.quiet, g.run, g.aheadAt = true, 0, g.keepN
			g.newRun()
		}
		j := firstSounding(pcm, ch)
		g.silent(r, pcm[:ch*j], wait)
		pcm = pcm[ch*j:]
		if j < n {
			// The silence ends.
			g.settle(r, wait)
			g.quiet, g.run, g.leading = false, 0, false
		}
	}
}

// end plays what the gate holds at the end of the track: the silence
// after its last sound, as any other.
func (g *silenceGate) end(r *ring, wait func(<-chan struct{}) bool) { g.settle(r, wait) }

// silent takes the frames of pcm, of the silence under way.
func (g *silenceGate) silent(r *ring, pcm []float32, wait func(<-chan struct{}) bool) {
	ch := g.ch
	mode := g.mode()
	for len(pcm) > 0 {
		n := int64(len(pcm) / ch)
		var k int64
		switch {
		case (g.cutting || g.holding) && !g.passes(mode):
			// Passed over no longer, as the settings changed: what it
			// holds plays, and the rest of the silence as recorded.
			g.settle(r, wait)
			continue
		case g.cutting:
			k = n
			g.keep(pcm)
		case g.holding:
			k = min(n, g.silentN-g.run)
			g.held = append(g.held, pcm[:ch*int(k)]...)
		case g.run < g.keepN:
			// The head of the silence plays.
			k = min(n, g.keepN-g.run)
			g.out(r, pcm[:ch*int(k)], wait)
		case g.holds(mode):
			if g.run >= g.silentN {
				g.cut(r)
			} else {
				g.holding = true
			}
			continue
		case mode == SilenceAtEnds && g.d.ahead.quiet.Load() == g.runs:
			// It lasts to the end of the track, as read ahead.
			g.cut(r)
			continue
		default:
			if mode == SilenceAtEnds {
				g.readAhead()
			}
			k = n
			g.out(r, pcm, wait)
		}
		g.run += k
		g.at += k
		pcm = pcm[ch*int(k):]
		if g.holding && g.run >= g.silentN {
			// It lasted: passed over from the end of its head.
			g.holding = false
			g.cut(r)
			g.keep(g.held)
			g.held = g.held[:0]
		}
	}
}

// holds reports whether the gate holds back the silence under way past its
// head, as mode passes over any silence long enough, or one at the start
// of the track.
func (g *silenceGate) holds(mode Silence) bool {
	return mode == SilenceSkipped || mode == SilenceAtEnds && g.leading
}

// passes reports whether the gate still passes over the silence under way,
// or holds it back, as mode says.
func (g *silenceGate) passes(mode Silence) bool {
	return g.holds(mode) || mode == SilenceAtEnds && g.d.ahead.quiet.Load() == g.runs
}

// cut starts passing over the silence under way, from the next frame:
// the ring runs dry meanwhile, which isn't the network's doing.
func (g *silenceGate) cut(r *ring) {
	g.cutting = true
	r.crossing.Store(true)
}

// keep takes frames of a silence passed over: the first joinN to
// fade, then each to tail, which keeps the last keepN of them.
func (g *silenceGate) keep(pcm []float32) {
	ch := int64(g.ch)
	if g.fade == nil {
		g.fade = make([]float32, ch*g.joinN)
		g.tail = make([]float32, ch*g.keepN)
	}
	n := int64(len(pcm)) / ch
	if f := min(n, g.joinN-g.fadeN); f > 0 {
		copy(g.fade[ch*g.fadeN:], pcm[:ch*f])
		g.fadeN += f
		pcm = pcm[ch*f:]
		n -= f
	}
	if n == 0 {
		return
	}
	g.dropped += max(0, g.tailN+n-g.keepN) - max(0, g.tailN-g.keepN)
	g.tailN += n
	if n > g.keepN {
		pcm = pcm[ch*(n-g.keepN):]
		n = g.keepN
	}
	for i := g.tailN - n; len(pcm) > 0; {
		at := i % g.keepN
		c := min(int64(len(pcm))/ch, g.keepN-at)
		copy(g.tail[ch*at:], pcm[:ch*c])
		pcm = pcm[ch*c:]
		i += c
	}
}

// settle plays what the gate holds of the silence under way: the frames it
// held back, as they were, or, once it passed over some, the join of the
// silence's two sides.
func (g *silenceGate) settle(r *ring, wait func(<-chan struct{}) bool) {
	switch {
	case g.cutting:
		g.cutting = false
		g.joinSides(r, wait)
	case g.holding:
		g.holding = false
		g.out(r, g.held, wait)
		g.held = g.held[:0]
	}
}

// joinSides writes the side of the silence passed over that plays after
// the frames it dropped, its first joinN crossfaded with the side
// before them, and tells the ring how many of the track's frames it
// dropped: when it dropped none, the frames it holds play as they were.
func (g *silenceGate) joinSides(r *ring, wait func(<-chan struct{}) bool) {
	ch := int64(g.ch)
	defer func() {
		g.fadeN, g.tailN, g.dropped = 0, 0, 0
		r.crossing.Store(false)
	}()
	if g.dropped == 0 {
		g.join = append(g.join[:0], g.fade[:ch*g.fadeN]...)
		g.join = append(g.join, g.tail[:ch*g.tailN]...)
		g.out(r, g.join, wait)
		return
	}
	// The tail is full, its oldest frame where the next goes, and so is the
	// fade.
	oldest := g.tailN % g.keepN
	g.join = append(g.join[:0], g.tail[ch*oldest:]...)
	g.join = append(g.join, g.tail[:ch*oldest]...)
	for i := range g.joinN {
		theta := (float64(i) + 0.5) / float64(g.joinN) * math.Pi / 2
		out, in := float32(math.Cos(theta)), float32(math.Sin(theta))
		for c := range ch {
			g.join[ch*i+c] = g.fade[ch*i+c]*out + g.join[ch*i+c]*in
		}
	}
	r.drop(g.joinN + g.dropped)
	g.out(r, g.join, wait)
}

// readAhead starts reading ahead in the silence under way, as one of
// SilenceAtEnds does once its head played, to find whether it lasts to the
// end of the track: one read at a time, and another aheadAgain later when
// what it read in hadn't come. A source that can't read ahead plays its
// silences as recorded.
func (g *silenceGate) readAhead() {
	a := &g.d.ahead
	if g.run < g.aheadAt || a.busy.Load() || a.loud.Load() == g.runs {
		return
	}
	src, ok := g.src.(Ahead)
	if !ok {
		g.aheadAt = math.MaxInt64
		return
	}
	g.aheadAt = g.run + framesAt(aheadAgain, int64(g.rate))
	run, from, ctx := g.runs, durationAt(g.at, int64(g.rate)), g.ctx
	a.busy.Store(true)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer a.busy.Store(false)
		quiet, err := quietTo(src, from, func() bool { return ctx.Err() != nil || a.run.Load() != run })
		switch {
		case err != nil:
		case quiet:
			a.quiet.Store(run)
		default:
			a.loud.Store(run)
		}
	}()
}

// quietTo reports whether the audio of src is silent from from to its end,
// reading ahead only in what is on this computer of it: it fails when what
// it needs hasn't come, or once stale returns true.
func quietTo(src Ahead, from time.Duration, stale func() bool) (bool, error) {
	r, err := src.Ahead()
	if err != nil {
		return false, err
	}
	defer r.Close()
	st, err := OpenStretches(r)
	if err != nil {
		return false, err
	}
	quiet := true
	err = st.each(from, aheadTo, func(pcm []float32, ch int) bool {
		quiet = firstSounding(pcm, ch) == len(pcm)/ch
		return quiet && !stale()
	})
	switch {
	case err != nil:
		return false, err
	case stale():
		return false, errStale
	}
	return quiet, nil
}

// firstSilent returns the first frame of pcm, of ch channels interleaved,
// whose every channel is under silentPeak: the frames of pcm when there is
// none.
func firstSilent(pcm []float32, ch int) int {
	n := len(pcm) / ch
	for i := range n {
		silent := true
		for _, v := range pcm[ch*i : ch*i+ch] {
			if v >= silentPeak || v <= -silentPeak {
				silent = false
				break
			}
		}
		if silent {
			return i
		}
	}
	return n
}

// firstSounding returns the first frame of pcm, of ch channels
// interleaved, of which a channel reaches silentPeak: the frames of pcm
// when there is none.
func firstSounding(pcm []float32, ch int) int {
	for i, v := range pcm {
		if v >= silentPeak || v <= -silentPeak {
			return i / ch
		}
	}
	return len(pcm) / ch
}
