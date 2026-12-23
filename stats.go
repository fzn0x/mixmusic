package main

// The Stats page: what the user listened to over the last 7 or 30 days,
// all time, or a week, a month or a year of the calendar, which arrows
// step back through to the first play counted (#544); and Your year
// (recap.go). Each tells its minutes, plays and different songs, artists
// and albums, with the change from the span before, its chart, its top
// songs, artists and albums, every one of them on Show all, and the
// user's habits (statshabits.go), and shares as an image or a mix
// (statsshare.go).

import (
	"math"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// statsRanges are the pivots of Stats before Your year: the last days, all
// time, and the periods of the calendar.
var statsRanges = []struct {
	label  func() string
	days   int
	period statsPeriod
}{
	{locales.StatsLast7Days, 7, periodNone}, {locales.StatsLast30Days, 30, periodNone}, {locales.StatsAllTime, 0, periodNone},
	{locales.StatsWeek, 0, periodWeek}, {locales.StatsMonth, 0, periodMonth}, {locales.StatsYear, 0, periodYear},
}

// statsShown is what Stats shows: its sums, and what names them.
type statsShown struct {
	st library.Stats
	// name is the range or the period, as the card's heading and its
	// file's name say it, and dates its days, "" where name tells them.
	name, dates string
	// change names the span the changes are from, for StatsChangeFrom.
	change string
}

// statsPage shows what the user listened to: artists rank as circles on
// one fixed size ramp, and each service's share shows as two rings.
func (s *shell) statsPage() {
	k := &s.lk
	labels := make([]string, len(statsRanges))
	for i, r := range statsRanges {
		labels[i] = r.label()
	}
	years := s.recapYears()
	if len(years) > 0 {
		labels = append(labels, recapLabel())
	}
	if s.statsRange >= len(labels) {
		s.statsRange = 0
	}
	s.pageScroll(func() {
		s.pageHeader(locales.StatsTitle(), labels, &s.statsRange)
		if len(years) > 0 && s.statsRange == len(statsRanges) {
			s.recapView(years)
			return
		}
		r := statsRanges[s.statsRange]
		now := recapClock()
		first, played := s.svc.Collection.FirstPlayed()
		var v statsShown
		switch {
		case r.period != periodNone:
			sp := s.statsPeriodNav(r.period, first, played)
			v = statsShown{st: s.svc.Collection.StatsOf(sp), name: periodLabel(r.period, sp)}
			if r.period != periodWeek {
				v.dates = spanDates(sp, first, now)
			}
			v.change = [...]string{periodWeek: "week", periodMonth: "month", periodYear: "year"}[r.period]
		default:
			v = statsShown{st: s.svc.Collection.Stats(r.days), name: r.label()}
			v.dates = spanDates(library.Span{From: v.st.From, Until: v.st.Until}, first, now)
			if r.days > 0 {
				v.change = "days" + count(r.days)
			}
		}
		if v.st.Plays == 0 {
			// TODO(mygo 1.0): .FontSize(k.bigSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.words(locales.StatsNothingCounted())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
			// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.StatsCountRule()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
			return
		}
		s.statsView(v)
	})
}

// statsView shows the sums of a range or a period.
func (s *shell) statsView(v statsShown) {
	k := &s.lk
	st := v.st
	hours := st.Minutes / 60
	spent := locales.FormatMinutes(st.Minutes)
	if hours > 0 {
		spent = locales.FormatHourMinutes(hours, st.Minutes%60)
	}
	// One message, whose bold and coloured parts are its placeholders.
	size := k.subtitleSize()
	bold := ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(400))}
	headline := locales.StatsHeadline(mark(0, locales.StatsPlayedTracks(st.Plays)), mark(1, spent),
		mark(2, locales.StatsFromSpotify(st.Spotify)), mark(3, locales.StatsFromYouTube(st.YouTube)))
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Spans(spansOf(headline, ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300))}, bold, bold,
		ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300), style.TextColor(k.spotify))}, ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300), style.TextColor(k.youtube))}),
	).Style(style.MaxWidth(760)).Margin(0, 0, 32)
	s.statsTotals(st, v.change)
	s.dayChart(st)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(48), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 8).Children(func() {
		ui.Column().Style(style.Width(320)).Children(func() {
			s.sectionTitle(locales.StatsTheMix())
			s.venn(st.Spotify, st.YouTube)
		})
		ui.Column().Style(style.Grow(1), style.Basis(320)).Children(func() {
			s.sectionTitle(locales.StatsTopArtists())
			s.artistCircles(s.keptArtists(st.All.Artists, statsTop))
		})
	})
	s.statsAllArtists(st)
	s.statsTaste(st.All)
	s.statsLists(st)
	s.statsHabits(st)
	s.statsShare(v)
}

