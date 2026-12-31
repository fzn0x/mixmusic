package main

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/wordlight"
	"github.com/fzn0x/mixmusic/lyrics"
)

// lettersOn has the lines sung in a test move their letters, as on a GPU, or
// not.
func lettersOn(t *testing.T, on bool) {
	t.Helper()
	was := lettersOnGPU
	t.Cleanup(func() { lettersOnGPU = was })
	lettersOnGPU = func(*ui.Painter) bool { return on }
}

var (
	sungLit = style.RGB(255, 255, 255)
	sungDim = style.RGB(90, 90, 90)
	sungBg  = style.RGB(10, 10, 10)
)

// letterView draws a line of lyrics from its top left at the song's time at,
// apart from the app: g is its layout, and next what paintLetters returned.
type letterView struct {
	g     *sungLayout
	words []lyrics.Word
	line  sungLine
	at    time.Duration
	still bool
	ink   sungInk
	next  time.Duration
	tt    *ui.Tester
	box   ui.Element
}

const letterPad = 20

func newLetterView(t *testing.T, text string, size, width float32, dir ui.Direction, words []lyrics.Word) *letterView {
	t.Helper()
	return newFadedView(t, text, size, width, dir, words, 1)
}

// newFadedView is newLetterView of a line as faint as fade says.
func newFadedView(t *testing.T, text string, size, width float32, dir ui.Direction, words []lyrics.Word, fade float32) *letterView {
	t.Helper()
	v := &letterView{words: words, ink: sungInk{lit: sungLit, dim: sungDim}}
	v.g = shapeSung(sungKey{text, ui.Font{Size: size, Weight: 600}, width, dir}, words)
	// Whole pixels, each painted.
	high := float32(math.Ceil(float64(v.g.tl.Height))) + 2*letterPad
	fits := style.Of(style.Width(width+2*letterPad), style.Height(high))
	v.tt = ui.NewTester(func() {
		ui.Column().Style(fits, style.Background(sungBg)).Children(func() {
			v.box = ui.Box().Style(fits, style.Opacity(fade)).Draw(func(p *ui.Painter, _ ui.Rect) {
				fill, _ := v.line.light(v.words, v.at, false)
				if v.next = -1; lettersOnGPU(p) && !v.still {
					v.next = v.g.paintLetters(p, letterPad, letterPad, v.words, fill, v.at, v.ink, &v.line.buf, true)
				} else {
					v.g.paint(p, letterPad, letterPad, fill, v.ink, &v.line.buf, lettersOnGPU(p))
				}
			})
		})
	}, width+2*letterPad, high)
	t.Cleanup(v.tt.Close)
	return v
}

// image is the line at the song's time at.
func (v *letterView) image(at time.Duration) *image.RGBA {
	v.at = at
	v.box.Repaint()
	v.tt.Frame()
	return v.tt.Image()
}

// fontHas tells whether a font of this computer has the letters of text: CI's
// Linux has few beyond the Latin ones, and paints nothing for the others.
func fontHas(t *testing.T, text string) bool {
	t.Helper()
	img := newLetterView(t, text, 40, 700, ui.LeftToRight, []lyrics.Word{word(text, 0, 1000)}).image(9 * time.Second)
	_, bright := inkTop(img, 0, 700)
	if bright <= sungBg.G+60 {
		t.Logf("no font has the letters of %s", text)
		return false
	}
	return true
}

// inkTop is the y of the topmost pixel with ink between x0 and x1 of the line,
// -1 for none, and inkAt how bright the brightest is.
func inkTop(img *image.RGBA, x0, x1 float32) (top int, bright uint8) {
	top = -1
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := int(math.Ceil(float64(x0))) + letterPad; x < int(x1)+letterPad; x++ {
			c := img.RGBAAt(x, y).G
			if c > sungBg.G+60 && top < 0 {
				top = y
			}
			bright = max(bright, c)
		}
	}
	return top, bright
}

