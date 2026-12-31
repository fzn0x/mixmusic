package main

import (
	"image/color"
	"slices"
	"strings"

	mygostyle "github.com/egoist/mygo/style"

	"github.com/fzn0x/mixmusic/internal/addons"
	"github.com/fzn0x/mixmusic/internal/colors"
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
// cover is left out, for the stage's ink, and the ground darkens as far as the
// others need to read on a white one (addons.Ground).
func themeLyricStyle(th addons.Theme) lyricStyle {
	l := *th.Lyrics
	st := lyricStyles[0]
	st.id, st.theme, st.name, st.about = settings.ThemeLyricStyle(th.ID), th.ID, th.Name, th.Description
	if st.about == "" {
		st.about = th.Author
	}
	// On a phone, a tablet or a TV, MixMusic's face, as the theme's text has
	// (themeFaces).
	if l.Font != "" && !onPhone {
		if f := fontFamily(l.Font); f != "" {
			st.family = f
		}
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
	inks := slices.Clone(addons.StageInks)
	sung := func(c string) mygostyle.Color {
		parsed, ok := colors.Parse(c)
		if c == "" || !ok || !addons.Reads(parsed, addons.LyricsGround.Max) {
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
	ground := float64(st.scrim)
	if l.Ground != nil {
		ground = *l.Ground
	}
	g, _ := addons.Ground(ground, inks...)
	st.scrim = float32(g)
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