// statsTotals shows the sums of a span: minutes, plays, and the different
// songs, artists and albums, each with its change from the span before,
// which change names, unless that one had no plays.
func (s *shell) statsTotals(st library.Stats, change string) {
	k := &s.lk
	var before library.Totals
	known := st.Before != nil && st.Before.Plays > 0 && change != ""
	if known {
		before = *st.Before
	}
	totals := []struct {
		n, was int
		name   string
	}{
		{st.Minutes, before.Minutes, locales.StatsTotalMinutes(st.Minutes)},
		{st.Plays, before.Plays, locales.StatsTotalPlays(st.Plays)},
		{st.Songs, before.Songs, locales.StatsTotalSongs(st.Songs)},
		{st.Artists, before.Artists, locales.StatsTotalArtists(st.Artists)},
		{st.Albums, before.Albums, locales.StatsTotalAlbums(st.Albums)},
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(32), style.Wrap(true)).Margin(0, 0, 8).Children(func() {
		for i, t := range totals {
			moved := ""
			if known && t.was > 0 {
				moved = changeOf(t.n, t.was)
			}
			label := numeral(t.n) + " " + t.name
			if moved != "" {
				label += ", " + moved
			}
			ui.Column().Key("stats-total-"+count(i)).Style(style.Gap(2), style.MinWidth(88)).Label(label).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.titleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.displayWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Font(k.display) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(numeral(t.n)).Style(style.FontSize(k.titleSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.FontFeatures("tnum"), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				if moved != "" {
					ink := k.muted
					if t.n > t.was {
						ink = k.accent
					}
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(moved).Style(style.FontSize(k.captionSize()), style.TextColor(ink), style.FontFeatures("tnum"), style.SingleLine(true))
				}
			})
		}
	})
	if known {
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.StatsChangeFrom(change)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted))
	}
	ui.Box().Style(style.Height(40))
}

// changeOf writes how much now moved from was, which isn't 0, as a
// percent with its sign, in the language's way: "+12%", "-8 %".
func changeOf(now, was int) string {
	return i18n.FormatNumber(i18n.Locale(), float64(now-was)/float64(was),
		i18n.NumberOptions{Percent: true, HalfEven: true, SignDisplay: i18n.SignExceptZero})
}

// niceCeil rounds a value up to a clean tick: 1, 2, 2.5 or 5 times a
// power of ten.
func niceCeil(v float64) float64 {
	if v <= 0 {
		return 0
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*p >= v {
			return m * p
		}
	}
	return 10 * p
}

// dayTip is the column of a chart whose minutes show above it: the one the
// pointer came on, or the arrow keys went to.
type dayTip struct {
	day            int
	shown, pointer bool
	// over is the column under the pointer, from 1, and focused whether
	// the chart had the focus, in the last frame; told asks to read the
	// column out, as the keys went to it.
	over          int
	focused, told bool
}

// dayLabel writes a date of the stats as "Tue, Oct 20", in the language's
// way.
func dayLabel(date string) string {
	t, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return date
	}
	return locales.FormatWeekdayDayMonth(t)
}

// monthLabel writes the month of a year's chart, by the date of its first
// day, as "March 2026".
func monthLabel(date string) string {
	t, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return date
	}
	return dateIn(t, "yMMMM")
}

