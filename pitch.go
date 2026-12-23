package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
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

// The pitch slider goes from an octave down to one up, as its presets do,
// by half a semitone: a drag lands on one of 49 clean values, and its
// label says them with one decimal at most. The pitch itself keeps its
// finer steps and wider range (settings.PitchStep, MinPitch, MaxPitch):
// one of the settings from before, or one a plugin sets, off the slider's
// steps or past its ends, shows at the nearest place of the slider and
// stays as it is until the slider moves it.
const (
	pitchSliderMin  = -12
	pitchSliderMax  = 12
	pitchSliderStep = 0.5
)

// pitchSlider is a slider of the pitch of songs, labeled label. A drag
// and the arrows move it by pitchSliderStep. It is dimmed while locked.
func (s *shell) pitchSlider(key, label string, locked bool) ui.Element {
	v := s.set.Pitch
	at := min(max(v, pitchSliderMin), pitchSliderMax)
	u := at
	// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep u in a *ui.Signal and pass it
	slider := ui.Slider(&u, pitchSliderMin, pitchSliderMax).Key(key).Step(pitchSliderStep).Label(label).Value(pitchWords(v)).Disabled(locked)
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if slider.Changed() && !locked && u != at {
		s.setPitch(u)
	}
	return slider
}

// pitchRows are the pitch of songs in the speed button's menu, under the
// speed: its slider between a semitone down and one up, its value, and
// the presets. While the pitch can't play what plays now, they're dimmed,
// and their tip tells why.
func (s *shell) pitchRows() {
	k := &s.lk
	why := s.pitchLocked()
	locked := why != ""
	// TODO(mygo 1.0): .Background(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.border))
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(k.words(locales.PitchOfSongs())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true)).Padding(4, 10, 6)
	tip := ui.Column().Key("pitch-tip").Style(style.Gap(2))
	if locked {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		tip.Tooltip(locales.PitchMenuLabel(why)).Style(ui.LiveOpacity(0.45))
	}
	tip.Children(func() {
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Padding(0, 4)).Children(func() {
			s.pitchStep("pitch-menu-down", -1, locked)
			s.pitchSlider("pitch-slider", locales.PitchOfSongs(), locked).KeepFocus().Style(style.Grow(1), style.MinWidth(0))
			s.pitchStep("pitch-menu-up", 1, locked)
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pitchNumber(s.set.Pitch)).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.Width(40), style.TextAlign(style.End), style.SingleLine(true))
		})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Row().Style(style.Gap(2)).Padding(2, 6, 4).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, p := range pitchPresets {
				label := pitchNumber(p)
				on := p == s.set.Pitch
				// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
				// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				b := s.buttonBase().Style(style.Height(26), style.Grow(1), style.MinWidth(0), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(pitchWords(p)).Role(ui.RoleMenuItemRadio).Checked(on).Disabled(locked)

				// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				switch {
				case locked:
				case on:
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.hover)
				case b.Pressed():
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.press)
				case b.Hovered():
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Background(k.hover)
				}
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if b.Clicked() && !locked {
					s.setPitch(p)
				}
				ink := k.muted
				if on {
					ink = k.accent
				}
				b.Children(func() {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(label).Style(style.FontSize(k.captionSize()), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true))
				})
			}
		})
	})
}

// pitchStep is a button that moves the pitch of songs a semitone, up for
// a positive dir.
func (s *shell) pitchStep(key string, dir float64, locked bool) {
	name, label := "plus", locales.CmdPitchUp()
	if dir < 0 {
		name, label = "minus", locales.CmdPitchDown()
	}
	end := s.set.Pitch >= settings.MaxPitch
	if dir < 0 {
		end = s.set.Pitch <= settings.MinPitch
	}
	b := s.iconButton(key, name, label, false, 16).Disabled(locked || end)
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
			m.Item(pitchWords(v)).Radio(v == set).OnClick(func() {
				s.setPitch(v)
			})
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
