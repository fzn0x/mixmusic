package main

// The habits of Stats (#544): the minutes of a range or a period by the
// hour of the day, its peak named, by the day of the week, and by the
// decade of the albums played, once half its plays have an album whose
// year is known. Each play counts once, at the local time it counted.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/locales"
)

// statsTip returns the tip of the chart of Stats of key.
func (s *shell) statsTip(key string) *dayTip {
	if s.statsTips == nil {
		s.statsTips = map[string]*dayTip{}
	}
	tip := s.statsTips[key]
	if tip == nil {
		tip = &dayTip{}
		s.statsTips[key] = tip
	}
	return tip
}

// hourAt is the time of hour h, for its name in the language's way.
func hourAt(h int) time.Time { return time.Date(2026, 1, 5, h, 0, 0, 0, time.Local) }

// decadesShown reports whether st's decades show: once half its plays
// have an album whose year is known.
func decadesShown(st library.Stats) bool { return len(st.Decades) > 0 && 2*st.Dated >= st.Plays }

// statsHabits shows the minutes of st by hour, weekday and decade.
func (s *shell) statsHabits(st library.Stats) {
	k := &s.lk
	s.sectionTitle(locales.StatsHabits())
	peak := 0
	for h, m := range st.Hours {
		if m > st.Hours[peak] {
			peak = h
		}
	}
	if st.Hours[peak] > 0 {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.StatsPeakHour(hourAt(peak))).Style(style.FontSize(k.bodySize()), style.MaxWidth(760)).Margin(0, 0, 16)
	}
	chart := func(key, title string, bars []chartBar) {
		ui.Column().Style(style.Grow(1), style.Basis(300), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Text(title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight()))).Margin(0, 0, 8)
			s.barChart(key, bars, s.statsTip(key), title, locales.StatsArrowKeysColumns())
		})
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(32), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 40).Children(func() {
		hours := make([]chartBar, 24)
		for h, m := range st.Hours {
			hours[h] = chartBar{minutes: m, tip: locales.StatsMinutesTip(dateIn(hourAt(h), "j"), m)}
			if h%6 == 0 {
				hours[h].axis = dateIn(hourAt(h), "j")
			}
		}
		chart("stats-hours", locales.StatsByHour(), hours)
		// Monday first, as the weeks of Stats go: January 5, 2026 was one.
		days := make([]chartBar, 7)
		for i := range days {
			day := time.Date(2026, 1, 5+i, 12, 0, 0, 0, time.Local)
			m := st.Weekdays[day.Weekday()]
			days[i] = chartBar{minutes: m, tip: locales.StatsMinutesTip(dateIn(day, "EEEE"), m), axis: weekdayName(day)}
		}
		chart("stats-weekdays", locales.StatsByWeekday(), days)
		if decadesShown(st) {
			decades := make([]chartBar, len(st.Decades))
			for i, d := range st.Decades {
				name := locales.StatsDecade(d.Decade)
				decades[i] = chartBar{minutes: d.Minutes, tip: locales.StatsMinutesTip(name, d.Minutes), axis: name}
			}
			chart("stats-decades", locales.StatsByDecade(), decades)
		}
	})
}
