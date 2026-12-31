package main

import (
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// stageLine is a line of lyrics as the stage shows it.
type stageLine struct {
	// style is the style the stage is in.
	style lyricStyle
	// index is the line's place, and active the place of the line sung now:
	// -1 before the first is sung.
	index, active int
	line          lyrics.Line
	// text, roman and meaning are what the line shows: its words, those in
	// Latin letters under it, and its translation (lyricsExtra.line).
	text, roman, meaning string
	// words are the line's words with their times, while it is the one sung
	// now.
	words []lyrics.Word
	// synced tells whether the lyrics follow the song, flat whether no line
	// blurs, and reading follows whether the user scrolled them lately, to
	// read back.
	synced, flat bool
	reading      func() bool
	// ball is set when the ball is on and the lyrics have words with times:
	// every line keeps room for it, and the line sung has it.
	ball bool
	// next is the line after, which the ball goes on to.
	next ballNext
	// shift is how far the lyrics show moved (lyricsShift).
	shift time.Duration
	// side is the side the line lines up on, vocal its background vocals,
	// in a row of their own under it, and rest the break in the singing
	// under way after it, or before it, the first, whose dots show there
	// (lyricslook.go).
	side  mygostyle.Alignment
	vocal *lineVocal
	rest  *lyricsBreak
	// voice is the voice of a duet the line is sung in (lineVoice).
	voice int
}

// ballNext is the line after the one sung, as the ball goes on to it: set
// where that line has its words timed, with the text it shows, its first
// word, and the side it lines up on.
type ballNext struct {
	ok   bool
	text string
	word lyrics.Word
	side mygostyle.Alignment
}

// stageLine shows a line of lyrics in the style: the line sung now whole,
// lit word by word with a glow, where the style has one, and the others
// dimmer and blurrier the farther they lie from it. A line the user clicks
// plays the song from there. Lines made again as the song goes on to
// another line fade and blur from where the line before put them, and all
// fade to where they read, and back, as the user starts and stops reading
// back.
func (s *shell) stageLine(a stageLine) {
	c := ui.Current()
	active := a.synced && a.index == a.active
	reading := false
	if a.reading != nil {
		reading = ui.Untrack(a.reading)
	}
	look := a.fadeAt(a.active, false)
	// The lines made again for the song going on to another line, until the
	// window's next turn, come from the look the line before gave them: of
	// the same lyrics, once they showed.
	mv := &s.stage.moved
	if mv.lyrics != s.lyricsView.track {
		*mv = stageMoved{lyrics: s.lyricsView.track, was: a.active, now: a.active}
	}
	if a.active != mv.now {
		mv.was, mv.now, mv.fresh = mv.now, a.active, true
		c.Post(func() { mv.fresh = false })
	}
	var from *lineFade
	if mv.fresh && mv.was != a.active && !s.steadyLyrics() {
		was := a.fadeAt(mv.was, reading)
		from = &was
	}
	var readingNow func() bool
	if a.synced {
		readingNow = a.reading
	}
	col := s.stageLineView(stageLineView{
		style: a.style, scale: s.stage.lineScale(), text: a.text, roman: a.roman, meaning: a.meaning,
		words: a.words, active: active, look: look, reading: readingNow, from: from, ball: a.ball,
		rig: &s.stage.ball, line: a.index, motion: s.set.LyricsBallMotion, next: a.next, shift: a.shift,
		side: a.side, spacing: s.lyricsSpacing(), vocal: a.vocal, rest: a.rest, voice: a.voice,
	})
	if a.synced && !s.st.Loading {
		col.Style(mygostyle.Cursor(mygostyle.CursorPointer))
		col.OnClick(func() { s.seekLine(a.line, a.shift) })
		// The pointer goes through a line too far from the one sung to show,
		// but as the user reads back, when all show. A screen reader reads
		// each, and plays from it.
		col.IgnoreInput(func() bool { return look.opacity == 0 && !(a.reading != nil && a.reading()) })
	}
}

// fadeAt is how the line looks while the line sung is active: before the
// first line is sung, all lie ahead, and the first is the nearest. While the
// user reads back, nothing blurs, and all can be read (readFade).
func (a stageLine) fadeAt(active int, reading bool) lineFade {
	if !a.synced {
		return lineFade{opacity: 0.92, scale: 1}
	}
	look := a.style.depthAt(a.index-active, a.flat)
	if reading {
		look = look.readFade()
	}
	return look
}

// lineFade is how opaque a line of the stage is, how much it blurs, and how
// big it is.
type lineFade struct{ opacity, blur, scale float32 }

// readFade is how a line of the stage that shows as f shows while the user
// reads back: whole, and readable.
func (f lineFade) readFade() lineFade {
	return lineFade{opacity: max(f.opacity, 0.7), scale: f.scale}
}

// stageMove is how a line of the stage fades, blurs and grows to where its
// distance from the line sung puts it.
var stageMove = &ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: stageFade}}

