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
	// miniCardPicture is the least height larger text leaves the cover: that
	// of the window's buttons over it.
	miniCardPicture = 32
	// miniCreditFor is how long the lyrics' credit shows from the start of
	// each song.
	miniCreditFor = 5 * time.Second
)

// miniCardFoot is the height of what a card part high shows under its cover,
// miniCardInfo or more with larger text, and in it that of the line sung with
// its credit: 0 in a low card where such text would leave no cover for it.
func (s *shell) miniCardFoot(part float32) (foot, line float32) {
	k := &s.lk
	if k.scale <= 1 {
		return miniCardInfo, miniCardLineRoom
	}
	foot = miniCardInfo - miniCardLineRoom + k.leading*(k.headSize(miniTitleRem)-16*miniTitleRem) + max(k.leading*k.smallSize()-24, 0)
	// The line over two rows, as a long one is, or else over one and the
	// credit.
	for _, under := range []float32{s.miniSungSize(), s.miniCreditSize()} {
		if line = k.tall(miniCardLineRoom, s.miniSungSize(), under); part-foot-line >= miniCardPicture {
			return foot + line, line
		}
	}
	return foot, 0
}

// miniSungSize is the size of the line sung now in a card, and of the chapter
// of an episode there: larger text grows less, as headings do, for the line to
// show whole.
func (s *shell) miniSungSize() float32 { return s.lk.headSize(0.9375) }

// miniCreditSize is the size of the lyrics' credit there. It names who made the
// lyrics, whole: it grows only once it has the line's place to itself.
func (s *shell) miniCreditSize() float32 {
	k := &s.lk
	if k.large() {
		return k.headSize(0.75)
	}
	return min(k.captionSize(), 12)
}

// miniCard is the card, w wide and part high, at 100%.
func (s *shell) miniCard(w, part float32) {
	k := &s.lk
	foot, line := s.miniCardFoot(part)
	s.miniPicture(w, 0, miniCardArt, part-foot, func() {
		// Over the cover's top end corner, on a scrim that keeps them in
		// sight over any cover.
		ui.Row().Key("mini-card-buttons").Style(style.Position(style.Absolute), style.Top(6), style.InsetEnd(6), style.Gap(4)).Children(func() {
			s.miniWindowButtons(26, 15)
		})
	})
	ui.Column().Style(style.NoShrink(true), style.MinWidth(0), style.Padding(8, 8, miniSeekRoom-4), style.PaddingStart(12), style.Gap(4)).Children(func() {
		s.miniTitleRow(k.headSize(miniTitleRem), false)
		s.miniLineRow(k.smallSize())
		if line > 0 {
			s.miniCardLine(line)
		}
		s.miniControls(w - 20)
	})
}

// miniCardLine is the line of the lyrics sung now, word by word where the
// lyrics have the words' times, and the lyrics' credit under it for the
// first seconds of each song; an episode shows its chapter. They take room of
// the card's height. It looks up the lyrics of the track, as an open lyrics view
// does. A track without timed lyrics shows nothing there.
func (s *shell) miniCardLine(room float32) {
	cur, ok := s.st.Current()
	if !ok {
		return
	}
	t := cur.Track
	if t.IsEpisode() {
		s.island(func() { s.miniCardChapter(t, room) })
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
		credits := func() bool { return miniCreditFor-s.pos.Get() > 0 && ly.Source != "" }
		line := func() {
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
				s.lyricsTextWith(text, words, lyricsTextOptions{size: s.miniSungSize(), ink: now.ink, shift: s.lyricsShift(t, ly), side: side}).Style(style.MinWidth(0))
			})
		}
		ui.Column().Key("mini-card-line").Style(style.MinWidth(0), style.Height(room), style.Overflow(style.Clip)).Children(func() {
			switch {
			case k.scale <= 1:
				line()
			case k.large():
				// Both rows are the credit's until it goes.
				ui.Show(credits, nil, line)
			default:
				// Larger text goes on over a second row more often, which waits
				// for the credit to go.
				ui.Column().Style(style.MinWidth(0), style.NoShrink(true), style.When(credits, style.MaxHeight(k.leading*s.miniSungSize()), style.Overflow(style.Clip))).Children(line)
			}
			// The credit shows for the first seconds of the song.
			ui.Show(credits, func() {
				ui.RichText(func() {
					s.creditParts(ly)
				}).Style(style.FontSize(s.miniCreditSize()), style.TextColor(k.muted), style.NoShrink(true))
			})
		})
	})
}

// miniCardChapter is the chapter of the episode t that plays now, where
// the card shows the line sung of a song, room high.
func (s *shell) miniCardChapter(t media.Track, room float32) {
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
	ui.Column().Key("mini-card-line").Style(style.MinWidth(0), style.Height(room), style.Overflow(style.Clip)).Children(func() {
		ui.Text(func() string { return chapters[at.Get()].Title }).Style(style.FontSize(s.miniSungSize()), style.FontWeight(style.Weight(k.leadWeight())), style.TextColor(k.accent), style.MaxLines(2), style.MinWidth(0))
	})
}
