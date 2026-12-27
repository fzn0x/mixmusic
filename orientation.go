package main

// How a phone's screen turns (#895): a phone stays upright, as a music
// player is held, and a tablet turns every way, its window laid out by its
// width (tablet.go). A phone is a screen whose smaller side is narrower than
// phoneWidth: every iPhone and Android phone, and a foldable folded, where
// iPads and Android tablets, and a foldable open, are wider.
//
// MixMusic holds a phone upright itself, with mygo.SetOrientations, on
// Android and on iPhones alike: Info.plist lets iPhones turn both ways
// (mygo.config.ts), as the lyrics stage turns on its side (#916), and iOS
// never turns to a way it leaves out. It asks as the window's size changes,
// so a foldable opened turns again, and closed stays upright.
//
// A TV's screen turns as its system does, though its smaller side is a
// phone's: a 1080p TV's is 540 DIPs. Held upright, Android shows MixMusic in
// a box of a phone's shape across the TV, and the phone's layout in it
// (#1013).
//
// The lyrics stage turns a phone every way while it shows (#916), for its
// lines to run across the screen held on its side; closed, the phone is
// upright again, which turns its screen back.

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/volume"
)

// screenSize gives the size of the device's screen, in points, once MyGo
// is ready to tell it; tests set it.
var screenSize = func() (w, h int, ok bool) {
	if !mygo.App.IsReady() {
		return 0, 0, false
	}
	b := mygo.Screen.PrimaryDisplay().Bounds
	return b.Width, b.Height, b.Width > 0 && b.Height > 0
}

// setOrientations limits how the screen turns; tests set it.
var setOrientations = mygo.SetOrientations

// orientationsOf gives the ways a screen w by h may turn: upright alone on
// a phone's, unless the lyrics stage shows, and any way on a tablet's.
func orientationsOf(w, h int, stage bool) mygo.Orientation {
	if min(w, h) < phoneWidth && !stage {
		return mygo.OrientationPortrait
	}
	return mygo.OrientationAny
}

// orientationState is what the main window keeps of how the screen turns.
type orientationState struct {
	// size is the window's size when the screen's was last read, and
	// stage whether the lyrics stage showed then.
	size  [2]float32
	stage bool
	// asked is how the screen may turn as MixMusic last asked: any way,
	// the system's own, until it asks.
	asked mygo.Orientation
	// wait stops the next try to read the screen's size, while MyGo can't
	// tell it yet.
	wait func()
	// full is set once fullVolume looked at the screen.
	full bool
}

// screenWait is how long MixMusic waits before it asks for the screen's
// size again, a frame.
const screenWait = 16 * time.Millisecond

// turnScreen lets a phone's screen turn the ways its size takes
// (orientationsOf), as the window of w by h first shows, each time its
// size changes, and as the lyrics stage opens or closes. While MyGo can't
// tell the screen's size yet, it asks again a frame later. Computers'
// and TVs' screens turn as their systems do.
func (s *shell) turnScreen(w, h float32) {
	stage := s.stageOpen().Peek()
	if !onPhone || television() || s.orient.size == [2]float32{w, h} && s.orient.stage == stage {
		return
	}
	sw, sh, ok := screenSize()
	if s.orient.wait != nil {
		s.orient.wait()
		s.orient.wait = nil
	}
	if !ok {
		s.orient.wait = ui.Current().After(screenWait, func() { s.turnScreen(w, h) })
		return
	}
	s.fullVolume(min(sw, sh))
	s.orient.size, s.orient.stage = [2]float32{w, h}, stage
	if o := orientationsOf(sw, sh, stage); o != s.orient.asked {
		s.orient.asked = o
		setOrientations(o)
	}
}

// fullVolume turns the volume all the way up on a phone, whose screen's
// smaller side is narrow, as MixMusic starts: it shows no slider for it, as
// a tablet or a computer does, and what turned it down would keep it down
// for good, as a computer's backup restored there in 0.5.15 or 0.5.16, or a
// room's host whose volume it followed (#1811). The phone's own buttons turn
// it down. A Spotify Connect speaker plays no louder than it did.
func (s *shell) fullVolume(narrow int) {
	if s.orient.full {
		return // a foldable closed as it plays stays as loud as it was
	}
	s.orient.full = true
	v := s.p.State().Volume
	if narrow >= phoneWidth || v == 1 {
		return
	}
	speaker := volume.Of(settings.ComputerVolume)
	if v > 0 {
		speaker = min(speaker, v)
	}
	s.p.FullVolume(speaker)
}
