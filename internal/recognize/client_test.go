package recognize

import (
	"context"
	"errors"
	"math"
	"strconv"
	"sync"
	"testing"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

func asError(err error, e **Error) bool { return errors.As(err, e) }

// tone returns n samples of a 440 Hz tone, loud enough to send.
func tone(n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(0.3 * math.Sin(2*math.Pi*440*float64(i)/Rate))
	}
	return s
}

// fakeService answers with answers in turn, the last again once they ran
// out, and keeps the clips it was sent.
type fakeService struct {
	mu      sync.Mutex
	answers []func() (Song, error)
	sent    [][]byte
}

func (f *fakeService) Name() string { return "Fake" }
func (f *fakeService) Key() string  { return "k" }

func (f *fakeService) Identify(_ context.Context, clip []byte) (Song, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, clip)
	a := f.answers[min(len(f.sent), len(f.answers))-1]
	return a()
}

func (f *fakeService) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func match(title string) func() (Song, error) {
	return func() (Song, error) { return Song{Title: title}, nil }
}

func fail(kind Kind, status int) func() (Song, error) {
	return func() (Song, error) { return Song{}, &Error{Kind: kind, Service: "Fake", status: status} }
}

// fakeClock is a clock that sleeping moves.
type fakeClock struct {
	mu     sync.Mutex
	t      time.Time
	slept  []time.Duration
	sleeps bool
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept = append(c.slept, d)
	c.t = c.t.Add(d)
	return nil
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newFakeClient(answers ...func() (Song, error)) (*Client, *fakeService, *fakeClock) {
	svc := &fakeService{answers: answers}
	c := NewClient(svc)
	clock := &fakeClock{t: time.Unix(1700000000, 0)}
	c.now, c.sleep = clock.now, clock.sleep
	return c, svc, clock
}

// TestSilenceNeverSent: sound under SilentLevel isn't sent.
func TestSilenceNeverSent(t *testing.T) {
	c, svc, _ := newFakeClient(match("x"))
	quiet := make([]float32, 4*Rate)
	for i := range quiet {
		quiet[i] = 0.001
	}
	if _, err := c.Identify(context.Background(), quiet); KindOf(err) != Silence {
		t.Errorf("got %v, want silence", err)
	}
	if svc.count() != 0 {
		t.Error("silence was sent")
	}
}

// TestClipChecked: a clip out of bounds isn't sent.
func TestClipChecked(t *testing.T) {
	c, svc, _ := newFakeClient(match("x"))
	for _, n := range []int{Rate / 2, 21 * Rate} {
		if _, err := c.Identify(context.Background(), tone(n)); !errors.Is(err, errClip) {
			t.Errorf("%d samples: got %v", n, err)
		}
	}
	if svc.count() != 0 {
		t.Error("a bad clip was sent")
	}
	if err := checkClip(wav(tone(4 * Rate))); err != nil {
		t.Error(err)
	}
	b := wav(tone(4 * Rate))
	b[22] = 2 // stereo
	if checkClip(b) == nil {
		t.Error("a stereo clip passed")
	}
}

// TestRetries: a 429 is tried again, after 2 then 4 seconds, 3 times in
// all; other errors aren't.
func TestRetries(t *testing.T) {
	c, svc, clock := newFakeClient(fail(Busy, 429), fail(Busy, 429), match("Song"))
	song, err := c.Identify(context.Background(), tone(4*Rate))
	if err != nil || song.Title != "Song" || song.Service != "Fake" {
		t.Fatalf("got %+v, %v", song, err)
	}
	if svc.count() != 3 {
		t.Errorf("sent %d times", svc.count())
	}
	// Each wait covers the second between requests too.
	if len(clock.slept) != 2 || clock.slept[0] != 2*time.Second || clock.slept[1] != 4*time.Second {
		t.Errorf("waited %v", clock.slept)
	}

	c, svc, _ = newFakeClient(fail(Busy, 429))
	if _, err := c.Identify(context.Background(), tone(4*Rate)); KindOf(err) != Busy || svc.count() != tries {
		t.Errorf("got %v after %d tries", err, svc.count())
	}
	c, svc, _ = newFakeClient(fail(Busy, 503))
	if _, err := c.Identify(context.Background(), tone(4*Rate)); KindOf(err) != Busy || svc.count() != 1 {
		t.Errorf("got %v after %d tries", err, svc.count())
	}
}

// TestGap: requests go a second apart.
func TestGap(t *testing.T) {
	c, svc, clock := newFakeClient(fail(NoMatch, 0))
	c.Identify(context.Background(), tone(4*Rate))
	clock.add(300 * time.Millisecond)
	c.Identify(context.Background(), tone(5*Rate))
	if svc.count() != 2 || len(clock.slept) != 1 || clock.slept[0] != 700*time.Millisecond {
		t.Errorf("sent %d, waited %v", svc.count(), clock.slept)
	}
}

// TestKept: the same clip within 5 minutes gets the answer kept, a match
// or none; after, it goes again.
func TestKept(t *testing.T) {
	c, svc, clock := newFakeClient(match("Song"))
	clip := tone(4 * Rate)
	c.Identify(context.Background(), clip)
	clock.add(4 * time.Minute)
	if song, err := c.Identify(context.Background(), clip); err != nil || song.Title != "Song" || svc.count() != 1 {
		t.Errorf("got %+v, %v after %d requests", song, err, svc.count())
	}
	clock.add(2 * time.Minute)
	c.Identify(context.Background(), clip)
	if svc.count() != 2 {
		t.Errorf("sent %d times", svc.count())
	}

	c, svc, _ = newFakeClient(fail(NoMatch, 0))
	c.Identify(context.Background(), clip)
	if _, err := c.Identify(context.Background(), clip); KindOf(err) != NoMatch || svc.count() != 1 {
		t.Errorf("got %v after %d requests", err, svc.count())
	}
	// Errors aren't kept.
	c, svc, _ = newFakeClient(fail(Offline, 0))
	c.Identify(context.Background(), clip)
	c.Identify(context.Background(), clip)
	if svc.count() != 2 {
		t.Errorf("sent %d times", svc.count())
	}
}

// TestCleaned: the text of a match is cleaned, and names its service.
func TestCleaned(t *testing.T) {
	c, _, _ := newFakeClient(func() (Song, error) { return Song{Title: " A\x07 B ", ISRC: "nope"}, nil })
	song, err := c.Identify(context.Background(), tone(4*Rate))
	if err != nil || song.Title != "A B" || song.ISRC != "" || song.Service != "Fake" {
		t.Errorf("got %+v, %v", song, err)
	}
}