// TestLettersAsLines paints a line before its words are sung, and after, as
// the text it is: before in the dim ink, and after in the lit, a little
// higher; and holds the letters' sweep to what the processor paints, but for
// its soft edge.
func TestLettersAsLines(t *testing.T) {
	words := []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting", 2000, 3000), word("home", 3000, 4000)}
	v := newLetterView(t, "Lanterns drifting home, slowly", 40, 260, ui.LeftToRight, words)
	if len(v.g.rows) < 2 {
		t.Fatal("the line doesn't wrap")
	}
	diff := func(a, b *image.RGBA, dy int) (worst int) {
		for y := a.Rect.Min.Y + dy; y < a.Rect.Max.Y; y++ {
			for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
				worst = max(worst, levelsApart(a.RGBAAt(x, y-dy), b.RGBAAt(x, y)))
			}
		}
		return worst
	}
	rest := int(math.Round(wordlight.Rest * 40))
	for _, still := range []bool{false, true} {
		v.still = still
		for _, c := range []struct {
			at  time.Duration
			ink style.Color
			up  int
		}{{0, sungDim, 0}, {9 * time.Second, sungLit, rest}} {
			if still {
				c.up = 0
			}
			lettersOn(t, true)
			got := v.image(c.at)
			if v.next != -1 && c.at > 0 {
				t.Errorf("still %v, at %v: letters move next in %v", still, c.at, v.next)
			}
			plain := ui.NewTester(func() {
				ui.Box().Style(style.Size(300), style.Background(sungBg)).Draw(func(p *ui.Painter, _ ui.Rect) {
					// Letters that may move aren't smoothed for an LCD's pixels.
					if still {
						p.Text(v.g.tl, letterPad, letterPad, c.ink)
					} else {
						p.Transform(ui.Identity, func() { p.Text(v.g.tl, letterPad, letterPad, c.ink) })
					}
				})
			}, float32(got.Rect.Dx()), float32(got.Rect.Dy()))
			plain.Frame()
			if d := diff(got, plain.Image(), c.up); d > 3 {
				t.Errorf("still %v, at %v the line isn't the text it is, %d px up: %d levels apart", still, c.at, c.up, d)
			}
			plain.Close()
		}
	}
}

// TestLettersSweep lights a word on a GPU as far as the processor does, with a
// soft edge between, in a line reading either way.
func TestLettersSweep(t *testing.T) {
	for _, c := range []struct {
		text string
		dir  ui.Direction
	}{{"MMMMMMMM", ui.LeftToRight}, {"ששששששששש", ui.RightToLeft}} {
		v := newLetterView(t, c.text, 40, 400, c.dir, []lyrics.Word{word(c.text, 1000, 3000)})
		v.still = true
		cell, wide := v.g.rows[0].cells[0], v.g.width[0]
		// at is the ink at a share of the word, from where it starts to read.
		bright := func(img *image.RGBA, share float32) uint8 {
			x := cell.x0 + share*wide
			if c.dir == ui.RightToLeft {
				x = cell.x1 - share*wide
			}
			_, b := inkTop(img, x-4, x+4)
			return b
		}
		for _, gpu := range []bool{true, false} {
			lettersOn(t, gpu)
			img := v.image(2 * time.Second)
			for _, p := range []struct {
				share    float32
				from, to uint8
			}{{0.1, 250, 255}, {0.36, 250, 255}, {0.45, 120, 252}, {0.55, 80, 92}, {0.9, 80, 92}} {
				if b := bright(img, p.share); b < p.from || b > p.to {
					t.Errorf("%s, on a GPU %v: half way, the word is %d bright at %v, want %d to %d", c.text, gpu, b, p.share, p.from, p.to)
				}
			}
		}
	}
}

