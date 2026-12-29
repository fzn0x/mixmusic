//go:build tv

package main

// MixMusic's TV build (#1013), which the build tag tv makes: with phonetv,
// a native module whose manifest shows MixMusic on Android TV's home
// screen, with its banner, and asks for no touchscreen. Its updates are the
// release's TV APKs. Its remote presses and moves the focus (#1014,
// tvremote.go).
//
//	GOFLAGS=-tags=tv bun run build -- -platform android

import (
	"log"
	"sync"

	"github.com/fzn0x/mixmusic/internal/phonetv"
)

// tvBuild tells that this is the TV build.
const tvBuild = true

// television tells whether the device is a TV, as Android tells it, asked
// once.
var television = sync.OnceValue(func() bool {
	s, err := phonetv.NewScreen()
	if err != nil {
		log.Printf("mixmusic: the TV's screen: %v", err)
		return false
	}
	tv, err := s.Television()
	if err != nil {
		log.Printf("mixmusic: whether the device is a TV: %v", err)
		return false
	}
	return tv
})

// The remote's presses of Tab, in order, which its module makes on
// Android's main thread: never from the frame, which that thread may be
// waiting on.
var tabs = make(chan bool, 16)

func init() {
	startRemote = sync.OnceFunc(func() { go tvRemote() })
	pressTab = func(back bool) {
		select {
		case tabs <- back:
		default: // presses far ahead of the window: dropped
		}
	}
}

// tvRemote has the remote's OK press as Enter does, then presses Tab for
// its arrows, until MixMusic quits.
func tvRemote() {
	r, err := phonetv.NewRemote()
	if err != nil {
		log.Printf("mixmusic: the TV's remote: %v", err)
		return
	}
	if err := r.Start(); err != nil {
		log.Printf("mixmusic: the TV remote's OK: %v", err)
	}
	for back := range tabs {
		if err := r.Tab(back); err != nil {
			log.Printf("mixmusic: the TV remote's arrows: %v", err)
		}
	}
}
