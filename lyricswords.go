package main

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The line sung now of lyrics synced word by word lights up word by word:
// each word fills with the accent from its start to its end, from the side
// its line reads from. Words sung stay lit, and words to come keep the
// colour of the lines to come. Under Reduce Motion, a word lights whole as
// it starts.
//
// The line is a text as the others are, which MyGo lays out, sizes and
// reads to screen readers, but in a clear colour: its Draw paints its
// glyphs from a layout of its own of the same text, in the same font and
// width, cut where the song is, the part sung in the accent. The song's
// time moves on from where the player last told it was, at the speed the
// track plays at, so the words fill between the player's reports, every
// 250 ms, in frames that only paint again: nothing is made again for them.

// sungOptions say what more a line lit word by word does (sungTextWith).
// Its zero value lights it at the song's time, from the side it reads
// from.
type sungOptions struct {
	// ball has a ball hop over the words as they are sung: the line tells the
	// ball's rig where they lie (lyricsballrig.go), and an overlay paints it.
	ball *ballFeed
	// state is the state of a player the line follows, in place of the real
	// one: the preview in Settings plays a made-up song.
	state *player.State
	// shift is how far the lyrics show moved from the song's time, earlier
	// above 0 (lyricsShift).
	shift time.Duration
	// look is how the line's glyphs are set beside their font: the
	// floating lyrics' cast a shadow, to stand out over any window, and
	// line up in the middle (floatinglyrics.go).
	look sungLook
}

// sungTextWith makes e, the text element of a line of lyrics in font,
// padX and padY in from its edges, light its words up as they are sung:
// the part sung in lit, the rest in dim. A line in Latin letters under its
// line lights so too (lyricsromanize.go), and so do its background vocals
// (lyricsvocals.go). The text of the lyrics panel's lines is
// lyricsTextWith's (lyricslook.go).
func (s *shell) sungTextWith(e ui.Element, text string, font ui.Font, lit, dim style.Color, words []lyrics.Word, padX, padY float32, o sungOptions) ui.Element {
	c := ui.Current()
	l := &sungLine{}
	dir, still := c.Direction(), s.still()
	if o.state == nil {
		// The line paints again as the player tells where the song is, or
		// that it stopped or went on; in between, it asks for the frames it
		// needs itself.
		ui.Effect(func() {
			s.pos.Get()
			s.play.Get()
			e.Repaint()
		})
	}
	return e.Style(style.Font(font.Family), style.FontWeight(style.Weight(font.Weight)), style.TextColor(lit.Alpha(0))).Draw(func(p *ui.Painter, r ui.Rect) {
		var clock songClock
		if o.state != nil {
			clock = l.follow(*o.state, p.Now())
		} else {
			clock = s.songNow(p.Now())
		}
		// The words light at the lyrics' time: the song's, moved by their
		// timing, with no lead.
		clock.pos += o.shift
		g := l.layout(sungKey{text, font, r.W - 2*padX, dir}, o.look, words)
		at := clock.at(p.Now())
		fill, next := l.light(words, at, still)
		g.paint(p, r.X+padX, r.Y+padY, fill, lit, dim, &l.buf)
		wake := next
		if o.ball != nil {
			// The ball asks for frames while it moves, and wakes the line for
			// its next hop.
			// Where the line lies is read from the frame before, in the window's
			// DIPs: what it paints is in its layer's own while it fades.
			if box := e.Bounds(); box.W > 0 {
				if b := l.publishBall(p, g, box.X+padX, box.Y+padY, font, dir, words, clock, o.ball, still); b >= 0 && (wake < 0 || b < wake) {
					wake = b
				}
			}
		}
		switch {
		case !clock.moving || wake < 0:
		case wake == 0:
			// A fill sweeps as slowly as a level meter moves.
			p.AnimationFrameRate(60)
		default:
			p.RepaintAfter(clock.wall(wake))
		}
	})
}

// sungLine is what the line sung now keeps from frame to frame: the song's
// time it last saw, its layout, and buffers of what it paints.
type sungLine struct {
	clock  songClock
	shaped *sungLayout
	fill   []float32
	buf    stretches
	// spots is where the words lie, for the ball (lyricsballrig.go), and
	// nextShaped and nextSpots the layout of the next line, and where its first
	// word lies.
	spots      []ballPoint
	nextShaped *sungLayout
	nextSpots  []ballPoint
}