// TestLettersSweepHeld has the light where it belongs in a held note, whose
// letters grow as they are swept, far from the start of its row: one cut in
// letters, one that grows whole, and one that reads right to left.
func TestLettersSweepHeld(t *testing.T) {
	lettersOn(t, true)
	for _, c := range []struct {
		first, held string
		dir         ui.Direction
	}{{"MMMMMMMMMM", "MM", ui.LeftToRight}, {"MMMMMMMMMM", "ทททททท", ui.LeftToRight}, {"שששששששששש", "ששששש", ui.RightToLeft}} {
		if !fontHas(t, c.held) {
			continue
		}
		v := newLetterView(t, c.first+" "+c.held, 40, 700, c.dir, []lyrics.Word{word(c.first, 0, 100), word(c.held, 1000, 4000)})
		v.ink.dim = sungBg // what isn't lit doesn't show
		cell, wide := v.g.rows[0].cells[1], v.g.width[1]
		img := v.image(1900 * time.Millisecond) // the light's front at 0.3 of the word
		lit := float32(0)
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
				at := (float32(x-letterPad) - cell.x0) / wide
				if c.dir == ui.RightToLeft {
					at = (cell.x1 - float32(x-letterPad)) / wide
				}
				if at > lit && img.RGBAAt(x, y).G > 130 { // half lit
					lit = at
				}
			}
		}
		// Its ink may have a gap at a quarter.
		if lit < 0.18 || lit > 0.28 {
			t.Errorf("%s: the light ends at %.2f of the word, want 0.25", c.held, lit)
		}
	}
}

// TestLettersFade has the letter under the light as faint as the rest of a
// line that fades in.
func TestLettersFade(t *testing.T) {
	lettersOn(t, true)
	v := newFadedView(t, "HHHH", 60, 400, ui.LeftToRight, []lyrics.Word{word("HHHH", 1000, 2000)}, 0.4)
	brightest := func(img *image.RGBA) (b uint8) {
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
				b = max(b, img.RGBAAt(x, y).G)
			}
		}
		return b
	}
	sweeping, sung := brightest(v.image(1500*time.Millisecond)), brightest(v.image(9*time.Second))
	if sung > 130 || sweeping > sung+2 {
		t.Errorf("in a line faded to 0.4, the word being sung is %d bright, and once sung %d", sweeping, sung)
	}
}

// TestLettersRise has the letters of a word rise one after another as the
// light reaches them, a held note's grow and glow, and none under Reduce
// Motion.
func TestLettersRise(t *testing.T) {
	lettersOn(t, true)
	const size = 100
	words := []lyrics.Word{word("HHHH", 1000, 2000), word("HH", 3000, 6000)}
	v := newLetterView(t, "HHHH HH", size, 700, ui.LeftToRight, words)
	// letters are where the left stems of a word's letters lie.
	letters := func(cell int) (out [][2]float32) {
		c, n := v.g.rows[0].cells[cell], len(v.g.words[cell])
		w := (c.x1 - c.x0) / float32(n)
		for i := range n {
			x := c.x0 + float32(i)*w
			out = append(out, [2]float32{x + w*0.12, x + w*0.18})
		}
		return out
	}
	tops := func(img *image.RGBA, cell int) (out []int) {
		for _, l := range letters(cell) {
			top, _ := inkTop(img, l[0], l[1])
			out = append(out, top)
		}
		return out
	}
	// The faint edge of a letter's top may count when it is lit, and not before:
	// its place is known to a pixel.
	was := tops(v.image(0), 0)[0]
	rest, rise := int(math.Round(wordlight.Rest*size)), int(math.Round(wordlight.Rise*size))
	// The second letter is lit at 0.6 of the word.
	got := tops(v.image(1600*time.Millisecond), 0)
	if up := was - got[1]; up < rise-1 || up > rise+1 {
		t.Errorf("the letter being lit is %d px up, want %d", up, rise)
	}
	if up := was - got[3]; up != 0 {
		t.Errorf("a letter to come is %d px up", up)
	}
	if v.next != 0 {
		t.Errorf("while letters move, they move next in %v", v.next)
	}
	for i, top := range tops(v.image(2800*time.Millisecond), 0) {
		if up := was - top; up < rest-1 || up > rest+1 {
			t.Errorf("letter %d stays %d px up, want %d", i, up, rest)
		}
	}
	if v.next <= 0 || v.next > 200*time.Millisecond {
		t.Errorf("before the next word, letters move next in %v", v.next)
	}

	// The held note: its first letter's top is higher than a rise puts it, and
	// the ground beside it is lit.
	held := v.image(4650 * time.Millisecond)
	if up := was - tops(held, 1)[0]; up < rise+3 {
		t.Errorf("a held note's letter is %d px up, so it doesn't grow", up)
	}
	c := v.g.rows[0].cells[1]
	mid := letterPad + int(v.g.rows[0].baseline) - size/3
	beside := func(img *image.RGBA) uint8 { return img.RGBAAt(letterPad+int(c.x0)-3, mid).G }
	if beside(held) < sungBg.G+15 {
		t.Errorf("a held note doesn't glow: %d beside it", beside(held))
	}

	v.still = true
	img := v.image(4650 * time.Millisecond)
	if got := append(tops(img, 0), tops(img, 1)...); max(was-got[0], got[0]-was, was-got[4], got[4]-was) > 1 {
		t.Errorf("under Reduce Motion, letters move: %v, from %d", got, was)
	}
	if b := beside(img); b > sungBg.G+3 {
		t.Errorf("under Reduce Motion, a held note glows: %d", b)
	}
	if v.next != -1 {
		t.Errorf("under Reduce Motion, letters move next in %v", v.next)
	}
}

