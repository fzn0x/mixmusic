package main

// The periods of the calendar Stats steps through (#544): a week, Monday
// to Sunday, a month or a year, of the user's own time, back from the
// current one to the one of the first play counted.

import (
	"strconv"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/locales"
)

// statsPeriod is a kind of period of the calendar, or none, for the last
// days and all time.
type statsPeriod int

const (
	periodNone statsPeriod = iota
	periodWeek
	periodMonth
	periodYear
)

// weekStart returns the Monday that starts the week of t, at midnight.
func weekStart(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d-(int(t.Weekday())+6)%7, 0, 0, 0, 0, t.Location())
}

// periodSpan returns the span of the period of kind back periods before
// the one of now: a year's chart counts its months.
func periodSpan(kind statsPeriod, now time.Time, back int) library.Span {
	loc := now.Location()
	y, m, _ := now.Date()
	switch kind {
	case periodWeek:
		wy, wm, wd := weekStart(now).Date()
		day := func(weeks int) time.Time { return time.Date(wy, wm, wd+7*weeks, 0, 0, 0, 0, loc) }
		return library.Span{From: day(-back), Until: day(1 - back), Before: day(-back - 1)}
	case periodMonth:
		month := func(months int) time.Time { return time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, loc) }
		return library.Span{From: month(-back), Until: month(1 - back), Before: month(-back - 1)}
	}
	year := func(years int) time.Time { return time.Date(y+years, 1, 1, 0, 0, 0, 0, loc) }
	return library.Span{From: year(-back), Until: year(1 - back), Before: year(-back - 1), Months: true}
}

// periodsBack returns how many periods of kind the one of first is before
// the one of now: as far back as the arrows go.
func periodsBack(kind statsPeriod, first, now time.Time) int {
	first = first.In(now.Location())
	switch kind {
	case periodWeek:
		// The days between the two Mondays, counted on the calendar, which
		// a change of the clock doesn't make longer or shorter.
		a, b := weekStart(first), weekStart(now)
		days := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC))
		return max(0, int(days.Hours()/24)/7)
	case periodMonth:
		return max(0, (now.Year()-first.Year())*12+int(now.Month()-first.Month()))
	}
	return max(0, now.Year()-first.Year())
}

// lastDay returns the last day a span counts: the day before its end, or
// today while it lasts.
func lastDay(sp library.Span, now time.Time) time.Time {
	end := sp.Until.AddDate(0, 0, -1)
	if now.Before(sp.Until) {
		end = now
	}
	return end
}

// spanDates writes the days of a span, from its first, or first when it
// has none, to its last: "Mar 2 – Mar 8, 2026", the years of both where
// they differ.
func spanDates(sp library.Span, first, now time.Time) string {
	from, to := sp.From, lastDay(sp, now)
	if from.IsZero() {
		from = first
	}
	if from.Year() != to.Year() {
		return locales.StatsDates(dateIn(from, "yMMMd"), dateIn(to, "yMMMd"))
	}
	return locales.StatsDates(dateIn(from, "MMMd"), dateIn(to, "yMMMd"))
}

// periodLabel names a period of kind whose span is sp: a week by its
// days, a month by its name and year, a year by its number.
func periodLabel(kind statsPeriod, sp library.Span) string {
	switch kind {
	case periodWeek:
		return spanDates(library.Span{From: sp.From, Until: sp.Until}, sp.From, sp.Until)
	case periodMonth:
		return dateIn(sp.From, "yMMMM")
	}
	return strconv.Itoa(sp.From.Year())
}
