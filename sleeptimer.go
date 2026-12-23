package main

// The sleep timer (#594) in the windows: the moon button by the player and
// its menu, a submenu of the mini player's menu, its commands, and its
// group of Settings › Playback. The player runs it
// (internal/player/sleep.go); the tray's submenu and its global shortcuts
// are the app's (internal/app/sleeptimer.go).

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// sleepMenuState is what the sleep timer's menu keeps while it's open: the
// tracks of After N tracks, and the minutes typed, with whether they were
// turned down.
type sleepMenuState struct {
	tracks  int
	minutes string
	bad     bool
}

// startSleep starts the sleep timer t, and closes the menu.
func (s *shell) startSleep(t player.SleepTimer, open *bool) {
	s.setSleep(t)
	*open = false
}

// setSleep starts the sleep timer t, with a phone's tick (#910).
func (s *shell) setSleep(t player.SleepTimer) {
	s.p.StartSleep(t)
	tick(feelSuccess)
}

// sleepButton is the moon button by the player, beside the speed button:
// while the timer runs, it shows how long it has left, to the second, in
// the accent. It opens sleepMenu.
func (s *shell) sleepButton(room *outputSlot) {
	c := ui.Current()
	k := &s.lk
	now := time.Now()
	left, on := s.st.SleepLeft(now)
	// With no timer, the moon gives way to the device button, which a
	// narrow window has room for alone: it shows once there is room for it
	// and a little more, and while it showed, until none is left; never while
	// the device button waits for room, nor the comments' button
	// (comments.go). A timer that runs always shows, as its time left. Its
	// menu is also in the palette, the mini player and the tray.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !on {
		waits := s.outputChoice() && !room.off && !room.shown || room.commentsWait
		if room.moon {
			room.moon = !waits && room.free >= 1
		} else {
			room.moon = !waits && room.free >= roomSleep+4
		}
		if !room.moon {
			// Without the gap before it.
			ui.Row().Key("sleep-slot").Style(style.NoShrink(true), style.MarginEnd(-4))
			return
		}
	}
	label := locales.SleepTimerTitle()
	if on {
		label = locales.SleepTimerLeft(player.SleepClock(left))
	}
	if on && !s.st.Sleep.Ending() {
		// Again as the time shown changes, which the button rounds up: the
		// time of a timer that ends with a track moves with the track.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(max(left%time.Second, 10*time.Millisecond))
	}
	tip := ui.Box().Key("sleep-tip").Style(style.NoShrink(true))
	if on {
		room.timer = tip.Bounds().W
	}
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	open := ui.Local(tip, "open", func() bool { return false })
	menu := ui.Local(tip, "menu", func() sleepMenuState { return sleepMenuState{tracks: 2} })
	// The tip would cover the menu.
	if !*open {
		tip.Tooltip(label)
	}
	tip.Children(func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		b := s.buttonBase().Style(style.Height(32), style.MinWidth(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).
			Expanded(*open)
		ink := k.muted
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case on:
			ink = k.accent
		case *open || b.Hovered():
			ink = k.text
		}
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Pressed() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.press)
		} else if *open || b.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(k.hover)
		}
		s.pressMotion(b, 0.9)
		// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			*open = !*open
		})
		b.Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("moon")).Style(style.FontSize(18), style.TextColor(ink))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if on {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(player.SleepClock(left)).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
				}
			})
		})
		s.sleepMenu(b, open, menu)
	})
}

