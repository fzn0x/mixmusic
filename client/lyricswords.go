package main

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/wordlight"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The line sung now of lyrics synced word by word lights up word by word:
// each word fills with the accent from its start to its end, from the side
// its line reads from, behind a soft edge. Words sung stay lit, and words to
// come keep the colour of the lines to come. On a GPU, each letter rises a
// little as the light reaches it, and a held note grows and glows
// (lyricsletters.go), but not under Reduce Motion. While the computer saves
// its battery, a word lights whole as it starts.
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
	// glow is the blur of the glow behind the words sung, in DIPs, as the
	// Glow style of the full-screen lyrics has it; 0 for none.
	glow float32
	// motion is how each word moves as it is sung, as the style has it.
	motion wordMotion
}

// sungTextWith makes e, the text element of a line of lyrics in font,
// padX and padY in from its edges, light its words up as they are sung:
// the part sung in lit, the rest in dim. A line in Latin letters under its
// line lights so too (lyricsromanize.go), and so do its background vocals
// (lyricsvocals.go). The text of the lyrics panel's lines is
// lyricsTextWith's (lyricslook.go).
func (s *shell) sungTextWith(e ui.Element, text string, font ui.Font, lit, dim style.Color, words []lyrics.Word, padX, padY float32, o sungOptions) ui.Element {
	l := &sungLine{}
	dir := lineWay()
	if o.state == nil {
		// The line paints again as the player tells where the song is, or
		// that it stopped or went on; in between, it asks for the frames it
		// needs itself.
		ui.Effect(func() {
			s.pos.Get()
			s.play.Get()
			s.still()
			e.Repaint()
		})
	}
	return e.Style(style.Font(font.Family), style.FontWeight(style.Weight(font.Weight)), style.TextColor(lit.Alpha(0))).Draw(func(p *ui.Painter, r ui.Rect) {
		still := s.still()
		whole := s.saving()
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
		ink := sungInk{lit: p.Theme().Resolve(lit), dim: p.Theme().Resolve(dim), glow: o.glow, motion: o.motion}
		fill, wake := l.light(words, at, whole)
		// The steps of the light's edge meet on whole pixels, but not in a line
		// that grows as it becomes the one sung: it has fewer.
		gpu := lettersOnGPU(p)
		fine := gpu && math.Abs(float64(e.Bounds().W-e.LayoutBounds().W)) < 0.5
		if gpu && !still {
			moves := g.paintLetters(p, r.X+padX, r.Y+padY, words, fill, at, ink, &l.buf, fine)
			if wake < 0 || moves >= 0 && moves < wake {
				wake = moves
			}
		} else {
			g.paint(p, r.X+padX, r.Y+padY, fill, ink, &l.buf, fine)
		}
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

// light returns how far the light swept through each word at the song's
// time at (wordlight.Word.Front): wordlight.Done for the words sung, 0 for
// those to come, and the front of the light's soft edge in those being
// sung, which light whole while whole is set. It returns too in how long of
// the song the light changes next: 0 while words fill, -1 when it doesn't.
func (l *sungLine) light(words []lyrics.Word, at time.Duration, whole bool) ([]float32, time.Duration) {
	l.fill = slices.Grow(l.fill[:0], len(words))[:len(words)]
	next, filling := time.Duration(-1), false
	for i, w := range words {
		sung := wordlight.Word{Start: ms(w.StartMs), End: ms(w.EndMs)}
		switch front := sung.Front(at); {
		case at < sung.Start:
			l.fill[i] = 0
			if in := sung.Start - at; next < 0 || in < next {
				next = in
			}
		case whole:
			l.fill[i] = wordlight.Done
		default:
			l.fill[i] = float32(front)
			filling = filling || front < wordlight.Done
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
// shadow its glyphs cast, lit or not (a ui.TextShadow, made once for the
// line: one made again is another, and the line would be laid out again),
// how its rows line up in its width, and the height of its rows, a
// multiple of its size, as its text's line height: 0 for the font's own.
// The zero sungLook casts none, and starts the rows at the side they read
// from.
type sungLook struct {
	shadow  style.Attr
	align   style.Alignment
	leading float32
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
	// starts is the rune of the text each word starts at, as far as they were
	// found in it.
	starts []int
	// pieces are the glyphs of each row, cut in words and in letters, counts
	// how many letters each word has, and glows what paints the glow behind
	// them: made as they are first painted (lyricsletters.go).
	pieces [][]sungPiece
	counts []int
	glows  sungGlow
	// shares is set, with the pieces, where two words share letters drawn as
	// one, as the parts of an Indic syllable or of a ligature.
	shares bool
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
	if look.shadow != (style.Attr{}) {
		spans[0].Style = look.shadow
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
		g.starts = append(g.starts, start)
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

// sungInk is what a line sung word by word is painted in: what is lit in
// lit, with a glow of a blur of glow DIPs behind it, 0 for none, and the
// rest in dim. Its colours have numbers of their own (Theme.Resolve).
type sungInk struct {
	lit, dim style.Color
	glow     float32
	// motion is how each word moves as it is sung.
	motion wordMotion
}

// at is the ink light of the way from dim to lit.
func (k sungInk) at(light float32) style.Color {
	switch {
	case light <= 0:
		return k.dim
	case light >= 1:
		return k.lit
	}
	return k.dim.Mix(k.lit, light)
}

// paint draws the line from (x, y) with its letters where they lie, as
// without a GPU and under Reduce Motion, each word as much lit as fill says.
// buf holds the stretches of its rows, and fine has more steps in the soft
// edge of the light.
func (g *sungLayout) paint(p *ui.Painter, x, y float32, fill []float32, ink sungInk, buf *stretches, fine bool) {
	// Glyphs reach past their boxes, as an italic's or an accent's, and a glow
	// past its glyphs.
	reach := g.key.font.Size
	if ink.glow > 0 {
		// The glow of the words sung, each alone: those to come have none.
		g.cut()
		glow, far := g.glow(ink.glow, ink.lit), reach+1.5*ink.glow
		for i, row := range g.rows {
			for k := range g.pieces[i] {
				pc := &g.pieces[i][k]
				if pc.word < 0 || pc.cell < 0 || fill[pc.word] <= 0 {
					continue
				}
				if fill[pc.word] >= wordlight.Done {
					p.TextSpans(pc.all, glow.at(sungGlowing), x, y, style.Transparent)
					continue
				}
				buf.start(fine)
				g.edgeOf(i, pc, fill[pc.word], far, buf)
				for _, st := range buf.out {
					if spans := glow.at(sungGlowing * st.light); spans != nil {
						st.clip(p, x, y+row.box.Y-far, y+row.box.Y+row.box.H+far, func() { p.TextSpans(pc.all, spans, x, y, style.Transparent) })
					}
				}
			}
		}
	}
	buf.start(fine)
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
			st.clip(p, x, y+top, y+bottom, func() {
				if g.spans != nil {
					p.TextSpans(g.tl, g.spans, x, y, ink.at(st.light))
				} else {
					p.Text(g.tl, x, y, ink.at(st.light))
				}
			})
		}
	}
}

// stretches are those of a row painted as lit as they are, whether the last is
// lit, and whether the light's edge has fine steps.
type stretches struct {
	out      []stretch
	on, fine bool
}

// start readies s for the first row.
func (s *stretches) start(fine bool) { s.out, s.on, s.fine = s.out[:0], false, fine }

// stretch is a stretch of a row, from x0 to x1, painted as lit as light
// says: 1 for lit, 0 for not, and between them the steps of a soft edge.
type stretch struct {
	x0, x1, light float32
}

// clip has fn paint in the stretch alone, of a row that starts at x, from top
// to bottom. It is cut on whole pixels, where the next one starts.
func (s stretch) clip(p *ui.Painter, x, top, bottom float32, fn func()) {
	px := p.Scale()
	whole := func(x float32) float32 { return float32(math.Round(float64(x*px))) / px }
	x0 := whole(x + s.x0)
	p.Clip(ui.Rect{X: x0, Y: top, W: whole(x+s.x1) - x0, H: bottom - top}, 0, fn)
}

// add adds the stretch from x0 to x1, which goes on the last when they
// touch and light alike.
func (s *stretches) add(x0, x1, light float32) {
	if x1 <= x0 {
		return
	}
	s.on = light >= 1
	if n := len(s.out); n > 0 && s.out[n-1].light == light && (s.out[n-1].x1 == x0 || s.out[n-1].x0 == x1) {
		last := &s.out[n-1]
		last.x0, last.x1 = min(last.x0, x0), max(last.x1, x1)
		return
	}
	s.out = append(s.out, stretch{x0, x1, light})
}

// The soft edge of the light is painted in edgeSteps steps, or, where they are
// fine, in as many as are half a DIP wide, up to fineSteps.
const (
	edgeSteps = 4
	fineSteps = 16
)

// sweep adds a word's stretch from x0, where it starts to read, to x1,
// which the light swept up to lit, whole, and to front, softly: x1 is left of
// x0 where the row reads right to left.
func (s *stretches) sweep(x0, x1, lit, front float32) {
	put := func(a, b, light float32) { s.add(min(a, b), max(a, b), light) }
	within := func(x float32) float32 { return min(max(x, min(x0, x1)), max(x0, x1)) }
	put(x0, within(lit), 1)
	steps := edgeSteps
	if s.fine {
		steps = min(max(int(2*max(front-lit, lit-front)), edgeSteps), fineSteps)
	}
	step := (front - lit) / float32(steps)
	for i := range steps {
		put(within(lit+step*float32(i)), within(lit+step*float32(i+1)), 1-(float32(i)+0.5)/float32(steps))
	}
	put(within(front), x1, 0)
}

// stretchesOf makes s the stretches of row i, as lit as fill says (light),
// reaching out past its glyphs by reach: each word's goes from its start to
// the next word's, so what lies between words lights with the word before,
// and a row's start with its first word. A row without words is as lit as
// what came before it, as s.on tells.
func (g *sungLayout) stretchesOf(i int, fill []float32, reach float32, s *stretches) {
	s.out = s.out[:0]
	row := g.rows[i]
	left, right := row.box.X-reach, row.box.X+row.box.W+reach
	if len(row.cells) == 0 {
		light := float32(0)
		if s.on {
			light = 1
		}
		s.add(left, right, light)
		return
	}
	for k, c := range row.cells {
		// from is where the cell starts to read, and to where it ends.
		from, to, start, way := c.x0, right, left, float32(1)
		if row.rtl {
			from, to, start, way = c.x1, left, right, -1
		}
		edge := from
		if k == 0 {
			from = start
		}
		if k+1 < len(row.cells) {
			to = row.cells[k+1].x0
			if row.rtl {
				to = row.cells[k+1].x1
			}
		}
		front, wide := fill[c.word], g.width[c.word]
		switch {
		case front >= wordlight.Done:
			s.add(min(from, to), max(from, to), 1)
		case front*wide <= c.before:
			s.add(min(from, to), max(from, to), 0)
		default:
			s.sweep(from, to, edge+way*((front-wordlight.Feather)*wide-c.before), edge+way*(front*wide-c.before))
		}
	}
}
