package main

// The letters of the line sung now, on a GPU (#1476): the light sweeps each
// word behind a soft edge, each letter rises a little as it reaches it, and
// a held note grows and glows while it lasts. internal/wordlight has their
// timing; this file cuts a line in letters and paints them.
//
// The line is laid out once, whole, and its letters are the glyphs of that
// layout, where it put them: nothing is shaped again, and kerning and joins
// stay as they are. Only the words being sung move, and only the letters under
// the light's edge are painted in steps, each a little less lit. A shader could
// fill them, but MyGo draws most frames that hold a shader's fill whole, where
// these redraw no more than the letters that changed.

import (
	"math"
	"runtime"
	"slices"
	"sort"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/wordlight"
	"github.com/fzn0x/mixmusic/lyrics"
)

const (
	// heldGlow is how strong the glow of a held note is at its strongest, and
	// heldBlur its blur, in ems.
	heldGlow = 0.5
	heldBlur = 0.3
	// sungGlowing is how strong the glow behind every word sung is, in a
	// style that has one.
	sungGlowing = 0.6
	// glowLevels is how many strengths a glow has, up to sungGlowing: each is
	// a shadow made once.
	glowLevels = 64
)

// lettersOnGPU tells whether p draws on a GPU, which moving letters need. It
// is a variable for tests, whose windows draw on none.
var lettersOnGPU = (*ui.Painter).Accelerated

// sungPiece is a run of a row's glyphs that belong to one word, with what
// lies between it and the next: the word, or -1 before the first, its cell of
// the row, or -1 on a row without words, and its letters, in the order the
// light reaches them.
type sungPiece struct {
	word, cell int
	all        *ui.TextLayout
	letters    []sungLetter
	// still is set for a part of a word whose script joins it to the part
	// after or before: moved apart, the join would break.
	still bool
}

// sungLetter is what moves on its own: a letter, or a whole word where its
// letters don't stand apart. It lies from x0 to x1, and grow is how much bigger
// it gets in a held note.
type sungLetter struct {
	wordlight.Letter
	tl           *ui.TextLayout
	x0, x1, grow float32
}

// newLetter is the letter of tl that lies from x0 to x1 in a font of size,
// its share of its word. A wide one, as a whole word, grows less: a quarter of
// an em to each side at most, and so stays off the words beside it.
func newLetter(share wordlight.Letter, tl *ui.TextLayout, x0, x1, size float32) sungLetter {
	return sungLetter{share, tl, x0, x1, min(wordlight.Grow, size/2/max(x1-x0, 1))}
}

// sungGlow are the spans that paint the glow of a layout's glyphs, and
// nothing else of them, of a blur and an ink, at each strength it has.
type sungGlow struct {
	text   string
	blur   float32
	ink    style.Color
	levels [glowLevels + 1][]ui.Span
}

// glow returns the glow of blur DIPs behind words lit in ink.
func (g *sungLayout) glow(blur float32, ink style.Color) *sungGlow {
	if w := &g.glows; w.blur != blur || w.ink != ink {
		*w = sungGlow{text: g.key.text, blur: blur, ink: ink}
	}
	return &g.glows
}

// at are the spans of the glow as strong as alpha says, nil for none. They are
// made once: a shadow made again is another.
func (w *sungGlow) at(alpha float32) []ui.Span {
	k := min(int(alpha/sungGlowing*glowLevels+0.5), glowLevels)
	if k <= 0 {
		return nil
	}
	if w.levels[k] == nil {
		w.levels[k] = []ui.Span{{Text: w.text, Style: ui.TextShadow(0, 0, w.blur, w.ink.Alpha(sungGlowing*float32(k)/glowLevels))}}
	}
	return w.levels[k]
}

