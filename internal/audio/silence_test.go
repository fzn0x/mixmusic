package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The tests of skip silence (#552) play tracks of sound and silence whose
// frames tell where they come from: a frame of sound is loud on every
// channel, a frame of silence under -50 dBFS on every one, each by its
// frame of the track.

// soundFrame and quietFrame are the value of channel c of frame i of the
// track, in sound and in silence.
func soundFrame(i, c int) float32 { return (0.25 + float32(i%4096)/16384) * float32(1-2*(c%2)) }

func quietFrame(i, c int) float32 {
	return 0.0025 * float32(i%1000) / 1000 * float32(1-2*(c%2))
}

// part is a stretch of a test track: sound or silence, so long.
type part struct {
	sound bool
	d     time.Duration
}

// trackOf makes a track of ch channels of parts, in turn.
func trackOf(ch int, parts ...part) []float32 {
	var pcm []float32
	for _, p := range parts {
		from := len(pcm) / ch
		for i := from; i < from+int(frames(p.d)); i++ {
			for c := range ch {
				if p.sound {
					pcm = append(pcm, soundFrame(i, c))
				} else {
					pcm = append(pcm, quietFrame(i, c))
				}
			}
		}
	}
	return pcm
}

// gated passes pcm, of ch channels, through a gate of mode in packets of
// 960 frames, as a deck that decodes its track from start does, and
// returns what its ring got, and the ring. A read ahead finishes before
// the next packet.
func gated(t *testing.T, mode Silence, ch int, pcm []float32, start time.Duration, src Source) ([]float32, *ring) {
	t.Helper()
	d := &deck{}
	d.silence.Store(int32(mode))
	g := newSilenceGate(d, context.Background(), src, ch, false)
	r := newRing(frames(start), ch)
	g.reset(start, Rate)
	full := func(<-chan struct{}) bool {
		t.Fatal("the ring filled")
		return false
	}
	var out []float32
	buf := make([]float32, ch*ringFrames)
	take := func() {
		n := r.readTo(buf)
		out = append(out, buf[:ch*n]...)
	}
	for len(pcm) > 0 {
		n := min(len(pcm), ch*960)
		g.write(r, pcm[:n], full)
		pcm = pcm[n:]
		d.ahead.wg.Wait()
		take()
	}
	g.end(r, full)
	g.stop()
	take()
	return out, r
}

// equal checks got, frames of ch channels from frame at of what a gate
// gave, against want.
func equal(t *testing.T, got, want []float32, ch, at int, what string) {
	t.Helper()
	near(t, got, want, ch, at, 0, what)
}

// near checks got against want as equal does, within tolerance: as a WAV
// file of 16 bits gives them.
func near(t *testing.T, got, want []float32, ch, at int, tolerance float64, what string) {
	t.Helper()
	if len(got) < len(want) {
		t.Fatalf("%s: %d frames, want %d", what, len(got)/ch, len(want)/ch)
	}
	for i := range want {
		if math.Abs(float64(got[i]-want[i])) > tolerance {
			t.Fatalf("%s: frame %d = %v, want %v", what, at+i/ch, got[i], want[i])
		}
	}
}

// TestSilenceSkippedPassesOverLongSilence keeps a quarter of a second of
// each side of a silence of a second or more, the sides joined by a
// crossfade of 10 ms, and plays the rest of the track as recorded: the
// ring tells the frame of the track each frame after the join is.
func TestSilenceSkippedPassesOverLongSilence(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{true, time.Second}, part{false, 3 * time.Second}, part{true, time.Second})
	got, r := gated(t, SilenceSkipped, ch, in, 0, nil)
	sec, keep, join := int(Rate), int(keepFrames), int(joinFrames)
	if want := 2*sec + 2*keep; len(got)/ch != want {
		t.Fatalf("%d frames, want %d", len(got)/ch, want)
	}
	// The sound and the silence's first quarter of a second.
	equal(t, got[:ch*(sec+keep)], in[:ch*(sec+keep)], ch, 0, "before the join")
	// The join: silence still, faded from one side to the other.
	tail := 4*sec - keep
	for i := range join {
		for c := range ch {
			v := got[ch*(sec+keep+i)+c]
			if v >= silentPeak || v <= -silentPeak {
				t.Fatalf("join frame %d = %v, not silent", i, v)
			}
		}
	}
	first, last := got[ch*(sec+keep)], got[ch*(sec+keep+join-1)]
	if d := math.Abs(float64(first - in[ch*(sec+keep)])); d > 1e-5 {
		t.Errorf("the join starts at %v, not near the side before it, %v", first, in[ch*(sec+keep)])
	}
	if d := math.Abs(float64(last - in[ch*(tail+join-1)])); d > 1e-5 {
		t.Errorf("the join ends at %v, not near the side after it, %v", last, in[ch*(tail+join-1)])
	}
	// The silence's last quarter of a second, and the sound after it.
	equal(t, got[ch*(sec+keep+join):], in[ch*(tail+join):], ch, sec+keep+join, "after the join")
	// Each frame's time in the track.
	for _, c := range []struct{ at, want int }{
		{0, 0}, {sec + keep - 1, sec + keep - 1}, {sec + keep, tail}, {sec + 2*keep, 4 * sec}, {2*sec + 2*keep - 1, 5*sec - 1},
	} {
		if got := r.track(int64(c.at)); got != int64(c.want) {
			t.Errorf("frame %d of the ring is frame %d of the track, want %d", c.at, got, c.want)
		}
	}
	if r.crossing.Load() {
		t.Error("crossing after the join")
	}
}

