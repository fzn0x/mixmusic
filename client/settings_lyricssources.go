package main

// The sources of lyrics in Settings › Playback › Lyrics: a row a source,
// with its switch and what it is sent, in the order MixMusic asks them
// (settings.Lyrics.SourceOrder), those plugins add among them, named
// "name (plugin name)", after MixMusic's own until the user moves them
// (#636). A row drags onto another, which it takes the place of, or moves
// a place up or down with Alt+Up and Alt+Down, as Edit home's shelves do
// (homelayout.go's movedOnto). The last source on can't be switched off,
// and reset to default puts the list back as it comes. A plugin's source
// shows while its plugin is on, and keeps its place while it's off. A
// change looks the lyrics of the track that plays up again.

import (
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricsSourceText tells the user of a source of lyrics, by its key: its
// name and what MixMusic sends it.
func lyricsSourceText() map[string]struct{ name, sent string } {
	return map[string]struct{ name, sent string }{
		settings.LyricsBetterLyrics: {"Better Lyrics", locales.LyricsSourceBetterLyricsSent()},
		settings.LyricsUnison:       {"Unison", locales.LyricsSourceUnisonSent()},
		settings.LyricsLrcRed:       {"lrc.red", locales.LyricsSourceLrcRedSent()},
		settings.LyricsSpotify:      {"Spotify", locales.LyricsSourceSpotifySent()},
		settings.LyricsLRCLIB:       {"LRCLIB", locales.LyricsSourceLRCLIBSent()},
		settings.LyricsQQMusic:      {"QQ Music", locales.LyricsSourceQQMusicSent()},
		settings.LyricsYouTubeMusic: {"YouTube Music", locales.LyricsSourceYouTubeMusicSent()},
		settings.LyricsCaptions:     {locales.LyricsSourceCaptionsName(), locales.LyricsSourceCaptionsSent()},
		settings.LyricsYouTubePage:  {locales.LyricsSourceYouTubePageName(), locales.LyricsSourceYouTubePageSent()},
	}
}

// sourceText tells the user of the source of lyrics key: one of MixMusic's
// own, as lyricsSourceText does, or one a plugin adds, by its name and its
// plugin's.
func (s *shell) sourceText(key string) struct{ name, sent string } {
	if text, ok := lyricsSourceText()[key]; ok {
		return text
	}
	return struct{ name, sent string }{s.svc.Catalog.PluginLyricsSourceName(key), locales.LyricsSourcePluginSent()}
}

// lyricsSourcesAbout describes the list of the sources of lyrics, with
// the keys that move a source where the window shows keys.
func (s *shell) lyricsSourcesAbout() string {
	return s.hintFor(locales.LyricsSourcesAbout, locales.LyricsSourcesAboutTouch, locales.LyricsSourcesAboutRemote)
}

// lyricsSourceDrag is a source of lyrics dragged, by its key.
type lyricsSourceDrag struct{ key string }

func init() { addSettings(lyricsRows, 10, (*shell).lyricsSourcesRow) }

// lyricsSourcesRow lists the sources of lyrics, as the package's comment
// tells.
func (s *shell) lyricsSourcesRow() {
	k := &s.lk
	order := s.svc.Catalog.LyricsSourceOrder(s.set.Lyrics)
	words := []string{"reset to default", "order", "move", "switch off", "plugin"}
	for _, src := range order {
		text := s.sourceText(src.Key)
		words = append(words, text.name, text.sent)
	}
	if !s.findable(locales.LyricsSourcesTitle(), s.lyricsSourcesAbout(), words...) {
		return
	}
	s.show(func() {
		ui.Column().Key("lyrics-sources").Style(style.Gap(4), style.Padding(14, 0)).Children(func() {
			ui.Row().Style(style.Gap(24), style.Margin(0, 0, 8), s.stacked(12)).Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(locales.LyricsSourcesTitle()).Style(style.FontSize(k.bodySize()))
					ui.Text(s.lyricsSourcesAbout()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
				ui.Row().Style(style.NoShrink(true)).Children(func() {
					s.button("lyrics-sources-reset", locales.LyricsSourcesReset(), false).Disabled(defaultSources(order, s.svc.Catalog.LyricsSourceOrder(settings.Lyrics{}))).OnClick(func() {
						s.setLyricsSources(nil)
					})
				})
			})
			on := 0
			for _, src := range order {
				if !src.Off {
					on++
				}
			}
			for i := range order {
				s.lyricsSourceRow(i, order, on)
			}
		})
	})
}