// cut cuts the layout's rows in pieces, the first time.
func (g *sungLayout) cut() {
	if g.pieces != nil {
		return
	}
	for _, w := range g.words {
		g.counts = append(g.counts, lettersIn(w))
	}
	g.pieces = make([][]sungPiece, len(g.rows))
	for i := range g.rows {
		glyphs := g.tl.Lines[i].Glyphs
		for _, gl := range glyphs {
			next := sort.SearchInts(g.starts, gl.Cluster+1)
			g.shares = g.shares || next < len(g.starts) && g.starts[next] < gl.Cluster+gl.Runes
		}
		for from := 0; from < len(glyphs); {
			word := g.wordAt(i, glyphs[from].Cluster)
			to := from + 1
			for to < len(glyphs) && g.wordAt(i, glyphs[to].Cluster) == word {
				to++
			}
			g.pieces[i] = append(g.pieces[i], g.piece(i, word, from, to))
			from = to
		}
	}
}

// wordAt is the word that rune at of the text, on row i, lights with: its
// own, or the one before for what lies between words, and the first of the
// row for what starts it. It is -1 before the first word.
func (g *sungLayout) wordAt(i, at int) int {
	word := sort.SearchInts(g.starts, at+1) - 1
	cells := g.rows[i].cells
	if len(cells) == 0 || slices.ContainsFunc(cells, func(c sungCell) bool { return c.word == word }) {
		return word
	}
	return cells[0].word
}

// glyphs is the layout of the glyphs from to to of row i alone, where the
// line has them.
func (g *sungLayout) glyphs(i, from, to int) *ui.TextLayout {
	tl := *g.tl
	tl.Lines = slices.Clone(tl.Lines[i : i+1])
	tl.Lines[0].Glyphs = tl.Lines[0].Glyphs[from:to:to]
	return &tl
}

// piece is the piece of word that the glyphs from to to of row i make.
func (g *sungLayout) piece(i, word, from, to int) sungPiece {
	row, all := &g.rows[i], g.tl.Lines[i].Glyphs[from:to]
	pc := sungPiece{word: word, cell: -1, all: g.glyphs(i, from, to)}
	for k, c := range row.cells {
		if c.word == word && (pc.cell < 0 || all[0].X >= c.x0-1 && all[0].X < c.x1) {
			pc.cell = k
		}
	}
	if pc.cell < 0 {
		return pc
	}
	c, wide := row.cells[pc.cell], g.width[word]
	apart := !row.rtl && wide > 0 && standApart(g.words[word])
	for _, gl := range all {
		apart = apart && !gl.RTL
	}
	if !apart {
		pc.letters = []sungLetter{newLetter(wordlight.Letter{To: 1}, pc.all, c.x0, c.x1, g.key.font.Size)}
		pc.still = g.joined(word)
		return pc
	}
	// Each cluster is a letter: an accent goes with its letter, and the
	// letters of a ligature together. What lies between words goes with the
	// last.
	end := g.starts[word] + len([]rune(g.words[word]))
	first := from
	for k := range all {
		next := k + 1
		last := next == len(all)
		if !last {
			if at := all[next].Cluster; at == all[k].Cluster || at >= end || unicode.Is(unicode.M, g.tl.Runes[at]) {
				continue
			}
		}
		x0, x1 := g.tl.Lines[i].Glyphs[first].X, c.x1
		if !last {
			x1 = all[next].X
		}
		x0, x1 = min(max(x0, c.x0), c.x1), min(max(x1, c.x0), c.x1)
		share := func(x float32) float64 { return float64((c.before + x - c.x0) / wide) }
		pc.letters = append(pc.letters, newLetter(wordlight.Letter{From: share(x0), To: share(x1)}, g.glyphs(i, first, from+next), x0, x1, g.key.font.Size))
		first = from + next
	}
	return pc
}

// joinedScripts are the scripts whose letters join those beside them, by a
// stroke or along the line they hang from.
var joinedScripts = []*unicode.RangeTable{
	unicode.Arabic, unicode.Syriac, unicode.Nko, unicode.Mandaic, unicode.Mongolian, unicode.Phags_Pa, unicode.Adlam,
	unicode.Hanifi_Rohingya, unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi, unicode.Tibetan,
}

