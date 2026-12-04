//go:build tv

package main

// MixMusic's TV build (#1013), which the build tag tv makes: with phonetv,
// a native module whose manifest shows MixMusic on Android TV's home
// screen, with its banner, and asks for no touchscreen. Its updates are the
// release's TV APKs.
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
