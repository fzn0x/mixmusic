package main

import (
	"context"
	"time"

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
func (s *shell) miniCard(c *ui.Context, w, part float32) {
	s.miniPicture(c, w, 0, miniCardArt, part-miniCardInfo, func() {
		// Over the cover's top end corner, on a scrim that keeps them in
		// sight over any cover.
		ui.Row(c.Key("mini-card-buttons")).Absolute().Top(6).End(6).Gap(4).Children(func() {
			s.miniWindowButtons(c, 26, 15)
		})
	})
	ui.Column(c).Shrink(0).MinWidth(0).Padding(8, 8, miniSeekRoom-4).PaddingStart(12).Gap(4).Children(func() {
		s.miniTitleRow(c, false)
		s.miniLineRow(c)
		s.miniCardLine(c)
		s.miniControls(c, w-20)
	})
}

// miniCardLine is the line of the lyrics sung now, word by word where the
// lyrics have the words' times, and the lyrics' credit under it for the
// first seconds of each song; an episode shows its chapter. It looks up the
// lyrics of the track, as an open lyrics view does. A track without
// timed lyrics shows nothing there.
func (s *shell) miniCardLine(c *ui.Context) {
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		s.miniCardChapter(c, t)
		return
	}
	l := fetch(s, "lyrics:"+t.ID, func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	if !l.done || l.err != nil || l.value.Instrumental || !l.value.Synced || len(l.value.Lines) == 0 {
		return
	}
	k := &s.lk
	ly := l.value
	lines := ly.Lines
	at := s.sungAt(c, t, ly)
	latin, how := s.latinLines(t, ly)
	ui.Column(c.Key("mini-card-line")).MinWidth(0).Height(miniCardLineRoom).Clip().Children(func() {
		if at >= 0 {
			text := notchLine(lines, latin, how, at)
			var words []lyrics.Word
			if text == lines[at].Text {
				words = lines[at].Words
			}
			side := s.lineSide(ly, lines[at], text, c.Direction())
			s.lyricsTextWith(c, text, words, lyricsTextOptions{size: k.bodySize(), ink: k.lyricsLitInk(), shift: s.lyricsShift(t, ly), side: side}).MinWidth(0)
		}
		if left := miniCreditFor - s.st.Position; left > 0 && ly.Source != "" {
			c.After(left)
			ui.RichText(c).FontSize(k.captionSize()).TextColor(k.muted).Shrink(0).Children(func() {
				s.creditParts(c, ly)
			})
		}
	})
}

// miniCardChapter is the chapter of the episode t that plays now, where
// the card shows the line sung of a song.
func (s *shell) miniCardChapter(c *ui.Context, t media.Track) {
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
	at := max(chapterAt(chapters[:in], s.st.Position+lyricsLead(s.st.Speed), limit), 0)
	ui.Column(c.Key("mini-card-line")).MinWidth(0).Height(miniCardLineRoom).Clip().Children(func() {
		ui.Text(c, chapters[at].Title).FontSize(k.bodySize()).FontWeight(k.leadWeight()).TextColor(k.accent).MaxLines(2).MinWidth(0)
	})
}