// joined tells whether a word joins the one before or after, as the parts of
// a word sung in parts do in a script whose letters join. Its vowel marks lie
// over or under the letters that join, and a tatweel draws the join out.
func (g *sungLayout) joined(word int) bool {
	joins := func(at, way int) bool {
		for at >= 0 && at < len(g.tl.Runes) && unicode.Is(unicode.M, g.tl.Runes[at]) {
			at += way
		}
		return at >= 0 && at < len(g.tl.Runes) && (g.tl.Runes[at] == 'ـ' || unicode.In(g.tl.Runes[at], joinedScripts...))
	}
	from := g.starts[word]
	to := from + len([]rune(g.words[word]))
	return joins(from-1, -1) && joins(from, 1) || joins(to-1, -1) && joins(to, 1)
}

// apartScripts are the scripts whose letters stand apart from each other, so
// that each can move on its own: not Arabic's, which join, nor those of
// India's scripts, which share a line or stack.
var apartScripts = []*unicode.RangeTable{
	unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Armenian, unicode.Georgian, unicode.Cherokee, unicode.Ethiopic,
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo, unicode.Hangul, unicode.Yi, unicode.Common, unicode.Inherited,
}

// standApart tells whether the letters of a word stand apart.
func standApart(word string) bool {
	for _, r := range word {
		if !unicode.In(r, apartScripts...) {
			return false
		}
	}
	return true
}

