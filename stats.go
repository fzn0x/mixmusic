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
func (s *shell) statsPage(c *ui.Context) {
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
	s.pageScroll(c, func() {
		s.pageHeader(c, locales.StatsTitle(), labels, &s.statsRange)
		if len(years) > 0 && s.statsRange == len(statsRanges) {
			s.recapView(c, years)
			return
		}
		r := statsRanges[s.statsRange]
		now := recapClock()
		first, played := s.svc.Collection.FirstPlayed()
		var v statsShown
		switch {
		case r.period != periodNone:
			sp := s.statsPeriodNav(c, r.period, first, played)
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
			ui.Text(c, k.words(locales.StatsNothingCounted())).FontSize(k.bigSize()).FontWeight(k.displayWeight()).Font(k.display).TextColor(k.accent)
			ui.Text(c, locales.StatsCountRule()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight())
			return
		}
		s.statsView(c, v)
	})
}

// statsView shows the sums of a range or a period.
func (s *shell) statsView(c *ui.Context, v statsShown) {
	k := &s.lk
	st := v.st
	hours := st.Minutes / 60
	spent := locales.FormatMinutes(st.Minutes)
	if hours > 0 {
		spent = locales.FormatHourMinutes(hours, st.Minutes%60)
	}
	// One message, whose bold and coloured parts are its placeholders.
	size := k.subtitleSize()
	bold := ui.Span{Size: size, Weight: 400}
	headline := locales.StatsHeadline(mark(0, locales.StatsPlayedTracks(st.Plays)), mark(1, spent),
		mark(2, locales.StatsFromSpotify(st.Spotify)), mark(3, locales.StatsFromYouTube(st.YouTube)))
	ui.RichText(c, spansOf(headline, ui.Span{Size: size, Weight: 300}, bold, bold,
		ui.Span{Size: size, Weight: 300, Color: k.spotify}, ui.Span{Size: size, Weight: 300, Color: k.youtube})...,
	).MaxWidth(760).Margin(0, 0, 32)
	s.statsTotals(c, st, v.change)
	s.dayChart(c, st)
	ui.Row(c).Gap(48).Wrap().AlignItems(ui.Start).Margin(0, 0, 8).Children(func() {
		ui.Column(c).Width(320).Children(func() {
			s.sectionTitle(c, locales.StatsTheMix())
			s.venn(c, st.Spotify, st.YouTube)
		})
		ui.Column(c).Grow(1).Basis(320).Children(func() {
			s.sectionTitle(c, locales.StatsTopArtists())
			s.artistCircles(c, s.keptArtists(st.All.Artists, statsTop))
		})
	})
	s.statsAllArtists(c, st)
	s.statsTaste(c, st.All)
	s.statsLists(c, st)
	s.statsHabits(c, st)
	s.statsShare(c, v)
}

