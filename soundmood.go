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
	// The speed's and the pitch's rows tell what the mood sets.
	s.touch()
}

// moodLocked tells why the sound mood m can't play what plays now, or ""
// when it can: Spotify's players and cast devices play songs as they are,
// as podcasts' episodes play, and a live stream or a listening room plays
// no Nightcore. Off is never locked.
func (s *shell) moodLocked(m settings.Mood) string {
	if !m.On() {
		return ""
	}
	st := s.play.Get()
	set := s.prefs.Get()
	src := st.Source
	if d, ok := s.svc.Player.CastingTo(); ok && st.Remote {
		return locales.MoodLockedCast(d.Name)
	}
	cur, playing := st.Current()
	switch {
	case src != nil && src.Mode != player.ModeStream:
		return locales.MoodLockedSpotify()
	case src == nil && playing && cur.Track.Source == media.SourceSpotify && set.SpotifyPlays() != settings.SpotifyPlaybackMatch:
		return locales.MoodLockedSpotify()
	case playing && cur.Track.IsEpisode():
		return locales.MoodLockedEpisode()
	case m != settings.MoodNightcore:
		return ""
	case st.Live:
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
	case s.play.Get().Live:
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
func (s *shell) moodRows(open *ui.Signal[bool]) {
	k := &s.lk
	ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(k.border))
	ui.Text(k.words(locales.MoodTitle())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.Padding(4, 10, 6))
	for _, m := range settings.Moods {
		on := func() bool {
			set := s.prefs.Get().SoundMood.Mood
			return m == set || m == settings.MoodOff && !set.On()
		}
		name := moodTitle(m)
		locked := func() bool { return s.moodLocked(m) != "" }
		label := func() string {
			if why := s.moodWhy(m); why != "" {
				return locales.MoodMenuLabel(name, why)
			}
			return name
		}
		tip := ui.Box().Key("mood-tip-" + string(m))
		tip.Tooltip(func() string {
			if l := label(); l != name {
				return l
			}
			return ""
		})
		tip.Children(func() {
			b := s.buttonBase().Key("mood-"+string(m)).Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer),
				style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover)), style.When(locked, style.Opacity(0.45))).Label(label).Role(ui.RoleMenuItemRadio).Checked(on).
				Disabled(locked)
			b.OnClick(func() {
				if !locked() {
					s.setMood(m)
					open.Set(false)
				}
			})
			b.Children(func() {
				ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
					ui.Show(on, func() {
						ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
					})
				})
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
				s.tell(notice(locales.MoodMenuLabel(moodTitle(m), why)))
			}
		}})
	}
	return cmds
}

// moodName names the sound mood that plays after the artists, in the
// player bar: a click on it turns it off. A phone's names it in its line
// (artistsLine).
func (s *shell) moodName() {
	if onPhone {
		return
	}
	k := &s.lk
	ui.Show(func() bool { return s.play.Get().Mood.On() }, func() {
		name := func() string { return moodTitle(s.play.Get().Mood) }
		ui.Text("·").Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.NoShrink(true))
		off := func() string { return locales.MoodTurnOff(name()) }
		b := s.buttonBase().Key("player-mood").Style(style.NoShrink(true), style.Cursor(style.CursorPointer),
			style.TextColor(k.muted), s.hover(style.TextColor(k.text))).Label(off).Tooltip(off)
		b.OnClick(func() {
			s.setMood(settings.MoodOff)
		})
		b.Children(func() {
			ui.Text(name).Style(style.FontSize(k.smallSize()), style.SingleLine(true))
		})
	})
}

// heardSpeed is the speed the player bar shows the current track at: the
// one set, under a sound mood, whose shift it doesn't count.
func (s *shell) heardSpeed() float64 {
	st := s.play.Get()
	if st.Mood.On() {
		speed, _ := s.speedOf()
		return speed
	}
	return st.Speed
}