// TestSilencePlaysAsRecorded plays every frame of a track as recorded
// where nothing is passed over: silences under a second, and any while
// silence is kept.
func TestSilencePlaysAsRecorded(t *testing.T) {
	for _, c := range []struct {
		name  string
		mode  Silence
		start time.Duration
		parts []part
	}{
		{"short silences", SilenceSkipped, 0, []part{
			{false, 900 * time.Millisecond}, {true, time.Second}, {false, 999 * time.Millisecond}, {true, time.Second},
			{false, 300 * time.Millisecond},
		}},
		{"kept", SilenceKept, 0, []part{{false, 2 * time.Second}, {true, time.Second}, {false, 3 * time.Second}}},
		{"silence within, at the ends only", SilenceAtEnds, 0, []part{
			{true, time.Second}, {false, 3 * time.Second}, {true, time.Second},
		}},
		{"at the ends, a source that can't read ahead", SilenceAtEnds, 0, []part{{true, time.Second}, {false, 3 * time.Second}}},
		{"at the ends, decoded from its middle", SilenceAtEnds, time.Second, []part{{false, 3 * time.Second}, {true, time.Second}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := trackOf(2, c.parts...)
			got, r := gated(t, c.mode, 2, in, c.start, nil)
			if len(got) != len(in) {
				t.Fatalf("%d frames, want %d", len(got)/2, len(in)/2)
			}
			equal(t, got, in, 2, 0, "the track")
			if r.drops.Load() != nil {
				t.Error("frames dropped")
			}
		})
	}
}

