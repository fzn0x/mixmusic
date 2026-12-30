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
	tracks  *ui.Signal[int]
	minutes *ui.Signal[string]
	bad     *ui.Signal[bool]
}

// startSleep starts the sleep timer t, and closes the menu.
func (s *shell) startSleep(t player.SleepTimer, open *ui.Signal[bool]) {
	s.setSleep(t)
	open.Set(false)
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
	// The time left, as a binding follows it: again as the time shown
	// changes, which the button rounds up. The time of a timer that ends with
	// a track moves with the track.
	ticks := ui.NewSignal(0)
	left := func() (time.Duration, bool) {
		ticks.Get()
		return s.play.Get().SleepLeft(time.Now())
	}
	ui.Effect(func() {
		ticks.Get()
		st := s.play.Get()
		if d, on := st.SleepLeft(time.Now()); on && !st.Sleep.Ending() {
			ui.OnCleanup(c.After(max(d%time.Second, 10*time.Millisecond), func() { ticks.Set(ticks.Peek() + 1) }))
		}
	})
	// With no timer, the moon gives way to the device button, which a
	// narrow window has room for alone: it shows once there is room for it
	// and a little more, and while it showed, until none is left; never while
	// the device button waits for room, nor the comments' button
	// (comments.go). A timer that runs always shows, as its time left. Its
	// menu is also in the palette, the mini player and the tray.
	shown := ui.NewMemo(func() bool {
		if _, on := left(); on {
			return true
		}
		room.ver.Get()
		waits, was := s.outputChoice() && !room.off && !room.shown || room.commentsWait, room.moon
		if was {
			room.moon = !waits && room.free >= 1
		} else {
			room.moon = !waits && room.free >= roomSleep+4
		}
		room.take(was, room.moon, roomSleep)
		return room.moon
	})
	room.tell(shown)
	ui.Show(shown, func() {
		label := func() string {
			if d, on := left(); on {
				return locales.SleepTimerLeft(player.SleepClock(steadyLeft(d)))
			}
			return locales.SleepTimerTitle()
		}
		on := func() bool { _, on := left(); return on }
		open := ui.NewSignal(false)
		menu := &sleepMenuState{tracks: ui.NewSignal(2), minutes: ui.NewSignal(""), bad: ui.NewSignal(false)}
		tip := ui.Box().Key("sleep-tip").Style(style.NoShrink(true))
		// The tip would cover the menu.
		tip.Tooltip(func() string {
			if open.Get() {
				return ""
			}
			return label()
		})
		tip.Children(func() {
			b := s.buttonBase().Key("sleep").Style(k.oneLine(32), style.MinWidth(32), style.Padding(0, 6, 0, 6), style.Cursor(style.CursorPointer),
				style.TextColor(k.muted), s.hover(style.Background(k.hover), style.TextColor(k.text)), style.Pressed(style.Background(k.press)),
				style.When(open, style.Background(k.hover), style.TextColor(k.text)), style.When(on, style.TextColor(k.accent)), s.pressLook(0.9, 0)).Label(label).
				Expanded(open)
			b.OnClick(func() {
				open.Set(!open.Peek())
			})
			b.Children(func() {
				ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
					ui.Icon(icon("moon")).Style(style.FontSize(18))
					ui.Show(on, func() {
						ui.Text(func() string { d, _ := left(); return player.SleepClock(d) }).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
					})
				})
			})
			s.sleepMenu(b, open, menu)
		})
	}, func() {
		// Without the gap before it.
		ui.Row().Key("sleep-slot").Style(style.NoShrink(true), style.MarginEnd(-4))
	})
}