// songClock is the time of the song, as the view last saw the player tell
// it, and when: it moves on from there, at speed, while the track plays.
// lag is how far ahead of pos the clock showed the song as a Spotify
// device's report put pos a little back: the clock goes on at half speed
// until the song catches up with it, rather than jump back (catchUp).
type songClock struct {
	pos    time.Duration
	seen   time.Time
	speed  float64
	moving bool
	lag    time.Duration
}

// glide is how far past the time the player last told the song's time
// moves on: the player tells it every 250 ms, and a Spotify device's every
// second. Past that, the track stalled.
const glide = 1500 * time.Millisecond

// catchUp is how far back a Spotify device's report may put the song from
// where the clock showed it, which the clock catches up with rather than
// jump back to (#1034). The engine moves the time on by a second a second
// between the device's reports, which come late by the network's time:
// each put the time back by part of a second, and the words lit again.
// Further back, as a seek, the clock jumps.
const catchUp = time.Second

// follow takes in what the player does, as the frame painted at now sees
// it, and returns the song's clock.
func (l *sungLine) follow(st player.State, now time.Time) songClock {
	l.clock.follow(st, now)
	return l.clock
}

// follow takes in what the player does, as the frame painted at now sees
// it.
func (c *songClock) follow(st player.State, now time.Time) {
	moving := st.Playing && !st.Buffering && !st.Loading && !st.Waiting
	if c.seen.IsZero() || st.Position != c.pos || moving != c.moving {
		lag := time.Duration(0)
		if back := c.at(now) - st.Position; moving && c.moving && fromDevice(st) && back > 0 && back < catchUp {
			lag = back
		}
		c.pos, c.seen, c.moving, c.lag = st.Position, now, moving, lag
	}
	c.speed = st.Speed
	if c.speed <= 0 {
		c.speed = 1
	}
}

// fromDevice tells whether the song's time comes from a Spotify device,
// which MixMusic controls, rather than from MixMusic's own player.
func fromDevice(st player.State) bool {
	return st.Source != nil && st.Source.Mode == player.ModeConnect
}

// songNow returns the song's clock at now, as every line of lyrics shown
// reads it: one clock, so that a line starts as the one before ended.
func (s *shell) songNow(now time.Time) songClock {
	s.song.follow(s.st, now)
	return s.song
}

// at returns the song's time at now: at half speed while it catches up its
// lag, then at speed.
func (c songClock) at(now time.Time) time.Duration {
	if !c.moving {
		return c.pos
	}
	d := time.Duration(float64(min(max(now.Sub(c.seen), 0), glide)) * c.speed)
	return c.pos + d + max(c.lag-d/2, 0)
}

// wall returns how long the song takes to play d of it.
func (c songClock) wall(d time.Duration) time.Duration {
	return time.Duration(float64(d) / c.speed)
}

// light returns how much of each word is lit at the song's time at: 1
// for the words sung, 0 for those to come, and the part sung of those
// being sung, which Reduce Motion (still) lights whole. It returns too in
// how long of the song the light changes next: 0 while words fill, -1
// when it doesn't.
func (l *sungLine) light(words []lyrics.Word, at time.Duration, still bool) ([]float32, time.Duration) {
	l.fill = slices.Grow(l.fill[:0], len(words))[:len(words)]
	next, filling := time.Duration(-1), false
	for i, w := range words {
		start, end := ms(w.StartMs), ms(w.EndMs)
		switch {
		case at < start:
			l.fill[i] = 0
			if next < 0 || start-at < next {
				next = start - at
			}
		case at >= end || still:
			l.fill[i] = 1
		default:
			l.fill[i] = float32(at-start) / float32(end-start)
			filling = true
		}
	}
	if filling {
		next = 0
	}
	return l.fill, next
}

// layout returns the layout of the line, set as look says, made again when
// what it's made of changed.
func (l *sungLine) layout(key sungKey, look sungLook, words []lyrics.Word) *sungLayout {
	if !l.shaped.lays(key, look, words) {
		l.shaped = shapeSungWith(key, look, words)
	}
	return l.shaped
}

// lays tells whether g is the layout of key, set as look says, with words:
// their texts too, as another source may split the same line into other
// words (#1324).
func (g *sungLayout) lays(key sungKey, look sungLook, words []lyrics.Word) bool {
	if g == nil || g.key != key || g.look != look || len(g.words) != len(words) {
		return false
	}
	for i, w := range words {
		if g.words[i] != w.Text {
			return false
		}
	}
	return true
}

