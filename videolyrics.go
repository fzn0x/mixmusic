package main

// Lyrics on the video (#602): the line sung now over the foot of the
// picture of a music video, lit word by word where the lyrics have the
// words' times, with its Latin letters and its translation under it while
// the lyrics panel shows them, and the lyrics' credit, as the panel writes
// it, for each song's first floatingCredit. They show wherever the picture
// does, in white over a shade that darkens the picture's foot, as the
// floating lyrics show over any window (floatinglyrics.go). A track whose
// lyrics aren't synced shows none there.

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// videoLyricsShade is the shade under the lines, at the picture's foot.
var videoLyricsShade = ui.RGBA(0, 0, 0, 0.6)

// videoLyricsSize is the size of the line sung over a picture w wide: from
// 14 points on a small one to 36 on a wide one.
func videoLyricsSize(w float32) float32 { return min(max(w/24, 14), 36) }

// videoLyrics lays the line sung of t, the track that plays, over the foot
// of the picture of its music video, a frame of w × h: nothing for an
// episode, before its lyrics came, or for lyrics that aren't synced. The
// pointer goes through to the box under them, which opens the track's
// menu.
func (s *shell) videoLyrics(c *ui.Context, t media.Track, w, h float32) {
	if t.IsEpisode() {
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	if !l.done || l.err != nil || l.value.Instrumental || !l.value.Synced || len(l.value.Lines) == 0 {
		return
	}
	ly := l.value
	at := s.sungAt(c, t, ly)
	credit := s.st.Position < floatingCredit
	if at < 0 && !credit {
		return
	}
	// As the full-screen lyrics do, quietly: no switches of their own.
	x := s.lyricsChoicesWith(c, t, ly, "video", lyricsChoiceOptions{quiet: true})
	shift := s.lyricsShift(t, ly)
	size := videoLyricsSize(w)
	pad := size * 0.75
	// Over a picture that fills the full-screen player, they rise above its
	// names and controls (fullplayer.go).
	lift := min(max(s.full.lift, s.video.lift), h/2)
	box := ui.Column(c.Key("video-lyrics")).Absolute().Left(0).Bottom(lift).Width(w).MaxHeight(h-lift).Padding(size*2, pad, pad).
		Gap(size / 4).AlignItems(ui.Center).PassThrough().Clip()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: ui.Transparent, To: videoLyricsShade, Angle: 180}, 0)
	})
	box.Children(func() {
		if at >= 0 {
			line := ly.Lines[at]
			text, roman, meaning := x.line(at, line.Text)
			if text == "" {
				text = "♪"
			}
			words, romanWords := x.words(at, line, text, roman)
			s.videoSung(c, text, size, words, shift)
			if roman != "" {
				s.videoSung(c, roman, size*0.6, romanWords, shift)
			}
			if meaning != "" {
				videoLine(c, meaning, size*0.6, floatingFaint)
			}
		}
		if credit {
			cx, cy, blur := floatingShadowOf(12)
			ui.RichText(c).FontSize(min(size*0.6, 13)).TextColor(floatingFaint).TextShadow(cx, cy, blur, floatingShadow).
				TextAlign(ui.Center).MaxLines(1).MinWidth(0).Children(func() { s.creditParts(c, ly) })
		}
	})
}

// videoSung is a line sung now over the picture, size high: its words
// light up white as they're sung, where they have times, and the whole of
// it otherwise.
func (s *shell) videoSung(c *ui.Context, text string, size float32, words []lyrics.Word, shift time.Duration) {
	if len(words) == 0 {
		videoLine(c, text, size, floatingWhite)
		return
	}
	k := &s.lk
	x, y, blur := floatingShadowOf(size)
	e := ui.Text(c, text).FontSize(size).TextAlign(ui.Center).MinWidth(0)
	look := sungLook{shadow: ui.NewTextShadow(x, y, blur, floatingShadow), align: ui.Center}
	s.sungTextWith(c, e, text, ui.Font{Family: k.body, Size: size, Weight: 600}, floatingWhite, floatingFaint, words, 0, 0,
		sungOptions{shift: shift, look: look})
}

// videoLine is a line over the picture, size high in ink, centred, with
// the shadow of the floating lyrics' words.
func videoLine(c *ui.Context, text string, size float32, ink ui.Color) ui.Element {
	x, y, blur := floatingShadowOf(size)
	return ui.Text(c, text).FontSize(size).FontWeight(600).TextColor(ink).TextShadow(x, y, blur, floatingShadow).
		TextAlign(ui.Center).MaxLines(2).MinWidth(0)
}