// TestSilenceAtTheEnds passes over the silence before a track's first
// sound, and the one after its last, a half second of each heard.
func TestSilenceAtTheEnds(t *testing.T) {
	const ch = 2
	sec, keep := int(Rate), int(keepFrames)
	for _, mode := range []Silence{SilenceSkipped, SilenceAtEnds} {
		// Before the first sound, as a deck decodes from the track's start.
		in := trackOf(ch, part{false, 2 * time.Second}, part{true, time.Second})
		got, r := gated(t, mode, ch, in, 0, nil)
		if want := 2*keep + sec; len(got)/ch != want {
			t.Fatalf("%v: %d frames from a silent start, want %d", mode, len(got)/ch, want)
		}
		equal(t, got[ch*2*keep:], in[ch*2*sec:], ch, 2*keep, "the sound after the start")
		if at := r.track(int64(2 * keep)); at != int64(2*sec) {
			t.Errorf("%v: the sound starts at frame %d of the track, want %d", mode, at, 2*sec)
		}
	}
	// After the last sound, to the end: read ahead in the file at the ends
	// only.
	in := trackOf(ch, part{true, time.Second}, part{false, 4 * time.Second})
	for _, c := range []struct {
		mode Silence
		src  Source
		max  int
	}{
		{SilenceSkipped, nil, sec + 2*keep},
		{SilenceAtEnds, &aheadSource{file: wavOf(Rate, ch, in)}, sec + 2*keep + 960},
	} {
		got, _ := gated(t, c.mode, ch, in, 0, c.src)
		if n := len(got) / ch; n < sec+2*keep || n > c.max {
			t.Errorf("%v: %d frames with a silent end, want %d to %d", c.mode, n, sec+2*keep, c.max)
		}
		equal(t, got[:ch*sec], in[:ch*sec], ch, 0, "the sound before the end")
	}
}

// TestSilenceNeverDropsSound keeps every frame above -50 dBFS, on any
// channel, as one in the middle of a long silence, which splits it in two.
func TestSilenceNeverDropsSound(t *testing.T) {
	const ch = 6
	in := trackOf(ch, part{true, time.Second}, part{false, 3 * time.Second}, part{true, time.Second})
	// A frame of the silence at -49 dBFS on its fourth channel alone.
	loud := 2*int(Rate) + 7
	in[ch*loud+3] = float32(math.Pow(10, -49.0/20))
	got, _ := gated(t, SilenceSkipped, ch, in, 0, nil)
	var found int
	for i := range len(got) / ch {
		if got[ch*i+3] == in[ch*loud+3] {
			found++
		}
	}
	if found != 1 {
		t.Errorf("the loud frame played %d times", found)
	}
	// Each half of the silence is a second or more: each passes in half a
	// second.
	sec, keep := int(Rate), int(keepFrames)
	if want := 2*sec + 4*keep + 1; len(got)/ch != want {
		t.Errorf("%d frames, want %d", len(got)/ch, want)
	}
}

// TestSilenceAheadReadsWhatCame passes over the silence that lasts to the
// end of a track once the deck reads ahead in it, and plays it as
// recorded while what it reads in hasn't come: it reads again 2 s later.
func TestSilenceAheadReadsWhatCame(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{true, time.Second}, part{false, 10 * time.Second})
	src := &aheadSource{file: wavOf(Rate, ch, in), fails: 1}
	got, _ := gated(t, SilenceAtEnds, ch, in, 0, src)
	sec, keep := int(Rate), int(keepFrames)
	// The head, the 2 s after which the deck reads again, at most a
	// packet more, then the join.
	n := len(got) / ch
	if lo, hi := sec+keep+2*sec+keep, sec+keep+2*sec+2*960+keep; n < lo || n > hi {
		t.Errorf("%d frames, want %d to %d", n, lo, hi)
	}
	if src.reads.Load() != 2 {
		t.Errorf("read ahead %d times, want 2", src.reads.Load())
	}
	// Sound after the silence, which the read ahead finds: it plays as
	// recorded.
	in = trackOf(ch, part{true, time.Second}, part{false, 3 * time.Second}, part{true, 100 * time.Millisecond})
	src = &aheadSource{file: wavOf(Rate, ch, in)}
	got, _ = gated(t, SilenceAtEnds, ch, in, 0, src)
	equal(t, got, in, ch, 0, "the track")
	if len(got) != len(in) || src.reads.Load() != 1 {
		t.Errorf("%d frames of %d, read ahead %d times", len(got)/ch, len(in)/ch, src.reads.Load())
	}
}

