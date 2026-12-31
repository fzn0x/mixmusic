package main

import (
	"image/color"
	"slices"
	"strings"

	mygostyle "github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colors"
	"github.com/fzn0x/mixmusic/internal/ripple"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// Themes' styles of the full-screen lyrics (#1626): a theme whose theme.json
// has a "lyrics" part adds a style of the lyrics, under its own name, which
// the listener may choose with any theme of the app. It is the first of
// MixMusic's own, Spotlight, with what the part sets, each kept in its bounds.
// The listener's own face for lyrics, their Lyrics size and the high contrast
// form go over it, as over MixMusic's own styles, and so does reduced motion.

// themeLyricStyles are the styles of the lyrics of themes, those whose
// manifest has a lyrics part, by their names.
func themeLyricStyles(themes []addons.Theme) []lyricStyle {
	var out []lyricStyle
	for _, th := range themes {
		if th.Lyrics != nil {
			out = append(out, themeLyricStyle(th))
		}
	}
	slices.SortStableFunc(out, func(a, b lyricStyle) int { return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)) })
	return out
}

// themeLyricStyle is the style of the lyrics of th, which has a lyrics part:
// Spotlight with what the part sets. A colour sung too dark to read on a dark
// cover is left out, for Sung or the stage's ink, and the ground darkens as far
// as the others need to read on a white one (addons.Shade).
func themeLyricStyle(th addons.Theme) lyricStyle {
	l := *th.Lyrics
	st := lyricStyles[0]
	st.id, st.theme, st.name, st.about = settings.ThemeLyricStyle(th.ID), th.ID, th.Name, th.Description
	if st.about == "" {
		st.about = themeBy(th)
	}
	// On a phone, a tablet or a TV, MixMusic's face, as the theme's text has
	// (themeFaces). Elsewhere the first family of the list the computer has,
	// or its own font for a list that ends with system-ui or sans-serif ("").
	if l.Font != "" && !onPhone {
		st.family = fontFamily(l.Font)
	}
	if l.Weight != 0 {
		st.weight = int(addons.LyricsWeight.Clamp(float64(l.Weight)))
	}
	if l.Size != 0 {
		st.size = float32(addons.LyricsSize.Clamp(l.Size))
	}
	if l.LineHeight != 0 {
		st.leading = float32(addons.LyricsLineHeight.Clamp(l.LineHeight))
	}
	for _, n := range []struct {
		v   *float64
		b   addons.Bound
		dst *float32
	}{{l.Fade, addons.LyricsFade, &st.dim}, {l.Blur, addons.LyricsBlur, &st.blur}, {l.Glow, addons.LyricsGlow, &st.glow}, {l.Cover, addons.LyricsCover, &st.cover}} {
		if n.v != nil {
			*n.dst = float32(n.b.Clamp(*n.v))
		}
	}
	// The words to come are as faint as the next line is, so that its words
	// don't change as it becomes the one sung, as in MixMusic's own styles.
	next, _ := ripple.Depth(1)
	st.later = st.dim * next
	// How the ground moves, the lines not sung show, and each word moves
	// (#1632): calm, in bounds, and still where the system asks for less
	// motion, as MixMusic's own.
	if g := l.Ground; g != nil {
		if g.Moving != nil {
			st.still = !*g.Moving
		}
		if g.Speed != nil {
			st.pace = float32(addons.LyricsSpeed.Clamp(*g.Speed))
		}
		if g.Warp != nil {
			st.calm = 1 - float32(addons.LyricsWarp.Clamp(*g.Warp))
		}
		if g.Saturation != nil {
			st.vivid = float32(addons.LyricsSaturation.Clamp(*g.Saturation)) - 1
		}
	}
	if l.Rest != nil {
		st.rest = float32(addons.LyricsRest.Clamp(*l.Rest))
	}
	switch l.Motion {
	case "none":
		st.motion = motionNone
	case "wave":
		st.motion = motionWave
	case "dip":
		st.motion = motionDip
	}
	inks := slices.Clone(addons.StageInks)
	sung := func(c string) mygostyle.Color {
		parsed, ok := colors.Parse(c)
		if c == "" || !ok || !addons.Reads(parsed, addons.LyricsShade.Max) {
			return mygostyle.Color{}
		}
		inks = append(inks, parsed)
		return styleColor(parsed)
	}
	st.ink = sung(l.Sung)
	if sg := l.Singers; sg != nil {
		st.voices = [3]mygostyle.Color{sung(sg.First), sung(sg.Second), sung(sg.Together)}
	}
	if c, ok := colors.Parse(l.Unsung); l.Unsung != "" && ok {
		st.unsung = styleColor(c)
	}
	shade := float64(st.scrim)
	if l.Shade != nil {
		shade = *l.Shade
	}
	shade, _ = addons.Shade(shade, inks...)
	st.scrim = float32(shade)
	return st
}

// styleColor is c as MyGo takes it.
func styleColor(c color.NRGBA) mygostyle.Color {
	return mygostyle.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// lyricStyles are the styles of the full-screen lyrics there are: MixMusic's
// own, in the order of settings.LyricStyles, then the themes', by their names.
func (k *look) lyricStyles() []lyricStyle {
	return append(slices.Clip(lyricStyles), k.themeLyrics...)
}

// lyricStyleOf is the style with the id: of a theme installed, or MixMusic's
// own (lyricStyleOf), the first for one neither has, as a theme's that went.
func (k *look) lyricStyleOf(id settings.LyricStyle) lyricStyle {
	if i := slices.IndexFunc(k.themeLyrics, func(st lyricStyle) bool { return st.id == id }); i >= 0 {
		return k.themeLyrics[i]
	}
	return lyricStyleOf(id)
}
