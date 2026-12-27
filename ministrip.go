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
	_, _, ok := s.miniNowPlaying()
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
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Gap(4), style.Padding(0, 6, miniSeekRoom-4), style.PaddingStart(12)).Children(func() {
		// What plays, on a line: the title gives way before the artists do.
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			title := k.headSize(1.1)
			ui.Text(func() string { title, _, _ := s.miniWords(s.play.Get()); return title }).Style(style.FontSize(title), style.FontWeight(style.Weight(k.titleWeight())), style.Font(k.display), style.LetterSpacing(k.tracking(-0.02, title)), style.SingleLine(true), style.Shrink(4), style.MinWidth(0))
			if k.large() {
				// The title needs the artists' room.
				return
			}
			ui.Text(func() string { _, line, _ := s.miniWords(s.play.Get()); return line }).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		})
		s.miniTransport(miniRow{hidden: hidden, gap: 2}, ok, skips)
		if volume {
			s.miniVolume()
		}
		// They give way last, a little, in a strip at its least: MyGo's
		// buttons keep their size otherwise.
		s.miniWindowButtons(26, 15, style.NoShrink(false), style.MinWidth(0))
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
