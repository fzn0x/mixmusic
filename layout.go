package main

// The layout designs: the shapes, the density and the style of the parts
// of the interface, which Settings › Appearance chooses apart from the
// theme, whose colours and faces they wear.

import (
	"cmp"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// headingStyle is how titles are set.
type headingStyle int

const (
	// headingsLight sets them in giant light lowercase words, Tiles'.
	headingsLight headingStyle = iota
	// headingsRegular sets them as written, at a regular weight and the
	// sizes of Material's type scale.
	headingsRegular
	// headingsBold sets them as written, heavy and tight.
	headingsBold
)

// motionStyle is how what the user presses and chooses moves.
type motionStyle int

const (
	// motionStandard moves nothing on its own: Tiles' presses and hovers
	// show at once.
	motionStandard motionStyle = iota
	// motionSmooth moves them on Material's standard springs, which hardly
	// overshoot.
	motionSmooth
	// motionExpressive moves them on Material's expressive springs, which
	// overshoot a little, and morphs the shapes of the buttons pressed.
	motionExpressive
)

// floatMargin is the room around what floats, as a floating player bar
// and the side panel beside it.
const floatMargin = 12

// layoutDesign is a layout design's measures and styles. pill rounds
// buttons, chips and the search box fully; tonal fills controls rather
// than outlining them; cards sets covers in filled cards; floating floats
// the player bar over the window's foot; glass makes the panels translucent,
// over one ground behind the window (glass.go).
type layoutDesign struct {
	// radius and small are the corners of what is large, as tiles and
	// dialogs, and of what is small, as rows and covers. Tiles has the
	// theme's radius, and 0.6 of it. middle are those of the menus the app
	// draws, small's for 0.
	radius, middle, small                 float32
	row, rail, player, gutter, gap, cover float32
	pill, tonal, cards, floating, glass   bool
	headings                              headingStyle
	motion                                motionStyle
}

// layoutDesigns are the layout designs, by the setting's values.
var layoutDesigns = map[settings.Layout]layoutDesign{
	settings.LayoutTiles: {row: 52, rail: 248, player: 92, gutter: 40, gap: 16, cover: 172},
	// After Material 3 Expressive: its contrast of shapes, 28px on tiles,
	// dialogs and the player bar and 12px on rows and covers, its type
	// scale and its springs.
	settings.LayoutExpressive: {radius: 28, small: 12, row: 64, rail: 256, player: 80, gutter: 32, gap: 16, cover: 176,
		pill: true, tonal: true, cards: true, floating: true, headings: headingsRegular, motion: motionExpressive},
	// Dense, with big covers, heavy headings and springs that hardly
	// overshoot.
	settings.LayoutCrate: {radius: 8, small: 4, row: 48, rail: 220, player: 76, gutter: 24, gap: 12, cover: 196,
		tonal: true, cards: true, headings: headingsBold, motion: motionSmooth},
	// Expressive's shapes and springs on Crate's density, covers and
	// headings.
	settings.LayoutBlend: {radius: 20, small: 10, row: 56, rail: 232, player: 80, gutter: 28, gap: 14, cover: 188,
		pill: true, tonal: true, cards: true, floating: true, headings: headingsBold, motion: motionExpressive},
	// Blend's density and springs, in frosted glass (glass.go).
	settings.LayoutGlass: {radius: 20, middle: 14, small: 10, row: 56, rail: 232, player: 100, gutter: 28, gap: 14, cover: 188,
		pill: true, tonal: true, cards: true, floating: true, glass: true, headings: headingsBold, motion: motionExpressive},
}

// designOf is the layout design the setting l names, Blend's for one
// unknown.
func designOf(l settings.Layout) layoutDesign {
	if d, ok := layoutDesigns[l]; ok {
		return d
	}
	return layoutDesigns[settings.LayoutBlend]
}

// layoutOf sets the layout design d in k, scaled by the density; k.radius
// is the theme's.
func (k *look) layoutOf(d layoutDesign) {
	k.leading = k.lineOf()
	k.radiusSm = k.radius * 0.6
	if d.radius > 0 {
		k.radius, k.radiusSm = d.radius, d.small
	}
	k.radiusMd = cmp.Or(d.middle, k.radiusSm)
	k.pill, k.tonal, k.cards, k.floating, k.glass = d.pill, d.tonal, d.cards, d.floating, d.glass
	k.margin = 0
	switch {
	case d.glass:
		k.margin = glassMargin
	case d.floating:
		k.margin = floatMargin
	}
	k.headings, k.motion = d.headings, d.motion
	k.row, k.rail, k.panel, k.player, k.gutter = d.row, d.rail, 340, d.player, d.gutter
	k.gap, k.cover = d.gap, d.cover
	if k.compact {
		// Compact takes off a design's measures what it takes off Tiles':
		// 52, 248, 92 and 40 become 40, 224, 80 and 28. A row keeps room
		// for its artwork.
		scale := func(v, from, to float32) float32 { return float32(math.Round(float64(v * to / from))) }
		k.row = max(40, scale(k.row, 52, 40))
		k.rail, k.player, k.gutter = scale(k.rail, 248, 224), scale(k.player, 92, 80), scale(k.gutter, 40, 28)
	}
	// A row holds a title over a smaller line, and the player bar the two over
	// what plays next.
	k.row = k.tall(k.row, k.rowText()...)
	k.player = k.tall(k.player, k.bodySize(), k.smallSize(), k.captionSize())
	if k.large() {
		// Room for the names of the pages in the rail.
		k.rail += 100 * (k.scale - 1.3)
	}
	if k.phone {
		// A phone's screen is some 360 to 430 DIPs wide: the pages keep
		// a narrow margin, and the covers leave room for a second one
		// beside the first.
		k.gutter, k.gap, k.cover = phoneGutter, min(k.gap, 12), min(k.cover, 148)
	}
}

// lineTall is how many times its size a line of text is tall in the faces of
// the interface, and lineOf in k's, the text's and the titles', which are
// taller where the user chose such a face (typeface.go), or a script is.
const lineTall = 1.35

func (k *look) lineOf() float32 {
	if k.scale <= 1 {
		return lineTall
	}
	const size = 100
	tall := float32(lineTall)
	for _, face := range []string{k.body, k.display} {
		tall = max(tall, ui.ShapeText(locales.NowPlayingTitle(), style.Of(style.Font(face), style.FontSize(size)), 0).Height/size)
	}
	return tall
}

// tall is h, the height of an element that holds lines of text of the sizes
// lines, or more once the text is larger than there is room for: what h leaves
// around the text at its usual size stays, up to 6 DIPs (#1614).
func (k *look) tall(h float32, lines ...float32) float32 {
	var text float32
	for _, size := range lines {
		text += k.leading * size
	}
	spare := min(max(h-text/k.scale, 0), 6)
	return max(h, float32(math.Round(float64(text+spare))))
}

// oneLine is the height of a button of one small line, h or more (tall), and
// its corners.
func (k *look) oneLine(h float32) style.Attr {
	h = k.tall(h, k.smallSize())
	return style.Of(style.Height(h), style.Radius(k.round(h)))
}

// wide is w, the width of a column of figures, wider as the text is larger,
// and wideField that of a control of words, as a select, which takes no more
// than there is.
func (k *look) wide(w float32) float32 { return w * max(k.scale, 1) }

func (k *look) wideField(w float32) style.Attr {
	return style.Of(style.Width(k.wide(w)), style.MaxWidth(style.Percent(100)))
}

// large tells whether the text is so large that names go on over a second
// line rather than end short.
func (k *look) large() bool { return k.scale > 1.3 }

// shortLine is how a name shows where it has little room: on one line, or on
// two once the text is large. rowName is it in a row of a list, whose names
// have less room on a phone alone, and rowText the lines a row holds then.
func (k *look) shortLine() style.Attr {
	if k.large() {
		return style.MaxLines(2)
	}
	return style.SingleLine(true)
}

// wholeLines is how words of MixMusic's own show where a usual size leaves them
// at most lines: all of them once the text is large.
func (k *look) wholeLines(lines int) style.Attr {
	switch {
	case k.large():
		return style.Attr{}
	case lines == 1:
		return style.SingleLine(true)
	}
	return style.MaxLines(lines)
}

func (k *look) rowName() style.Attr {
	if k.phone {
		return k.shortLine()
	}
	return style.SingleLine(true)
}

func (k *look) rowText() []float32 {
	if k.phone && k.large() {
		return []float32{k.bodySize(), k.bodySize(), k.smallSize()}
	}
	return []float32{k.bodySize(), k.smallSize()}
}

// topTall is the height of the top bar, over the search box.
func (k *look) topTall() float32 { return max(48, k.tall(36, k.bodySize())+8) }

// flowing is a row that keeps its width, but for larger text, which has it go on
// over more lines rather than past the end of the one it's in.
func (k *look) flowing() style.Attr {
	if k.scale <= 1 {
		return style.NoShrink(true)
	}
	return style.Of(style.NoShrink(true), style.Wrap(true), style.GapY(8), style.MaxWidth(style.Percent(100)))
}

// round is the corner radius of a control of height h: a pill's, or the
// small radius.
func (k *look) round(h float32) float32 {
	if k.pill {
		return h / 2
	}
	return k.radiusSm
}

// words are the interface's own words, and the titles, as the headings
// set them: lowercase in Tiles' light style, as written otherwise. The
// lowercase words are kept, so that a frame lowers none twice: the
// interface's own are a few dozen.
func (k *look) words(s string) string {
	if k.headings != headingsLight {
		return s
	}
	if l, ok := k.lowered[s]; ok {
		return l
	}
	l := strings.ToLower(s)
	if l == s {
		return s // lowered without a copy
	}
	if k.lowered == nil || len(k.lowered) >= 256 {
		k.lowered = map[string]string{}
	}
	k.lowered[s] = l
	return l
}

// sentence is a label of the interface's, as "sign out": as it is in the
// light style, whose words are lowercase, and with its first letter in
// capitals otherwise. Those are kept, as the lowered words are.
func (k *look) sentence(s string) string {
	if k.headings == headingsLight || s == "" {
		return s
	}
	if c, ok := k.capped[s]; ok {
		return c
	}
	r, n := utf8.DecodeRuneInString(s)
	up := unicode.ToUpper(r)
	if up == r {
		return s // capitalised without a copy
	}
	c := string(up) + s[n:]
	if k.capped == nil || len(k.capped) >= 256 {
		k.capped = map[string]string{}
	}
	k.capped[s] = c
	return c
}

// labelWeight sets the weight of the labels of buttons and chips: the
// face's regular one in the light style, as before, and heavier in the
// others, as Material's labels are.
func (k *look) labelWeight(t ui.Element) { t.Style(k.labelAttr()) }

// labelAttr is labelWeight's weight, as an attribute.
func (k *look) labelAttr() style.Attr {
	switch k.headings {
	case headingsRegular:
		return style.FontWeight(500)
	case headingsBold:
		return style.FontWeight(600)
	}
	return style.Attr{}
}

// displayWeight is the weight of the largest words, as the pages' titles;
// titleWeight that of the sections' titles, the tiles' and the panels';
// and leadWeight that of the sentences set large under them.
func (k *look) displayWeight() int {
	switch k.headings {
	case headingsRegular:
		return 400
	case headingsBold:
		return 800
	}
	return 300
}

func (k *look) titleWeight() int {
	switch k.headings {
	case headingsRegular:
		return 500
	case headingsBold:
		return 800
	}
	return 300
}

func (k *look) leadWeight() int {
	if k.headings == headingsLight {
		return 300
	}
	return 400
}

// tracking is the letter spacing of words of size set at Tiles' tracking
// of em: theirs in the light style, none in the regular one, whose sizes
// Material's type scale tracks, and at most -0.01em in the bold one.
func (k *look) tracking(em, size float32) float32 {
	switch k.headings {
	case headingsRegular:
		return 0
	case headingsBold:
		return max(em, -0.01) * size
	}
	return em * size
}

// spring is the motion of what moves on its own, in the theme's style: a
// spatial spring, for what moves or changes size, or one of effects, for
// what changes colour or fades, which never overshoots.
func (k *look) spring(spatial bool) ui.Animation {
	switch {
	case k.motion == motionExpressive && spatial:
		// Material's expressive default spatial spring: a damping ratio of
		// 0.8 at a stiffness of 380.
		return springOf(380, 0.8)
	case k.motion == motionExpressive:
		return springOf(1600, 1)
	case spatial:
		// Material's standard default spatial spring.
		return springOf(700, 0.9)
	}
	return springOf(1600, 1)
}

// springOf is the spring of stiffness and damping ratio, of a mass of 1.
func springOf(stiffness, ratio float64) ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{Stiffness: stiffness, Damping: 2 * ratio * math.Sqrt(stiffness)}}
}

// moves reports whether presses, hovers and choices move on springs.
func (k *look) moves() bool { return k.motion != motionStandard }

// scrimRadius rounds the scrim over a row's artwork as the artwork is, in
// the themes of tonal controls; others keep the square one they had.
func (k *look) scrimRadius() float32 {
	if k.tonal {
		return k.radiusSm
	}
	return 0
}

// bigSize is the size of the large words of an empty page, as "nothing
// playing": Tiles' 3.5rem, or Material's display small.
// They grow little on a phone, whose width their longest word takes already.
func (k *look) bigSize() float32 {
	most, rem := float32(2), float32(2.25)
	if k.phone {
		most = 1.25
	}
	if k.headings == headingsLight {
		rem = 3.5
		if k.phone {
			most = 1.05
		}
	}
	return rem * 16 * min(k.heads(), most)
}
