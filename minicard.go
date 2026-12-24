package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The mini player's card (#608): the cover fills its width on top, with the
// buttons that open MixMusic and close the window over its corner. Under
// it, the title, the artists with the time and the panels' buttons, the
// line sung now word by word, as the Lyrics panel shows it, when the lyrics
// have times (an episode shows its chapter), the transport, and the
// progress along its foot. The cover is the card's picture area, where the
// picture of a music video plays when the mini player shows it (#685).

const (
	// miniCardLineRoom is the height of the area of the line sung and the
	// lyrics' credit, which the card keeps whether the lyrics have them or
	// not as the song goes on.
	miniCardLineRoom = 38
	// miniCreditFor is how long the lyrics' credit shows from the start of
	// each song.
	miniCreditFor = 5 * time.Second
)

// miniCard is the card, w wide and part high, at 100%.
func (s *shell) miniCard(w, part float32) {
	s.miniPicture(w, 0, miniCardArt, part-miniCardInfo, func() {
		// Over the cover's top end corner, on a scrim that keeps them in
		// sight over any cover.
		ui.Row().Key("mini-card-buttons").Style(style.Position(style.Absolute), style.Top(6), style.InsetEnd(6), style.Gap(4)).Children(func() {
			s.miniWindowButtons(26, 15)
		})
	})
	ui.Column().Style(style.NoShrink(true), style.MinWidth(0), style.Padding(8, 8, miniSeekRoom-4), style.PaddingStart(12), style.Gap(4)).Children(func() {
		s.miniTitleRow(false)
		s.miniLineRow()
		s.miniCardLine()
		s.miniControls(w - 20)
	})
}

// miniCardLine is the line of the lyrics sung now, word by word where the
// lyrics have the words' times, and the lyrics' credit under it for the
// first seconds of each song; an episode shows its chapter. It looks up the
// lyrics of the track, as an open lyrics view does. A track without
// timed lyrics shows nothing there.
func (s *shell) miniCardLine() {
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		s.island(func() { s.miniCardChapter(t) })
		return
	}
	// Made again as the lyrics load.
	s.island(func() {
		l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
		if !l.done || l.err != nil || l.value.Instrumental || !l.value.Synced || len(l.value.Lines) == 0 {
			return
		}
		k := &s.lk
		ly := l.value
		lines := ly.Lines
		now := s.sungNow(func() int { return s.sungAt(t, ly) })
		latin, how := s.latinLines(t, ly)
		ui.Column().Key("mini-card-line").Style(style.MinWidth(0), style.Height(miniCardLineRoom), style.Overflow(style.Clip)).Children(func() {
			ui.DynamicOn(now.Get, func(now sungNow) {
				at := now.at
				if at < 0 {
					return
				}
				text := notchLine(lines, latin, how, at)
				var words []lyrics.Word
				if text == lines[at].Text {
					words = lines[at].Words
				}
				side := s.lineSide(ly, lines[at], text, func(i int) string { return notchLine(lines, latin, how, i) }, lineWay())
				s.lyricsTextWith(text, words, lyricsTextOptions{size: k.bodySize(), ink: now.ink, shift: s.lyricsShift(t, ly), side: side}).Style(style.MinWidth(0))
			})
			// The credit shows for the first seconds of the song.
			ui.Show(func() bool { return miniCreditFor-s.pos.Get() > 0 && ly.Source != "" }, func() {
				ui.RichText(func() {
					s.creditParts(ly)
				}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.NoShrink(true))
			})
		})
	})
}

// miniCardChapter is the chapter of the episode t that plays now, where
// the card shows the line sung of a song.
func (s *shell) miniCardChapter(t media.Track) {
	k := &s.lk
	_, l := s.episodeDetailsOf(t)
	if !l.done || l.err != nil {
		return
	}
	chapters, limit := l.value.Chapters, s.seekLimit(t, l.value)
	in := chapterAt(chapters, max(limit, 0), limit) + 1
	if in == 0 {
		return
	}
	at := ui.NewMemo(func() int {
		return max(chapterAt(chapters[:in], s.pos.Get()+lyricsLead(s.play.Get().Speed), limit), 0)
	})
	ui.Column().Key("mini-card-line").Style(style.MinWidth(0), style.Height(miniCardLineRoom), style.Overflow(style.Clip)).Children(func() {
		ui.Text(func() string { return chapters[at.Get()].Title }).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent), style.MaxLines(2), style.MinWidth(0))
	})
}
