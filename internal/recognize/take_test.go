package recognize

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

// clipSeconds is how long the clip sent was.
func clipSeconds(clip []byte) float64 {
	return float64(binary.LittleEndian.Uint32(clip[40:])/2) / Rate
}

// feed writes seconds of a tone to r, of 48 kHz stereo, a tenth at a
// time.
func feed(r *Recording, seconds float64, loud float32) { feedEvery(r, seconds, loud, 0) }

// feedEvery is feed that waits pause after each tenth.
func feedEvery(r *Recording, seconds float64, loud float32, pause time.Duration) {
	chunk := tone(2 * 4800)
	for i := range chunk {
		chunk[i] *= loud
	}
	for range int(seconds * 10) {
		r.Write(chunk)
		time.Sleep(pause)
	}
}

func TestRecordingResamples(t *testing.T) {
	r, err := NewRecording(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	feed(r, 2, 1)
	if got := r.Heard(); got < 1900*time.Millisecond || got > 2*time.Second {
		t.Errorf("heard %v of 2 s", got)
	}
	if r.Level() < 0.1 {
		t.Errorf("level %g", r.Level())
	}
	// It keeps the last Longest, and a little more.
	feed(r, 30, 1)
	if s, _ := r.last(); len(s) != int(Longest/time.Second)*Rate {
		t.Errorf("last holds %d samples", len(s))
	}
}

// TestListenTries: a take asks at 4 seconds, then at 8 with all the
// sound, and stops at the match.
func TestListenTries(t *testing.T) {
	c, svc, _ := newFakeClient(fail(NoMatch, 0), match("Song"))
	c.now = time.Now
	r, _ := NewRecording(48000, 2)
	go feedEvery(r, 12, 1, 10*time.Millisecond)
	song, err := c.listen(context.Background(), r, []time.Duration{1200 * time.Millisecond, 2400 * time.Millisecond, 3600 * time.Millisecond})
	if err != nil || song.Title != "Song" {
		t.Fatalf("got %+v, %v", song, err)
	}
	if svc.count() != 2 {
		t.Fatalf("sent %d clips", svc.count())
	}
	if a, b := clipSeconds(svc.sent[0]), clipSeconds(svc.sent[1]); a < 1.2 || b < 2.4 || b <= a {
		t.Errorf("sent %g s, then %g s", a, b)
	}
}

// TestListenHeardBefore: sound heard before the take, as MixMusic's own,
// goes at once, as one try.
func TestListenHeardBefore(t *testing.T) {
	c, svc, _ := newFakeClient(match("Song"))
	r, _ := NewRecording(48000, 2)
	feed(r, 13, 1)
	if _, err := c.Listen(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if svc.count() != 1 || clipSeconds(svc.sent[0]) != Longest.Seconds() {
		t.Errorf("sent %d clips, the first of %g s", svc.count(), clipSeconds(svc.sent[0]))
	}
}

func TestListenSilence(t *testing.T) {
	c, svc, _ := newFakeClient(match("Song"))
	r, _ := NewRecording(48000, 2)
	feed(r, 13, 0)
	if _, err := c.Listen(context.Background(), r); KindOf(err) != Silence || svc.count() != 0 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
}

func TestListenNoMatch(t *testing.T) {
	c, svc, _ := newFakeClient(fail(NoMatch, 0))
	c.now = time.Now
	r, _ := NewRecording(48000, 2)
	feed(r, 3.7, 1)
	_, err := c.listen(context.Background(), r, []time.Duration{1200 * time.Millisecond, 2400 * time.Millisecond, 3600 * time.Millisecond})
	if KindOf(err) != NoMatch || svc.count() != 1 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
}

// TestListenStops: a take stops at the first error that isn't no match
// nor silence, as a refused key.
func TestListenStops(t *testing.T) {
	c, svc, _ := newFakeClient(fail(Refused, 0))
	c.now = time.Now
	r, _ := NewRecording(48000, 2)
	go feedEvery(r, 3, 1, 10*time.Millisecond)
	_, err := c.listen(context.Background(), r, []time.Duration{1200 * time.Millisecond, 2400 * time.Millisecond})
	if KindOf(err) != Refused || svc.count() != 1 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
}

// TestListenCapture: a source that fails, or gives nothing, ends the take.
func TestListenCapture(t *testing.T) {
	c, _, _ := newFakeClient(match("Song"))
	r, _ := NewRecording(48000, 2)
	gone := errors.New("device gone")
	go func() {
		feed(r, 0.2, 1)
		r.Fail(gone)
	}()
	_, err := c.Listen(context.Background(), r)
	if KindOf(err) != Capture || !errors.Is(err, gone) {
		t.Errorf("got %v", err)
	}

	// A clock that runs an hour each time it's read: past every try.
	c, _, _ = newFakeClient(match("Song"))
	r, _ = NewRecording(48000, 2)
	at := time.Unix(1700000000, 0)
	c.now = func() time.Time {
		at = at.Add(time.Hour)
		return at
	}
	if _, err := c.Listen(context.Background(), r); KindOf(err) != Capture {
		t.Errorf("got %v", err)
	}
}

func TestListenCancel(t *testing.T) {
	c, _, _ := newFakeClient(match("Song"))
	c.now = time.Now
	r, _ := NewRecording(48000, 2)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	if _, err := c.Listen(ctx, r); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// TestClips: a file's clips go in turn, until one is named.
func TestClips(t *testing.T) {
	c, svc, _ := newFakeClient(fail(NoMatch, 0), match("Song"))
	song, err := c.Clips(context.Background(), tone(12*Rate), tone(11*Rate))
	if err != nil || song.Title != "Song" || svc.count() != 2 {
		t.Errorf("got %+v, %v after %d clips", song, err, svc.count())
	}
	c, svc, _ = newFakeClient(fail(NoMatch, 0))
	if _, err := c.Clips(context.Background(), make([]float32, 12*Rate), tone(12*Rate)); KindOf(err) != NoMatch || svc.count() != 1 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
}

// TestListenEnded: a source that has no more sound, as MixMusic paused, is
// asked once with what it has, rather than waited for.
func TestListenEnded(t *testing.T) {
	c, svc, _ := newFakeClient(fail(NoMatch, 0))
	r, _ := NewRecording(48000, 1)
	mono := tone(6 * 48000)
	r.Write(mono)
	r.End()
	start := time.Now()
	if _, err := c.Listen(context.Background(), r); KindOf(err) != NoMatch || svc.count() != 1 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
	if time.Since(start) > time.Second {
		t.Errorf("waited %v", time.Since(start))
	}
	// Nothing at all is silence.
	c, svc, _ = newFakeClient(match("x"))
	r, _ = NewRecording(48000, 1)
	r.End()
	if _, err := c.Listen(context.Background(), r); KindOf(err) != Silence || svc.count() != 0 {
		t.Errorf("got %v after %d clips", err, svc.count())
	}
}
