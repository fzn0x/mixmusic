package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 75, (*shell).longTitlesRow) }

// longTitlesRow picks how hovering a truncated song title or artist reveals its
// full text, in Settings › Appearance › Colour and type. Phones have no hover,
// so they leave the row out.
func (s *shell) longTitlesRow() {
	if onPhone {
		return
	}
	first := 1
	switch s.longTitlesMode() {
	case settings.LongTitlesScroll:
		first = 0
	case settings.LongTitlesOff:
		first = 2
	}
	chosen := ui.NewSignal(first)
	s.row(locales.AppearanceLongTitles(), locales.AppearanceLongTitlesDescription(), func() {
		s.segmented("long-titles", locales.AppearanceLongTitles(), chosen, func() {
			switch chosen.Peek() {
			case 0:
				s.set.LongTitles = settings.LongTitlesScroll
			case 2:
				s.set.LongTitles = settings.LongTitlesOff
			default:
				s.set.LongTitles = settings.LongTitlesTooltip
			}
			s.save()
		},
			locales.AppearanceLongTitlesScroll(),
			locales.AppearanceLongTitlesTooltip(),
			locales.AppearanceLongTitlesOff(),
		)
	}, "marquee", "scroll", "tooltip", "truncated", "hover", "queue", "overflow")
}
