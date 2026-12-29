package main

import (
	"context"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The lyrics under the cover of a phone's now playing sheet (#1236): the
// line sung and, fainter, the one after it, in the room between the cover
// and the title, which a tap leaves for the sheet's lyrics.

// coverLyricsLeading is the room kept for a row of them, by the size of its
// text. Some scripts' fonts have rows taller than that (coverLyricsRows).
const coverLyricsLeading = 1.4

// coverLyricsCut is the most the cover gives up of its side for them, over what
// it does for the quality's badge: on a screen with less room, they don't show.
const coverLyricsCut = 56

// coverLyricsLeast is the least side a cover keeps, as with no lyrics.
const coverLyricsLeast = 120

// coverLyricsRoom is how the lyrics under the cover fit: whether they do,
// and what the cover gives up of its side for them.
type coverLyricsRoom struct {
	show bool
	cut  float32
	// bare is what the cover gives up with no lyrics under it: the row of the
	// quality's badge at most, so that a short page scrolls no more for it.
	bare float32
}

// fit is the room for lyrics tall high beside a cover, or a video's picture,
// of side at its longest and shape as high as that: room is what the page
// has for both, whatever the cover gives up now. The badge's row, which the
// room is without, comes on top of what the cover gives up for the lyrics.
func (r coverLyricsRoom) fit(room, side, shape, tall float32) coverLyricsRoom {
	badge, least := qualitySlotTall/shape, side-coverLyricsLeast
	bare, _ := cutFor(r.bare, room, side, shape, min(badge, least))
	was, most := float32(-1), min(coverLyricsCut+badge, least)
	if r.show {
		// Those that show stay for a step more: the picture's shape is measured
		// in whole pixels, another at another size, so that a cut on the edge
		// would have them come and go.
		was, most = r.cut, most+cutStep+cutRounding
	}
	cut, fits := cutFor(was, room-tall, side, shape, most)
	if !fits {
		return coverLyricsRoom{bare: bare}
	}
	return coverLyricsRoom{show: true, cut: cut, bare: bare}
}

// cutStep is the step the cover gives up its side by, and cutRounding what
// sizes measured in the screen's pixels are off by.
const cutStep, cutRounding = 4, 1

// cutFor is what a cover of side, shape as high as that, gives up of it to fit
// room, most at most, and whether it fits then. The cut goes by whole steps;
// was, the one now, stays while it does, or -1 for none, as sizes come rounded
// to the screen's pixels, and what a cut changes must not change it again.
func cutFor(was, room, side, shape, most float32) (cut float32, fits bool) {
	spare := func(cut float32) float32 { return room - shape*(side-cut) }
	if s := spare(was); was >= 0 && was <= most && s >= -cutRounding && (was == 0 || s < (cutStep+cutRounding)*shape) {
		return was, true
	}
	cut = max(0, float32(math.Ceil(float64(-spare(0)/shape/cutStep)))*cutStep)
	if cut <= most {
		return cut, true
	}
	if was >= 0 && max(was-most, most-was) <= cutRounding {
		return was, false
	}
	return max(0, most), false
}

// coverLyricsSizes are the sizes of the line sung and of the next one,
// which the lyrics' own size scales as it does the sheet's.
func (s *shell) coverLyricsSizes() (sung, next float32) {
	scale := s.lyricsTextScale()
	return s.lk.size(1.125) * scale, s.lk.bodySize() * scale
}

// coverLyricsTall is how tall the lyrics under the cover are: two rows of
// the line sung, which a long one takes, and one of the next, whatever
// the lines are, so that nothing around them moves as they change.
func (s *shell) coverLyricsTall() float32 {
	sung, next := s.coverLyricsSizes()
	return float32(math.Ceil(float64((2*sung+next)*coverLyricsLeading + 4)))
}

// coverLyricsFit fits the line sung, whose rows are row high, and the next
// one, of a row next high, in the room for them: how many rows the line sung
// takes of the two kept for it, one where its script's are taller, as
// Burmese's, rather than one and the top of another, and whether the next
// one shows.
func (s *shell) coverLyricsFit(row, next float32) (rows int, both bool) {
	size, _ := s.coverLyricsSizes()
	rows = 1
	if 2*row <= float32(math.Ceil(float64(2*size*coverLyricsLeading))) {
		rows = 2
	}
	return rows, row+4+next <= s.coverLyricsTall()
}

// What a song has to show under its cover: nothing, or lyrics, which may
// still be on their way.
const (
	coverLyricsNone = iota
	coverLyricsComing
	coverLyricsHere
)

// coverLyricsOf tells what t has to show under its cover, on a phone or a
// tablet: lyrics that came show if they are synced, as text that doesn't
// follow the song isn't, and if the picture of its video doesn't show them,
// which one held still doesn't.
func (s *shell) coverLyricsOf(t media.Track) int {
	s.loadsVer.Get()
	p := s.prefs.Get()
	if !onPhone || !p.CoverLyrics || p.LyricsPlain || t.IsEpisode() {
		return coverLyricsNone
	}
	s.video.ver.Get()
	if rec, ok := s.videoTrack(); ok && p.MusicVideoLyrics && !s.videoHeld(rec) {
		return coverLyricsNone
	}
	l, ok := s.loads[lyricsKey(t)].(*loaded[lyrics.Lyrics])
	switch {
	case !ok || !l.done:
		return coverLyricsComing
	case s.findableLyrics(t) && l.value.Synced:
		return coverLyricsHere
	}
	return coverLyricsNone
}

// coverLyrics are the line of t's lyrics sung now, word by word where they
// have the words' times, and the one after it, in Latin letters where the
// lyrics show in those alone. A tap opens the sheet's lyrics. For the song's
// first seconds their credit, whose links the sources ask for, shows in
// place of the line after.
func (s *shell) coverLyrics(t media.Track) {
	box := ui.Column().Key("cover-lyrics-room").Style(style.Width(style.Fill), style.Height(s.coverLyricsTall()), style.NoShrink(true), style.Justify(style.Center), style.Overflow(style.Clip))
	box.Children(func() {
		s.island(func() {
			k := &s.lk
			l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
			if !l.done || l.err != nil || len(l.value.Lines) == 0 {
				return
			}
			ly := l.value
			lines, dir := ly.Lines, lineWay()
			latin, how := s.latinLines(t, ly)
			shown := func(i int) string { return notchLine(lines, latin, how, i) }
			size, small := s.coverLyricsSizes()
			credit := ui.NewMemo(func() bool { return miniCreditFor-s.pos.Get() > 0 && ly.Source != "" })
			line := s.sungNow(func() int { return s.sungAt(t, ly) })
			b := s.buttonBase().Key("cover-lyrics").Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).
				Label(s.lyricsTitle()).OnClick(func() { s.phone.pageSig().Set(sheetLyrics) })
			if !steadyReader {
				// VoiceOver would get the whole sheet again at each line (tellsPlace).
				b.Description(func() string { return notchLine(lines, latin, how, line.Get().at) })
			}
			b.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Gap(4), style.Justify(style.Center)).Children(func() {
					ui.DynamicOn(line.Get, func(now sungNow) {
						text := notchLine(lines, latin, how, now.at)
						var sung lyrics.Line
						var words []lyrics.Word
						if now.at >= 0 {
							if sung = lines[now.at]; text == sung.Text {
								words = sung.Words
							}
						}
						row, nextRow, next := ui.ShapeText(text, style.Of(style.Font(k.lyricsFace()), style.FontSize(size), style.FontWeight(style.Weight(k.leadWeight()))), 0).Height, float32(0), ""
						if now.at+1 < len(lines) {
							next = notchLine(lines, latin, how, now.at+1)
							nextRow = ui.ShapeText(next, style.Of(style.Font(k.lyricsFace()), style.FontSize(small)), 0).Height
						}
						rows, both := s.coverLyricsFit(row, nextRow)
						// The words sung draw every row they take: one too many is
						// cut. A line lit whole ends in an ellipsis.
						ui.Column().Style(style.MaxHeight(float32(rows)*row), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
							e := s.lyricsTextWith(text, words, lyricsTextOptions{size: size, ink: now.ink, shift: s.lyricsShift(t, ly), side: s.lineSide(ly, sung, text, shown, dir)}).
								Style(style.MinWidth(0), style.NoShrink(true))
							if len(words) == 0 {
								e.Style(style.MaxLines(rows))
							}
						})
						if now.at+1 < len(lines) && both {
							ui.Show(func() bool { return !credit.Get() }, func() {
								textAlign(ui.Text(next).Style(style.Font(k.lyricsFace()), style.FontSize(small), style.TextColor(k.lyricsDimInk()), style.SingleLine(true), style.MinWidth(0)), next,
									s.lineSide(ly, lines[now.at+1], next, shown, dir))
							})
						}
					})
				})
			})
			ui.Show(credit, func() {
				ui.RichText(func() { s.creditParts(ly) }).Key("cover-lyrics-credit").
					Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.MaxLines(1), style.NoShrink(true))
			})
		})
	})
}