// sleepMenu is the moon button's menu, above it while *open: while the
// timer runs, what it does, more minutes and Cancel; the lengths, and a
// field for any other; then, but for a live stream, which never ends, the
// end of this track, of the queue or of a few tracks, and Let the track
// finish.
func (s *shell) sleepMenu(anchor ui.Element, open *bool, m *sleepMenuState) {
	k := &s.lk
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MarginY is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		panel.AttachTo(anchor, style.AnchorTopEnd, style.AnchorBottomEnd).MarginY(8).Width(260).Padding(6).Gap(2).
			Radius(k.radiusSm).Background(k.raised).Border(1, k.border).Shadow(0, 12, 32, -8, style.RGBA(0, 0, 0, 0.55)).
			TextColor(k.text).Font(k.body)
		panel.Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(k.words(locales.SleepTimerTitle())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true)).Padding(4, 10, 6)
			// MyGo keeps the menu inside the window: in one too short for
			// it, its rows scroll under the title, rather than run over the
			// player bar.
			ui.ScrollView().Key("sleep-rows").Style(style.Shrink(1), style.MinHeight(0), style.Gap(2)).Children(func() {
				sl := s.st.Sleep
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if line := s.st.SleepLine(time.Now()); line != "" {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Text(line).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.TextColor(k.accent)).Padding(2, 10, 6)
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					ui.Row().Style(style.Gap(6), style.Wrap(true)).Padding(0, 6, 4).Children(func() {
						for _, add := range player.SleepAdds {
							if s.sleepChip("sleep-add-"+strconv.Itoa(add), locales.SleepAdd(add)) {
								s.p.AddSleep(add, false)
							}
						}
						if s.sleepChip("sleep-cancel", locales.SleepCancel()) {
							s.p.CancelSleep(false)
							*open = false
						}
					})
					s.sleepDivider()
				}
				for _, n := range player.SleepLengths {
					if s.sleepItem("sleep-"+strconv.Itoa(n), locales.SleepMinutes(n), false) {
						s.startSleep(player.SleepTimer{Mode: player.SleepMinutes, N: n}, open)
					}
				}
				s.sleepField(open, m)
				if s.st.Live {
					return
				}
				s.sleepDivider()
				if s.sleepItem("sleep-track", locales.SleepEndOfTrack(), sl != nil && sl.Mode == player.SleepTracks && sl.Tracks == 1) {
					s.startSleep(player.SleepTimer{Mode: player.SleepTracks, N: 1}, open)
				}
				if s.sleepItem("sleep-queue", locales.SleepEndOfQueue(), sl != nil && sl.Mode == player.SleepQueue) {
					s.startSleep(player.SleepTimer{Mode: player.SleepQueue}, open)
				}
				s.sleepTracks(open, m, sl != nil && sl.Mode == player.SleepTracks && sl.Tracks > 1)
				s.sleepDivider()
				ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.SleepFinish()).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
					// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if s.switchOf(&s.set.SleepTimer.Finish).Label(locales.SleepFinish()).Changed() {
						s.save()
					}
				})
			})
		})
	})
}

// sleepItem is an item of the sleep timer's menu, checked while it is
// what the timer does. It tells whether it was clicked.
func (s *shell) sleepItem(key, label string, on bool) bool {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(32), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label).Role(ui.RoleMenuItemRadio).Checked(on)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	b.Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
			if on {
				// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
			}
		})
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// sleepChip is a small outlined button of the sleep timer's menu, as +5
// min. It tells whether it was clicked.
func (s *shell) sleepChip(key, label string) bool {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(k.round(28)), style.BorderWidth(1), style.BorderColor(k.border), style.Cursor(style.CursorPointer)).Label(label)
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return b.Clicked()
}

// sleepDivider parts the sleep timer's menu.
func (s *shell) sleepDivider() {
	// TODO(mygo 1.0): .Background(s.lk.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Height(1), style.Margin(4, 6), style.Background(s.lk.border))
}

// sleepField takes a length of any whole number of minutes, from 1 to
// settings.MaxSleepMinutes, which Enter or Start starts; another is
// turned down, with why.
func (s *shell) sleepField(open *bool, m *sleepMenuState) {
	k := &s.lk
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep m.minutes in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&m.minutes).Key("sleep-minutes"), fieldDigits).Placeholder(k.sentence(locales.SleepMinutesField())).
			Label(locales.SleepMinutesFieldLabel()).Style(style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if in.Changed() {
			m.bad = false
		}
		start := s.sleepChip("sleep-start", locales.SleepStart())
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if !in.Submitted() && !start {
			return
		}
		n, err := strconv.Atoi(strings.TrimSpace(m.minutes))
		if err != nil || n < 1 || n > settings.MaxSleepMinutes {
			m.bad = true
			return
		}
		m.minutes, m.bad = "", false
		s.startSleep(player.SleepTimer{Mode: player.SleepMinutes, N: n}, open)
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if m.bad {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.SleepMinutesInvalid(settings.MaxSleepMinutes)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger)).Padding(0, 10, 4)
	}
}

