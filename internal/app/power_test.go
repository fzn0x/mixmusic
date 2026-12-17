package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// TestPowerFollowed tells the windows when the computer goes on and off
// battery, as a fake power source says: at the first check, and within one
// period of the change, with no restart (#675).
func TestPowerFollowed(t *testing.T) {
	var on atomic.Bool
	a := newQuietApp(t, func(o *Options) { o.OnBattery = on.Load })
	s := &System{a}
	was := powerEvery
	powerEvery = 5 * time.Millisecond
	t.Cleanup(func() { powerEvery = was })
	var told atomic.Int32
	cancel := a.Watch(func() { told.Add(1) })
	defer cancel()
	if s.OnBattery() {
		t.Fatal("on battery before the first check")
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a.followPower(ctx)
	if s.OnBattery() || told.Load() != 0 {
		t.Fatalf("plugged in, but on battery %v, told %d times", s.OnBattery(), told.Load())
	}
	// wait waits for the answer want, and for the windows to be told of it:
	// the answer shows a moment before they are, as the watchers are told
	// after it changed, one after another.
	wait := func(want bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); s.OnBattery() != want || told.Load() == 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("on battery %v, told %d times, waiting for %v, told", s.OnBattery(), told.Load(), want)
			}
		}
	}
	on.Store(true)
	wait(true)
	told.Store(0)
	// The same answer tells nothing.
	time.Sleep(30 * time.Millisecond)
	if n := told.Load(); n != 0 {
		t.Errorf("told %d times of no change", n)
	}
	// The plug is told.
	on.Store(false)
	wait(false)
	// A check on its own, as waking runs it.
	on.Store(true)
	stop()
	time.Sleep(20 * time.Millisecond)
	a.CheckPower()
	if !s.OnBattery() {
		t.Error("CheckPower misses the battery")
	}
}
