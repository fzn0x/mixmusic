package app

import (
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/phonenet"
)

// fakeMulticast counts what takes and lets go of Wi-Fi's multicast lock.
type fakeMulticast struct {
	mu                sync.Mutex
	held              bool
	acquired, release int
}

func (f *fakeMulticast) Acquire() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held = true
	f.acquired++
	return nil
}

func (f *fakeMulticast) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held = false
	f.release++
	return nil
}

// TestMulticastHeldWhileLooking holds Wi-Fi's multicast lock on Android
// while a look for computers runs, through looks at once, and lets it go
// after the last; elsewhere it takes none.
func TestMulticastHeldWhileLooking(t *testing.T) {
	defer func(was bool, mk func() (phonenet.Multicast, error)) {
		takesMulticast, newMulticast = was, mk
		multicastLock.once, multicastLock.lock, multicastLock.looks = sync.Once{}, nil, 0
	}(takesMulticast, newMulticast)
	f := &fakeMulticast{}
	newMulticast = func() (phonenet.Multicast, error) { return f, nil }
	multicastLock.once, multicastLock.lock, multicastLock.looks = sync.Once{}, nil, 0

	takesMulticast = false
	withMulticast(func() {})
	if f.acquired != 0 {
		t.Fatal("a computer took the multicast lock")
	}

	takesMulticast = true
	inner := make(chan bool, 1)
	withMulticast(func() {
		if !f.held {
			t.Error("a look ran without the lock")
		}
		// Another look, at once: it finds the lock held, and leaves it so.
		withMulticast(func() {})
		inner <- f.held
	})
	if !<-inner {
		t.Error("the second look let the lock go while the first ran")
	}
	if f.held || f.acquired != 1 || f.release != 1 {
		t.Errorf("after the looks: held %v, taken %d times, let go %d", f.held, f.acquired, f.release)
	}
}