// describeDay tells a day's minutes and plays.
func describeDay(d library.DayPlays) string {
	return locales.StatsDayTip(dayLabel(d.Date), d.Minutes, d.Plays)
}

// chartBar is a column of a chart of Stats: its minutes, what its tip and
// the screen reader tell of it, and what shows under it, if anything.
type chartBar struct {
	minutes   int
	tip, axis string
}

// dayChart draws the minutes listened each day of the span, or each month
// of a year, as columns in the accent, with a table of them, newest first.
func (s *shell) dayChart(st library.Stats) {
	k := &s.lk
	days := st.Daily
	n := len(days)
	if n == 0 {
		return
	}
	today := recapClock().Format(time.DateOnly)
	wide := s.paneWidth() >= 600
	bars := make([]chartBar, n)
	for i, d := range days {
		b := chartBar{minutes: d.Minutes, tip: describeDay(d)}
		t, err := time.ParseInLocation(time.DateOnly, d.Date, time.Local)
		switch {
		case err != nil:
		case st.Months:
			b.tip = locales.StatsDayTip(monthLabel(d.Date), d.Minutes, d.Plays)
			if wide || i%3 == 0 {
				b.axis = dateIn(t, "MMM")
			}
		case d.Date == today:
			b.axis = locales.StatsToday()
		case n <= 7:
			b.axis = weekdayName(t)
		case (n-1-i)%7 == 0 && (st.Days > 0 || st.From.IsZero()), st.Days == 0 && !st.From.IsZero() && i%7 == 0:
			// The last days count back from today; a month, from its first.
			b.axis = locales.FormatDayMonth(t)
		}
		bars[i] = b
	}
	title, caption, label, unit := locales.StatsDayByDay(), locales.StatsMinutesEachDay(), locales.StatsMinutesLabel(), locales.StatsColDay()
	if st.Months {
		title, caption, label, unit = locales.StatsMonthByMonth(), locales.StatsMinutesEachMonth(), locales.StatsMinutesEachMonth(), locales.StatsColMonth()
	}
	s.sectionTitle(title)
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 12)
	s.barChart("stats-days", bars, &s.statsDay, label, locales.StatsArrowKeys())
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.NoShrink(true)).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		// TODO(mygo 1.0): ui.CollapsibleBase takes a signal in 1.0, not a pointer: keep s.statsTable in a *ui.Signal and pass it
		table := ui.CollapsibleBase(&s.statsTable)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingStart(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingEnd(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(t.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		trigger := s.pointerKeys(table.Trigger).Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)), style.Radius(t.Radius))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if trigger.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			// TODO(mygo 1.0): .Progress is not in 1.0: see docs/ui/migration.md
			disclosure(90*table.Progress(), t.TextMuted)
			ui.Text(k.words(locales.StatsShowTable())).Style(style.SingleLine(true))
		})
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		table.Panel(func() {
			columns := []ui.TableColumn{{Title: unit}, {Title: locales.StatsColMinutes(), Width: 110, Align: style.End}, {Title: locales.StatsColPlays(), Width: 90, Align: style.End}}
			// Ten rows show at once, under the header.
			row := k.theme.Space(8)
			// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
			// TODO(mygo 1.0): .Height(row*float32(min(n, 10)+1) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Table(&s.statsRows, columns, n, func(i, col int) {
				d := days[n-1-i]
				switch col {
				case 0:
					name := dayLabel(d.Date)
					if st.Months {
						name = monthLabel(d.Date)
					}
					ui.Text(name).Style(style.SingleLine(true))
				case 1:
					ui.Text(numeral(d.Minutes)).Style(style.FontFeatures("tnum"))
				case 2:
					ui.Text(numeral(d.Plays)).Style(style.FontFeatures("tnum"))
				}
			}).Style(style.Height(row*float32(min(n, 10)+1)+1), style.MaxWidth(520)).Margin(8, 0, 0)
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}

