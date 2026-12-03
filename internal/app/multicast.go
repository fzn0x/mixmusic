package app

// Wi-Fi's multicast lock (#900): many Android phones drop the multicast
// packets mDNS answers by, to save their battery, unless an app holds
// Wi-Fi's multicast lock. MixMusic holds it while it looks for the
// computers it controls, and lets it go after, for the battery's sake.

import (
	"log"
	"runtime"
	"sync"

	"github.com/fzn0x/mixmusic/internal/phonenet"
)

// multicastLock is the lock of the looks under way, made at the first.
// Tests set takesMulticast and newMulticast.
var (
	takesMulticast = runtime.GOOS == "android"
	newMulticast   = phonenet.NewMulticast
	multicastLock  struct {
		once  sync.Once
		mu    sync.Mutex
		lock  phonenet.Multicast
		looks int
	}
)

// withMulticast runs look holding Wi-Fi's multicast lock on Android: the
// first of looks under way at once takes it, and the last lets it go.
// Elsewhere, or where the lock can't be made, it just runs look.
func withMulticast(look func()) {
	if !takesMulticast {
		look()
		return
	}
	m := &multicastLock
	m.once.Do(func() {
		lock, err := newMulticast()
		if err != nil {
			log.Printf("mixmusic: Wi-Fi's multicast lock: %v", err)
			return
		}
		m.lock = lock
	})
	if m.lock == nil {
		look()
		return
	}
	m.mu.Lock()
	if m.looks == 0 {
		if err := m.lock.Acquire(); err != nil {
			log.Printf("mixmusic: taking Wi-Fi's multicast lock: %v", err)
		}
	}
	m.looks++
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.looks--
		if m.looks == 0 {
			if err := m.lock.Release(); err != nil {
				log.Printf("mixmusic: letting Wi-Fi's multicast lock go: %v", err)
			}
		}
		m.mu.Unlock()
	}()
	look()
}