// stageLineView is what a line of lyrics looks like in the stage's styles,
// wherever it shows: the stage's lyrics, and the preview in Settings.
type stageLineView struct {
	style lyricStyle
	// scale multiplies the line's sizes, its blur and its glow: 1 on the
	// stage, less in the preview.
	scale                float32
	text, roman, meaning string
	// words are the words of the line sung, with their times.
	words  []lyrics.Word
	active bool
	// look is where the line's distance from the line sung puts it, and,
	// while reading follows that the user reads back, it reads (readFade),
	// fading there and back; from, when set, is where the line it takes the
	// place of was, which it moves from, rather than jumps.
	look    lineFade
	reading func() bool
	from    *lineFade
	// state is the state of a player to follow in place of the real one.
	state *player.State
	// key, when set, keys the line.
	key any
	// ball is set when every line keeps room above it for the ball, and the
	// line sung has it hop over its words, for the rig to paint (rig), in the
	// motion between lines the user chose, from the line's place, line, to the
	// line after, next.
	ball   bool
	rig    *ballRig
	line   int
	motion settings.LyricBallMotion
	next   ballNext
	// feed is what the line gives the rig, set as the line is made.
	feed *ballFeed
	// shift is how far the lyrics show moved from the song's time
	// (lyricsShift): none in the preview.
	shift time.Duration
	// side is the side the line lines up on, and spacing how many times the
	// room around it it keeps (Settings' Alignment and Line spacing):
	// below 1, 1.
	side    mygostyle.Alignment
	spacing float32
	// vocal are the line's background vocals, in a row of their own under
	// it, and rest the break in the singing under way after it, or before
	// it, the first line, whose dots show there.
	vocal *lineVocal
	rest  *lyricsBreak
	// voice is the voice of a duet the line is sung in, whose ink a theme's
	// style may set (lyricStyle.sung).
	voice int
}

// stageLineRoom is how big the text of a line in the style st is, and the room
// the line keeps over it and under it: over it, with the ball on, enough for
// the ball, which a style of more room has already, or nearly.
func (s *shell) stageLineRoom(st lyricStyle, scale, spacing float32, ball bool) (size, over, under float32) {
	size = s.lk.headSize(st.size*float32(s.set.LyricsSize)) * scale
	spacing = max(spacing, 1)
	under = st.room * size * spacing
	over = under
	if ball {
		over = max(over, (0.14*spacing+0.42)*size)
	}
	return size, over, under
}

