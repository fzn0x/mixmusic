package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// The pitch of songs (#652): a song plays higher or lower in semitones, at
// any speed. It is a row of Settings › Playback › Speed (settings_pitch.go),
// a slider of the speed button's menu, under the speed, a submenu of the
// mini player's right-click menu, and three commands of the palette; the
// player bar tells it after the speed while it isn't 0. Episodes keep
// their own pitch, as does what Spotify's players and cast devices play,
// and a sound mood sets the pitch while one plays.

// pitchPresets are the pitches the speed button's menu and the mini
// player's submenu offer: an octave, a fifth and a fourth either way.
var pitchPresets = []float64{-12, -7, -5, 0, 5, 7, 12}

// pitchNumber writes a pitch in semitones with its sign, as +2, −7 or
// +2.35, in the language's digits.
func pitchNumber(v float64) string {
	return i18n.FormatNumber(i18n.Locale(), v, i18n.NumberOptions{MaxFractionDigits: 2, SignDisplay: i18n.SignExceptZero})
}

// pitchWords writes a pitch in semitones, as +2 semitones.
func pitchWords(v float64) string {
	if v == math.Trunc(v) {
		return locales.PitchSemitones(int(math.Abs(v)), pitchNumber(v))
	}
	return locales.PitchSemitonesFraction(pitchNumber(v))
}

// ratioLabel writes the ratio of a pitch of v semitones to a song's own,
// as 1.122×.
func ratioLabel(v float64) string {
	return strconv.FormatFloat(math.Pow(2, v/12), 'f', 3, 64) + "×"
}

// pitchDescription tells the pitch v under its row: in semitones and as a
// ratio, or a song's own.
func pitchDescription(v float64) string {
	if v == 0 {
		return locales.PitchOwn()
	}
	return locales.PitchAt(pitchWords(v), ratioLabel(v))
}

// setPitch sets the pitch of songs, which the settings keep and the player
// takes in.
func (s *shell) setPitch(v float64) {
	s.set.Pitch = settings.CleanPitch(v)
	s.save()
}

// changePitch sets the pitch of songs and tells it, as the commands do: a
// pitch that can't play what plays now tells why.
func (s *shell) changePitch(v float64) {
	s.setPitch(v)
	why := s.pitchLocked()
	var msg string
	switch p := s.set.Pitch; {
	case p == 0 && why == "":
		msg = locales.CmdPitchOwn()
	case p == 0:
		msg = locales.CmdPitchOwnWhy(why)
	case why == "":
		msg = locales.CmdPitchAt(pitchWords(p))
	default:
		msg = locales.CmdPitchAtWhy(pitchWords(p), why)
	}
	s.notes = append(s.notes, notice(msg))
}

// pitchLocked tells why the pitch set can't play what plays now, or ""
// when it can: Spotify's players and cast devices play songs as they are,
// as podcasts' episodes play, and a sound mood sets the pitch while one
// plays. A live stream takes it.
func (s *shell) pitchLocked() string {
	src := s.st.Source
	if d, ok := s.svc.Player.CastingTo(); ok && s.st.Remote {
		return locales.MoodLockedCast(d.Name)
	}
	cur, playing := s.st.Current()
	switch {
	case src != nil && src.Mode != player.ModeStream:
		return locales.MoodLockedSpotify()
	case src == nil && playing && cur.Track.Source == media.SourceSpotify && s.set.SpotifyPlays() != settings.SpotifyPlaybackMatch:
		return locales.MoodLockedSpotify()
	case playing && cur.Track.IsEpisode():
		return locales.MoodLockedEpisode()
	case s.set.SoundMood.Mood.On():
		return locales.PitchLockedMood(moodTitle(s.set.SoundMood.Mood))
	}
	return ""
}

// The pitch slider is finer near 0, where a song is moved a little, than
// near its ends: its knob is at a place u from -1 to 2/3, whose pitch is
// 6·u + 18·u·|u| semitones, -24 at -1 and 12 at 2/3: the first semitone
// up takes nearly a fifth of the way to 12, rather than a twelfth. It
// moves by pitchFine, less than a twentieth of a semitone even at its
// ends, so that a drag reaches every pitch.
const pitchFine = 0.001

// pitchOfPlace is the pitch of the place u of the slider's knob.
func pitchOfPlace(u float64) float64 { return 6*u + 18*u*math.Abs(u) }

// placeOfPitch is the place of the slider's knob at the pitch v.
func placeOfPitch(v float64) float64 {
	if v >= 0 {
		return (math.Sqrt(36+72*v) - 6) / 36
	}
	return (6 - math.Sqrt(36-72*v)) / 36
}

// pitchSlider is a slider of the pitch of songs, labeled label, and
// reports whether it changed it: the arrows move it a twentieth of a
// semitone, and a drag along pitchOfPlace. It is dimmed while locked.
func (s *shell) pitchSlider(c *ui.Context, key, label string, locked bool) ui.Element {
	v := s.set.Pitch
	lo, hi := placeOfPitch(settings.MinPitch), placeOfPitch(settings.MaxPitch)
	at := placeOfPitch(v)
	u := at
	slider := ui.Slider(c.Key(key), &u, lo, hi).Step(pitchFine).Label(label).Value(pitchWords(v)).Disabled(locked)
	if slider.Changed() && !locked {
		next := pitchOfPlace(u)
		// The keys move the knob a step, which the pitch moves by one of
		// its own: Home, End and the pages, further, go where they go.
		if !slider.Pressed() && math.Abs(u-at) <= 1.5*pitchFine {
			next = v + math.Copysign(settings.PitchStep, u-at)
		}
		s.setPitch(next)
	}
	return slider
}