// sungLook is how a line sung word by word is set beside its font: the
// shadow its glyphs cast, lit or not, how its rows line up in its width,
// and the height of its rows, a multiple of its size, as its text's line
// height: 0 for the font's own. The zero sungLook casts none, and starts
// the rows at the side they read from.
type sungLook struct {
	shadow  sungShadow
	align   style.Alignment
	leading float32
}

// sungShadow is the shadow the glyphs of a line sung cast: its offset, its
// blur and its colour, as ui.TextShadow takes them. The zero sungShadow
// casts none.
type sungShadow struct {
	x, y, blur float32
	color      style.Color
}

// sungKey is what the layout of a line sung word by word is made of: its
// text, its font, the width it wraps at and the direction of the view.
type sungKey struct {
	text  string
	font  ui.Font
	width float32
	dir   ui.Direction
}

// sungLayout is the layout of a line sung word by word, as its text lays
// it out, and where its words are on its rows. spans are what it was laid
// out of, which paint its shadow, where it casts one.
type sungLayout struct {
	key   sungKey
	look  sungLook
	tl    *ui.TextLayout
	spans []ui.Span
	rows  []sungRow
	// words is the text of each word it lays out.
	words []string
	// width is that of each word, on all its rows, and rise how high the
	// tallest letter of each stands over its row's baseline, against the size
	// of the font.
	width []float32
	rise  []float32
}

// sungRow is a row of the layout: its box, the y of its baseline, whether it
// reads right to left, and the parts of words on it, in the order it reads.
type sungRow struct {
	box      ui.Rect
	baseline float32
	rtl      bool
	cells    []sungCell
}

// sungCell is the part of a word on a row: the word, the left and right
// of its glyphs, and how wide the word is on the rows before.
type sungCell struct {
	word           int
	x0, x1, before float32
}

// shapeSung lays out the line of key, with its words.
func shapeSung(key sungKey, words []lyrics.Word) *sungLayout {
	return shapeSungWith(key, sungLook{}, words)
}

// shapeSungWith is shapeSung of a line set as look says.
func shapeSungWith(key sungKey, look sungLook, words []lyrics.Word) *sungLayout {
	g := &sungLayout{key: key, look: look, words: make([]string, len(words)), width: make([]float32, len(words)), rise: make([]float32, len(words))}
	for i, w := range words {
		g.words[i] = w.Text
		g.rise[i] = glyphRise(w.Text)
	}
	spans := []ui.Span{{Text: key.text}}
	if sh := look.shadow; sh != (sungShadow{}) {
		spans[0].Style = ui.TextShadow(sh.x, sh.y, sh.blur, sh.color)
		g.spans = spans
	}
	g.tl = ui.ShapeRichTextWith(spans, sungFont(key.font, look.leading), ui.TextShape{Width: key.width, RTL: key.dir == ui.RightToLeft, Align: look.align})
	for _, line := range g.tl.Lines {
		g.rows = append(g.rows, sungRow{box: ui.Rect{X: line.X, Y: line.Y, W: line.Width, H: line.Height}, baseline: line.Baseline, rtl: line.RTL})
	}
	// The layout counts in runes.
	from, runes := 0, 0
	for i, w := range words {
		at := strings.Index(key.text[from:], w.Text)
		if at < 0 {
			break
		}
		start := runes + utf8.RuneCountInString(key.text[from:from+at])
		end := start + utf8.RuneCountInString(w.Text)
		from, runes = from+at+len(w.Text), end
		for _, r := range g.tl.Selection(start, end) {
			if row := g.rowAt(r.Y + r.H/2); row >= 0 {
				g.rows[row].cells = append(g.rows[row].cells, sungCell{word: i, x0: r.X, x1: r.X + r.W, before: g.width[i]})
				g.width[i] += r.W
			}
		}
	}
	for i := range g.rows {
		row := &g.rows[i]
		slices.SortStableFunc(row.cells, func(a, b sungCell) int {
			if row.rtl {
				return cmp.Compare(b.x1, a.x1)
			}
			return cmp.Compare(a.x0, b.x0)
		})
	}
	return g
}

// rowAt returns the row at y, -1 when none is.
func (g *sungLayout) rowAt(y float32) int {
	for i, row := range g.rows {
		if y >= row.box.Y && y < row.box.Y+row.box.H {
			return i
		}
	}
	return -1
}