// TestLettersSteady keeps the letters from hopping: as a held note grows and
// rises, no letter of the line, sung, being sung or to come, goes up or down by
// more than a part of a pixel from a frame to the next.
func TestLettersSteady(t *testing.T) {
	lettersOn(t, true)
	v := newLetterView(t, "HH HHH H", 32, 300, ui.LeftToRight, []lyrics.Word{word("HH", 100, 400), word("HHH", 400, 2200), word("H", 2200, 2400)})
	v.ink.dim = v.ink.lit // where a letter is, not how lit it is
	// feet is where the middle of each letter's crossbar is.
	feet := func(img *image.RGBA) (out []float64) {
		for _, c := range v.g.rows[0].cells {
			n := len(v.g.words[c.word])
			w := (c.x1 - c.x0) / float32(n)
			for i := range n {
				x := int(c.x0 + (float32(i)+0.5)*w)
				sum, all := 0.0, 0.0
				for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
					// A held note's glow is no part of the letter.
					ink := max(float64(img.RGBAAt(letterPad+x, y).G)-150, 0)
					sum, all = sum+ink*float64(y), all+ink
				}
				out = append(out, sum/all)
			}
		}
		return out
	}
	was := feet(v.image(0))
	for at := 16 * time.Millisecond; at < 3400*time.Millisecond; at += 16 * time.Millisecond {
		now := feet(v.image(at))
		for i := range now {
			if d := math.Abs(now[i] - was[i]); !(d < 0.3) {
				t.Fatalf("at %v letter %d hops by %.2f px", at, i, d)
			}
		}
		was = now
	}
}