// sleepMenu is the moon button's menu, above it while open: while the
// timer runs, what it does, more minutes and Cancel; the lengths, and a
// field for any other; then, but for a live stream, which never ends, the
// end of this track, of the queue or of a few tracks, and Let the track
// finish.
func (s *shell) sleepMenu(anchor ui.Element, open *ui.Signal[bool], m *sleepMenuState) {
	k := &s.lk
	// The timer, and the line that tells what it does, which moves as it
	// runs.
	sleeping := func() *player.Sleep { return s.play.Get().Sleep }
	ticks := ui.NewSignal(0)
	ui.Effect(func() {
		ticks.Get()
		if st := s.play.Get(); st.Sleep != nil {
			ui.OnCleanup(ui.Current().After(time.Second, func() { ticks.Set(ticks.Peek() + 1) }))
		}
	})
	line := func() string {
		ticks.Get()
		return s.play.Get().SleepLine(time.Now())
	}
	told := func() string {
		ticks.Get()
		st, now := s.play.Get(), time.Now()
		left, _ := st.SleepLeft(now)
		return st.SleepLine(now.Add(left - steadyLeft(left)))
	}
	s.overHeads(open)
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		wordRole(panel, ui.RolePopup)
		panel.Style(style.MarginY(8), style.Width(s.lk.wide(260)), style.Padding(6), style.Gap(2),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -8, Color: style.RGBA(0, 0, 0, 0.55)}),
			style.TextColor(k.text), style.Font(k.body))
		s.menuFace(panel)
		panel.Children(func() {
			ui.Text(k.words(locales.SleepTimerTitle())).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true), style.Padding(4, 10, 6))
			// MyGo keeps the menu inside the window: in one too short for
			// it, its rows scroll under the title, rather than run over the
			// player bar.
			rows := ui.ScrollView().Key("sleep-rows").Style(style.Shrink(1), style.MinHeight(0), style.Gap(2))
			s.readsOver(namedOver(rows, func() string { return k.words(locales.SleepTimerTitle()) }))
			rows.Children(func() {
				ui.Show(func() bool { return line() != "" }, func() {
					ui.Text(line).Label(told).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.TextColor(k.accent), style.Padding(2, 10, 6))
					ui.Row().Style(style.Gap(6), style.Wrap(true), style.Padding(0, 6, 4)).Children(func() {
						for _, add := range player.SleepAdds {
							s.sleepChip("sleep-add-"+strconv.Itoa(add), locales.SleepAdd(add)).OnClick(func() {
								s.p.AddSleep(add, false)
							})
						}
						s.sleepChip("sleep-cancel", locales.SleepCancel()).OnClick(func() {
							s.p.CancelSleep(false)
							open.Set(false)
						})
					})
					s.sleepDivider()
				})
				for _, n := range player.SleepLengths {
					s.sleepItem("sleep-"+strconv.Itoa(n), locales.SleepMinutes(n), never).OnClick(func() {
						s.startSleep(player.SleepTimer{Mode: player.SleepMinutes, N: n}, open)
					})
				}
				s.sleepField(open, m)
				ui.Show(func() bool { return !s.play.Get().Live }, func() {
					s.sleepDivider()
					s.sleepItem("sleep-track", locales.SleepEndOfTrack(), func() bool {
						sl := sleeping()
						return sl != nil && sl.Mode == player.SleepTracks && sl.Tracks == 1
					}).OnClick(func() {
						s.startSleep(player.SleepTimer{Mode: player.SleepTracks, N: 1}, open)
					})
					s.sleepItem("sleep-queue", locales.SleepEndOfQueue(), func() bool {
						sl := sleeping()
						return sl != nil && sl.Mode == player.SleepQueue
					}).OnClick(func() {
						s.startSleep(player.SleepTimer{Mode: player.SleepQueue}, open)
					})
					s.sleepTracks(open, m, func() bool {
						sl := sleeping()
						return sl != nil && sl.Mode == player.SleepTracks && sl.Tracks > 1
					})
					s.sleepDivider()
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
						ui.Text(locales.SleepFinish()).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
						s.toggle(func(st *settings.Settings) *bool { return &st.SleepTimer.Finish }, locales.SleepFinish()).Key("sleep-finish")
					})
				})
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.End})
}

// sleepItem is an item of the sleep timer's menu, checked while on is true
// of what the timer does. The caller gives it what a click does.
func (s *shell) sleepItem(key, label string, on func() bool) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(style.Height(k.tall(32, k.smallSize())), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover))).Label(label).Role(ui.RoleMenuItemRadio).Checked(on)
	b.Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
			ui.Show(on, func() {
				ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
			})
		})
		ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
	})
	return b
}

// sleepChip is a small outlined button of the sleep timer's menu, as +5
// min. The caller gives it what a click does.
func (s *shell) sleepChip(key, label string) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(k.oneLine(28), style.Padding(0, 10, 0, 10), style.BorderWidth(k.line), style.BorderColor(k.border), style.Cursor(style.CursorPointer),
		style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover))).Label(label)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
	})
	return b
}

// sleepDivider parts the sleep timer's menu.
func (s *shell) sleepDivider() {
	ui.Box().Style(style.Height(s.lk.line), style.Margin(4, 6), style.Background(s.lk.border))
}

// sleepField takes a length of any whole number of minutes, from 1 to
// settings.MaxSleepMinutes, which Enter or Start starts; another is
// turned down, with why.
func (s *shell) sleepField(open *ui.Signal[bool], m *sleepMenuState) {
	k := &s.lk
	start := func() {
		n, err := strconv.Atoi(strings.TrimSpace(m.minutes.Peek()))
		if err != nil || n < 1 || n > settings.MaxSleepMinutes {
			m.bad.Set(true)
			return
		}
		m.minutes.Set("")
		m.bad.Set(false)
		s.startSleep(player.SleepTimer{Mode: player.SleepMinutes, N: n}, open)
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Padding(4, 10)).Children(func() {
		s.keyboard(ui.TextInput(m.minutes), fieldDigits).Placeholder(k.sentence(locales.SleepMinutesField())).OnChange(func() { m.bad.Set(false) }).OnSubmit(start).
			Key("sleep-minutes").Label(locales.SleepMinutesFieldLabel()).Style(style.Grow(1), style.MinWidth(0))
		s.sleepChip("sleep-start", locales.SleepStart()).OnClick(start)
	})
	ui.Show(m.bad, func() {
		s.alertText(locales.SleepMinutesInvalid(settings.MaxSleepMinutes)).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.Padding(0, 10, 4))
	})
}