// sungFont is the look of the text of a line sung in font, its rows leading
// times its size high, or as high as the font has them for 0.
func sungFont(font ui.Font, leading float32) style.Attr {
	attrs := []style.Attr{style.FontSize(font.Size), style.FontWeight(style.Weight(font.Weight))}
	if font.Family != "" {
		attrs = append(attrs, style.Font(font.Family))
	}
	if font.Italic {
		attrs = append(attrs, style.Italic(true))
	}
	if font.Features != "" {
		attrs = append(attrs, style.FontFeatures(font.Features))
	}
	if leading > 0 {
		attrs = append(attrs, style.LineHeight(leading))
	}
	return style.Of(attrs...)
}

// paint draws the line from (x, y), each word as much lit as fill says:
// the part lit in lit, the rest in dim. buf holds the stretches of its
// rows.
func (g *sungLayout) paint(p *ui.Painter, x, y float32, fill []float32, lit, dim style.Color, buf *stretches) {
	// Glyphs reach past their boxes, as an italic's or an accent's.
	reach := g.key.font.Size
	buf.on = false
	for i := range g.rows {
		top, bottom := g.rows[i].box.Y, g.rows[i].box.Y+g.rows[i].box.H
		if i == 0 {
			top -= reach
		}
		if i == len(g.rows)-1 {
			bottom += reach
		}
		g.stretchesOf(i, fill, reach, buf)
		for _, st := range buf.out {
			ink := dim
			if st.lit {
				ink = lit
			}
			p.Clip(ui.Rect{X: x + st.x0, Y: y + top, W: st.x1 - st.x0, H: bottom - top}, 0, func() {
				if g.spans != nil {
					p.TextSpans(g.tl, g.spans, x, y, ink)
				} else {
					p.Text(g.tl, x, y, ink)
				}
			})
		}
	}
}

// stretches are those of a row painted lit or not, and whether the last
// is lit.
type stretches struct {
	out []stretch
	on  bool
}

// stretch is a stretch of a row painted lit or not, from x0 to x1.
type stretch struct {
	x0, x1 float32
	lit    bool
}

// add adds the stretch from x0 to x1, which goes on the last when they
// touch and light alike.
func (s *stretches) add(x0, x1 float32, lit bool) {
	if x1 <= x0 {
		return
	}
	s.on = lit
	if n := len(s.out); n > 0 && s.out[n-1].lit == lit && (s.out[n-1].x1 == x0 || s.out[n-1].x0 == x1) {
		last := &s.out[n-1]
		last.x0, last.x1 = min(last.x0, x0), max(last.x1, x1)
		return
	}
	s.out = append(s.out, stretch{x0, x1, lit})
}

// stretchesOf makes s the stretches of row i, as lit as fill says, reaching
// out past its glyphs by reach: each word's goes from its start to the
// next word's, so what lies between words lights with the word before,
// and a row's start with its first word. A row without words is as lit as
// what came before it, as s.on tells.
func (g *sungLayout) stretchesOf(i int, fill []float32, reach float32, s *stretches) {
	s.out = s.out[:0]
	row := g.rows[i]
	left, right := row.box.X-reach, row.box.X+row.box.W+reach
	if len(row.cells) == 0 {
		s.add(left, right, s.on)
		return
	}
	for k, c := range row.cells {
		f := fill[c.word]
		part := min(max(f*g.width[c.word]-c.before, 0), c.x1-c.x0)
		if row.rtl {
			from, to := c.x1, left
			if k == 0 {
				from = right
			}
			if k+1 < len(row.cells) {
				to = row.cells[k+1].x1
			}
			cut := c.x1 - part
			switch {
			case f >= 1:
				s.add(to, from, true)
			case part <= 0:
				s.add(to, from, false)
			default:
				s.add(cut, from, true)
				s.add(to, cut, false)
			}
			continue
		}
		from, to := c.x0, right
		if k == 0 {
			from = left
		}
		if k+1 < len(row.cells) {
			to = row.cells[k+1].x0
		}
		cut := c.x0 + part
		switch {
		case f >= 1:
			s.add(from, to, true)
		case part <= 0:
			s.add(from, to, false)
		default:
			s.add(from, cut, true)
			s.add(cut, to, false)
		}
	}
}