// TestSilenceFollowsTheSetting passes over a silence once silence is
// skipped while it plays, and plays what it held once it isn't.
func TestSilenceFollowsTheSetting(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{true, time.Second}, part{false, 4 * time.Second}, part{true, time.Second})
	d := &deck{}
	g := newSilenceGate(d, context.Background(), nil, ch, false)
	r := newRing(0, ch)
	g.reset(0, Rate)
	var out []float32
	buf := make([]float32, ch*ringFrames)
	wait := func(<-chan struct{}) bool { t.Fatal("the ring filled"); return false }
	sec := int(Rate)
	for i := 0; i < len(in)/ch; i += 960 {
		switch i {
		case 2 * sec:
			d.silence.Store(int32(SilenceSkipped)) // a second into the silence
		case 4*sec + 960:
			d.silence.Store(int32(SilenceKept)) // as it passes it over
		}
		g.write(r, in[ch*i:ch*min(i+960, len(in)/ch)], wait)
		out = append(out, buf[:ch*r.readTo(buf)]...)
	}
	g.end(r, wait)
	out = append(out, buf[:ch*r.readTo(buf)]...)
	// The second of the silence before it was skipped plays, what it was
	// skipped of joins in a quarter of a second, and the rest plays as
	// recorded.
	if want := 4*sec + int(keepFrames) - 960; len(out)/ch != want {
		t.Errorf("%d frames, want %d", len(out)/ch, want)
	}
	equal(t, out[:ch*2*sec], in[:ch*2*sec], ch, 0, "before it was skipped")
	equal(t, out[len(out)-ch*(2*sec-960):], in[ch*(4*sec+960):], ch, 0, "after")
}

// TestSilenceOfALiveStream plays a live stream's every sample.
func TestSilenceOfALiveStream(t *testing.T) {
	in := trackOf(2, part{true, time.Second}, part{false, 3 * time.Second}, part{true, time.Second})
	d := &deck{}
	d.silence.Store(int32(SilenceSkipped))
	g := newSilenceGate(d, context.Background(), nil, 2, true)
	r := newRing(0, 2)
	g.reset(0, Rate)
	var out []float32
	buf := make([]float32, 2*ringFrames)
	wait := func(<-chan struct{}) bool { t.Fatal("the ring filled"); return false }
	for i := 0; i < len(in); i += 2 * 960 {
		g.write(r, in[i:min(i+2*960, len(in))], wait)
		out = append(out, buf[:2*r.readTo(buf)]...)
	}
	g.end(r, wait)
	out = append(out, buf[:2*r.readTo(buf)]...)
	equal(t, out, in, 2, 0, "the live stream")
	if len(out) != len(in) {
		t.Errorf("%d frames, want %d", len(out)/2, len(in)/2)
	}
}

// aheadSource is a Source of a file all there, which reads ahead in it:
// the first fails reads fail as if what they need hadn't come.
type aheadSource struct {
	file  []byte
	fails int32
	reads atomic.Int32
}

func (s *aheadSource) Read([]byte) (int, error)       { return 0, io.EOF }
func (s *aheadSource) Seek(int64, int) (int64, error) { return 0, nil }
func (s *aheadSource) Wake()                          {}
func (s *aheadSource) Close() error                   { return nil }

func (s *aheadSource) Ahead() (io.ReadSeekCloser, error) {
	if s.reads.Add(1) <= s.fails {
		return nil, errors.New("not downloaded yet")
	}
	return memSource{bytes.NewReader(s.file)}, nil
}

// wavOpener opens the WAV files of files, by URL, as all there and read
// ahead in.
func wavOpener(files map[string][]byte) Opener {
	return func(ctx context.Context, url string, interrupted func() bool) (Source, error) {
		b, ok := files[url]
		if !ok {
			return nil, errors.New("no such file")
		}
		return aheadMem{memSource{bytes.NewReader(b)}, b}, nil
	}
}

// aheadMem is a memSource that reads ahead in its bytes.
type aheadMem struct {
	memSource
	b []byte
}

func (s aheadMem) Ahead() (io.ReadSeekCloser, error) { return memSource{bytes.NewReader(s.b)}, nil }

