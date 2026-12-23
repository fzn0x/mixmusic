package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The lyrics' own look, in Settings › Playback › Lyrics (#604): their size
// in the panel, on the now playing page and in the mini player, the side
// their lines line up on and the room between them, how the lines away
// from the line sung show, and a duet's singers set apart (lyricslook.go).

func init() { addSettings(lyricsRows, 33, (*shell).lyricsLookRows) }

// lyricsLookRows set how the lyrics look.
func (s *shell) lyricsLookRows() {
	// A phone's window shows the lyrics in the now playing sheet, with no
	// panel and no mini player (#1118).
	about := locales.LyricsLookSizeDesc()
	if s.phoneWindow() {
		about = locales.LyricsLookSizeDescPhone()
	}
	s.row(locales.LyricsLookSize(), about, func() {
		// The slider goes by whole percents, as the full-screen lyrics' does.
		pct := math.Round(s.set.LyricsTextSize * 100)
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep pct in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&pct, settings.MinLyricsTextSize*100, settings.MaxLyricsTextSize*100, settings.LyricsTextSizeStep*100).Key("lyrics-text-size").
			Style(style.Width(200)).Label(locales.LyricsLookSize()).Value(locales.LyricStyleSettingsSizePercent(int(pct))).Changed() {
			s.set.LyricsTextSize = pct / 100
			s.save()
		}
	}, "font", "text size", "bigger", "larger", "smaller")
	s.row(locales.LyricsLookAlign(), locales.LyricsLookAlignDesc(), func() {
		side := max(slices.Index(settings.LyricAligns, s.set.LyricsAlign), 0)
		if s.segmented("lyrics-align", locales.LyricsLookAlign(), &side,
			locales.LyricsLookAlignStart(), locales.LyricsLookAlignCenter(), locales.LyricsLookAlignEnd()) {
			s.set.LyricsAlign = settings.LyricAligns[side]
			s.save()
		}
	}, "align", "center", "centre", "left", "right")
	s.row(locales.LyricsLookSpacing(), locales.LyricsLookSpacingDesc(), func() {
		x := math.Round(s.set.LyricsSpacing*10) / 10
		// TODO(mygo 1.0): ui.StepSlider takes a signal in 1.0, not a pointer: keep x in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.StepSlider(&x, settings.MinLyricsSpacing, settings.MaxLyricsSpacing, settings.LyricsSpacingStep).Key("lyrics-spacing").
			Style(style.Width(200)).Label(locales.LyricsLookSpacing()).Value(speedLabel(x)).Changed() {
			s.set.LyricsSpacing = math.Round(x*10) / 10
			s.save()
		}
	}, "line height", "gap", "room")
	s.row(locales.LyricsLookOthers(), deviceWords(locales.LyricsLookOthersDesc, locales.LyricsLookOthersDescDevice), func() {
		way := max(slices.Index(settings.LyricOthersWays, s.set.LyricsOthers), 0)
		if s.segmented("lyrics-others", locales.LyricsLookOthers(), &way,
			locales.LyricsLookOthersSame(), locales.LyricsLookOthersDim(), locales.LyricsLookOthersBlur()) {
			s.set.LyricsOthers = settings.LyricOthersWays[way]
			s.save()
		}
	}, "dim", "blur", "fade", "focus", "highlight")
	s.row(locales.LyricsLookDuets(), locales.LyricsLookDuetsDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.LyricsDuets).Label(locales.LyricsLookDuets()).Changed() {
			s.save()
		}
	}, "duet", "singer", "background vocals")
}
