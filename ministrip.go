package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The mini player's strip (#608): no cover, the title and the artists on
// one line, previous, play or pause and next, the volume, the buttons that
// open MixMusic and close the window, and the progress along its foot.
// Shuffle, repeat, like, dislike and the panels' buttons are in its menu,
// and so is Mute when the strip has no room for the volume. As it narrows,
// the title gives way first.

// miniStripVolume is the width of a strip from which it has room for the
// volume as well as the transport and the window's buttons, and a part of
// the title.
const miniStripVolume = 290

// miniStrip is the strip's row, w wide.
func (s *shell) miniStrip(w float32) {
	k := &s.lk
	title, line, ok := s.miniNowPlaying()
	skips := s.skipsShow()
	volume := w >= miniStripVolume
	hidden := miniShuffle | miniRepeat | miniLike | miniDislike
	if skips {
		hidden |= miniSkips
	}
	if !volume {
		hidden |= miniMute
	}
	s.mini.hidden = hidden
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(4), style.PaddingStart(12)).Padding(0, 6, miniSeekRoom-4).Children(func() {
		// What plays, on a line: the title gives way before the artists do.
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.size(1.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .LetterSpacing(k.tracking(-0.02, k.size(1.1))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(k.size(1.1)), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, k.size(1.1))), style.SingleLine(true), style.Shrink(4), style.MinWidth(0))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		s.miniTransport(miniRow{hidden: hidden, gap: 2}, ok, skips)
		if volume {
			s.miniVolume()
		}
		s.miniWindowButtons(26, 15)
	})
}

// miniPanelItems are the menu's items for the panels of the strip, which
// has no buttons for them: each opens its panel, or closes it while it
// shows.
func (s *shell) miniPanelItems(m *ui.Menu) {
	st := &s.mini
	if st.live != settings.MiniStrip {
		return
	}
	item := func(key, label string) {
		m.Item(label).Checked(st.panel == key).OnClick(func() {
			s.toggleMiniAt(st.height, key)
		})
	}
	item(settings.MiniQueue, locales.PlayerQueue())
	item(settings.MiniLyrics, s.lyricsTitle())
	item(settings.MiniOutput, locales.OutputDevice())
	if _, failed := s.miniFailure(); failed {
		item(miniError, locales.MiniPanelWhy())
	}
	m.Separator()
}