// lettersIn is how many letters a word has.
func lettersIn(word string) (n int) {
	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// letterPaint is a paint of a line's letters: from (x, y), at the song's time
// at, the light at fill in each word. edge holds the stretches of the word
// under the light's edge, whose steps are fine or not.
type letterPaint struct {
	p     *ui.Painter
	g     *sungLayout
	x, y  float32
	words []lyrics.Word
	fill  []float32
	at    time.Duration
	ink   sungInk
	edge  *stretches
	fine  bool
	// rest is how high the letters sung stay, on a whole pixel: they show as
	// sharp as the rest.
	rest float32
	// next is in how long of the song a letter moves next: 0 while one does,
	// and -1 for none.
	next time.Duration
}

// paintLetters draws the line from (x, y) at the song's time at, the light as
// far in each word as fill says, and returns in how long of the song a letter
// moves next: 0 while one does, and -1 for none. buf holds the stretches of
// the light's edge, whose steps are fine or not. A line with letters drawn as
// one across two words, each with a time of its own, is painted as it lies.
func (g *sungLayout) paintLetters(p *ui.Painter, x, y float32, words []lyrics.Word, fill []float32, at time.Duration, ink sungInk, buf *stretches, fine bool) time.Duration {
	if g.cut(); g.shares {
		g.paint(p, x, y, fill, ink, buf, fine)
		return -1
	}
	d := letterPaint{p: p, g: g, x: x, y: y, words: words, fill: fill, at: at, ink: ink, edge: buf, fine: fine, next: -1}
	px := float64(p.Scale())
	d.rest = float32(math.Round(wordlight.Rest*float64(g.key.font.Size)*px) / px)
	// The shadows and the glows lie under every letter.
	for i := range g.pieces {
		for k := range g.pieces[i] {
			d.under(i, &g.pieces[i][k])
		}
	}
	for i := range g.pieces {
		for k := range g.pieces[i] {
			d.over(i, &g.pieces[i][k])
		}
	}
	return d.next
}

// word is the word of a piece as wordlight has it.
func (d *letterPaint) word(pc *sungPiece) wordlight.Word {
	w := d.words[pc.word]
	return wordlight.Word{Start: ms(w.StartMs), End: ms(w.EndMs), Letters: d.g.counts[pc.word]}
}

// moving tells whether a letter of the piece moves or glows now, and notes
// when one does next.
func (d *letterPaint) moving(pc *sungPiece, w wordlight.Word) bool {
	if pc.still || pc.cell < 0 {
		return false
	}
	moves := false
	for _, l := range pc.letters {
		from, to := w.Moves(l.Letter)
		if d.ink.motion == motionNone {
			// Letters that don't move ask only for the glow of a held note.
			if !w.Held() {
				continue
			}
			from, to = w.Start, w.Start+w.Glows()
		}
		in := time.Duration(-1)
		switch {
		case d.at < from:
			in = from - d.at
		case d.at < to:
			in, moves = 0, true
		}
		if in >= 0 && (d.next < 0 || in < d.next) {
			d.next = in
		}
	}
	return moves
}

// wordMotion is how each word moves as it is sung: its letters rising and
// staying a little higher, MixMusic's own, or as a theme's style of the
// lyrics has them (#1632).
type wordMotion uint8

const (
	// motionLift has the letters rise as they are lit, a little more than
	// where they stay.
	motionLift wordMotion = iota
	// motionNone has them stand still.
	motionNone
	// motionWave has them rise and fall back.
	motionWave
	// motionDip has them dip and rise back.
	motionDip
)

// lift is how high what settled of a piece shows.
func (d *letterPaint) lift(pc *sungPiece, front float32) float32 {
	if pc.still || front <= 0 || d.ink.motion != motionLift {
		return 0
	}
	return d.rest
}

// front is how far the light is in the piece's word.
func (d *letterPaint) front(pc *sungPiece) float32 {
	if pc.word < 0 {
		return 0
	}
	return d.fill[pc.word]
}

// under paints what lies under a piece of row i: its shadow, and the glow of
// what is lit.
func (d *letterPaint) under(i int, pc *sungPiece) {
	front, spans := d.front(pc), d.g.spans
	settled := d.pose(i, d.lift(pc, front), 0, 0)
	if pc.word < 0 || pc.cell < 0 {
		d.shade(i, pc.all, spans, settled)
		return
	}
	w := d.word(pc)
	strong, blur := float32(heldGlow*w.Glow(d.at)), d.ink.glow
	if blur > 0 {
		strong = max(strong, sungGlowing)
	} else {
		blur = heldBlur * d.g.key.font.Size
	}
	if !d.moving(pc, w) && (front <= 0 || front >= wordlight.Done) {
		d.shade(i, pc.all, spans, settled)
		if front > 0 && d.ink.glow > 0 {
			d.shade(i, pc.all, d.g.glow(blur, d.ink.lit).at(strong), settled)
		}
		return
	}
	for _, l := range pc.letters {
		m := d.posed(i, pc, w, l)
		d.shade(i, l.tl, spans, m)
		if strong > 0 && light(front, l.From) > 0 {
			glow := d.g.glow(blur, d.ink.lit)
			d.swept(i, pc, l, front, func(light float32) { d.shade(i, l.tl, glow.at(strong*light), m) })
		}
	}
}

// over paints the glyphs of a piece of row i.
func (d *letterPaint) over(i int, pc *sungPiece) {
	front := d.front(pc)
	whole := front <= 0 || front >= wordlight.Done
	if pc.cell < 0 || whole && !d.moving(pc, d.word(pc)) {
		d.text(i, pc.all, d.ink.at(front), d.pose(i, d.lift(pc, front), 0, 0))
		return
	}
	w := d.word(pc)
	for _, l := range pc.letters {
		m := d.posed(i, pc, w, l)
		d.swept(i, pc, l, front, func(light float32) { d.text(i, l.tl, d.ink.at(light), m) })
	}
}

// light is how lit a word is at a share of its width, the light's front at
// front: 1 and above for whole, and 0 and below for not.
func light(front float32, at float64) float64 { return (float64(front) - at) / wordlight.Feather }

// text paints the glyphs of tl, of row i, where m puts them (pose).
func (d *letterPaint) text(i int, tl *ui.TextLayout, ink style.Color, m ui.Matrix) {
	d.p.Transform(m, func() { d.p.Text(tl, d.x, -d.g.rows[i].baseline, ink) })
}

// shade paints the shadows of spans of the glyphs of tl, of row i, alone,
// where m puts them.
func (d *letterPaint) shade(i int, tl *ui.TextLayout, spans []ui.Span, m ui.Matrix) {
	if spans != nil {
		d.p.Transform(m, func() { d.p.TextSpans(tl, spans, d.x, -d.g.rows[i].baseline, style.Transparent) })
	}
}

// lean is how much the letters lean, by less than a thousandth of a pixel.
// Under a transform that isn't straight, MyGo settles no baseline on a whole
// pixel, and so doesn't have the letters of a line hop, by up to one, as one of
// them grows (TestLettersSteady). Under any, no glyph is smoothed for the
// pixels of an LCD: letters keep their weight as they start to move.
const lean = 1e-9

// pose puts glyphs of row i painted with their baseline at 0 where the line
// has them, lift higher and grow bigger around x, from their foot. One rule
// places the baseline of every letter, moving or not.
func (d *letterPaint) pose(i int, lift, grow, x float32) ui.Matrix {
	foot := baselineAt(d.y+d.g.rows[i].baseline, d.p.Scale())
	return ui.Matrix{A: 1 + grow, B: lean, D: 1 + grow, X: -grow * (d.x + x), Y: foot - lift}
}

// posed is the pose of the letter l of a piece of row i now.
func (d *letterPaint) posed(i int, pc *sungPiece, w wordlight.Word, l sungLetter) ui.Matrix {
	if pc.still || d.ink.motion == motionNone {
		return d.pose(i, 0, 0, 0)
	}
	pose := w.Pose(l.Letter, d.at)
	lift, grow := d.rest*float32(pose.Up)+(wordlight.Rise*d.g.key.font.Size-d.rest)*float32(pose.Crest), float32(0)
	switch rise := wordlight.Rise * d.g.key.font.Size * float32(pose.Crest); d.ink.motion {
	case motionWave:
		lift = rise
	case motionDip:
		lift = -rise
	}
	if w.Held() {
		grow = l.grow * float32(pose.Crest)
	}
	return d.pose(i, lift, grow, (l.x0+l.x1)/2)
}

// baselineAt is the whole pixel of a baseline y down, in DIPs of scale pixels:
// the next one down where Apple's text system draws, and the nearest
// elsewhere, as MyGo has them, so the line doesn't jump as it starts. With GTK
// before 4.16, MyGo may have the one above, which nothing tells: there the line
// starts up to a pixel lower.
func baselineAt(y, scale float32) float32 {
	px := float64(y * scale)
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		px = math.Ceil(px - 1e-3)
	} else {
		px = math.Round(px)
	}
	return float32(px / float64(scale))
}

