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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/lyrics"
)

// videoLyricsShade is the shade under the lines, at the picture's foot.
var videoLyricsShade = style.RGBA(0, 0, 0, 0.6)

// videoLyricsSize is the size of the line sung over a picture w wide: from
// 14 points on a small one to 36 on a wide one.
func videoLyricsSize(w float32) float32 { return min(max(w/24, 14), 36) }

// videoLyrics lays the line sung of t, the track that plays, over the foot
// of the picture of its music video, a frame of w × h: nothing for an
// episode, before its lyrics came, or for lyrics that aren't synced. The
// pointer goes through to the box under them, which opens the track's
// menu.
func (s *shell) videoLyrics(t media.Track, w, h float32) {
	if t.IsEpisode() {
		return
	}
	l := fetch(s, lyricsKey(t), func(ctx context.Context) (lyrics.Lyrics, error) { return s.svc.Catalog.Lyrics(ctx, t) })
	if !l.done || l.err != nil || l.value.Instrumental || !l.value.Synced || len(l.value.Lines) == 0 {
		return
	}
	ly := l.value
	at := s.sungAt(t, ly)
	credit := s.st.Position < floatingCredit
	if at < 0 && !credit {
		return
	}
	// As the full-screen lyrics do, quietly: no switches of their own.
	x := s.lyricsChoicesWith(t, ly, "video", lyricsChoiceOptions{quiet: true})
	shift := s.lyricsShift(t, ly)
	size := videoLyricsSize(w)
	pad := size * 0.75
	// Over a picture that fills the full-screen player, they rise above its
	// names and controls (fullplayer.go).
	lift := min(max(s.full.lift, s.video.lift), h/2)
	// TODO(mygo 1.0): .Bottom(lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Bottom(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .MaxHeight(h - lift) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(size / 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	box := ui.Column().Key("video-lyrics").Style(style.Position(style.Absolute), style.Left(0), style.Bottom(lift), style.Width(w), style.MaxHeight(h-lift), style.Gap(size/4), style.Align(style.Center), style.Overflow(style.Clip)).Padding(size*2, pad, pad).
		PassThrough(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: style.Transparent, To: videoLyricsShade, Angle: 180}, 0)
	})
	box.Children(func() {
		if at >= 0 {
			line := ly.Lines[at]
			text, roman, meaning := x.line(at, line.Text)
			if text == "" {
				text = "♪"
			}
			words, romanWords := x.words(at, line, text, roman)
			s.videoSung(text, size, words, shift)
			if roman != "" {
				s.videoSung(roman, size*0.6, romanWords, shift)
			}
			if meaning != "" {
				videoLine(meaning, size*0.6, floatingFaint)
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if credit {
			cx, cy, blur := floatingShadowOf(12)
			// TODO(mygo 1.0): .FontSize(min(size*0.6, 13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextShadow(cx) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.RichText(func() {
				s.creditParts(ly)
			}).Style(style.FontSize(min(size*0.6, 13)), style.TextColor(floatingFaint), ui.TextShadow(cx, cy, blur, floatingShadow), style.TextAlign(style.Center), style.MaxLines(1), style.MinWidth(0))
		}
	})
}

// videoSung is a line sung now over the picture, size high: its words
// light up white as they're sung, where they have times, and the whole of
// it otherwise.
func (s *shell) videoSung(text string, size float32, words []lyrics.Word, shift time.Duration) {
	if len(words) == 0 {
		videoLine(text, size, floatingWhite)
		return
	}
	k := &s.lk
	x, y, blur := floatingShadowOf(size)
	e := ui.Text(text).Style(style.FontSize(size), style.TextAlign(style.Center), style.MinWidth(0))
	// TODO(mygo 1.0): ui.NewTextShadow(x, y, blur, color) is the attribute ui.TextShadow(x, y, blur, color) in 1.0, given to Style
	look := sungLook{shadow: ui.NewTextShadow(x, y, blur, floatingShadow), align: style.Center}
	s.sungTextWith(e, text, ui.Font{Family: k.body, Size: size, Weight: 600}, floatingWhite, floatingFaint, words, 0, 0,
		sungOptions{shift: shift, look: look})
}

// videoLine is a line over the picture, size high in ink, centred, with
// the shadow of the floating lyrics' words.
func videoLine(text string, size float32, ink style.Color) ui.Element {
	x, y, blur := floatingShadowOf(size)
	// TODO(mygo 1.0): .TextShadow(x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, ui.TextShadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Text(text).Style(style.FontSize(size), style.FontWeight(600), style.TextColor(ink), ui.TextShadow(x, y, blur, floatingShadow), style.TextAlign(style.Center), style.MaxLines(2), style.MinWidth(0))
}