// TestLettersApart cuts the words whose letters stand apart in letters, an
// accent with its own, and leaves those that join, stack or read right to left
// whole; a part of a joined word doesn't move apart from the rest of it.
func TestLettersApart(t *testing.T) {
	for _, c := range []struct {
		text    string
		dir     ui.Direction
		words   []string
		letters []int
		still   bool
	}{
		{"Go home!", ui.LeftToRight, []string{"Go", "home!"}, []int{2, 5}, false},
		{"e\u0301te\u0301", ui.LeftToRight, []string{"e\u0301te\u0301"}, []int{3}, false},
		{"“Go”, now", ui.LeftToRight, []string{"Go", "now"}, []int{3, 3}, false},
		{"桜の花", ui.LeftToRight, []string{"桜の", "花"}, []int{2, 1}, false},
		{"사랑해", ui.LeftToRight, []string{"사랑해"}, []int{3}, false},
		{"नमस्ते दुनिया", ui.LeftToRight, []string{"नमस्ते", "दुनिया"}, []int{1, 1}, false},
		{"قلب حبيب", ui.RightToLeft, []string{"قلب", "حبيب"}, []int{1, 1}, false},
		{"حبيبي", ui.RightToLeft, []string{"حبي", "بي"}, []int{1, 1}, true},
		{"שלום", ui.RightToLeft, []string{"שלום"}, []int{1}, false},
		{"नमस्ते", ui.LeftToRight, []string{"नम", "स्ते"}, []int{1, 1}, true},
		{"حَبِيبي", ui.RightToLeft, []string{"حَبِ", "يبي"}, []int{1, 1}, true},
		{"حـبيبي", ui.RightToLeft, []string{"حـ", "بيبي"}, []int{1, 1}, true},
		{"ฉันรักเธอ", ui.LeftToRight, []string{"ฉัน", "รัก", "เธอ"}, []int{1, 1, 1}, false},
		{"shalom שלום", ui.LeftToRight, []string{"sha", "lom", "ש", "לום"}, []int{3, 3, 1, 1}, false},
	} {
		var words []lyrics.Word
		for i, w := range c.words {
			words = append(words, word(w, 1000*i, 1000*i+1000))
		}
		g := shapeSung(sungKey{c.text, ui.Font{Size: 40}, 2000, c.dir}, words)
		g.cut()
		got, glyphs := make([]int, len(words)), 0
		for _, row := range g.pieces {
			for _, pc := range row {
				if pc.word < 0 {
					t.Errorf("%q: a part of it lights with no word", c.text)
					continue
				}
				got[pc.word] += len(pc.letters)
				if pc.still != c.still {
					t.Errorf("%q: %q stays still: %v, want %v", c.text, c.words[pc.word], pc.still, c.still)
				}
				last := 0.0
				for _, l := range pc.letters {
					glyphs += len(l.tl.Lines[0].Glyphs)
					if l.From > l.To || l.To > 1.001 || l.From < last-0.001 {
						t.Errorf("%q: a letter of %q lies from %v to %v, after %v", c.text, c.words[pc.word], l.From, l.To, last)
					}
					last = l.To
				}
				if n := len(pc.letters); n > 0 && last < 0.999 {
					t.Errorf("%q: the letters of %q end at %v of it", c.text, c.words[pc.word], last)
				}
			}
		}
		for i := range got {
			if got[i] != c.letters[i] {
				t.Errorf("%q: %q is cut in %d, want %d", c.text, c.words[i], got[i], c.letters[i])
			}
		}
		if n := len(g.tl.Lines[0].Glyphs); glyphs != n {
			t.Errorf("%q: %d of its %d glyphs are painted", c.text, glyphs, n)
		}
	}
}

// TestLettersGlow casts the glow of a style that has one behind the words
// sung, and not behind those to come, on a GPU or without one.
func TestLettersGlow(t *testing.T) {
	for _, gpu := range []bool{true, false} {
		lettersOn(t, gpu)
		v := newLetterView(t, "HHH HHH", 60, 400, ui.LeftToRight, []lyrics.Word{word("HHH", 1000, 2000), word("HHH", 3000, 4000)})
		v.ink.glow = 12
		// under is the ground a little under a word's feet, at its brightest.
		under := func(img *image.RGBA, cell int) (b uint8) {
			c := v.g.rows[0].cells[cell]
			for x := int(c.x0) + 10; x < int(c.x1)-10; x++ {
				b = max(b, img.RGBAAt(letterPad+x, letterPad+int(v.g.rows[0].baseline)+3).G)
			}
			return b
		}
		for _, c := range []struct {
			at         time.Duration
			sung, next bool
		}{{0, false, false}, {2500 * time.Millisecond, true, false}, {3800 * time.Millisecond, true, true}} {
			img := v.image(c.at)
			for cell, glows := range []bool{c.sung, c.next} {
				if b := under(img, cell); (b > sungBg.G+3) != glows {
					t.Errorf("on a GPU %v, at %v: %d under word %d, which glows: %v", gpu, c.at, b, cell, glows)
				}
			}
		}
	}
}

