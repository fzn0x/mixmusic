package main

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
)

// steadyReader has a seek bar tell screen readers where it is every
// steadyEvery, and not as it moves. On iPhones and iPads MyGo tells VoiceOver
// of a new layout with each change of what it reads, and gives it every
// element again: a bar that follows the song did so four times a second, and
// VoiceOver could lose its place (egoist/mygo#4577). Once a MyGo release tells
// VoiceOver of the value alone, this file can go. Tests set it.
var steadyReader = runtime.GOOS == "ios"

// steadyEvery is the seconds of the song at whose multiples a bar tells its
// place, so that two bars in a window tell it at once. steadyJump is how far
// it goes on at once in a seek, and not as the song plays, which a Spotify
// device tells each second, and at three times the speed 0.75 s of at once.
// steadyBack is how far it goes back: a device's reports each put the song's
// time back by part of a second (#1034).
const steadyEvery, steadyJump, steadyBack = 10, 2, 1

// tellsPlace has screen readers hear where the seek bar sl is, in words: at of
// most, in seconds, which sl shows. On an iPhone or an iPad it tells it every
// ten seconds, and at once as the user moves it or seeks, as the song pauses or
// plays on, and as another plays; what the bar shows moves as before.
func (s *shell) tellsPlace(sl ui.Element, at *ui.Signal[float64], most func() float64, words func(at float64) string) ui.Element {
	if !steadyReader {
		return sl.Value(func() string { return words(at.Get()) })
	}
	told := ui.NewSignal(at.Peek())
	tell := func() { told.Set(at.Peek()) }
	ui.Watch(at.Get, func(v, was float64) {
		if was-v >= steadyBack || v-was > steadyJump || int(v)/steadyEvery > int(told.Peek())/steadyEvery {
			tell()
		}
	})
	ui.Watch(s.playing.Get, func(_, _ bool) { tell() })
	ui.Watch(s.curUID.Get, func(_, _ string) { tell() })
	// A swipe of VoiceOver up or down on it steps it, by less than a jump.
	sl.OnChange(tell)
	// In place of the range the slider tells itself, whose value moves.
	ui.Effect(func() { sl.Range(0, most(), told.Get()) })
	return sl.Value(func() string { return words(told.Get()) })
}

// besideBar hides time, the time played beside a seek bar, from the screen
// readers that the bar tells it every ten seconds alone.
func besideBar(time ui.Element) ui.Element {
	return time.AccessHidden(steadyReader)
}

// steadyLeft is left, the time a sleep timer has left, as screen readers hear it:
// on an iPhone or an iPad in whole minutes, the one begun with it, and not at
// each second.
func steadyLeft(left time.Duration) time.Duration {
	if !steadyReader {
		return left
	}
	return (left + time.Minute - 1).Truncate(time.Minute)
}

// steadyLyrics reports whether the lyrics go to the line sung at once, rather
// than glide to it as the lines grow and shrink, each frame of which moves what
// a screen reader reads: while one runs on an iPhone or an iPad.
func (s *shell) steadyLyrics() bool { return steadyReader && s.readerOn().Peek() }
