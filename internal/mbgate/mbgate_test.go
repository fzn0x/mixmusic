package mbgate

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// fakeClock moves only as a gate waits.
type fakeClock struct {
	now   time.Time
	waits []time.Duration
	times []time.Time
}

func (f *fakeClock) gate() *Gate {
	return &Gate{Now: func() time.Time { return f.now }, Wait: func(_ context.Context, d time.Duration) error {
		f.waits = append(f.waits, d)
		f.now = f.now.Add(d)
		f.times = append(f.times, f.now)
		return nil
	}}
}

func TestEveryIsOneSecond(t *testing.T) {
	if Every != time.Second {
		t.Errorf("Every = %v, MusicBrainz asks for one request a second", Every)
	}
}

func TestGateSpacesRequests(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var waits []time.Duration
	// The clock stands still, as when three requests come at once.
	g := &Gate{Now: func() time.Time { return now }, Wait: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	for range 3 {
		if err := g.Turn(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if want := []time.Duration{0, time.Second, 2 * time.Second}; !slices.Equal(waits, want) {
		t.Errorf("three requests at once wait %v, want %v", waits, want)
	}
}

func TestLimitedHoldsAndDoubles(t *testing.T) {
	f := &fakeClock{now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	g := f.gate()
	g.Limited(0)
	if err := g.Turn(context.Background()); !errors.Is(err, ErrHeld) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
	f.now = f.now.Add(61 * time.Second)
	if err := g.Turn(context.Background()); err != nil {
		t.Fatal(err)
	}
	g.Limited(0) // doubled: 2 minutes
	f.now = f.now.Add(61 * time.Second)
	if err := g.Turn(context.Background()); !errors.Is(err, ErrHeld) {
		t.Errorf("err = %v, want the doubled wait still on", err)
	}
	g.Recovered()
	g.Limited(30 * time.Second) // the service's own wait wins
	f.now = f.now.Add(31 * time.Second)
	if err := g.Turn(context.Background()); err != nil {
		t.Errorf("after the service's 30 seconds: %v", err)
	}
}