// pitchRows are the pitch of songs in the speed button's menu, under the
// speed: its slider between a semitone down and one up, its value, and
// the presets. While the pitch can't play what plays now, they're dimmed,
// and their tip tells why.
func (s *shell) pitchRows(c *ui.Context) {
	k := &s.lk
	why := s.pitchLocked()
	locked := why != ""
	ui.Box(c).Height(1).Margin(4, 6).Background(k.border)
	ui.Text(c, k.words(locales.PitchOfSongs())).FontSize(k.captionSize()).TextColor(k.muted).Padding(4, 10, 6).SingleLine()
	tip := ui.Column(c.Key("pitch-tip")).Gap(2)
	if locked {
		tip.Tooltip(locales.PitchMenuLabel(why)).Opacity(0.45)
	}
	tip.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Padding(0, 4).Children(func() {
			s.pitchStep(c, "pitch-menu-down", -1, locked)
			s.pitchSlider(c, "pitch-slider", locales.PitchOfSongs(), locked).KeepFocus().Grow(1).MinWidth(0)
			s.pitchStep(c, "pitch-menu-up", 1, locked)
			ui.Text(c, pitchNumber(s.set.Pitch)).FontSize(k.smallSize()).FontFeatures("tnum").TextColor(k.muted).
				Width(40).TextAlign(ui.End).SingleLine()
		})
		ui.Row(c).Gap(2).Padding(2, 6, 4).Children(func() {
			for _, p := range pitchPresets {
				label := pitchNumber(p)
				on := p == s.set.Pitch
				b := s.buttonBase(c.Key("pitch-preset-" + strconv.FormatFloat(p, 'f', -1, 64))).Height(26).Grow(1).MinWidth(0).
					Radius(k.radiusSm).Label(pitchWords(p)).Role(ui.RoleMenuItemRadio).Checked(on).Disabled(locked).
					Cursor(ui.CursorPointer)
				switch {
				case locked:
				case on:
					b.Background(k.hover)
				case b.Pressed():
					b.Background(k.press)
				case b.Hovered():
					b.Background(k.hover)
				}
				if b.Clicked() && !locked {
					s.setPitch(p)
				}
				ink := k.muted
				if on {
					ink = k.accent
				}
				b.Children(func() {
					ui.Text(c, label).FontSize(k.captionSize()).FontFeatures("tnum").TextColor(ink).SingleLine()
				})
			}
		})
	})
}

// pitchStep is a button that moves the pitch of songs a semitone, up for
// a positive dir.
func (s *shell) pitchStep(c *ui.Context, key string, dir float64, locked bool) {
	name, label := "plus", locales.CmdPitchUp()
	if dir < 0 {
		name, label = "minus", locales.CmdPitchDown()
	}
	end := s.set.Pitch >= settings.MaxPitch
	if dir < 0 {
		end = s.set.Pitch <= settings.MinPitch
	}
	b := s.iconButton(c, key, name, label, false, 16).Disabled(locked || end)
	if b.Clicked() && !locked {
		s.setPitch(s.set.Pitch + dir)
	}
}

// pitchItems are the pitch of songs in a menu, as the mini player's: a
// submenu of pitchPresets, and of the pitch set when it's none of them,
// the one set checked; or, while the pitch can't play what plays now,
// why.
func (s *shell) pitchItems(m *ui.Menu) {
	if why := s.pitchLocked(); why != "" {
		m.Item(locales.PitchMenuLabel(why)).Disabled(true)
		return
	}
	set := s.set.Pitch
	m.Submenu(locales.PitchOfSongs(), func(m *ui.Menu) {
		for _, v := range menuPitches(set) {
			if m.Item(pitchWords(v)).Radio(v == set).Chosen() {
				s.setPitch(v)
			}
		}
	})
}

// menuPitches are pitchPresets, and v among them, in order, when it's none.
func menuPitches(v float64) []float64 {
	for i, p := range pitchPresets {
		switch {
		case p == v:
			return pitchPresets
		case p > v:
			return append(append(append([]float64(nil), pitchPresets[:i]...), v), pitchPresets[i:]...)
		}
	}
	return append(append([]float64(nil), pitchPresets...), v)
}

// pitchCommands are the commands of the pitch in the palette, with no
// keys of their own: a semitone up, a semitone down, and a song's own.
func (s *shell) pitchCommands() []command {
	group := locales.CmdGroupPlayback()
	return []command{
		{"player.pitchUp", locales.CmdPitchUp(), "", group, func() { s.changePitch(s.set.Pitch + 1) }},
		{"player.pitchDown", locales.CmdPitchDown(), "", group, func() { s.changePitch(s.set.Pitch - 1) }},
		{"player.normalPitch", locales.CmdNormalPitch(), "", group, func() { s.changePitch(0) }},
	}
}

// pitchLine adds the pitch the current track plays at to line, the
// player bar's under its title, while it isn't 0.
func (s *shell) pitchLine(line string) string {
	if p := s.st.Pitch; p != 0 && s.st.Source != nil {
		return locales.PlayerSpeed(line, pitchWords(p))
	}
	return line
}

// barSpeed is the speed the player bar tells, sp: with its pitch moving
// with it, while it does.
func (s *shell) barSpeed(sp float64) string {
	if s.st.PitchFollows {
		return locales.PlayerSpeedPitched(speedLabel(sp))
	}
	return speedLabel(sp)
}
