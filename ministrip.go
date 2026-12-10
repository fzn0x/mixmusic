package main

import (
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
func (s *shell) miniStrip(c *ui.Context, w float32) {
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
	ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(4).Padding(0, 6, miniSeekRoom-4).PaddingStart(12).Children(func() {
		// What plays, on a line: the title gives way before the artists do.
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(k.size(1.1)).FontWeight(k.titleWeight()).Font(k.display).
				LetterSpacing(k.tracking(-0.02, k.size(1.1))).SingleLine().Shrink(4).MinWidth(0)
			ui.Text(c, line).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().Shrink(1).MinWidth(0)
		})
		s.miniTransport(c, miniRow{hidden: hidden, gap: 2}, ok, skips)
		if volume {
			s.miniVolume(c)
		}
		s.miniWindowButtons(c, 26, 15)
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
		if m.Item(label).Checked(st.panel == key).Chosen() {
			s.toggleMiniAt(st.height, key)
		}
	}
	item(settings.MiniQueue, locales.PlayerQueue())
	item(settings.MiniLyrics, s.lyricsTitle())
	item(settings.MiniOutput, locales.OutputDevice())
	if _, failed := s.miniFailure(); failed {
		item(miniError, locales.MiniPanelWhy())
	}
	m.Separator()
}
