package settings

import "strings"

// The floating lyrics' text sizes (FloatingLyricsSize), in pixels at 100%:
// the least, the largest, the step the settings and the strip's buttons
// move it by, and the size of a new install.
const (
	MinFloatingLyricsSize     = 16
	MaxFloatingLyricsSize     = 64
	FloatingLyricsSizeStep    = 2
	DefaultFloatingLyricsSize = 32
)

// MinFloatingLyricsOpacity is the faintest the floating lyrics' words go,
// in percent: fainter, they would be lost over what is under them.
const MinFloatingLyricsOpacity = 40

// FloatingLyricsOpacityStep is the step of the opacities of the floating
// lyrics' words and of their backdrop, in percent.
const FloatingLyricsOpacityStep = 10

// FloatingLyricsWhite is the floating lyrics' words sung in white
// (FloatingLyricsColor).
const FloatingLyricsWhite = "white"

// cleanFloatingSize is the size n of the floating lyrics' text, in their
// range, at its nearest step.
func cleanFloatingSize(n int) int {
	n = min(max(n, MinFloatingLyricsSize), MaxFloatingLyricsSize)
	return MinFloatingLyricsSize + (n-MinFloatingLyricsSize+FloatingLyricsSizeStep/2)/FloatingLyricsSizeStep*FloatingLyricsSizeStep
}

// cleanPercent is the opacity n, in percent, from least to 100, at its
// nearest step.
func cleanPercent(n, least int) int {
	n = min(max(n, least), 100)
	return (n + FloatingLyricsOpacityStep/2) / FloatingLyricsOpacityStep * FloatingLyricsOpacityStep
}

// cleanFloatingColor is the colour c of the words sung, in lower case: ""
// for the accent, in place of one that isn't a colour.
func cleanFloatingColor(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == FloatingLyricsWhite || colorRe.MatchString(c) {
		return c
	}
	return ""
}
