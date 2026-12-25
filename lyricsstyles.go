package main

import (
	"slices"

	mygostyle "github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/ripple"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricStyle is how the full-screen lyrics (lyricsstage.go) look in one
// style: what their lines are set in, how those away from the line sung
// fade and blur, and the glow of the words sung. The theme's colours don't
// reach them: the stage sets its own ink over the cover. A style is data:
// the stage draws all of them the same way.
type lyricStyle struct {
	id settings.LyricStyle
	// family, weight and size set the line sung now, size in rem, as
	// look.size takes it, and leading its line height, a multiple of its
	// size. There is no letter spacing: the words sung are painted from a
	// layout of their own (lyricswords.go), which has none.
	family  string
	weight  int
	size    float32
	leading float32
	// room is the room over a line and under it, in shares of its size, for
	// Settings' Line spacing to widen.
	room float32
	// dim is how strong the ink of the lines that aren't sung is, and blur
	// the most they blur, in DIPs, 0 for not at all: each line takes the share
	// of both its distance from the one sung gives it (internal/ripple).
	dim, blur float32
	// later is how strong the ink of the words to come is, in the line sung.
	later float32
	// strong are the inks of a style whose own are fainter than the others',
	// while the computer asks for more contrast (in); zero for the same.
	strong lyricInks
	// glow is the blur of the glow behind the words sung, in DIPs; 0 for
	// none.
	glow float32
	// cover is the corner radius of the cover, in DIPs, and scrim how dark
	// the blurred cover is under the lyrics, from 0 to 1: dark enough that
	// the stage's ink reads at 4.5:1 on any cover, a white one included,
	// which a test checks.
	cover, scrim float32
	// clear has the cover's colours show as they are, darker only where they
	// are too light for the ink (inks), and the buttons lie on glass.
	clear bool
}

// lyricInks are a style's dim and later.
type lyricInks struct{ dim, later float32 }

// lyricStyles are the styles, in the order of settings.LyricStyles: a test
// keeps the two the same.
var lyricStyles = []lyricStyle{
	{
		id:     settings.LyricStyleSpotlight,
		family: face, weight: 700, size: 3.2, leading: 1.1, room: 0.14,
		dim: 0.58, later: 0.5, blur: 10, cover: 16, scrim: 0.64,
	},
	{
		id:     settings.LyricStyleGlow,
		family: faceRound, weight: 700, size: 2.1, leading: 1.25, room: 0.14,
		dim: 0.6, later: 0.5, blur: 6, glow: 9, cover: 12, scrim: 0.62,
	},
	{
		id:     settings.LyricStyleFocus,
		family: faceMaterial, weight: 700, size: 2, leading: 1.2, room: 0.14,
		dim: 0.62, later: 0.5, blur: 5, cover: 6, scrim: 0.64,
	},
	{
		id:     settings.LyricStyleSimple,
		family: face, weight: 600, size: 1.9, leading: 1.3, room: 0.14,
		dim: 0.58, later: 0.5, cover: 4, scrim: 0.62,
	},
	{
		id:     settings.LyricStyleBold,
		family: faceArchivo, weight: 800, size: 2.9, leading: 1.02, room: 0.14,
		dim: 0.52, later: 0.5, cover: 0, scrim: 0.68,
	},
	{
		id:     settings.LyricStyleCalm,
		family: faceMaterial, weight: 500, size: 1.5, leading: 1.4, room: 0.14,
		dim: 0.66, later: 0.5, blur: 2, cover: 14, scrim: 0.62,
	},
	{
		// The next line, at 0.88 of dim (internal/ripple), is as faint as the
		// words to come, so that its words don't change as it becomes the one
		// sung. The lines lie about twice their size apart.
		id:     settings.LyricStyleGlass,
		family: faceInter, weight: 700, size: 3, leading: 1.1, room: 0.4,
		dim: 0.34, later: 0.3, strong: lyricInks{dim: 0.52, later: 0.46}, blur: 6, cover: 14, scrim: 0.08, clear: true,
	},
}

// title is the name of the style, and about says what it looks like, in
// the language shown: what Settings and the command palette call it.
func (st lyricStyle) title() string {
	switch st.id {
	case settings.LyricStyleGlow:
		return locales.LyricsStyleGlow()
	case settings.LyricStyleFocus:
		return locales.LyricsStyleFocus()
	case settings.LyricStyleSimple:
		return locales.LyricsStyleSimple()
	case settings.LyricStyleBold:
		return locales.LyricsStyleBold()
	case settings.LyricStyleCalm:
		return locales.LyricsStyleCalm()
	case settings.LyricStyleGlass:
		return locales.LyricsStyleGlass()
	}
	return locales.LyricsStyleSpotlight()
}

func (st lyricStyle) about() string {
	switch st.id {
	case settings.LyricStyleGlow:
		return locales.LyricsStyleGlowAbout()
	case settings.LyricStyleFocus:
		return locales.LyricsStyleFocusAbout()
	case settings.LyricStyleSimple:
		return locales.LyricsStyleSimpleAbout()
	case settings.LyricStyleBold:
		return locales.LyricsStyleBoldAbout()
	case settings.LyricStyleCalm:
		return locales.LyricsStyleCalmAbout()
	case settings.LyricStyleGlass:
		return locales.LyricsStyleGlassAbout()
	}
	return locales.LyricsStyleSpotlightAbout()
}

// lyricStyleOf is the style with the id, or the first, for one it doesn't
// know.
func lyricStyleOf(id settings.LyricStyle) lyricStyle {
	if i := slices.IndexFunc(lyricStyles, func(st lyricStyle) bool { return st.id == id }); i >= 0 {
		return lyricStyles[i]
	}
	return lyricStyles[0]
}

// in is st as it shows while the computer asks for more contrast, for a
// contrast that is set.
func (st lyricStyle) in(contrast bool) lyricStyle {
	if contrast && st.strong != (lyricInks{}) {
		st.dim, st.later = st.strong.dim, st.strong.later
	}
	return st
}

// vocalsLater is the ink of the background vocals to come, in the line sung:
// the stage's quieter one, or that of the words to come in a style that
// keeps those fainter than the others do.
func (st lyricStyle) vocalsLater() mygostyle.Color {
	if st.strong != (lyricInks{}) {
		return stageInk.Alpha(st.later)
	}
	return stageDim
}

// depthAt is how the line looks that lies dist lines after the one sung, or
// before it for a dist below 0: whole for the line sung, and the rest smaller
// and fainter the farther they lie, and, unless flat, more blurred.
func (st lyricStyle) depthAt(dist int, flat bool) lineFade {
	if dist == 0 {
		return lineFade{opacity: 1, scale: 1}
	}
	opacity, blur := ripple.Depth(dist)
	if flat {
		blur = 0
	}
	return lineFade{opacity: st.dim * opacity, blur: st.blur * blur, scale: ripple.Waiting}
}