// TestLettersAllocate paints the letters of a line again and again without
// asking for memory, as it does up to 60 times a second: a glow alone, of a held
// note or of its style, has the toolkit ask for some.
func TestLettersAllocate(t *testing.T) {
	lettersOn(t, true)
	words := []lyrics.Word{word("Lanterns", 1000, 2000), word("drifting", 3000, 4000)}
	v := newLetterView(t, "Lanterns drifting", 32, 600, ui.LeftToRight, words)
	for _, c := range []struct {
		what string
		at   time.Duration
		most float64
	}{
		{"nothing moves", 2700 * time.Millisecond, 0},
		{"the last letters settle", 2150 * time.Millisecond, 0},
		{"the light sweeps a word", 1500 * time.Millisecond, 0},
	} {
		allocs := -1.0
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Size(300)).Draw(func(p *ui.Painter, _ ui.Rect) {
				paint := func() {
					fill, _ := v.line.light(words, c.at, false)
					v.g.paintLetters(p, letterPad, letterPad, words, fill, c.at, v.ink, &v.line.buf, true)
				}
				paint()
				allocs = testing.AllocsPerRun(20, paint)
			})
		}, 600, 100)
		tt.Frame()
		tt.Close()
		if allocs < 0 || allocs > c.most {
			t.Errorf("while %s, a frame asks for memory %v times, want %v at most", c.what, allocs, c.most)
		}
	}
}

// TestLettersGlowRows has the glow of a row sung fade out under it, over a row
// to come, on a GPU or without one: nothing cuts it.
func TestLettersGlowRows(t *testing.T) {
	for _, gpu := range []bool{true, false} {
		lettersOn(t, gpu)
		words := []lyrics.Word{word("HHHHHH", 0, 1000), word("HHHHHH", 60000, 61000)}
		wide := shapeSung(sungKey{"HHHHHH", ui.Font{Size: 40, Weight: 600}, 700, ui.LeftToRight}, words[:1]).width[0]
		v := newLetterView(t, "HHHHHH HHHHHH", 40, float32(int(1.3*wide)), ui.LeftToRight, words)
		if len(v.g.rows) != 2 {
			t.Fatal("the line doesn't wrap in two")
		}
		v.ink.glow = 24
		v.ink.dim = sungBg // the glow alone, under the first row
		img := v.image(9 * time.Second)
		row, c := v.g.rows[0], v.g.rows[0].cells[0]
		was, foot := -1, letterPad+int(row.baseline)+2
		for y := foot; y < foot+40; y++ {
			sum, n := 0, 0
			for x := letterPad + int(c.x0); x < letterPad+int(c.x1); x++ {
				sum, n = sum+int(img.RGBAAt(x, y).G), n+1
			}
			if now := sum / n; was >= 0 && was-now > 12 {
				t.Errorf("on a GPU %v: the glow drops from %d to %d %d px under the row's feet", gpu, was, now, y-foot)
			} else {
				was = now
			}
		}
		if was > int(sungBg.G)+3 {
			t.Errorf("on a GPU %v: the glow doesn't end: %d", gpu, was)
		}
	}
}

// TestLettersShared lights the second part of a word when it is sung, though its
// letters are drawn as one with the first part's last.
func TestLettersShared(t *testing.T) {
	if !fontHas(t, "नमस्ते") {
		t.Skip("no font has Devanagari letters")
	}
	lettersOn(t, true)
	v := newLetterView(t, "नमस्ते", 60, 400, ui.LeftToRight, []lyrics.Word{word("नमस्", 0, 1000), word("ते", 2000, 3000)})
	lit := func(at time.Duration) (n int) {
		img := v.image(at)
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
				if img.RGBAAt(x, y).G > 200 {
					n++
				}
			}
		}
		return n
	}
	first, whole := lit(1500*time.Millisecond), lit(4*time.Second)
	if first == 0 || whole < first+first/10 {
		t.Errorf("%d pixels are lit before the second part is sung, and %d after", first, whole)
	}
}

