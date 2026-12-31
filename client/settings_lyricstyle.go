package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricStyleChoices are the lyrics' styles, as Settings › Appearance offers
// them: MixMusic's own, in the order of settings.LyricStyles, named in the
// language shown, then the themes', by the themes' names and descriptions.
// Built on each call, as the language may change.
func lyricStyleChoices(styles []lyricStyle) []choice {
	out := make([]choice, len(styles))
	for i, st := range styles {
		out[i] = choice{title: st.title(), description: st.description()}
	}
	return out
}

func init() { addSettings("appearance", 35, (*shell).lyricStyleSettings) }

// lyricStyleSettings choose how the full-screen lyrics look: their style, the
// size of their text and whether a ball hops over the words, with a preview
// of what the three make, and show them.
func (s *shell) lyricStyleSettings() {
	s.group(locales.LyricStyleSettingsGroup(), func() {
		styles := s.lk.lyricStyles()
		// A theme's style whose theme went has none chosen, as the lyrics show
		// in the first meanwhile: a press on any, the first too, chooses it.
		stylev := ui.NewSignal(slices.IndexFunc(styles, func(st lyricStyle) bool { return st.id == s.set.LyricsStyle }))
		options := lyricStyleChoices(styles)
		if s.lk.headings == headingsLight {
			// Tiles' own words are lowercase, as the layout choices': a theme's
			// name stays as the theme writes it, as on its card.
			for i, o := range options {
				if styles[i].theme == "" {
					o.title = s.lk.words(o.title)
				}
				options[i] = o
			}
		}
		s.choices("lyric-style", locales.LyricStyleSettingsGroup(), stylev, options, func() {
			s.set.LyricsStyle = styles[stylev.Peek()].id
			s.save()
		})
		s.found(locales.LyricStyleSettingsPreview(), locales.LyricStyleSettingsPreviewDesc(), func() { s.lyricPreview() })
		s.row(locales.LyricStyleSettingsSize(), locales.LyricStyleSettingsSizePercent(int(s.set.LyricsSize*100+0.5)), func() {
			// The slider goes by whole percents: stepping from 0.6 to 1.8 by 0.1
			// reaches 1.8000000000000003, past its end, which it steps back from.
			pct := ui.NewSignal(math.Round(s.set.LyricsSize * 100))
			s.stepSlider(pct, settings.MinLyricsSize*100, settings.MaxLyricsSize*100, settings.LyricsSizeStep*100).Key("lyric-size").Style(style.Width(200)).Label(locales.LyricStyleSettingsSize()).
				Value(func() string { return percentOf(pct.Get() / 100) }).OnPress(s.slideHold()).OnChange(func() {
				s.set.LyricsSize = pct.Peek() / 100
				s.saveSoon("lyric-size")
			})
		}, "font")
		s.row(locales.LyricStyleSettingsBall(), locales.LyricStyleSettingsBallDesc(), func() {
			s.toggle(func(st *settings.Settings) *bool { return &st.LyricsBall }, locales.LyricStyleSettingsBallShow()).Key("lyric-ball")
		}, "karaoke")
		if s.set.LyricsBall {
			// How the ball goes from a line to the next: one motion, or a
			// different one for each line.
			labels, first := make([]string, len(ballMotions)), ""
			for i, m := range ballMotions {
				labels[i] = m.name()
				if m.id == s.set.LyricsBallMotion {
					first = m.name()
				}
			}
			chosen := ui.NewSignal(first)
			s.row(locales.LyricStyleSettingsBallMotion(), ballMotionOf(s.set.LyricsBallMotion).about(), func() {
				s.selectOf(chosen, labels).Key("lyric-ball-motion").Style(s.lk.wideField(200)).Label(locales.LyricStyleSettingsBallMotionLabel()).OnChange(func() {
					if i := slices.Index(labels, chosen.Peek()); i >= 0 {
						s.set.LyricsBallMotion = ballMotions[i].id
						s.save()
						s.touch()
					}
				})

			}, "boomerang", "loop", "motion", "animation")
		}
		s.row(locales.LyricsFullScreen(), deviceWords(locales.LyricStyleSettingsStageDesc, locales.LyricStyleSettingsStageDescDevice), func() {
			s.button("lyric-stage-show", locales.LyricStyleSettingsStageShow(), false).OnClick(func() {
				s.toggleStage()
			})
		})
	})
}
