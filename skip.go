package main

// Skips (#647): while an episode plays, back and forward buttons that show
// their seconds sit beside Previous and Next, in the player bar, the mini
// player and the player around the notch, and the arrow keys and the
// command palette's Back and Forward move by the same seconds, those of
// Settings › Playback › Speed. Songs move by settings.SongSkip.

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The arcs of the skip buttons' icons, on icons' 24-unit grid: a circle
// open at its top, whose arrow points back, or ahead, around a number of
// seconds.
const (
	skipBackArc    = "M4.5 12A7.5 7.5 0 1 0 12 4.5M14.5 2 12 4.5l2.5 2.5"
	skipForwardArc = "M19.5 12A7.5 7.5 0 1 1 12 4.5M9.5 2 12 4.5 9.5 7"
)

// skipDigits are the digits of the seconds inside the circle, as lines in
// a cell skipDigitW wide and skipDigitH high, from its top left: those of
// settings.SkipChoices and settings.SongSkip. Lines draw them, as the
// icons are drawn, rather than text, which an icon doesn't hold.
var skipDigits = map[rune]string{
	'0': "M0 0h3.6v6.4H0z",
	'1': "M0.7 1.3 2 0v6.4",
	'3': "M0 0h3.6v6.4H0M0.9 3.2h2.7",
	'5': "M3.6 0H0v3.2h3.6v3.2H0",
	'6': "M3.6 0H0v6.4h3.6V3.2H0",
}

// The cell of a digit, and the room between two.
const (
	skipDigitW, skipDigitH, skipDigitGap = 3.6, 6.4, 1.2
)

// skipNumber returns the path of seconds' digits, centred in the circle.
func skipNumber(seconds int) string {
	digits := []rune(strconv.Itoa(seconds))
	w := float64(len(digits))*skipDigitW + float64(len(digits)-1)*skipDigitGap
	x, y := 12-w/2, 12-skipDigitH/2
	var b strings.Builder
	for _, d := range digits {
		b.WriteString(`<path transform="translate(` + strconv.FormatFloat(x, 'f', 2, 64) + " " + strconv.FormatFloat(y, 'f', 2, 64) +
			`)" stroke-width="1.3" d="` + skipDigits[d] + `"/>`)
		x += skipDigitW + skipDigitGap
	}
	return b.String()
}

// skipIconName names the icon of a skip button of seconds: back, or
// forward.
func skipIconName(forward bool, seconds int) string {
	if forward {
		return "skipForward" + strconv.Itoa(seconds)
	}
	return "skipBack" + strconv.Itoa(seconds)
}

// The skip buttons' icons join icons, one for each way and each of
// settings.SkipChoices and settings.SongSkip, drawn as icons draws its
// lines, with the seconds in the circle.
func init() {
	for _, forward := range []bool{false, true} {
		arc := skipBackArc
		if forward {
			arc = skipForwardArc
		}
		for _, seconds := range append([]int{settings.SongSkip}, settings.SkipChoices...) {
			icons[skipIconName(forward, seconds)] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="square" stroke-linejoin="miter"><path d="` +
				arc + `"/>` + skipNumber(seconds) + `</svg>`))
		}
	}
}

// skipSeconds returns how far what plays skips back and ahead, in
// seconds: an episode by the podcasts' skips, anything else by
// settings.SongSkip.
func (s *shell) skipSeconds() (back, forward int) {
	// The buttons follow the track and the settings.
	s.play.Get()
	s.prefs.Get()
	if cur, ok := s.st.Current(); ok && cur.Track.IsEpisode() {
		return s.set.PodcastSkip.Back, s.set.PodcastSkip.Forward
	}
	return settings.SongSkip, settings.SongSkip
}

// skipsShow reports whether the skip buttons show: while an episode plays,
// that isn't live, as nothing ahead of its live edge plays.
func (s *shell) skipsShow() bool {
	cur, ok := s.st.Current()
	return ok && cur.Track.IsEpisode() && !s.st.Live
}

// skip moves within what plays by its seconds: ahead when forward, else
// back, not before its start.
func (s *shell) skip(forward bool) {
	back, ahead := s.skipSeconds()
	to := s.st.Position - time.Duration(back)*time.Second
	if forward {
		to = s.st.Position + time.Duration(ahead)*time.Second
	}
	s.p.Seek(max(to, 0))
}

// skipLabel names the skip of what plays: back, or forward, by its
// seconds.
func (s *shell) skipLabel(forward bool) string {
	back, ahead := s.skipSeconds()
	if forward {
		return locales.CmdPlayerForwardBy(ahead)
	}
	return locales.CmdPlayerBackBy(back)
}

// skipIcon is the icon of the skip of what plays: back, or forward.
func (s *shell) skipIcon(forward bool) string {
	back, ahead := s.skipSeconds()
	if forward {
		return skipIconName(true, ahead)
	}
	return skipIconName(false, back)
}

// skipRound is a skip button of the transport, a round one size wide,
// which skips back, or forward, when clicked.
func (s *shell) skipRound(key string, forward bool, size float32) {
	s.roundLive(key, func() string { return s.skipIcon(forward) }, func() string { return s.skipLabel(forward) }, false,
		func() bool { return s.play.Get().Loading }, size, size*0.62).OnClick(func() {
		s.skip(forward)
	})
}