// TestLettersGlowBeside has the glow of a word sung fade out over the gap to the
// next, which has none until it is sung: on a GPU, under Reduce Motion, and
// without one.
func TestLettersGlowBeside(t *testing.T) {
	for _, c := range []struct{ gpu, still bool }{{true, false}, {true, true}, {false, false}} {
		lettersOn(t, c.gpu)
		v := newLetterView(t, "HHH HHH", 40, 400, ui.LeftToRight, []lyrics.Word{word("HHH", 0, 1000), word("HHH", 60000, 61000)})
		v.still, v.ink.glow, v.ink.dim = c.still, 9, sungBg
		img := v.image(9 * time.Second)
		cells := v.g.rows[0].cells
		y := letterPad + int(v.g.rows[0].baseline) - 14
		was := 255
		for x := letterPad + int(cells[0].x1) + 1; x < letterPad+int(cells[1].x1); x++ {
			now := int(img.RGBAAt(x, y).G)
			if now > was+1 {
				t.Errorf("%+v: the glow goes from %d up to %d toward a word to come", c, was, now)
				break
			}
			if was < 255 && was > now+25 {
				t.Errorf("%+v: the glow is cut from %d to %d", c, was, now)
				break
			}
			was = now
		}
	}
}

// TestLettersMotion has a theme's style of the lyrics move each word as it
// says (#1632): not at all, in a wave that falls back, or dipping and rising
// back, where MixMusic's own lifts the letters and leaves them a little higher.
func TestLettersMotion(t *testing.T) {
	lettersOn(t, true)
	const size = 100
	words := []lyrics.Word{word("HHHH", 1000, 2000), word("HH", 3000, 6000)}
	rest, rise := int(math.Round(wordlight.Rest*size)), int(math.Round(wordlight.Rise*size))
	for _, c := range []struct {
		name         string
		motion       wordMotion
		lit, settled int // px up, of the letter being lit and once the word is sung
	}{
		{"lift", motionLift, rise, rest},
		{"none", motionNone, 0, 0},
		{"wave", motionWave, rise, 0},
		{"dip", motionDip, -rise, 0},
	} {
		v := newLetterView(t, "HHHH HH", size, 700, ui.LeftToRight, words)
		v.ink.motion = c.motion
		cell := v.g.rows[0].cells[0]
		w := (cell.x1 - cell.x0) / 4
		top := func(img *image.RGBA, i int) int {
			x := cell.x0 + float32(i)*w
			at, _ := inkTop(img, x+w*0.12, x+w*0.18)
			return at
		}
		was := top(v.image(0), 1)
		if up := was - top(v.image(1600*time.Millisecond), 1); up < c.lit-1 || up > c.lit+1 {
			t.Errorf("%s: the letter being lit is %d px up, want %d", c.name, up, c.lit)
		}
		if up := was - top(v.image(2800*time.Millisecond), 1); up < c.settled-1 || up > c.settled+1 {
			t.Errorf("%s: the letter sung stays %d px up, want %d", c.name, up, c.settled)
		}
		// As it falls back, the wave and the dip leave the letter where the
		// lift doesn't: the lift keeps it rest px up.
		pose := wordlight.Word{Start: time.Second, End: 2 * time.Second, Letters: v.g.counts[0]}.Pose(v.g.pieces[0][0].letters[1].Letter, 1900*time.Millisecond)
		crest := wordlight.Rise * size * pose.Crest
		falling := map[wordMotion]float64{motionLift: wordlight.Rest*size*pose.Up + (wordlight.Rise-wordlight.Rest)*size*pose.Crest, motionNone: 0, motionWave: crest, motionDip: -crest}[c.motion]
		if up := was - top(v.image(1900*time.Millisecond), 1); math.Abs(float64(up)-falling) > 1.5 {
			t.Errorf("%s: the letter falling back is %d px up, want %.1f", c.name, up, falling)
		}
	}
}