// stageLineView makes a line of lyrics in the style, and returns it. Its
// fade and its blur move from where from puts them, if set, as the lyrics
// glide, rather than jump; a line made for the first time starts where its
// distance puts it. With the ball on, every line keeps room above it for
// the ball, so that the lyrics don't change height as the line sung
// changes.
func (s *shell) stageLineView(v stageLineView) ui.Element {
	st := v.style
	size, top, pad := s.stageLineRoom(st, v.scale, v.spacing, v.ball)
	// col shrinks and fades the line, and what is in it blurs.
	col := ui.Column()
	if v.key != nil {
		col = col.Key(v.key)
	}
	if v.ball && v.active && v.rig != nil {
		// The line gives the ball's rig where its words lie, and the box of its
		// column tells where the next line begins.
		v.feed = &ballFeed{
			rig: v.rig, look: ballLook{ink: st.sung(v.voice), radius: min(max(0.11*size, 4), 12)},
			line: v.line, motion: v.motion, top: top, col: col,
			hasNext: v.next.ok, nextText: v.next.text, nextWord: v.next.word, nextSide: v.next.side,
		}
	}
	blur := v.look.blur * v.scale
	// The line shrinks to the side its words are on, and stays there.
	x, way := sideOf(v.side)
	shrunk := func(scale float32) []mygostyle.Attr {
		return []mygostyle.Attr{mygostyle.Scale(scale), mygostyle.X(way * 28 * v.scale * (1 - scale))}
	}
	look := append(shrunk(v.look.scale), mygostyle.Origin(x, 0.5))
	soft := []mygostyle.Attr{mygostyle.Padding(top, 28*v.scale, pad), mygostyle.Gap(0.1 * size)}
	if v.reading == nil {
		look = append(look, mygostyle.Opacity(v.look.opacity))
		if blur > 0.05 {
			soft = append(soft, mygostyle.Blur(blur))
		}
	} else {
		// The line fades as the user starts or stops reading back.
		fade := func() lineFade {
			if v.reading() {
				return v.look.readFade()
			}
			return v.look
		}
		look = append(look, ui.Animate(stageMove), mygostyle.Opacity(func() float32 { return fade().opacity }))
		soft = append(soft, ui.Animate(stageMove), mygostyle.Blur(func() float32 { return fade().blur * v.scale }))
	}
	// The line that becomes the one sung takes fainter inks for its words to
	// come: its words and each row under them fade in on their own, from how
	// strong they were. Faded as one, the words would dip as the song goes on.
	lit := v.active && len(v.words) > 0 && v.from != nil
	rise := func(e ui.Element, was, ink mygostyle.Color) {
		if lit {
			e.Style(ui.Animate(stageMove), mygostyle.Enter(mygostyle.Opacity(min(v.from.opacity*float32(was.A)/float32(ink.A), 1))))
		}
	}
	if f := v.from; f != nil && *f != v.look {
		enter := shrunk(f.scale)
		if !lit {
			enter = append(enter, mygostyle.Opacity(f.opacity))
		}
		look = append(look, ui.Animate(stageMove), mygostyle.Enter(enter...))
		soft = append(soft, ui.Animate(stageMove), mygostyle.Enter(mygostyle.Blur(f.blur*v.scale)))
	}
	col.Style(look...)
	if blur > 0.05 && !v.active {
		// A line that waits is kept as it shows, blurred, until its look
		// changes: kept with its own blur, as Cache on the same element would,
		// the GPU blurs it again for every frame the line sung asks for.
		col.Cache()
	}
	col.Children(func() {
		ui.Column().Style(soft...).Children(func() {
			// The dots of a break go over the first line, before it, and under
			// the line sung else, which the ball's flight to the next takes in.
			above := v.rest != nil && v.rest.before == v.line
			if above {
				s.breakDots(*v.rest, v.shift, 0.3*size, st.sung(noVoice), v.side, 0).Style(mygostyle.Padding(0, 0, 0.2*size, 0))
			}
			rise(s.stageLineText(v, size), st.sung(v.voice), st.laterInk(v.voice))
			dim := stageDim
			if st.strong {
				dim = stageInk // under a line that rests, fainter itself
			}
			if v.vocal != nil {
				ink := dim
				if v.active && len(v.vocal.words) > 0 {
					ink = st.vocalsLater()
				}
				rise(s.vocalRow(v.vocal, size, v.active, st.sung(v.voice), ink, st.family, v.shift, v.side, st.motion), dim, ink)
			}
			if v.roman != "" {
				roman := textAlign(ui.Text(v.roman).Style(mygostyle.Font(st.family), mygostyle.FontSize(0.55*size), mygostyle.FontWeight(400), mygostyle.TextColor(dim)), v.roman, v.side)
				rise(roman, dim, dim)
			}
			if v.meaning != "" {
				meaning := textAlign(ui.Text(v.meaning).Style(mygostyle.Font(st.family), mygostyle.FontSize(0.5*size), mygostyle.FontWeight(400), mygostyle.TextColor(dim)), v.meaning, v.side)
				rise(meaning, dim, dim)
			}
			if v.rest != nil && !above {
				s.breakDots(*v.rest, v.shift, 0.3*size, st.sung(noVoice), v.side, 0).Style(mygostyle.Padding(0.2*size, 0, 0, 0))
			}
		})
	})
	return col
}

// stageLineText is the words of a line, size big. The line sung now lights
// word by word when its words have times (sungTextWith), has the ball hop over
// them when the ball is on, and, where the style has a glow, casts it behind
// what is lit: the glow follows the words as they light.
func (s *shell) stageLineText(v stageLineView, size float32) ui.Element {
	st := v.style
	s.seeLetters(v.text)
	font := ui.Font{Family: st.family, Size: size, Weight: st.weight}
	plain := func(ink mygostyle.Color) ui.Element {
		return textAlign(ui.Text(v.text).Style(mygostyle.Font(st.family), mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.leading), mygostyle.TextColor(ink)), v.text, v.side)
	}
	if !v.active {
		return plain(st.restInk(v.voice))
	}
	ink := st.sung(v.voice)
	glow := st.glow * v.scale
	if len(v.words) == 0 {
		e := plain(ink)
		if glow > 0 {
			e.Style(ui.TextShadow(0, 0, glow, ink.Alpha(sungGlowing)))
		}
		return e
	}
	// The line's layout of the words has no letter spacing, nor does its text.
	e := textAlign(ui.Text(v.text).Style(mygostyle.FontSize(size), mygostyle.LineHeight(st.leading), mygostyle.TextColor(ink)), v.text, v.side)
	return s.sungTextWith(e, v.text, font, ink, st.laterInk(v.voice), v.words, 0, 0, sungOptions{ball: v.feed, state: v.state, shift: v.shift,
		look: sungLook{align: ownSide(v.text, v.side), leading: st.leading}, glow: glow, motion: st.motion})
}