// barChart draws bars as columns in the accent, the peak's minutes above
// it. A column's tip shows above it as the pointer comes on it, or the
// arrow keys go to it while the chart has the focus, which reads it out;
// tip keeps which. keys tells screen readers of the arrow keys, where the
// window shows keys.
func (s *shell) barChart(key string, bars []chartBar, tip *dayTip, label, keys string) {
	c := ui.Current()
	k := &s.lk
	n := len(bars)
	if n == 0 {
		return
	}
	if !s.showsKeys() {
		keys = ""
	}
	tip.day = min(tip.day, n-1)
	peak, most := 0, 0
	for i, b := range bars {
		if b.minutes > most {
			peak, most = i, b.minutes
		}
	}
	top := niceCeil(float64(most))
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.FormatMinutes(int(math.Round(top)))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	// The chart reads left to right in every language, as it draws, and
	// so do its labels under it.
	// TODO(mygo 1.0): .BorderColor(k.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	plot := ui.Box().Key(key).Direction(ui.LeftToRight).Style(style.Height(160), style.Width(style.Fill), style.BorderColor(k.border), style.BorderWidth(0, 0, 1, 0)).Margin(4, 0, 0).
		Label(label).Description(keys).Focusable().
		Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W / float32(n)
			for i, b := range bars {
				h := float32(0)
				if top > 0 {
					h = float32(float64(b.minutes)/top) * r.H
				}
				if h > 0 {
					fill := k.accent
					if tip.shown && i == tip.day {
						fill = k.accent.Mix(k.text, 0.28)
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*w + max(1, w*0.15), Y: r.Y + r.H - h, W: max(1, w*0.7), H: h}, fill, 0)
				}
				if i == peak && b.minutes > 0 {
					p.Text(r.X+float32(i)*w, r.Y+r.H-h-16, locales.FormatMinutes(b.minutes), k.captionSize(), k.text)
				}
			}
		})
	// The chart's own shortcuts, which go before the window's arrows.
	for _, nav := range []struct {
		key  ui.Key
		step int
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyHome, -n}, {ui.KeyEnd, n}} {
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
		if plot.Shortcut(0, nav.key) {
			if !tip.shown {
				tip.day = n - 1
			}
			tip.day, tip.shown, tip.pointer, tip.told = min(max(tip.day+nav.step, 0), n-1), true, false, true
		}
	}
	// A column of the plot for each bar, which the pointer comes on and
	// the tip goes above.
	columns := make([]ui.Element, n)
	over := 0
	plot.Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Stretch)).Children(func() {
			for i := range bars {
				columns[i] = ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				if columns[i].Hovered() {
					over = i + 1
				}
			}
		})
	})
	if over != tip.over {
		switch {
		case over > 0:
			tip.day, tip.shown, tip.pointer = over-1, true, true
		case tip.pointer:
			tip.shown, tip.pointer = false, false
		}
		tip.over = over
	}
	switch focused := plot.Focused(); {
	case focused && !tip.focused && !tip.shown:
		tip.day, tip.shown = n-1, true
	case !focused && tip.focused && !tip.pointer:
		tip.shown = false
	}
	tip.focused = plot.Focused()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tip.shown {
		told := bars[tip.day].tip
		if tip.told {
			c.Announce(told)
			tip.told = false
		}
		// The tip of a column at an end of the chart goes along it, not
		// past.
		at, self := style.AnchorTop, style.AnchorBottom
		switch f := (float32(tip.day) + 0.5) / float32(n); {
		case f < 0.1:
			at, self = style.AnchorTopLeft, style.AnchorBottomLeft
		case f > 0.9:
			at, self = style.AnchorTopRight, style.AnchorBottomRight
		}
		ui.Overlay(func() {
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
			ui.Box().AttachTo(columns[tip.day], at, self).Style(style.Margin(6, 0, 6, 0), style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg)).PassThrough(true).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(told).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
			})
		})
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Direction(ui.LeftToRight).Style(style.Width(style.Fill)).Margin(4, 0, 12).Children(func() {
		for _, b := range bars {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(b.axis).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Grow(1), style.Basis(0), style.MinWidth(0), style.NoWrap(true))
		}
	})
}

