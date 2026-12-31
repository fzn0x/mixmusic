package main

import (
	"image/color"
	"runtime"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// look is how the interface looks: a theme's tokens, which themes keep in
// the native interface, and the design's measures, scaled by the text
// size and the density of the settings.
type look struct {
	theme ui.Theme
	dark  bool
	// systemDark is the computer's appearance, which the themes that
	// follow it go by, or the hours' where they go by the time of day.
	systemDark bool

	bg, surface, surface2, surface3, border style.Color
	text, muted, accent, accentText         style.Color
	danger, success, youtube, spotify       style.Color
	tiles                                   [4]style.Color
	tileText                                style.Color
	// themeAccent is the accent of the theme, or of the colour file, which
	// the user's and the artwork's replace.
	themeAccent style.Color
	// accentRaw and accentTextRaw are the accent's colours, where accent and
	// accentText are the theme palette's, which follow it (tokenAccent): for
	// what mixes them, as the palette's blend as black.
	accentRaw, accentTextRaw style.Color
	// The tints derived from the tokens.
	hover, press, rule, outline, scrim style.Color
	// raised is the face of the menus that float over the page: surface-2
	// over the ground, solid where the theme's surfaces show the page
	// through, as Aurora's glass does.
	raised style.Color

	// pane is the tint of the glass of the Glass layout, and of the dialogs
	// of a theme of glass panes (glass.go).
	pane style.Color

	// radiusMd rounds the menus the app draws.
	radius, radiusMd, radiusSm float32

	body, display string
	scale         float32
	leading       float32 // how many times its size a line is tall (lineOf)
	compact       bool
	// strong is set in the high contrast form (strongcontrast.go), and line is
	// how wide its borders are, in DIPs.
	strong bool
	line   float32
	// phone is set while the main window takes the phone's layout, whose
	// measures layoutOf gives (#889).
	phone bool
	// fx are the effects of the built-in themes.
	fx effects

	// The shell's measures; rail is the unfolded rail's width, gap the gap
	// between covers, and cover their size on the shelves.
	row, rail, panel, player, gutter float32
	gap, cover                       float32
	// The layout tokens' styles (layout.go): pill rounds buttons, chips
	// and the search box fully; tonal fills controls rather than outlining
	// them; cards sets covers in filled cards; floating floats the player
	// bar over the window's foot.
	//
	// glass has the panels translucent over one ground (glass.go), and margin
	// is the room around the player bar where it floats.
	pill, tonal, cards, floating, glass bool

	margin float32
	// lens is the glass of the panes in the Glass layout.
	lens     lens
	headings headingStyle
	motion   motionStyle
	// selected fills what is chosen, as the current page and the track
	// that plays, and selectedText and selectedSub ink it: the accent, or,
	// with tonal controls, a quieter fill. tonalFill fills the secondary
	// buttons of tonal controls, and tonalInk inks them.
	selected, selectedText, selectedSub style.Color
	tonalFill, tonalInk                 style.Color
	// lowered are the words the light headings lowered, by the words.
	lowered map[string]string
	// capped are the labels the other styles capitalised, by the labels.
	capped map[string]string
	// lyrics is the face the user chose for lyrics, "" for none (lyricsFace,
	// lyricStyle).
	lyrics string
	// themeLyrics are the styles of the full-screen lyrics of the themes
	// installed (themeLyricStyles).
	themeLyrics []lyricStyle
}

// fallbackTheme is the Mix theme's tokens, for a theme that lacks some.
var fallbackTheme = map[string]string{
	"bg": "#000000", "surface": "#0b0b0b", "surface-2": "#181818", "surface-3": "#272727",
	"border": "rgba(255, 255, 255, 0.16)", "text": "#ffffff", "text-muted": "#a3a3a3",
	"accent": "#00bde3", "accent-text": "#000000", "danger": "#ff5a4f", "success": "#a4e600",
	"youtube": "#ff4040", "spotify": "#1ed760", "tile-1": "#00bde3", "tile-2": "#e6007e",
	"tile-3": "#a4e600", "tile-4": "#ffb000", "tile-text": "#000000",
}

// newLook is the look of the active theme of s, among themes, in the
// layout design of s; dark tells whether the computer is in dark mode,
// for themes that follow it, and artwork is the colour of the artwork
// playing, "" for none. While the settings take the colours from a file,
// file's colours replace the theme's, which keeps its type, corners and
// effects. A contrast of ContrastHigh gives it its high contrast form: whether
// the system asks for one is the caller's to tell.
func newLook(s settings.Settings, themes []addons.Theme, dark bool, artwork string, file colorfile.Colors) look {
	design := designOf(s.Layout)
	id := s.ActiveTheme(dark)
	var th addons.Theme
	for _, t := range themes {
		if t.ID == id {
			th = t
			break
		}
	}
	mode := "dark"
	if th.ID != "" && th.Scheme == "light" {
		mode = "light"
	}
	var fromFile map[string]color.NRGBA
	fileDark := false
	if s.ColorSource != settings.ColorsTheme {
		fromFile, fileDark = fileTokens(file, mode)
	}
	var fx effects
	if th.Builtin {
		fx = themeEffects(th, s.ThemeOptions[th.ID])
	}
	if onPhone {
		fx = phoneEffects(fx)
	}
	strong := s.Contrast == settings.ContrastHigh
	if strong {
		fx = strongEffects(fx)
	}
	// The accent: the artwork's, the user's, or the theme's.
	pick := s.Accent
	if s.DynamicAccent && artwork != "" {
		pick = artwork
	}
	// The Material themes make all their colours of it, as their seed,
	// unless a colour file gives the colours.
	var mat *materialColors
	if fx.material && fromFile == nil {
		seed := materialSeed
		if a, ok := parseColor(pick); ok && pick != "" {
			seed = a
		}
		mat = materialOf(seed, mode == "dark")
	}
	themeTok := func(name string) color.NRGBA {
		if c, ok := mat.token(name); ok {
			return c
		}
		if c, ok := parseColor(th.Colors[name]); ok {
			return c
		}
		c, _ := parseColor(fallbackTheme[name])
		return c
	}
	tok := func(name string) color.NRGBA {
		c, ok := fromFile[name]
		if !ok {
			return themeTok(name)
		}
		// The theme's glass, as Aurora's and Glasshouse's surfaces, which
		// show the lights of its ground through, stays glass, which shows
		// the file's colour over the ground.
		if t := themeTok(name); t.A < 255 && (name == "surface" || name == "surface-2" || name == "surface-3") {
			ground := fromFile["bg"]
			return glassOf(over(c, ground), ground, t.A)
		}
		return c
	}
	p := paletteOf(tok)
	p.bg.A = 255
	whiteTiles := th.Builtin && th.ID == "mix" && optionValue(th, s.ThemeOptions[th.ID], "white-tiles") == "true"
	if whiteTiles {
		// Classic white ink on tiles, for those who prefer it to contrast.
		p.tileText = white
	}
	if fromFile != nil {
		p.keepReadable(whiteTiles)
	}
	var (
		panes lens
		worst color.NRGBA
	)
	switch {
	case strong:
		worst = p.strengthen(whiteTiles)
	case design.glass:
		panes, worst = p.glassSurfaces(luminance(p.bg) < luminance(p.text))
	}
	bg, text := p.bg, p.text
	k := look{dark: mode == "dark", systemDark: dark, line: 1, scale: float32(s.FontScale), compact: s.Density == settings.DensityCompact}
	if fromFile != nil {
		k.dark = fileDark
	}
	k.themeAccent = col(p.accent)
	// Other themes take the accent as it reads on the ground: at 3:1, or,
	// in the layouts of tonal controls, which set it as small text on
	// their fills, at 4.5:1 on the panels' surface, which has less
	// contrast with it.
	surface := over(p.surface, bg)
	if a, ok := parseColor(pick); ok && pick != "" && mat == nil {
		switch {
		case strong:
			a = readableAt(a, worst, strongText)
		case design.tonal:
			a = readableAt(a, surface, 4.5)
		default:
			a = readableOn(a, bg)
		}
		p.accent, p.accentText = a, inkOn(a)
	} else if design.tonal && mat == nil && !strong {
		// The theme's own accent too, or the colour file's, chosen for
		// the ground.
		if a := readableAt(p.accent, surface, 4.5); a != p.accent {
			p.accent, p.accentText = a, inkOn(a)
		}
	}
	if design.glass && !strong {
		// The accent's words lie on the cover's colours.
		if a := readableAt(p.accent, worst, 4.5); a != p.accent {
			p.accent, p.accentText = a, inkOn(a)
		}
	}
	accent := p.accent
	if k.scale <= 0 {
		k.scale = 1
	}
	k.bg, k.surface, k.surface2, k.surface3 = col(bg), col(p.surface), col(p.surface2), col(p.surface3)
	k.border, k.text, k.muted = col(p.border), col(text), col(p.muted)
	k.accent, k.accentText = col(accent), col(p.accentText)
	k.danger, k.success, k.youtube, k.spotify = col(p.danger), col(p.success), col(p.youtube), col(p.spotify)
	for i := range k.tiles {
		k.tiles[i] = col(p.tiles[i])
	}
	k.tileText = col(p.tileText)
	k.fx = fx
	k.hover = col(alpha(text, 0.07))
	k.press = col(alpha(text, 0.13))
	k.rule = col(alpha(accent, 0.45))
	k.outline = col(alpha(text, 0.85))
	k.scrim = col(alpha(bg, 0.72))
	k.raised = col(over(p.surface2, bg))
	k.pane = col(glassTint(over(p.surface2, bg), over(text, bg), over(p.muted, bg)))
	if strong {
		k.hover, k.press, k.rule, k.outline = col(alpha(text, 0.1)), col(alpha(text, 0.17)), k.accent, k.text
		k.scrim = k.bg
	}
	if k.lens = panes; !design.glass {
		// The dialogs of the Glass Dark theme are panes in every layout.
		k.lens = lensOf(over(text, bg), over(p.muted, bg), k.dark)
	}
	k.radius = cssLength(th.Radius)
	k.body, k.display = themeFaces(th)
	// The typeface the user chose, apart for the text and the titles, in
	// place of the theme's (typeface.go).
	if f := chosenFace(s.TextFont); f != "" {
		k.body = f
	}
	if f := chosenFace(s.TitleFont); f != "" {
		k.display = f
	}
	k.lyrics = chosenFace(s.LyricsFont)
	k.themeLyrics = themeLyricStyles(themes)
	k.layoutOf(design)
	if strong {
		k.strengthenLayout()
	}
	k.selected, k.selectedText, k.selectedSub = k.accent, k.accentText, k.accentText.Alpha(0.78)
	k.tonalFill, k.tonalInk = col(over(p.surface3, bg)), k.text
	switch {
	case strong:
		// What is chosen is a block of the accent in every layout.
		k.selectedSub = k.accentText
	case k.glass:
		onDark := luminance(bg) < luminance(text)
		k.tonalFill = col(p.glassTonal(onDark))
		fill, ink, sub := p.glassChosen(onDark)
		k.selected, k.selectedText, k.selectedSub = col(fill), col(ink), col(sub)
	case k.tonal && mat != nil:
		// Material's secondary container.
		k.selected, k.selectedText, k.selectedSub = col(mat.selected), col(mat.selectedText), col(mat.selectedText)
		k.tonalFill, k.tonalInk = k.selected, k.selectedText
	case k.tonal:
		// The highest surface, with the accent's ink and the muted text's,
		// as they read there.
		k.selected = k.tonalFill
		k.selectedText = col(readableAt(nrgba(k.accent), nrgba(k.tonalFill), 4.5))
		k.selectedSub = col(readableAt(nrgba(k.muted), nrgba(k.tonalFill), 4.5))
	}

	t := *ui.DarkTheme()
	if !k.dark {
		t = *ui.LightTheme()
	}
	t.Dark = k.dark
	t.Background, t.Surface = k.bg, k.surface
	t.SurfaceHover, t.SurfacePressed = col(over(alpha(text, 0.07), bg)), col(over(alpha(text, 0.13), bg))
	t.Border, t.Text, t.TextMuted = k.border, k.text, k.muted
	t.Accent, t.AccentText = k.accent, k.accentText
	// The sliders and switches keep the accent while another window is in
	// front, as the rest of MixMusic does: MyGo fades its widgets' to gray
	// there.
	t.InactiveAccent = t.Accent
	t.AccentHover = col(mix(accent, text, 0.14))
	t.AccentPressed = col(mix(accent, bg, 0.14))
	t.Danger, t.Success, t.Warning = k.danger, k.success, k.tiles[3]
	if k.tonal {
		// The ink of what is chosen, which follows the accent: MixMusic
		// shows nothing of MyGo's that draws a warning's colour, so the
		// palette carries the ink in its place, and it changes without the
		// window made again (tokenAccent).
		t.Warning = k.selectedText
	}
	t.Selection, t.Focus = col(alpha(accent, 0.35)), k.accent
	// Toasts are inverted, an ink block with ground-coloured text.
	t.Inverse, t.InverseText = k.text, k.bg
	// The text's ink, seen through, shows on whatever the text reads on, a
	// cover too.
	t.Scrollbar = col(alpha(text, 0.35))
	t.Radius = k.radiusSm
	t.FontSize = k.size(0.9375)
	t.Font = k.body
	if strong {
		// The text's own ink, wherever the focus is.
		t.Focus, t.FocusRingWidth, t.FocusRingOffset, t.Scrollbar = k.text, strongRing, 2, k.text
		t.BorderStrong = k.border
		t.DisabledOpacity = strongDisabled
	}
	if television() {
		// The focus a remote moves shows from across the room (#1014).
		t.FocusRingWidth, t.FocusRingOffset = tvFocusRing, tvFocusRing/2
	}
	k.theme = t
	return k
}

// faint is the text's ink at a, from 0 to 1, or at as much more as it takes
// to read at ratio on the ground, as in the light themes: for the page
// titles not chosen, which are large and need 3:1, and their counts, which
// need 4.5:1.
func (k *look) faint(a, ratio float64) style.Color {
	grounds := []style.Color{k.bg}
	if k.strong {
		// A panel and a card are apart from the page then, and hold such text too.
		ratio, grounds = strongText, append(grounds, k.surface, k.surface2, k.surface3)
	}
	text := nrgba(k.text)
	for _, g := range grounds {
		bg := nrgba(g)
		for a < 1 && contrast(over(alpha(text, a), bg), bg) < ratio {
			a += 0.02
		}
	}
	return col(alpha(text, min(a, 1)))
}

// size is rem rem of text, scaled by the text size.
func (k *look) size(rem float32) float32 { return rem * 16 * k.scale }

// heads is the scale of headings, which are large already: over 130% they grow
// less than the text, as a phone's own do, so that their words fit.
func (k *look) heads() float32 { return min(k.scale, 1.3+0.4*(k.scale-1.3)) }

// headSize is size of what is large already, as a heading (heads).
func (k *look) headSize(rem float32) float32 { return k.size(rem) * k.heads() / k.scale }

// The type scale.
func (k *look) bodySize() float32     { return k.size(0.9375) }
func (k *look) smallSize() float32    { return k.size(0.8125) }
func (k *look) captionSize() float32  { return k.size(0.75) }
func (k *look) subtitleSize() float32 { return 1.375 * 16 * k.heads() }
func (k *look) titleSize() float32    { return 2.125 * 16 * k.heads() }
func (k *look) pivotSize() float32    { return 1.75 * 16 * k.heads() }

// tile is the colour of the tile of tone i, which rotate.
func (k *look) tile(i int) style.Color { return k.tiles[((i%4)+4)%4] }

func col(c color.NRGBA) style.Color { return style.RGBA(c.R, c.G, c.B, float32(c.A)/255) }

// cssLength reads a length in pixels, as "12px", "0.75rem" or "0", a rem
// or an em being 16 pixels.
func cssLength(s string) float32 {
	s, unit := strings.TrimSpace(s), float64(1)
	for _, u := range []string{"rem", "em"} {
		if strings.HasSuffix(s, u) {
			s, unit = strings.TrimSuffix(s, u), 16
			break
		}
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 32)
	if err != nil || v < 0 {
		return 0
	}
	return float32(v * unit)
}

// themeFaces are the faces of the text and of the titles in theme th: its
// own on a computer, MixMusic's on a phone, a tablet or a TV, whatever the
// theme names. Each face has widths of its own, and a screen as narrow as a
// phone's has no room to spare for them: buttons wrapped in one theme and
// not in the next, and titles were cut at other letters (#1572).
func themeFaces(th addons.Theme) (body, display string) {
	if onPhone {
		return face, face
	}
	body = fontFamily(th.Fonts.Body)
	if th.Fonts.Display == "" {
		return body, body
	}
	return body, fontFamily(th.Fonts.Display)
}

// fontFamily picks the first family of a CSS font stack that MixMusic or
// the system has, or the system's font.
func fontFamily(stack string) string {
	have := map[string]bool{}
	for _, f := range ui.FontFamilies() {
		have[strings.ToLower(f.Name)] = true
	}
	for _, name := range strings.Split(stack, ",") {
		name = strings.Trim(strings.TrimSpace(name), `'"`)
		switch strings.ToLower(name) {
		case "":
			continue
		case "selawik":
			return face
		case "system-ui", "sans-serif", "-apple-system":
			return ""
		case "monospace", "ui-monospace":
			return monospace()
		}
		if have[strings.ToLower(name)] {
			return name
		}
	}
	if stack == "" {
		return face
	}
	return ""
}

// monospace is the system's monospaced family.
func monospace() string {
	switch runtime.GOOS {
	case "windows":
		return "Consolas"
	case "darwin":
		return "Menlo"
	}
	return "DejaVu Sans Mono"
}