// heldAheads opens sources as open does, whose reads ahead keep reading
// above zero while one is open.
func heldAheads(open Opener, reading *atomic.Int32) Opener {
	return func(ctx context.Context, url string, interrupted func() bool) (Source, error) {
		src, err := open(ctx, url, interrupted)
		if err != nil {
			return nil, err
		}
		return heldAhead{src.(aheadMem), reading}, nil
	}
}

type heldAhead struct {
	aheadMem
	reading *atomic.Int32
}

func (s heldAhead) Ahead() (io.ReadSeekCloser, error) {
	r, err := s.aheadMem.Ahead()
	if err != nil {
		return nil, err
	}
	s.reading.Add(1)
	return &heldRead{ReadSeekCloser: r, reading: s.reading}, nil
}

// heldRead is a read ahead, which counts itself out of reading as it
// closes.
type heldRead struct {
	io.ReadSeekCloser
	reading *atomic.Int32
	closed  atomic.Bool
}

func (r *heldRead) Close() error {
	if !r.closed.Swap(true) {
		r.reading.Add(-1)
	}
	return r.ReadSeekCloser.Close()
}

// TestDeckSkipsSilence plays a track through a deck that passes over its
// silences, and starts over at a seek into one.
func TestDeckSkipsSilence(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{false, 2 * time.Second}, part{true, time.Second}, part{false, 5 * time.Second},
		part{true, time.Second}, part{false, 3 * time.Second})
	file := wavOf(Rate, ch, in)
	for _, c := range []struct {
		mode Silence
		want time.Duration
	}{
		{SilenceSkipped, 2*time.Second + 3*time.Second/2},
		{SilenceKept, 12 * time.Second},
	} {
		d := newDeckSilent("a", 0, nil, c.mode, wavOpener(map[string][]byte{"a": file}), func() {})
		got := drain(t, d)
		d.close()
		if n, want := int64(len(got)/ch), frames(c.want); n != want {
			t.Errorf("%v: %v played, want %v", c.mode, duration(n), c.want)
		}
	}
	// A seek into the long silence keeps a quarter of a second from there.
	d := newDeckSilent("a", 0, nil, SilenceSkipped, wavOpener(map[string][]byte{"a": file}), func() {})
	defer d.close()
	d.seek(4 * time.Second)
	got := drain(t, d)
	if n, want := int64(len(got)/ch), frames(2*time.Second); n != want {
		t.Errorf("%v played from 4 s, want %v", duration(n), duration(want))
	}
	if at := d.ring.Load().track(frames(time.Second / 2)); at != frames(8*time.Second) {
		t.Errorf("the sound after the seek is at %v of the track, want 8s", duration(at))
	}
}

// paced reads a deck's ring to the end of its track at speed times the
// rate it plays at, as an output would play it faster: the deck decodes
// ahead of it no further than its ring holds. While held, it reads
// nothing, and its pace starts again from where it was after.
func paced(t *testing.T, d *deck, speed float64, held func() bool) []float32 {
	t.Helper()
	var out []float32
	buf := make([]float32, 2*1024)
	start := time.Now()
	deadline := start.Add(10 * time.Second)
	for {
		if held() {
			from := time.Now()
			for held() && time.Since(from) < 10*time.Second {
				time.Sleep(time.Millisecond)
			}
			start, deadline = start.Add(time.Since(from)), deadline.Add(time.Since(from))
		}
		due := int64(time.Since(start).Seconds()*Rate*speed) - int64(len(out)/2)
		r := d.ring.Load()
		n := r.readTo(buf[:2*min(1024, max(due, 0))])
		out = append(out, buf[:2*n]...)
		if n == 0 {
			if r.done.Load() && r.readable() == 0 {
				return out
			}
			if time.Now().After(deadline) {
				t.Fatalf("the deck gave %d frames, then nothing", len(out)/2)
			}
			time.Sleep(time.Millisecond)
		}
	}
}

