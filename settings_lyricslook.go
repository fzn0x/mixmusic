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
// in the panel, on the now playing page and in the mini player, their face,
// there and in the full-screen lyrics (#1484, typeface.go), the side
// their lines line up on and the room between them, how the lines away
// from the line sung show, a duet's singers set apart (lyricslook.go), and the
// quality's badge in the full-screen and the floating lyrics (#1608).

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
		pct := ui.NewSignal(math.Round(s.set.LyricsTextSize * 100))
		s.stepSlider(pct, settings.MinLyricsTextSize*100, settings.MaxLyricsTextSize*100, settings.LyricsTextSizeStep*100).Key("lyrics-text-size").
			Style(style.Width(200)).Label(locales.LyricsLookSize()).Value(func() string { return locales.LyricStyleSettingsSizePercent(int(pct.Get())) }).OnPress(s.slideHold()).OnChange(func() {
			s.set.LyricsTextSize = pct.Peek() / 100
			s.saveSoon("lyrics-text-size")
		})
	}, "font", "text size", "bigger", "larger", "smaller")
	s.row(locales.LyricsLookFace(), locales.LyricsLookFaceDesc(), func() {
		s.faceMenu(locales.LyricsLookFace(), locales.LyricsLookFaceDefault(), lyricFaces, &s.set.LyricsFont).Key("lyrics-face")
	}, "font", "typeface")
	// A TV has the computer's layout, with no sheet.
	if onPhone && !television() {
		s.row(locales.LyricsLookCover(), locales.LyricsLookCoverDesc(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.CoverLyrics }, locales.LyricsLookCover()).Key("lyrics-cover")
		}, "now playing", "preview", "artwork", "cover")
	}
	s.row(locales.LyricsLookAlign(), locales.LyricsLookAlignDesc(), func() {
		side := ui.NewSignal(max(slices.Index(settings.LyricAligns, s.set.LyricsAlign), 0))
		s.segmented("lyrics-align", locales.LyricsLookAlign(), side, func() {
			s.set.LyricsAlign = settings.LyricAligns[side.Peek()]
			s.save()
		}, locales.LyricsLookAlignStart(), locales.LyricsLookAlignCenter(), locales.LyricsLookAlignEnd())
	}, "align", "center", "centre", "left", "right")
	s.row(locales.LyricsLookSpacing(), locales.LyricsLookSpacingDesc(), func() {
		x := ui.NewSignal(math.Round(s.set.LyricsSpacing*10) / 10)
		s.stepSlider(x, settings.MinLyricsSpacing, settings.MaxLyricsSpacing, settings.LyricsSpacingStep).Key("lyrics-spacing").
			Style(style.Width(200)).Label(locales.LyricsLookSpacing()).Value(func() string { return speedLabel(x.Get()) }).OnPress(s.slideHold()).OnChange(func() {
			s.set.LyricsSpacing = math.Round(x.Peek()*10) / 10
			s.saveSoon("lyrics-spacing")
		})
	}, "line height", "gap", "room")
	s.row(locales.LyricsLookOthers(), deviceWords(locales.LyricsLookOthersDesc, locales.LyricsLookOthersDescDevice), func() {
		way := ui.NewSignal(max(slices.Index(settings.LyricOthersWays, s.set.LyricsOthers), 0))
		s.segmented("lyrics-others", locales.LyricsLookOthers(), way, func() {
			s.set.LyricsOthers = settings.LyricOthersWays[way.Peek()]
			s.save()
		}, locales.LyricsLookOthersSame(), locales.LyricsLookOthersDim(), locales.LyricsLookOthersBlur())
	}, "dim", "blur", "fade", "focus", "highlight")
	s.row(locales.LyricsLookDuets(), locales.LyricsLookDuetsDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LyricsDuets }, locales.LyricsLookDuets()).Key("lyrics-duets")

	}, "duet", "singer", "background vocals")
	s.row(locales.LyricsLookQuality(), deviceWords(locales.LyricsLookQualityDesc, locales.LyricsLookQualityDescDevice), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LyricsQuality }, locales.LyricsLookQuality()).Key("lyrics-quality")
	}, "quality", "badge", "lossless", "codec", "bitrate")
}