// statsTotals shows the sums of a span: minutes, plays, and the different
// songs, artists and albums, each with its change from the span before,
// which change names, unless that one had no plays.
func (s *shell) statsTotals(c *ui.Context, st library.Stats, change string) {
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
	ui.Row(c).Gap(32).Wrap().Margin(0, 0, 8).Children(func() {
		for i, t := range totals {
			moved := ""
			if known && t.was > 0 {
				moved = changeOf(t.n, t.was)
			}
			label := numeral(t.n) + " " + t.name
			if moved != "" {
				label += ", " + moved
			}
			ui.Column(c.Key("stats-total-" + count(i))).Gap(2).MinWidth(88).Label(label).Children(func() {
				ui.Text(c, numeral(t.n)).FontSize(k.titleSize()).FontWeight(k.displayWeight()).Font(k.display).FontFeatures("tnum").SingleLine()
				ui.Text(c, t.name).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
				if moved != "" {
					ink := k.muted
					if t.n > t.was {
						ink = k.accent
					}
					ui.Text(c, moved).FontSize(k.captionSize()).TextColor(ink).FontFeatures("tnum").SingleLine()
				}
			})
		}
	})
	if known {
		ui.Text(c, locales.StatsChangeFrom(change)).FontSize(k.captionSize()).TextColor(k.muted)
	}
	ui.Box(c).Height(40)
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
func (s *shell) dayChart(c *ui.Context, st library.Stats) {
	k := &s.lk
	days := st.Daily
	n := len(days)
	if n == 0 {
		return
	}
	today := recapClock().Format(time.DateOnly)
	wide := s.paneWidth(c) >= 600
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
	s.sectionTitle(c, title)
	ui.Text(c, caption).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 12)
	s.barChart(c, "stats-days", bars, &s.statsDay, label, locales.StatsArrowKeys())
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	ui.Column(c).Shrink(0).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		table := ui.CollapsibleBase(c, &s.statsTable)
		trigger := s.pointerKeys(table.Trigger).AlignSelf(ui.Start).AlignItems(ui.Center).Gap(t.Space(1)).
			Padding(t.Space(1), 0).PaddingStart(t.Space(0.5)).PaddingEnd(t.Space(2)).Radius(t.Radius)
		if trigger.Hovered() {
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			disclosure(c, 90*table.Progress(), t.TextMuted)
			ui.Text(c, k.words(locales.StatsShowTable())).SingleLine()
		})
		table.Panel(func() {
			columns := []ui.TableColumn{{Title: unit}, {Title: locales.StatsColMinutes(), Width: 110, Align: ui.End}, {Title: locales.StatsColPlays(), Width: 90, Align: ui.End}}
			// Ten rows show at once, under the header.
			row := k.theme.Space(8)
			ui.Table(c, &s.statsRows, columns, n, func(i, col int) {
				d := days[n-1-i]
				switch col {
				case 0:
					name := dayLabel(d.Date)
					if st.Months {
						name = monthLabel(d.Date)
					}
					ui.Text(c, name).SingleLine()
				case 1:
					ui.Text(c, numeral(d.Minutes)).FontFeatures("tnum")
				case 2:
					ui.Text(c, numeral(d.Plays)).FontFeatures("tnum")
				}
			}).Height(row*float32(min(n, 10)+1)+1).MaxWidth(520).Margin(8, 0, 0)
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}

// barChart draws bars as columns in the accent, the peak's minutes above
// it. A column's tip shows above it as the pointer comes on it, or the
// arrow keys go to it while the chart has the focus, which reads it out;
// tip keeps which. keys tells screen readers of the arrow keys, where the
// window shows keys.
func (s *shell) barChart(c *ui.Context, key string, bars []chartBar, tip *dayTip, label, keys string) {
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
	ui.Text(c, locales.FormatMinutes(int(math.Round(top)))).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum")
	// The chart reads left to right in every language, as it draws, and
	// so do its labels under it.
	plot := ui.Box(c.Key(key)).Direction(ui.LeftToRight).Height(160).FillWidth().Margin(4, 0, 0).BorderWidth(0, 0, 1, 0).BorderColor(k.border).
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
		ui.Row(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).AlignItems(ui.Stretch).Children(func() {
			for i := range bars {
				columns[i] = ui.Box(c).Grow(1).Basis(0).MinWidth(0)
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
	if tip.shown {
		told := bars[tip.day].tip
		if tip.told {
			c.Announce(told)
			tip.told = false
		}
		// The tip of a column at an end of the chart goes along it, not
		// past.
		at, self := ui.AnchorTop, ui.AnchorBottom
		switch f := (float32(tip.day) + 0.5) / float32(n); {
		case f < 0.1:
			at, self = ui.AnchorTopLeft, ui.AnchorBottomLeft
		case f > 0.9:
			at, self = ui.AnchorTopRight, ui.AnchorBottomRight
		}
		ui.Overlay(c, func() {
			ui.Box(c).AttachTo(columns[tip.day], at, self).MarginY(6).Padding(6, 10).Radius(k.radiusSm).
				Background(k.text).TextColor(k.bg).PassThrough().Children(func() {
				ui.Text(c, told).FontSize(k.smallSize()).FontFeatures("tnum").NoWrap()
			})
		})
	}
	ui.Row(c).Direction(ui.LeftToRight).FillWidth().Margin(4, 0, 12).Children(func() {
		for _, b := range bars {
			ui.Text(c, b.axis).FontSize(k.captionSize()).TextColor(k.muted).Grow(1).Basis(0).MinWidth(0).NoWrap()
		}
	})
}

// disclosure draws the arrow of a disclosure as MyGo's Collapsible draws
// its own: pointing right, turned by deg degrees clockwise, or right to
// left mirrored, pointing left.
func disclosure(c *ui.Context, deg float32, ink ui.Color) {
	mirror := float32(1)
	if c.Direction() == ui.RightToLeft {
		mirror = -1
	}
	ui.Box(c).Size(16, 16).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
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
func (s *shell) venn(c *ui.Context, spotify, youtube int) {
	k := &s.lk
	most := float64(max(spotify, youtube, 1))
	rs := float32(20 + 70*math.Sqrt(float64(spotify)/most))
	ry := float32(20 + 70*math.Sqrt(float64(youtube)/most))
	ui.Box(c).Size(300, 200).Label(locales.StatsVennLabel(spotify, youtube)).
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
				w, h := p.MeasureText(0, ui.Span{Text: t, Size: k.subtitleSize(), Weight: 300})
				p.Text(x-w/2, cy-h/2, t, k.subtitleSize(), k.text)
			}
			label(sx, spotify)
			label(yx, youtube)
		})
}

// artistCircles ranks the top artists as circles whose areas grow with
// their plays.
func (s *shell) artistCircles(c *ui.Context, artists []library.ArtistPlays) {
	k := &s.lk
	if len(artists) == 0 {
		return
	}
	top := float64(max(artists[0].Plays, 1))
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		for i, a := range artists {
			r := float32(14 + 46*math.Sqrt(float64(a.Plays)/top))
			b := s.buttonBase(c.Key("stat-artist-"+count(i))).Size(2*r, 2*r).Radius(r).Background(k.tile(i)).Column().Center().
				Padding(4).Label(locales.StatsArtistPlays(a.Artist.Name, a.Plays)).Tooltip(a.Artist.Name).
				Disabled(a.Artist.ID == "")
			if a.Artist.ID != "" {
				b.Cursor(ui.CursorPointer)
				if b.Clicked() {
					s.navigate(artistPath(a.Artist.ID))
				}
			}
			b.Children(func() {
				if r >= 30 {
					ui.Text(c, a.Artist.Name).FontSize(k.captionSize()).TextColor(k.tileText).SingleLine().MaxWidth(2*r - 12)
				}
				ui.Text(c, numeral(a.Plays)).FontSize(k.captionSize()).TextColor(k.tileText).FontFeatures("tnum")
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
