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
	s.tell(notice(msg))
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
	case src == nil && playing && cur.Track.Source == media.SourceSpotify && s.spotifyPlays() != settings.SpotifyPlaybackMatch:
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

// slidPitch is the pitch of songs as its slider has it, which sets it as it
// goes: the settings save it once it rests, and a finger lifts. It follows
// s.set's at any change of them.
func (s *shell) slidPitch() *ui.Signal[float64] {
	pitch := ui.NewSignal(0.0)
	ui.WatchFunc(func() float64 {
		s.prefs.Get()
		return s.set.Pitch
	}, func(p, _ float64) { pitch.Set(p) }, nil)
	return pitch
}

// pitchSlider is a slider of the pitch of songs, labeled label, which sets
// pitch as it goes (slidPitch). A drag and the arrows move it by
// pitchSliderStep. It is dimmed while locked. around is stepSlider's.
func (s *shell) pitchSlider(key, label string, pitch *ui.Signal[float64], locked bool, around ...style.Attr) ui.Element {
	clamp := func(v float64) float64 { return min(max(v, pitchSliderMin), pitchSliderMax) }
	u := ui.NewSignal(clamp(pitch.Peek()))
	// The slider follows the pitch the steps and the presets set.
	ui.Watch(func() float64 { return clamp(pitch.Get()) }, func(p, _ float64) {
		if u.Peek() != p {
			u.Set(p)
		}
	})
	slider := s.stepSlider(u, pitchSliderMin, pitchSliderMax, pitchSliderStep, around...).Key(key).Label(label).Disabled(locked)
	slider.Value(func() string { return pitchWords(pitch.Get()) })
	slider.OnPress(s.slideHold()).OnChange(func() {
		if !locked && u.Peek() != clamp(s.set.Pitch) {
			// The save waits for the slider to rest, which makes the page of
			// the settings again.
			s.set.Pitch = settings.CleanPitch(u.Peek())
			pitch.Set(s.set.Pitch)
			s.saveSoon("pitch")
		}
	})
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
	pitch := s.slidPitch()
	ui.Box().Style(style.Height(k.line), style.Margin(4, 6), style.Background(k.border))
	ui.Text(k.words(locales.PitchOfSongs())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.Padding(4, 10, 6))
	tip := ui.Column().Key("pitch-tip").Style(style.Gap(2))
	if locked {
		tip.Tooltip(locales.PitchMenuLabel(why)).Style(style.Opacity(0.45))
	}
	tip.Children(func() {
		ui.Row().Style(style.Gap(4), style.Align(style.Center), style.Padding(0, 4)).Children(func() {
			s.pitchStep("pitch-menu-down", -1, locked)
			s.pitchSlider("pitch-slider", locales.PitchOfSongs(), pitch, locked, style.Grow(1)).KeepFocus().Style(style.Grow(1), style.MinWidth(0))
			s.pitchStep("pitch-menu-up", 1, locked)
			ui.Text(func() string { return pitchNumber(pitch.Get()) }).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.TextColor(k.muted), style.Width(k.wide(40)), style.TextAlign(style.End), style.SingleLine(true))
		})
		ui.Row().Style(style.Gap(2), style.Padding(2, 6, 4)).Children(func() {
			for _, p := range pitchPresets {
				label := pitchNumber(p)
				on := func() bool { return p == pitch.Get() }
				b := s.buttonBase().Key("pitch-preset-"+strconv.FormatFloat(p, 'f', -1, 64)).Style(style.Height(k.tall(26, k.smallSize())), style.Grow(1), style.MinWidth(0), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).
					Label(pitchWords(p)).Role(ui.RoleMenuItemRadio).Checked(on).Disabled(locked)
				if !locked {
					b.Style(style.When(on, style.Background(k.hover)), s.hover(style.Background(k.hover)), style.Pressed(style.Background(k.press)))
				}
				b.OnClick(func() {
					if !locked {
						s.setPitch(p)
					}
				})
				b.Children(func() {
					ui.Text(label).Style(style.FontSize(k.captionSize()), style.FontFeatures("tnum"), style.SingleLine(true), style.TextColor(func() style.Color {
						if on() {
							return k.accent
						}
						return k.muted
					}))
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
	end := func() bool {
		if dir < 0 {
			return s.prefs.Get().Pitch <= settings.MinPitch
		}
		return s.prefs.Get().Pitch >= settings.MaxPitch
	}
	s.iconButton(key, name, label, false, 16).Disabled(func() bool { return locked || end() }).OnClick(func() {
		if !locked {
			s.setPitch(s.set.Pitch + dir)
		}
	})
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
	s.submenu(m, locales.PitchOfSongs(), func(m *ui.Menu) {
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