// TestDeckSkipsSilenceAtTheEnds plays a track through a deck that passes
// over only the silences at its ends: the one at its end once it read
// ahead in it, as it played what its ring held. The output waits while
// the deck reads ahead: as fast as it plays, on a busy runner it would
// play the silence as recorded for as long as the read takes, which
// isn't the deck's to tell.
func TestDeckSkipsSilenceAtTheEnds(t *testing.T) {
	in := trackOf(2, part{false, 2 * time.Second}, part{true, time.Second}, part{false, 5 * time.Second},
		part{true, time.Second}, part{false, 30 * time.Second})
	var reading atomic.Int32
	d := newDeckSilent("a", 0, nil, SilenceAtEnds, heldAheads(wavOpener(map[string][]byte{"a": wavOf(Rate, 2, in)}), &reading), func() {})
	defer d.close()
	got := paced(t, d, 20, func() bool { return reading.Load() > 0 })
	// The start's half second, the sound and the silence within, and of
	// the end, a quarter of a second, what played before the read ahead
	// told it lasts, and a quarter of a second.
	lo := frames(time.Second/2 + 7*time.Second + time.Second/2)
	if n := int64(len(got) / 2); n < lo || n > lo+frames(4*time.Second) {
		t.Errorf("%v played, want %v to %v", duration(n), duration(lo), duration(lo+frames(4*time.Second)))
	}
	near(t, got[2*keepFrames*2:2*(2*keepFrames+frames(7*time.Second))], in[2*frames(2*time.Second):2*frames(9*time.Second)],
		2, int(2*keepFrames), 2.0/32767, "the sound and the silence within")
}

// TestDeckCrossesSilenceFast passes over a minute of silence at 40 times
// its speed or faster, as fast as the deck decodes it.
func TestDeckCrossesSilenceFast(t *testing.T) {
	in := trackOf(1, part{true, time.Second}, part{false, time.Minute}, part{true, time.Second})
	file := wavOf(Rate, 1, in)
	start := time.Now()
	d := newDeckSilent("a", 0, nil, SilenceSkipped, wavOpener(map[string][]byte{"a": file}), func() {})
	defer d.close()
	got := drain(t, d)
	if took := time.Since(start); took > 62*time.Second/40 {
		t.Errorf("decoding 62 s, a minute of it silence, took %v", took)
	}
	if n, want := int64(len(got)/2), frames(time.Second+time.Second/2+time.Second); n != want {
		t.Errorf("%v played, want %v", duration(n), duration(want))
	}
}

// blockedSource is a Source of bytes all there, but those from at, which
// it reads once release is closed: as a stream slow to come.
type blockedSource struct {
	*bytes.Reader
	at      int64
	release <-chan struct{}
}

func (s blockedSource) Read(b []byte) (int, error) {
	if pos, _ := s.Seek(0, io.SeekCurrent); pos+int64(len(b)) > s.at {
		<-s.release
	}
	return s.Reader.Read(b)
}

func (blockedSource) Wake()        {}
func (blockedSource) Close() error { return nil }