// sleepTracks is After N tracks, from 2 to player.MaxSleepTracks, with
// buttons for fewer and more.
func (s *shell) sleepTracks(open *bool, m *sleepMenuState, on bool) {
	m.tracks = min(max(m.tracks, 2), player.MaxSleepTracks)
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			if s.sleepItem("sleep-tracks", locales.SleepAfterTracksItem(m.tracks), on) {
				s.startSleep(player.SleepTimer{Mode: player.SleepTracks, N: m.tracks}, open)
			}
		})
		for _, step := range []struct {
			key, icon, label string
			by               int
		}{{"sleep-fewer", "minus", locales.SleepFewerTracks(), -1}, {"sleep-more", "plus", locales.SleepMoreTracks(), 1}} {
			next := m.tracks + step.by
			b := s.iconButton(step.key, step.icon, step.label, false, 16).Disabled(next < 2 || next > player.MaxSleepTracks)
			// TODO(mygo 1.0): this handler changes m.tracks, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				m.tracks = next
			})
		}
		ui.Box().Style(style.Width(2))
	})
}

// sleepItems are the sleep timer in a menu, as the mini player's: a
// submenu of what the moon button's menu offers, but the field of minutes
// and After N tracks.
func (s *shell) sleepItems(m *ui.Menu) {
	m.Submenu(locales.SleepTimerTitle(), func(m *ui.Menu) {
		sl := s.st.Sleep
		if line := s.st.SleepLine(time.Now()); line != "" {
			m.Item(line).Disabled(true)
			for _, add := range player.SleepAdds {
				m.Item(locales.SleepAdd(add)).OnClick(func() {
					s.p.AddSleep(add, false)
				})
			}
			m.Item(locales.SleepCancel()).OnClick(func() {
				s.p.CancelSleep(false)
			})
			m.Separator()
		}
		for _, n := range player.SleepLengths {
			m.Item(locales.SleepMinutes(n)).OnClick(func() {
				s.setSleep(player.SleepTimer{Mode: player.SleepMinutes, N: n})
			})
		}
		if s.st.Live {
			return
		}
		m.Item(locales.SleepEndOfTrack()).Radio(sl != nil && sl.Mode == player.SleepTracks && sl.Tracks == 1).OnClick(func() {
			s.setSleep(player.SleepTimer{Mode: player.SleepTracks, N: 1})
		})
		m.Item(locales.SleepEndOfQueue()).Radio(sl != nil && sl.Mode == player.SleepQueue).OnClick(func() {
			s.setSleep(player.SleepTimer{Mode: player.SleepQueue})
		})
	})
}

// sleepCommands are the sleep timer's commands: a length of the menu, the
// end of this track or of the queue, the length chosen last, and Cancel,
// whose IDs the last two's global shortcuts share.
func (s *shell) sleepCommands() []command {
	group := locales.CmdGroupPlayback()
	start := func(t player.SleepTimer) func() { return func() { s.setSleep(t) } }
	cmds := make([]command, 0, len(player.SleepLengths)+4)
	for _, n := range player.SleepLengths {
		cmds = append(cmds, command{"player.sleep" + strconv.Itoa(n), locales.CmdSleepMinutes(n), "", group,
			start(player.SleepTimer{Mode: player.SleepMinutes, N: n})})
	}
	return append(cmds,
		command{"player.sleepTrack", locales.CmdSleepTrack(), "", group, start(player.SleepTimer{Mode: player.SleepTracks, N: 1})},
		command{"player.sleepQueue", locales.CmdSleepQueue(), "", group, start(player.SleepTimer{Mode: player.SleepQueue})},
		command{"player.sleepLast", locales.CmdSleepLast(), "", group, func() {
			s.setSleep(player.SleepTimer{Mode: player.SleepMinutes, N: s.set.SleepTimer.Minutes})
		}},
		command{"player.sleepCancel", locales.CmdSleepCancel(), "", group, func() { s.p.CancelSleep(false) }})
}

func init() { addSettings("playback", 35, (*shell).sleepTimerSettings) }

