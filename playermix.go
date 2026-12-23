package main

// Automix on screen (#551): the seek bars mark where the song that plays
// blends into the next once both are measured (seekparts.go), the last 16
// beats before it count down beside the time on the player bar, and Track
// info of the song that plays tells its tempo and how it blends into the
// next, or why the blend is plainer: a loop mix, and its bars (#653), and
// how far Match keys moves its pitch.

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// automixOf returns how the current entry of st blends into the next,
// while Automix plans it.
func automixOf(st player.State) (player.Mix, bool) {
	cur, ok := st.Current()
	if !ok || st.Mix == nil || st.Mix.UID != cur.UID || st.Mix.Why == automix.AutomixOff {
		return player.Mix{}, false
	}
	return *st.Mix, true
}

// automixMark returns where the current entry of st blends into the next,
// once both songs are measured, for the seek bars: 0 for nowhere.
func automixMark(st player.State) time.Duration {
	if m, ok := automixOf(st); ok && m.Measured && !st.Live {
		return m.Out
	}
	return 0
}

// automixCountdown shows how many beats are left before the song that
// plays blends into the next, beside the time of the player bar, through
// the last 16.
func (s *shell) automixCountdown() {
	m, ok := automixOf(s.st)
	if !ok || s.seeking {
		return
	}
	n := m.Countdown(s.st.Position)
	if n <= 0 {
		return
	}
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(strconv.Itoa(n)).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.FontFeatures("tnum"), style.Width(22), style.TextAlign(style.End)).Tooltip(locales.PlayerMixCountdown(n))
}

// automixRows are the rows of Track info of t, while it plays, of its
// tempo and how it blends into the next song, as Automix plans it: none
// for another track, or while Automix is off.
func (s *shell) automixRows(t media.Track) []infoRow {
	cur, ok := s.st.Current()
	m, planned := automixOf(s.st)
	if !ok || !planned || cur.Track.ID != t.ID {
		return nil
	}
	var rows []infoRow
	if m.Tempo > 0 {
		rows = append(rows, infoRow{locales.TrackInfoTempo(), locales.TrackInfoTempoValue(int(m.Tempo + 0.5)), false})
	}
	rows = append(rows, infoRow{locales.TrackInfoMix(), automixLine(m), false})
	if why := automixWhy(m.Why); why != "" {
		rows = append(rows, infoRow{"", why, false})
	}
	if m.Shift != 0 {
		rows = append(rows, infoRow{"", automixKeys(m.Shift), false})
	}
	return rows
}

// automixKeys says how far Match keys moves the pitch of the song that
// plays as it blends, by semitones, up when above 0.
func automixKeys(semitones int) string {
	if semitones < 0 {
		return locales.TrackInfoMixKeys("down", -semitones)
	}
	return locales.TrackInfoMixKeys("up", semitones)
}

// automixLine says how m's song blends into the next.
func automixLine(m player.Mix) string {
	at := clock(m.Out)
	switch {
	case m.Kind == automix.Loops:
		return locales.TrackInfoMixLoops(at, m.Loop.Bars, m.Bars())
	case m.Kind == automix.Matched:
		return locales.TrackInfoMixMatched(at, m.Bars())
	case m.Kind == automix.OnBeat:
		return locales.TrackInfoMixOnBeat(at)
	}
	return locales.TrackInfoMixFade(at, max(1, int(m.Fade.Round(time.Second)/time.Second)))
}

// automixWhy says why a blend is no more than it is: "" when nothing held
// it back.
func automixWhy(why automix.Why) string {
	switch why {
	case automix.Unmeasured:
		return locales.TrackInfoMixWhyUnmeasured()
	case automix.Short:
		return locales.TrackInfoMixWhyShort()
	case automix.NoBeats:
		return locales.TrackInfoMixWhyNoBeats()
	case automix.UnclearBeats:
		return locales.TrackInfoMixWhyUnclear()
	case automix.TempoApart:
		return locales.TrackInfoMixWhyApart()
	case automix.NoRoom:
		return locales.TrackInfoMixWhyNoRoom()
	}
	return ""
}