// lyricsSourceRow is the row of the source at i of order, of which on are
// on: it drags onto another, and moves with Alt+Up and Alt+Down while it
// has the focus, which s.lyricsFocus tells it takes once it moved.
func (s *shell) lyricsSourceRow(i int, order []settings.LyricsSource, on int) {
	k := &s.lk
	src := order[i]
	text := s.sourceText(src.Key)
	state := locales.LyricsSourceOn()
	if src.Off {
		state = locales.LyricsSourceOff()
	}
	// The accent's line shows where a source dragged over the row goes:
	// below, from above, and above, from below.
	dragged := ui.NewSignal(false)
	over := ui.NewSignal(0)
	lineBelow := []style.BoxShadow{{Y: -2, Color: k.accent, Inset: true}}
	lineAbove := []style.BoxShadow{{Y: 2, Color: k.accent, Inset: true}}
	row := ui.Row().Key("lyrics-source-"+src.Key).Style(style.MinHeight(56), style.Padding(8), style.PaddingStart(16), style.Gap(12), style.Radius(k.radiusSm), style.Background(k.surface2), style.Cursor(style.CursorGrab),
		s.hover(style.Background(k.surface2.Mix(k.text, 0.06))),
		s.lifted(dragged.Get),
		style.Shadow(func() []style.BoxShadow {
			switch over.Get() {
			case 1:
				return lineBelow
			case 2:
				return lineAbove
			}
			return nil
		})).Label(locales.LyricsSourceRowLabel(text.name, state)).Focusable()
	s.keepsClear(row)
	row.Drag(lyricsSourceDrag{src.Key})
	s.liftCopy(row)
	row.OnDragging(func(on bool) {
		dragged.Set(on)
		s.dragged(on)
	})
	row.OnDragOver(func(d lyricsSourceDrag, in bool) {
		switch {
		case !in || d.key == src.Key:
			over.Set(0)
		case shelfAt(order, d.key) < i:
			over.Set(1)
		default:
			over.Set(2)
		}
	})
	row.OnDrop(func(d lyricsSourceDrag, _ ui.Point) {
		if d.key != src.Key {
			s.setLyricsSources(movedOnto(order, d.key, src.Key))
		}
	})
	step := func(to int) {
		if to >= 0 && to < len(order) {
			s.lyricsFocus = src.Key
			s.setLyricsSources(movedOnto(order, src.Key, order[to].Key))
		}
	}
	row.OnShortcut(ui.Alt, ui.KeyUp, func() { step(i - 1) })
	row.OnShortcut(ui.Alt, ui.KeyDown, func() { step(i + 1) })
	if s.lyricsFocus == src.Key {
		s.lyricsFocus = ""
		s.focusMoved(row)
		ui.Current().Post(func() { row.ScrollIntoView(ui.ScrollIntoViewOptions{}) })
	}
	row.Children(func() {
		s.grip()
		lit := !src.Off
		// The last source on stays on: lyrics come from somewhere.
		last := lit && on == 1
		// The row drags: on a phone its words take the tap, which turns
		// the source on or off as its switch does, so that a swipe from
		// them scrolls (#1257).
		s.dragFace("lyrics-source-face-"+src.Key, text.name, nil, func() {
			if !last {
				next := slices.Clone(order)
				next[i].Off = lit
				s.setLyricsSources(next)
			}
		}, func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ink := k.text
				if src.Off {
					ink = k.muted
				}
				ui.Text(text.name).Style(style.FontSize(k.bodySize()), style.TextColor(ink), k.wholeLines(1), style.MinWidth(0))
				ui.Text(text.sent).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			})
		})
		// The button keeps the focus, not the row, so OK again moves it on.
		s.moveButtons("lyrics-source-"+src.Key, i, len(order), func(by int) { step(i + by); s.lyricsFocus = "" })
		label := text.name
		if last {
			label = locales.LyricsSourceLastOn(text.name)
		}
		lights := ui.NewSignal(lit)
		s.switchOf(lights, label).Key("lyrics-source-on-" + src.Key).Description(text.sent).Disabled(last).OnChange(func() {
			if !last {
				next := slices.Clone(order)
				next[i].Off = !lights.Peek()
				s.setLyricsSources(next)
			}
		})
	})
}

// defaultSources reports whether order is the sources' own, own: every one
// on, in their own order, those of plugins after MixMusic's.
func defaultSources(order, own []settings.LyricsSource) bool { return slices.Equal(order, own) }

// setLyricsSources keeps order as the sources of lyrics, nil as they
// come, and looks the lyrics of the track that plays up again. The
// sources order leaves out, as a plugin's while its plugin is off, keep
// their places (settings.Lyrics.Arranged).
func (s *shell) setLyricsSources(order []settings.LyricsSource) {
	kept := []settings.LyricsSource{}
	if order != nil {
		kept = s.set.Arranged(order)
	}
	s.set.LyricsSources = kept
	s.save()
	s.lyricsAgain()
	s.touch()
}

// lyricsAgain has the lyrics of the track that plays, and the transcript
// of an episode, looked up again, as the sources of lyrics changed.
func (s *shell) lyricsAgain() {
	if cur, ok := s.st.Current(); ok {
		s.forget(lyricsKey(cur.Track))
		s.forget("transcript:" + cur.Track.ID)
	}
}

func init() { addSettings(lyricsRows, 20, (*shell).preferWordsRow) }

// preferWordsRow has lyrics timed word by word come first.
func (s *shell) preferWordsRow() {
	s.row(locales.LyricsPreferWords(), locales.LyricsPreferWordsDescription(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.LyricsPreferWords }, locales.LyricsPreferWords(), s.lyricsAgain).Key("lyrics-prefer-words")
	}, "word by word", "karaoke")
}

func init() { addSettings(lyricsRows, 30, (*shell).captionLanguageRow) }

// captionLanguageRow chooses the language of the captions lyrics come
// from: the video's own, or one Translate lyrics to offers.
func (s *shell) captionLanguageRow() {
	s.row(locales.LyricsCaptionLanguage(), locales.LyricsCaptionLanguageDescription(), func() {
		options := make([]string, 0, len(translateLanguages)+1)
		options = append(options, locales.LyricsCaptionLanguageOriginal())
		first := options[0]
		for _, l := range translateLanguages {
			options = append(options, l.name())
			if l.code == s.set.LyricsCaptionLanguage {
				first = l.name()
			}
		}
		chosen := ui.NewSignal(first)
		s.selectOf(chosen, options).Key("caption-language").Style(s.lk.wideField(220)).Label(locales.LyricsCaptionLanguage()).OnChange(func() {
			s.set.LyricsCaptionLanguage = ""
			if i := slices.Index(options, chosen.Peek()); i > 0 {
				s.set.LyricsCaptionLanguage = translateLanguages[i-1].code
			}
			s.save()
			s.lyricsAgain()
		})
	}, "subtitles", "captions")
}