// TestEngineShowsNoBufferingCrossingSilence plays a track whose deck runs
// dry as it crosses a silence it passes over, slowly: the engine shows no
// buffering, and holds the time until the silence's other side comes.
func TestEngineShowsNoBufferingCrossingSilence(t *testing.T) {
	in := trackOf(2, part{true, time.Second}, part{false, 5 * time.Second}, part{true, time.Second})
	file := wavOf(Rate, 2, in)
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	// The bytes from 3 s into the track, 2 s into the silence: the deck
	// passes over it by then.
	at := int64(44 + 4*frames(3*time.Second))
	open := func(ctx context.Context, url string, interrupted func() bool) (Source, error) {
		return blockedSource{bytes.NewReader(file), at, release}, nil
	}
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(open, dev.start, rec)
	dev.e = e
	t.Cleanup(e.Close)
	e.SetSilence(SilenceSkipped)
	e.Load("a", Cue{Autoplay: true})
	e.mu.Lock()
	d := e.decks[e.active]
	e.mu.Unlock()
	for deadline := time.Now().Add(5 * time.Second); !d.ring.Load().crossing.Load(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the deck didn't pass over the silence")
		}
	}
	// The sound and the silence's head, which the ring holds, then a dry
	// ring.
	dev.mu.Lock()
	render := dev.render
	dev.mu.Unlock()
	render(make([]float32, 2*int(Rate+keepFrames)), 2)
	render(make([]float32, 2*480), 2)
	e.wake()
	time.Sleep(50 * time.Millisecond)
	if rec.has("buffering true") {
		t.Errorf("events %q", rec.events)
	}
	if p := e.Position(); p != 1250*time.Millisecond {
		t.Errorf("position %v crossing the silence", p)
	}
	released = true
	close(release)
	dev.play(t, int(keepFrames)+480)
	if p := e.Position(); p < 6*time.Second || p > 6100*time.Millisecond {
		t.Errorf("position %v past the silence, want 6 s and a few frames", p)
	}
}

// TestEngineSkipsSilence plays a track through the engine, which tells
// the time of the track, past a cut, and no buffering as the deck crosses
// it.
func TestEngineSkipsSilence(t *testing.T) {
	in := trackOf(2, part{true, time.Second}, part{false, 5 * time.Second}, part{true, 2 * time.Second})
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(wavOpener(map[string][]byte{"a": wavOf(Rate, 2, in)}), dev.start, rec)
	dev.e = e
	t.Cleanup(e.Close)
	e.SetSilence(SilenceSkipped)
	if err := e.Load("a", Cue{Autoplay: true}); err != nil {
		t.Fatal(err)
	}
	// A second of sound, the silence's half second, half a second of sound.
	dev.play(t, 2*int(Rate))
	if p, want := e.Position(), 6500*time.Millisecond; p < want-time.Millisecond || p > want+time.Millisecond {
		t.Errorf("position %v, want %v", p, want)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, ev := range rec.events {
		if strings.HasPrefix(ev, "buffering true") {
			t.Errorf("events %q", rec.events)
			break
		}
	}
}

// TestEngineCrossfadeAfterSilenceCut crossfades into the next track once
// the one playing passed over the silence at its end, which jumped its
// clock to it: the next starts at full volume, as without a crossfade.
func TestEngineCrossfadeAfterSilenceCut(t *testing.T) {
	a := trackOf(2, part{true, time.Second}, part{false, 10 * time.Second})
	b := trackOf(2, part{true, 2 * time.Second})
	dev := &fakeDevice{}
	rec := newRecorder()
	e := NewEngine(wavOpener(map[string][]byte{"a": wavOf(Rate, 2, a), "b": wavOf(Rate, 2, b)}), dev.start, rec)
	dev.e = e
	t.Cleanup(e.Close)
	e.SetSilence(SilenceSkipped)
	e.Load("a", Cue{Autoplay: true})
	// Into the end's last quarter of a second, 10.75 s into the track.
	dev.play(t, int(Rate+keepFrames+joinFrames))
	if p := e.Position(); p < 10750*time.Millisecond {
		t.Fatalf("position %v before the crossfade", p)
	}
	if err := e.Crossfade("b", 5*time.Second, Cue{}); err != nil {
		t.Fatal(err)
	}
	dev.play(t, 480)
	e.mu.Lock()
	in := e.decks[e.active]
	g := in.gain
	e.mu.Unlock()
	if g.value != 1 || g.target != 1 {
		t.Errorf("the next track came in at %v, toward %v", g.value, g.target)
	}
}

// TestDeckLoopKeepsItsSilence passes over no silence of a track a deck
// loops: the loop counts the frames of the track, so it plays in full,
// the silence in it and after it too.
func TestDeckLoopKeepsItsSilence(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{false, time.Second}, part{true, 3 * time.Second}, part{false, time.Second},
		part{true, 3 * time.Second}, part{false, time.Second})
	file := wavOf(Rate, ch, in)
	l := newDeckLoop(frames(500*time.Millisecond), frames(3*time.Second), 2)
	d := newDeckLooping("a", 0, nil, l, SilenceSkipped, wavOpener(map[string][]byte{"a": file}), func() {}, nil)
	defer d.close()
	got := drain(t, d)
	if l.failed.Load() {
		t.Fatal("the loop failed")
	}
	// The 9 s of the track, and the loop's second pass of 3 s.
	if n, want := int64(len(got)/ch), frames(12*time.Second); n != want {
		t.Errorf("%v played, want %v", duration(n), duration(want))
	}
}

