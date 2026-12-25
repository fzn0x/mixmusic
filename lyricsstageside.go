package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// What the full-screen lyrics (lyricsstage.go) show at their sides: at the
// left of the cover, or under the title in a window taller than it is wide,
// the buttons that play and pause, and go to the next and the previous track;
// at the right, beside the lyrics' scroll bar, the covers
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
// of the size given, whose name and label change as what it does does:
// filled, if main, and outlined by its hover otherwise. The stage's ink is
// white, whatever the theme, as the ground is dark.
func (s *shell) stageButton(key string, name, label func() string, size, glyph float32, main bool) ui.Element {
	b := s.buttonBase().Key(key).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size/2), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	if main {
		b.Style(style.Background(stageInk), style.TextColor(style.RGB(0, 0, 0)), s.hover(style.Background(stageInk.Alpha(0.86))))
	} else {
		b.Style(style.TextColor(stageInk), s.hover(style.Background(stageInk.Alpha(0.16))), style.Pressed(style.Background(stageInk.Alpha(0.28))))
	}
	b.Style(s.pressLook(0.9, 0))
	b.Children(func() { ui.Icon(func() *ui.SVG { return icon(name()) }).Style(style.FontSize(glyph)) })
	return b
}

// stageControls are the player's buttons at the left of the cover, in a
// column as tall as the cover, so that they lie at its middle.
func (s *shell) stageControls(cover float32) {
	s.stageButtons(ui.Column().Style(style.Width(stageControlsW), style.Height(cover), style.Justify(style.Center)))
}

// stageButtons has box hold the player's buttons: the previous track, play or
// pause, and the next track.
func (s *shell) stageButtons(box ui.Element) {
	box.Key("stage-controls").Style(style.NoShrink(true), style.Align(style.Center), style.Gap(14)).Label(locales.LyricsStageControls()).Children(func() {
		s.stageButton("stage-previous", is("previous"), is(locales.CmdPlayerPrevious()), 40, 18, false).OnClick(func() {
			s.p.Previous()
		})
		name := func() string { n, _ := toggleOf(s.play.Get()); return n }
		label := func() string { _, l := toggleOf(s.play.Get()); return l }
		s.stageButton("stage-toggle", name, label, 52, 22, true).OnClick(func() {
			s.p.Toggle()
		})
		s.stageButton("stage-next", is("next"), is(locales.CmdPlayerNext()), 40, 18, false).OnClick(func() {
			s.p.Next()
		})
	})
}

// stageQueue is the strip of the covers of the tracks next in the queue, h
// high, as many as fit between the close button and the foot: the queue
// panel's upcoming entries (s.st.Queue after the current one), each of which
// plays when it is clicked. The strip takes its room even when it is empty.
// Its covers are made again as the entries next change.
func (s *shell) stageQueue(h float32) {
	const size, gap = 52, 12
	room := min(max(int((h-2*80+gap)/(size+gap)), 0), stageQueueCovers)
	ui.Column().Key("stage-queue").Style(style.Width(stageQueueW), style.Height(h), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Gap(gap)).
		Label(locales.PanelUpNext()).Children(func() {
		ui.DynamicOn(func() string {
			st := s.play.Get()
			var next strings.Builder
			for rank, i := 0, st.Index+1; i < len(st.Queue) && rank < room; rank, i = rank+1, i+1 {
				fmt.Fprintf(&next, "%d %s %s\n", i, st.Queue[i].UID, st.Queue[i].Skip)
			}
			return next.String()
		}, func(string) {
			st := s.play.Peek()
			q, at := st.Queue, st.Index
			for rank, i := 0, at+1; i < len(q) && rank < room; rank, i = rank+1, i+1 {
				s.stageQueueCover(i, q[i], rank, size)
			}
		})
	})
}

// stageQueueCover is the cover of the entry i of the queue, which plays that
// entry when it is clicked. The nearer to playing it lies, the plainer it
// shows, and an entry the queue passes over shows dim.
func (s *shell) stageQueueCover(i int, it player.Item, rank int, size float32) {
	t := it.Track
	op := max(1-0.09*float32(rank), 0.45)
	if it.Skip != "" {
		op = min(op, 0.35)
	}
	b := s.buttonBase().Key("stage-q-"+it.UID).Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(10), style.Overflow(style.Clip), style.Cursor(style.CursorPointer),
		style.Opacity(op), s.hover(style.Opacity(1), style.BorderWidth(2), style.BorderColor(stageInk))).
		Label(locales.TracksPlay(t.Title)).Tooltip(t.Title + " · " + names(t.Artists))
	b.Children(func() { s.cover("stage-q-cover-"+it.UID, t.Artwork, size, false) })
	b.OnClick(func() {
		s.p.PlayAt(i)
	})
}
