package main

import (
	"slices"

	mygostyle "github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/coverwash"
	"github.com/fzn0x/mixmusic/internal/ripple"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// lyricStyle is how the full-screen lyrics (lyricsstage.go) look in one
// style: what their lines are set in, how those away from the line sung
// fade and blur, and the glow of the words sung. The app's theme's colours
// don't reach them: the stage sets its own ink over the cover, but in the
// style of a theme's own, which may set the inks of the words too
// (themeLyricStyle). A style is data: the stage draws all of them the same
// way.
type lyricStyle struct {
	id settings.LyricStyle
	// theme is the theme whose style it is, "" for one of MixMusic's, and
	// name and about what Settings calls it and says of it: the theme's own
	// words, which have no others.
	theme, name, about string
	// ink is the colour of the words sung, not set for the stage's ink;
	// unsung that of the words to come and of the other lines, before they
	// fade, not set for ink, fainter for the words to come (later); voices
	// those of the words a duet's first singer sings, its second and both,
	// where the listener sets them apart, not set for ink. Only a theme's
	// style sets them: each reads on the ground of the style (scrim).
	ink, unsung mygostyle.Color
	voices      [3]mygostyle.Color
	// Only a theme's style sets these too (#1632): still has the ground stand
	// still while music plays, pace is how fast it moves, a share of its own
	// speed, 0 for 1, and calm and vivid how much less it warps and how much
	// stronger its colours are (coverwash.Look). rest is how big the lines not
	// sung are, 0 for ripple.Waiting, and motion how each word moves as it is
	// sung.
	still             bool
	pace, calm, vivid float32
	rest              float32
	motion            wordMotion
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
	// strong is set in the high contrast form (in): the lines are as strong as
	// one another but the one sung, none blurs, and no cover is under them.
	strong bool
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
		dim: 0.34, later: 0.3, blur: 6, cover: 14, scrim: 0.08, clear: true,
	},
}

// title is the name of the style, and about says what it looks like, in
// the language shown: what Settings and the command palette call it. A
// theme's style has the theme's name, and its description.
func (st lyricStyle) title() string {
	if st.theme != "" {
		return st.name
	}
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

func (st lyricStyle) description() string {
	if st.theme != "" {
		return st.about
	}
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

// in is st as it shows in the high contrast form (strongcontrast.go), for a
// strong that is set: its fainter inks read at strongText on black, and a
// theme's inks give way to the stage's.
func (st lyricStyle) in(strong bool) lyricStyle {
	if strong {
		st.strong, st.dim, st.later, st.blur, st.glow = true, 0.66, 0.66, 0, 0
		st.ink, st.unsung, st.voices = mygostyle.Color{}, mygostyle.Color{}, [3]mygostyle.Color{}
	}
	return st
}

// The voices of a duet whose singers are set apart (duetVoice): its first
// singer, its second, and them together. noVoice is a line of no one's.
const (
	noVoice = iota
	firstVoice
	secondVoice
	bothVoices
)

// sung is the ink of the words sung in the voice, noVoice for a line of no
// one's.
func (st lyricStyle) sung(voice int) mygostyle.Color {
	if voice > noVoice && voice <= len(st.voices) && st.voices[voice-1].IsSet() {
		return st.voices[voice-1]
	}
	if st.ink.IsSet() {
		return st.ink
	}
	return stageInk
}

// laterInk is the ink of the words to come of the line sung in the voice: as
// faint as the next line, so that its words don't change as it becomes the
// one sung.
func (st lyricStyle) laterInk(voice int) mygostyle.Color {
	return st.restInk(voice).Alpha(st.later)
}

// restInk is the ink of a line in the voice that isn't sung, before it fades
// by its distance from the line sung.
func (st lyricStyle) restInk(voice int) mygostyle.Color {
	if st.unsung.IsSet() {
		return st.unsung
	}
	return st.sung(voice)
}

// vocalsLater is the ink of the background vocals to come, in the line sung:
// the stage's quieter one, or that of the words to come in a style that
// keeps those fainter than the others do.
func (st lyricStyle) vocalsLater() mygostyle.Color {
	if st.clear || st.strong {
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
	if st.strong {
		opacity = 1
	}
	if flat {
		blur = 0
	}
	return lineFade{opacity: st.dim * opacity, blur: st.blur * blur, scale: st.restScale()}
}

// restScale is how big the lines not sung are, a share of the line sung's size.
func (st lyricStyle) restScale() float32 {
	if st.rest > 0 {
		return st.rest
	}
	return ripple.Waiting
}

// groundLook is what the style's ground lays over the cover, but for its edge.
func (st lyricStyle) groundLook() coverwash.Look {
	return coverwash.Look{Scrim: st.scrim, Foot: st.foot(), Calm: st.calm, Vivid: st.vivid}
}
