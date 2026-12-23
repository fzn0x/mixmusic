package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// What the full-screen lyrics (lyricsstage.go) show at their sides: at the
// left of the cover, the buttons that play and pause, and go to the next and
// the previous track; at the right, beside the lyrics' scroll bar, the covers
// of the tracks next in the queue, which a click plays.

const (
	// stageControlsW is the width of the column of buttons at the left of the
	// cover.
	stageControlsW = 52
	// stageQueueW is the width of the strip of the next tracks' covers. The
	// stage keeps it whether or not there are tracks next, so that the lyrics
	// don't change width, and wrap anew, as the queue runs out.
	stageQueueW = 68
	// stageQueueCovers is the most covers the strip shows.
	stageQueueCovers = 10
)

// stageButton is a round button of the stage's ink, size across with a glyph
// of the size given: filled, if main, and outlined by its hover otherwise.
// It tells whether it was pressed. The stage's ink is white, whatever the
// theme, as the ground is dark.
func (s *shell) stageButton(key, name, label string, size, glyph float32, main bool) bool {
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	ink := stageInk
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case main:
		bg := stageInk
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			bg = stageInk.Alpha(0.86)
		}
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(bg)
		ink = style.RGB(0, 0, 0)
	case b.Pressed():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(stageInk.Alpha(0.28))
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(stageInk.Alpha(0.16))
	}
	s.pressMotion(b, 0.9)
	b.Children(func() { ui.Icon(icon(name)).Style(style.FontSize(glyph), style.TextColor(ink)) })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// stageControls are the buttons at the left of the cover, in a column as tall
// as the cover, so that they lie at its middle: the previous track, play or
// pause, and the next track.
func (s *shell) stageControls(cover float32) {
	name, label := toggleOf(s.st)
	ui.Column().Key("stage-controls").Style(style.Width(stageControlsW), style.Height(cover), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(14)).
		Label(locales.LyricsStageControls()).Children(func() {
		if s.stageButton("stage-previous", "previous", locales.CmdPlayerPrevious(), 40, 18, false) {
			s.p.Previous()
		}
		if s.stageButton("stage-toggle", name, label, 52, 22, true) {
			s.p.Toggle()
		}
		if s.stageButton("stage-next", "next", locales.CmdPlayerNext(), 40, 18, false) {
			s.p.Next()
		}
	})
}

// stageQueue is the strip of the covers of the tracks next in the queue, h
// high, as many as fit between the close button and the foot: the queue
// panel's upcoming entries (s.st.Queue after the current one), each of which
// plays when it is clicked. The strip takes its room even when it is empty.
func (s *shell) stageQueue(h float32) {
	const size, gap = 52, 12
	q, at := s.st.Queue, s.st.Index
	room := min(max(int((h-2*80+gap)/(size+gap)), 0), stageQueueCovers)
	ui.Column().Key("stage-queue").Style(style.Width(stageQueueW), style.Height(h), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(gap)).
		Label(locales.PanelUpNext()).Children(func() {
		for rank, i := 0, at+1; i < len(q) && rank < room; rank, i = rank+1, i+1 {
			s.stageQueueCover(i, q[i], rank, size)
		}
	})
}

// stageQueueCover is the cover of the entry i of the queue, which plays that
// entry when it is clicked. The nearer to playing it lies, the plainer it
// shows, and an entry the queue passes over shows dim.
func (s *shell) stageQueueCover(i int, it player.Item, rank int, size float32) {
	t := it.Track
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(10), style.Overflow(style.Clip), style.Cursor(style.CursorPointer)).Label(locales.TracksPlay(t.Title)).Tooltip(t.Title + " · " + names(t.Artists))
	op := max(1-0.09*float32(rank), 0.45)
	if it.Skip != "" {
		op = min(op, 0.35)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		op = 1
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		b.Border(2, stageInk)
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	b.Style(ui.LiveOpacity(op))
	b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
	b.OnClick(func() {
		s.p.PlayAt(i)
	})
}
