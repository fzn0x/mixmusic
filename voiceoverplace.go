package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// steadyReader has a seek bar tell screen readers where it is every
// steadyEvery, and not as it moves. On iPhones and iPads MyGo tells VoiceOver
// of a new layout with each change of what it reads, and gives it every
// element again: a bar that follows the song did so ten times a second, and
// VoiceOver could lose its place (egoist/mygo#4577). Once a MyGo release tells
// VoiceOver of the value alone, this file can go. Tests set it.
var steadyReader = runtime.GOOS == "ios"

// steadyEvery is the seconds of the song at whose multiples a bar tells its
// place, so that two bars in a window tell it at once, and steadyJump how far
// it goes at once in a seek, and not as the song plays on: a tick is 0.1 s, or
// 0.3 s at three times the speed.
const steadyEvery, steadyJump = 10, 2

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
		if v < was || v-was > steadyJump || int(v)/steadyEvery != int(told.Peek())/steadyEvery {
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

// steadyLyrics reports whether the lyrics go to the line sung at once, rather
// than glide to it as the lines grow and shrink, each frame of which moves what
// a screen reader reads: while one runs on an iPhone or an iPad.
func (s *shell) steadyLyrics() bool { return steadyReader && s.readerOn().Peek() }