// TestDeckLoopFailsAfterSilencePassed leaves a track as it is that passed
// over a silence before its loop starts.
func TestDeckLoopFailsAfterSilencePassed(t *testing.T) {
	const ch = 2
	in := trackOf(ch, part{false, time.Second}, part{true, 3 * time.Second}, part{false, 3 * time.Second})
	file := wavOf(Rate, ch, in)
	d := newDeckLooping("a", 0, nil, nil, SilenceSkipped, wavOpener(map[string][]byte{"a": file}), func() {}, nil)
	defer d.close()
	waitFor(t, func() bool { r := d.ring.Load(); return r.drops.Load() != nil })
	l := newDeckLoop(frames(6*time.Second), frames(time.Second), 2)
	d.loopAt(l)
	if !l.failed.Load() {
		t.Error("the loop didn't fail")
	}
}

// TestSilenceAtRate passes over the same silences of a track decoded at
// 96 kHz as at 48 kHz (#657): a second and more of silence plays as half
// a second, a quarter of a second of each side, joined by 10 ms, and
// 0.8 s of it as recorded, in the track's own time at either rate.
func TestSilenceAtRate(t *testing.T) {
	const ch = 2
	for _, rate := range []int{Rate, 96000} {
		track := func(parts ...part) []float32 {
			var pcm []float32
			for _, p := range parts {
				n := int(framesAt(p.d, int64(rate)))
				from := len(pcm) / ch
				for i := from; i < from+n; i++ {
					for c := range ch {
						if p.sound {
							pcm = append(pcm, soundFrame(i, c))
						} else {
							pcm = append(pcm, quietFrame(i, c))
						}
					}
				}
			}
			return pcm
		}
		in := track(part{true, time.Second}, part{false, 3 * time.Second}, part{true, time.Second},
			part{false, 800 * time.Millisecond}, part{true, time.Second})
		d := &deck{}
		d.silence.Store(int32(SilenceSkipped))
		g := newSilenceGate(d, context.Background(), nil, ch, false)
		r := newRingAt(0, ch, rate)
		g.reset(0, rate)
		if g.keepN != framesAt(silenceKeep, int64(rate)) || g.joinN != framesAt(silenceJoin, int64(rate)) {
			t.Fatalf("at %d Hz, the gate keeps %d frames and joins over %d", rate, g.keepN, g.joinN)
		}
		full := func(<-chan struct{}) bool {
			t.Fatal("the ring filled")
			return false
		}
		var out []float32
		buf := make([]float32, ch*int(r.size))
		take := func() {
			n := r.readTo(buf)
			out = append(out, buf[:ch*n]...)
		}
		packet := ch * rate / 50
		for len(in) > 0 {
			n := min(len(in), packet)
			g.write(r, in[:n], full)
			in = in[n:]
			take()
		}
		g.end(r, full)
		g.stop()
		take()
		// 3.8 s of sound and kept silence, and 0.5 s of the 3 s.
		want := 4300 * time.Millisecond
		if got := durationAt(int64(len(out)/ch), int64(rate)); got != want {
			t.Errorf("at %d Hz, %v plays, want %v", rate, got, want)
		}
		if got := durationAt(r.dropped(r.write.Load()), int64(rate)); got != 2500*time.Millisecond {
			t.Errorf("at %d Hz, %v of the track passed over, want 2.5 s", rate, got)
		}
	}
}