// sleepTracks is After N tracks, from 2 to player.MaxSleepTracks, with
// buttons for fewer and more.
func (s *shell) sleepTracks(open *ui.Signal[bool], m *sleepMenuState, on func() bool) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			s.sleepItemOf("sleep-tracks", func() string { return locales.SleepAfterTracksItem(m.tracks.Get()) }, on).OnClick(func() {
				s.startSleep(player.SleepTimer{Mode: player.SleepTracks, N: m.tracks.Peek()}, open)
			})
		})
		for _, step := range []struct {
			key, icon, label string
			by               int
		}{{"sleep-fewer", "minus", locales.SleepFewerTracks(), -1}, {"sleep-more", "plus", locales.SleepMoreTracks(), 1}} {
			b := s.iconButton(step.key, step.icon, step.label, false, 16).Disabled(func() bool {
				next := m.tracks.Get() + step.by
				return next < 2 || next > player.MaxSleepTracks
			})
			b.OnClick(func() {
				m.tracks.Set(min(max(m.tracks.Peek()+step.by, 2), player.MaxSleepTracks))
			})
		}
		ui.Box().Style(style.Width(2))
	})
}

// sleepItemOf is sleepItem whose label changes.
func (s *shell) sleepItemOf(key string, label func() string, on func() bool) ui.Element {
	k := &s.lk
	b := s.buttonBase().Key(key).Style(style.Height(k.tall(32, k.smallSize())), style.Padding(0, 10, 0, 10), style.Gap(10), style.Radius(k.radiusSm), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer),
		style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover))).Label(label).Role(ui.RoleMenuItemRadio).Checked(on)
	b.Children(func() {
		ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Children(func() {
			ui.Show(on, func() {
				ui.Icon(icon("check")).Style(style.FontSize(16), style.TextColor(k.accent))
			})
		})
		ui.Text(label).Style(style.FontSize(k.bodySize()), style.FontFeatures("tnum"), style.SingleLine(true), style.MinWidth(0))
	})
	return b
}

// sleepItems are the sleep timer in a menu, as the mini player's: a
// submenu of what the moon button's menu offers, but the field of minutes
// and After N tracks.
func (s *shell) sleepItems(m *ui.Menu) {
	s.submenu(m, locales.SleepTimerTitle(), func(m *ui.Menu) {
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
			i := ui.NewSignal(slices.Index(settings.SleepFades, st.Fade))
			s.segmented("sleep-fade", locales.SleepFadeTitle(), i, func() {
				if at := i.Peek(); at >= 0 {
					st.Fade = settings.SleepFades[at]
					s.save()
				}
			}, labels...)
		}, "sleep timer fade out volume")
		s.row(locales.SleepFinish(), locales.SleepFinishDesc(), func() {
			s.toggle(func(x *settings.Settings) *bool { return &x.SleepTimer.Finish }, locales.SleepFinish()).Key("sleep-finish-setting")
		}, "sleep timer end track")
		s.row(locales.SleepBedtimeTitle(), locales.SleepBedtimeDesc(st.Minutes), func() {
			s.toggle(func(x *settings.Settings) *bool { return &x.SleepTimer.Bedtime }, locales.SleepBedtimeTitle()).Key("sleep-bedtime")
		}, "sleep timer bedtime night automatic")
		if !st.Bedtime {
			return
		}
		s.row(locales.SleepBedtimeWhen(), "", func() {
			i := 0
			if st.ByDay {
				i = 1
			}
			by := ui.NewSignal(i)
			s.segmented("sleep-by-day", locales.SleepBedtimeWhen(), by, func() {
				st.ByDay = by.Peek() == 1
				s.save()
			}, locales.SleepBedtimeEveryDay(), locales.SleepBedtimeByDay())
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
				wd := d.Weekday()
				w := &st.Days[wd]
				s.row(day, "", func() {
					s.toggle(func(x *settings.Settings) *bool { return &x.SleepTimer.Days[wd].On }, locales.SleepBedtimeDayLabel(day)).Key("sleep-day-" + strconv.Itoa(int(wd)))
					s.bedtimeTimes("sleep-day-"+strconv.Itoa(int(wd)), day, w)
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
	ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center)).Children(func() {
		from, to := ui.NewSignal(dayTime(w.From)), ui.NewSignal(dayTime(w.To))
		s.selectOf(from, dayTimes(from.Peek())).Key(key + "-from").Style(s.lk.wideField(96)).Label(locales.SleepBedtimeStartLabel(day)).OnChange(func() {
			w.From = from.Peek()
			s.save()
		})
		ui.Text(locales.SleepBedtimeTo()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
		s.selectOf(to, dayTimes(to.Peek())).Key(key + "-to").Style(s.lk.wideField(96)).Label(locales.SleepBedtimeEndLabel(day)).OnChange(func() {
			w.To = to.Peek()
			s.save()
		})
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