// swept has fn paint the letter l of a piece of row i as lit as the light's
// front makes it: once where it is as lit all over, or else in each step of the
// light's edge, cut on whole pixels. The edge stays where it is in the word as
// a letter grows.
func (d *letterPaint) swept(i int, pc *sungPiece, l sungLetter, front float32, fn func(light float32)) {
	switch {
	case light(front, l.To) >= 1:
		fn(1)
		return
	case light(front, l.From) <= 0:
		fn(0)
		return
	}
	row := &d.g.rows[i]
	// Glyphs reach past their boxes, and a glow past its glyphs.
	reach := d.g.key.font.Size + 1.5*d.ink.glow
	d.edge.start(d.fine)
	d.g.edgeOf(i, pc, front, reach, d.edge)
	for _, st := range d.edge.out {
		if st.x1 > l.x0-reach && st.x0 < l.x1+reach {
			st.clip(d.p, d.x, d.y+row.box.Y-reach, d.y+row.box.Y+row.box.H+reach, func() { fn(st.light) })
		}
	}
}

// edgeOf adds to s the stretches of the word of a piece of row i, the light's
// front at front in it, reaching past the row's ends by reach.
func (g *sungLayout) edgeOf(i int, pc *sungPiece, front, reach float32, s *stretches) {
	row := &g.rows[i]
	c, wide := row.cells[pc.cell], g.width[pc.word]
	start, end, from, way := row.box.X-reach, row.box.X+row.box.W+reach, c.x0-c.before, float32(1)
	if row.rtl {
		start, end, from, way = end, start, c.x1+c.before, -1
	}
	s.sweep(start, end, from+way*(front-wordlight.Feather)*wide, from+way*front*wide)
}