// disclosure draws the arrow of a disclosure as MyGo's Collapsible draws
// its own: pointing right, turned by deg degrees clockwise, or right to
// left mirrored, pointing left.
func disclosure(deg float32, ink style.Color) {
	c := ui.Current()
	mirror := float32(1)
	if c.Direction() == ui.RightToLeft {
		mirror = -1
	}
	ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
		sin, cos := math.Sincos(float64(deg) * math.Pi / 180)
		at := func(x, y float32) (float32, float32) {
			return cx + mirror*(x*float32(cos)-y*float32(sin)), cy + x*float32(sin) + y*float32(cos)
		}
		var path ui.Path
		path.MoveTo(at(-d, -2*d)).LineTo(at(d, 0)).LineTo(at(-d, 2*d))
		p.StrokePath(&path, 1.5, ink)
	})
}

// venn draws the plays of each service as rings whose areas match,
// overlapping as the icon's.
func (s *shell) venn(spotify, youtube int) {
	k := &s.lk
	most := float64(max(spotify, youtube, 1))
	rs := float32(20 + 70*math.Sqrt(float64(spotify)/most))
	ry := float32(20 + 70*math.Sqrt(float64(youtube)/most))
	ui.Box().Style(style.Width(300), style.Height(200)).Label(locales.StatsVennLabel(spotify, youtube)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			cy := r.Y + 100
			sx, yx := r.X+150-rs*0.55, r.X+150+ry*0.55
			var a, b ui.Path
			a.Circle(sx, cy, rs)
			b.Circle(yx, cy, ry)
			p.StrokePath(&a, 2, k.spotify)
			p.StrokePath(&b, 2, k.youtube)
			label := func(x float32, n int) {
				t := numeral(n)
				// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
				w, h := p.MeasureText(0, ui.Span{Text: t, Style: style.Of(style.FontSize(k.subtitleSize()), style.FontWeight(300))})
				p.Text(x-w/2, cy-h/2, t, k.subtitleSize(), k.text)
			}
			label(sx, spotify)
			label(yx, youtube)
		})
}

// artistCircles ranks the top artists as circles whose areas grow with
// their plays.
func (s *shell) artistCircles(artists []library.ArtistPlays) {
	k := &s.lk
	if len(artists) == 0 {
		return
	}
	top := float64(max(artists[0].Plays, 1))
	ui.Row().Style(style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		for i, a := range artists {
			r := float32(14 + 46*math.Sqrt(float64(a.Plays)/top))
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): .Size(2 * r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Radius(r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(k.tile(i)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			b := s.buttonBase().Style(style.Width(2*r), style.Height(2*r), style.Radius(r), style.Background(k.tile(i)), style.Direction(style.Vertical), style.Align(style.Center), style.Justify(style.Center), style.Padding(4)).Label(locales.StatsArtistPlays(a.Artist.Name, a.Plays)).Tooltip(a.Artist.Name).
				Disabled(a.Artist.ID == "")
			if a.Artist.ID != "" {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				b.Cursor(style.CursorPointer)
				b.OnClick(func() {
					s.navigate(artistPath(a.Artist.ID))
				})
			}
			b.Children(func() {
				if r >= 30 {
					// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .MaxWidth(2*r - 12) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.Artist.Name).Style(style.FontSize(k.captionSize()), style.TextColor(k.tileText), style.SingleLine(true), style.MaxWidth(2*r-12))
				}
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.tileText) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(numeral(a.Plays)).Style(style.FontSize(k.captionSize()), style.TextColor(k.tileText), style.FontFeatures("tnum"))
			})
		}
	})
}

// trackOf is the track of each of tps.
func tracksOf(tps []library.TrackPlays) []media.Track {
	out := make([]media.Track, len(tps))
	for i, t := range tps {
		out[i] = t.Track
	}
	return out
}
