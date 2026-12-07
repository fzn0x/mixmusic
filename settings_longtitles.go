package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings(colorTypeRows, 75, (*shell).longTitlesRow) }

// longTitlesRow picks how hovering a truncated song title or artist reveals its
// full text, in Settings › Appearance › Colour and type.
func (s *shell) longTitlesRow(c *ui.Context) {
	chosen := 0
	switch s.longTitlesMode() {
	case settings.LongTitlesTooltip:
		chosen = 1
	case settings.LongTitlesOff:
		chosen = 2
	}
	s.row(c, locales.AppearanceLongTitles(), locales.AppearanceLongTitlesDescription(), func() {
		if s.segmented(c, "long-titles", locales.AppearanceLongTitles(), &chosen,
			locales.AppearanceLongTitlesScroll(),
			locales.AppearanceLongTitlesTooltip(),
			locales.AppearanceLongTitlesOff(),
		) {
			switch chosen {
			case 1:
				s.set.LongTitles = settings.LongTitlesTooltip
			case 2:
				s.set.LongTitles = settings.LongTitlesOff
			default:
				s.set.LongTitles = settings.LongTitlesScroll
			}
			s.save()
		}
	}, "marquee", "scroll", "tooltip", "truncated", "hover", "queue", "overflow")
}
