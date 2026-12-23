package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Sound moods (#547): Slowed + reverb, Nightcore and 8D, one click from the
// player. They sit in the speed button's menu, the mini player's
// right-click menu and the command palette, beside the speed, and in
// Settings › Playback (settings_soundmood.go); while one plays, the player
// bar names it after the artists, and a click on the name turns it off.

// moodTitle names the sound mood m.
func moodTitle(m settings.Mood) string {
	switch m {
	case settings.MoodSlowed:
		return locales.MoodSlowed()
	case settings.MoodNightcore:
		return locales.MoodNightcore()
	case settings.Mood8D:
		return locales.Mood8D()
	}
	return locales.MoodOff()
}

// setMood has songs play in the sound mood m, which the settings keep and
// the player takes in.
func (s *shell) setMood(m settings.Mood) {
	s.set.SoundMood.Mood = m
	s.save()
}

// moodLocked tells why the sound mood m can't play what plays now, or ""
// when it can: Spotify's players and cast devices play songs as they are,
// as podcasts' episodes play, and a live stream or a listening room plays
// no Nightcore. Off is never locked.
func (s *shell) moodLocked(m settings.Mood) string {
	if !m.On() {
		return ""
	}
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
	case m != settings.MoodNightcore:
		return ""
	case s.st.Live:
		return locales.MoodLockedLive()
	case s.a.InStep():
		return locales.MoodLockedRoom()
	}
	return ""
}

// moodPart tells what of the sound mood m plays what plays now, when only
// part of it does, or "": Slowed + reverb plays only its reverb on a live
// stream and in a listening room.
func (s *shell) moodPart(m settings.Mood) string {
	if m != settings.MoodSlowed || s.moodLocked(m) != "" {
		return ""
	}
	switch {
	case s.st.Live:
		return locales.MoodOnlyReverbLive()
	case s.a.InStep():
		return locales.MoodOnlyReverbRoom()
	}
	return ""
}

// moodWhy is what a sound mood's tip, or its item in a menu, tells beside
// its name: why it can't play what plays now, or what of it does.
func (s *shell) moodWhy(m settings.Mood) string {
	if why := s.moodLocked(m); why != "" {
		return why
	}
	return s.moodPart(m)
}

// moodRows are the sound moods in the speed button's menu, under the
// speed: a row each, the one set checked, which sets it and closes the
// menu. A mood that can't play what plays now is dimmed, and its tip tells
// why, as does one that plays only part of itself.
func (s *shell) moodRows(open *bool) {
	k := &s.lk
	// TODO(mygo 1.0): .Background(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.border))
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	ui.Text(k.words(locales.MoodTitle())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true)).Padding(4, 10, 6)
	for _, m := range settings.Moods {
		on := m == s.set.SoundMood.Mood || m == settings.MoodOff && !s.set.SoundMood.Mood.On()
		name := moodTitle(m)
		locked := s.moodLocked(m)
		label := name
		if why := s.moodWhy(m); why != "" {
			label = locales.MoodMenuLabel(name, why)
		}
		tip := ui.Box().Key("mood-tip-" + string(m))
		if label != name {
			tip.Tooltip(label)
		}
		tip.Children(func() {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label).Role(ui.RoleMenuItemRadio).Checked(on).
				Disabled(locked != "")
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case locked != "":
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				b.Style(ui.LiveOpacity(0.45))
			case b.Pressed():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.press)
			case b.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.hover)
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if b.Clicked() && locked == "" {
				s.setMood(m)
				*open = false
			}
			b.Children(func() {
				ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if on {
						// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
					}
				})
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(name).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
			})
		})
	}
}

// moodItems are the sound moods in a menu, as the mini player's: a
// submenu of them, the one set checked; a mood that can't play what plays
// now is dimmed, and tells why. While none can, as Spotify plays, the menu
// tells why in their place, as it does of the speed.
func (s *shell) moodItems(m *ui.Menu) {
	if why := s.moodLocked(settings.MoodSlowed); why != "" {
		m.Item(locales.MoodMenuLabel(locales.MoodTitle(), why)).Disabled(true)
		return
	}
	set := s.set.SoundMood.Mood
	m.Submenu(locales.MoodTitle(), func(m *ui.Menu) {
		for _, mood := range settings.Moods {
			label := moodTitle(mood)
			if why := s.moodWhy(mood); why != "" {
				label = locales.MoodMenuLabel(label, why)
			}
			on := mood == set || mood == settings.MoodOff && !set.On()
			m.Item(label).Radio(on).Disabled(s.moodLocked(mood) != "").OnClick(func() {
				s.setMood(mood)
			})
		}
	})
}

// moodCommands are the sound moods in the command palette, one command
// each, which sets it: one that can't play what plays now tells why.
func (s *shell) moodCommands() []command {
	group := locales.CmdGroupPlayback()
	cmds := make([]command, 0, len(settings.Moods))
	for _, m := range settings.Moods {
		cmds = append(cmds, command{"player.mood." + string(m), locales.CmdSoundMood(moodTitle(m)), "", group, func() {
			s.setMood(m)
			if why := s.moodLocked(m); why != "" {
				s.notes = append(s.notes, notice(locales.MoodMenuLabel(moodTitle(m), why)))
			}
		}})
	}
	return cmds
}

// moodName names the sound mood that plays after the artists, in the
// player bar: a click on it turns it off. A phone's names it in its line
// (artistsLine).
func (s *shell) moodName() {
	m := s.st.Mood
	if !m.On() || onPhone {
		return
	}
	k := &s.lk
	name := moodTitle(m)
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.NoShrink(true))
	off := locales.MoodTurnOff(name)
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	b := s.buttonBase().Style(style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(off).Tooltip(off)
	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		ink = k.text
	}
	b.OnClick(func() {
		s.setMood(settings.MoodOff)
	})
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
	})
}

// heardSpeed is the speed the player bar shows the current track at: the
// one set, under a sound mood, whose shift it doesn't count.
func (s *shell) heardSpeed() float64 {
	if s.st.Mood.On() {
		speed, _ := s.playingSpeed()
		return *speed
	}
	return s.st.Speed
}