// sleepTimerSettings are the group Sleep timer of Settings › Playback: the
// fade, Let the track finish, and the bedtime it starts at by itself, in
// one window for every day or one for each day of the week.
func (s *shell) sleepTimerSettings() {
	st := &s.set.SleepTimer
	s.group(locales.SleepTimerTitle(), func() {
		s.row(locales.SleepFadeTitle(), locales.SleepFadeDesc(), func() {
			labels := make([]string, len(settings.SleepFades))
			for i, f := range settings.SleepFades {
				labels[i] = locales.SleepFadeSeconds(f)
				if f == 0 {
					labels[i] = locales.SleepFadeOff()
				}
			}
			i := slices.Index(settings.SleepFades, st.Fade)
			if s.segmented("sleep-fade", locales.SleepFadeTitle(), &i, labels...) && i >= 0 {
				st.Fade = settings.SleepFades[i]
				s.save()
			}
		}, "sleep timer fade out volume")
		s.row(locales.SleepFinish(), locales.SleepFinishDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&st.Finish).Label(locales.SleepFinish()).Changed() {
				s.save()
			}
		}, "sleep timer end track")
		s.row(locales.SleepBedtimeTitle(), locales.SleepBedtimeDesc(st.Minutes), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&st.Bedtime).Label(locales.SleepBedtimeTitle()).Changed() {
				s.save()
			}
		}, "sleep timer bedtime night automatic")
		if !st.Bedtime {
			return
		}
		s.row(locales.SleepBedtimeWhen(), "", func() {
			i := 0
			if st.ByDay {
				i = 1
			}
			if s.segmented("sleep-by-day", locales.SleepBedtimeWhen(), &i, locales.SleepBedtimeEveryDay(), locales.SleepBedtimeByDay()) {
				st.ByDay = i == 1
				s.save()
			}
		}, "sleep timer bedtime")
		if !st.ByDay {
			every := locales.SleepBedtimeEveryDay()
			s.row(every, "", func() { s.bedtimeTimes("sleep-every", every, &st.Every) }, "sleep timer bedtime")
		} else {
			// From Monday; the days of the settings are from Sunday.
			monday := time.Date(2026, time.November, 16, 12, 0, 0, 0, time.UTC)
			for i := range 7 {
				d := monday.AddDate(0, 0, i)
				if int(d.Weekday()) >= len(st.Days) {
					continue
				}
				day := dateIn(d, "EEEE")
				w := &st.Days[d.Weekday()]
				s.row(day, "", func() {
					// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					if s.switchOf(&w.On).Label(locales.SleepBedtimeDayLabel(day)).Changed() {
						s.save()
					}
					s.bedtimeTimes("sleep-day-"+strconv.Itoa(int(d.Weekday())), day, w)
				}, "sleep timer bedtime")
			}
		}
		s.hint(locales.SleepBedtimeHint())
	})
}

// bedtimeTimes are the menus of the times a window of day starts and
// ends, by half hours, and the times it has if it has others.
func (s *shell) bedtimeTimes(key, day string, w *settings.BedtimeWindow) {
	k := &s.lk
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		from, to := dayTime(w.From), dayTime(w.To)
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&from, dayTimes(from)).Style(style.Width(96)).Label(locales.SleepBedtimeStartLabel(day)).Changed() {
			w.From = from
			s.save()
		}
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.SleepBedtimeTo()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&to, dayTimes(to)).Style(style.Width(96)).Label(locales.SleepBedtimeEndLabel(day)).Changed() {
			w.To = to
			s.save()
		}
	})
}

// dayTime writes a time of the day of the settings as the menus of times
// do, with two digits of hours, as "06:00".
func dayTime(t string) string {
	m, ok := settings.DayMinutes(t)
	if !ok {
		return t
	}
	return settings.DayTime(m)
}

// dayTimes are the times of the day by half hours, and t among them, in
// order, when it's none.
func dayTimes(t string) []string {
	out := make([]string, 0, 49)
	for m := 0; m < 24*60; m += 30 {
		out = append(out, settings.DayTime(m))
	}
	if i, found := slices.BinarySearch(out, t); !found {
		out = slices.Insert(out, i, t)
	}
	return out
}

// roomSleep is the width the sleep timer's button needs beside the others
// in the player bar, with no timer, with its gap.
const roomSleep = 36
