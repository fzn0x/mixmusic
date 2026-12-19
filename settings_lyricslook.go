package main

import (
	"math"
	"slices"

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
func (s *shell) lyricsLookRows(c *ui.Context) {
	// A phone's window shows the lyrics in the now playing sheet, with no
	// panel and no mini player (#1118).
	about := locales.LyricsLookSizeDesc()
	if s.phoneWindow() {
		about = locales.LyricsLookSizeDescPhone()
	}
	s.row(c, locales.LyricsLookSize(), about, func() {
		// The slider goes by whole percents, as the full-screen lyrics' does.
		pct := math.Round(s.set.LyricsTextSize * 100)
		if ui.StepSlider(c.Key("lyrics-text-size"), &pct, settings.MinLyricsTextSize*100, settings.MaxLyricsTextSize*100, settings.LyricsTextSizeStep*100).
			Width(200).Label(locales.LyricsLookSize()).Value(locales.LyricStyleSettingsSizePercent(int(pct))).Changed() {
			s.set.LyricsTextSize = pct / 100
			s.save()
		}
	}, "font", "text size", "bigger", "larger", "smaller")
	s.row(c, locales.LyricsLookAlign(), locales.LyricsLookAlignDesc(), func() {
		side := max(slices.Index(settings.LyricAligns, s.set.LyricsAlign), 0)
		if s.segmented(c, "lyrics-align", locales.LyricsLookAlign(), &side,
			locales.LyricsLookAlignStart(), locales.LyricsLookAlignCenter(), locales.LyricsLookAlignEnd()) {
			s.set.LyricsAlign = settings.LyricAligns[side]
			s.save()
		}
	}, "align", "center", "centre", "left", "right")
	s.row(c, locales.LyricsLookSpacing(), locales.LyricsLookSpacingDesc(), func() {
		x := math.Round(s.set.LyricsSpacing*10) / 10
		if ui.StepSlider(c.Key("lyrics-spacing"), &x, settings.MinLyricsSpacing, settings.MaxLyricsSpacing, settings.LyricsSpacingStep).
			Width(200).Label(locales.LyricsLookSpacing()).Value(speedLabel(x)).Changed() {
			s.set.LyricsSpacing = math.Round(x*10) / 10
			s.save()
		}
	}, "line height", "gap", "room")
	s.row(c, locales.LyricsLookOthers(), deviceWords(locales.LyricsLookOthersDesc, locales.LyricsLookOthersDescDevice), func() {
		way := max(slices.Index(settings.LyricOthersWays, s.set.LyricsOthers), 0)
		if s.segmented(c, "lyrics-others", locales.LyricsLookOthers(), &way,
			locales.LyricsLookOthersSame(), locales.LyricsLookOthersDim(), locales.LyricsLookOthersBlur()) {
			s.set.LyricsOthers = settings.LyricOthersWays[way]
			s.save()
		}
	}, "dim", "blur", "fade", "focus", "highlight")
	s.row(c, locales.LyricsLookDuets(), locales.LyricsLookDuetsDesc(), func() {
		if s.switchOf(c.Key("lyrics-duets"), &s.set.LyricsDuets).Label(locales.LyricsLookDuets()).Changed() {
			s.save()
		}
	}, "duet", "singer", "background vocals")
}
