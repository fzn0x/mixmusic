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
	"slices"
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
	pick := s.statsPicked()
	s.pageScroll(func() {
		s.pageHeader(locales.StatsTitle(), labels, pick)
		s.island(func() {
			at := pick.Get()
			if at >= len(labels) {
				at = 0
			}
			if len(years) > 0 && at == len(statsRanges) {
				s.recapView(years)
				return
			}
			r := statsRanges[at]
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
				ui.Text(k.words(locales.StatsNothingCounted())).Style(style.FontSize(k.bigSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.TextColor(k.accent))
				ui.Text(locales.StatsCountRule()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				return
			}
			s.statsView(v)
		})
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
	ui.Spans(spansOf(headline, ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300))}, bold, bold,
		ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300), style.TextColor(k.spotify))}, ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300), style.TextColor(k.youtube))}),
	).Style(style.MaxWidth(760), style.Margin(0, 0, 32))
	s.statsTotals(st, v.change)
	s.dayChart(st)
	ui.Row().Style(style.Gap(48), style.Wrap(true), style.Align(style.Start), style.Margin(0, 0, 8)).Children(func() {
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
	ui.Row().Style(style.Gap(32), style.Wrap(true), style.Margin(0, 0, 8)).Children(func() {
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
				ui.Text(numeral(t.n)).Style(style.FontSize(k.titleSize()), style.FontWeight(style.Weight(k.displayWeight())), style.Font(k.display), style.FontFeatures("tnum"), style.SingleLine(true))
				ui.Text(t.name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				if moved != "" {
					ink := k.muted
					if t.n > t.was {
						ink = k.accent
					}
					ui.Text(moved).Style(style.FontSize(k.captionSize()), style.TextColor(ink), style.FontFeatures("tnum"), style.SingleLine(true))
				}
			})
		}
	})
	if known {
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
// pointer came on, or the arrow keys went to. Its day and whether it shows
// are signals, made as the chart is first: the bars repaint and the tip
// follows them.
type dayTip struct {
	dayS   *ui.Signal[int]
	shownS *ui.Signal[bool]
	// pointer is set while the tip is where the pointer is, over the
	// column under it, from 1, and focused whether the chart had the
	// focus.
	pointer bool
	over    int
	focused bool
}

// sigs makes the signals of the tip, once.
func (t *dayTip) sigs() (*ui.Signal[int], *ui.Signal[bool]) {
	if t.dayS == nil {
		t.dayS, t.shownS = ui.NewSignal(0), ui.NewSignal(false)
	}
	return t.dayS, t.shownS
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
	today     bool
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
	bars := dayBars(st, s.paneWidth() >= 600)
	title, caption, label, unit := locales.StatsDayByDay(), locales.StatsMinutesEachDay(), locales.StatsMinutesLabel(), locales.StatsColDay()
	if st.Months {
		title, caption, label, unit = locales.StatsMonthByMonth(), locales.StatsMinutesEachMonth(), locales.StatsMinutesEachMonth(), locales.StatsColMonth()
	}
	s.sectionTitle(title)
	ui.Text(caption).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 12))
	s.barChart("stats-days", bars, &s.statsDay, label, locales.StatsArrowKeys())
	// MyGo's Collapsible, built of its parts for pointerKeys to reach its
	// trigger: a click on it leaves Space to play or pause.
	ui.Column().Style(style.NoShrink(true), style.Margin(0, 0, 48)).Children(func() {
		t := &k.theme
		table := ui.CollapsibleBase(s.statsTableOpen())
		trigger := s.pointerKeys(table.Trigger).Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)), style.Radius(t.Radius),
			s.hover(style.Background(t.SurfaceHover)))
		tellsOpen(trigger, s.statsTableOpen())
		trigger.Children(func() {
			disclosure(s.statsTableOpen().Get, t.TextMuted)
			ui.Text(k.words(locales.StatsShowTable())).Style(style.SingleLine(true))
		})
		table.Panel(func(panel ui.Element) {
			panel.Style(style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(5.5)), style.Gap(t.Space(2)))
			columns := []ui.TableColumn{{Title: unit}, {Title: locales.StatsColMinutes(), Width: k.column(110), Align: style.End}, {Title: locales.StatsColPlays(), Width: k.column(90), Align: style.End}}
			// Ten rows show at once, under the header.
			row := k.tableRow()
			order := make([]int, n)
			for i := range order {
				order[i] = i
			}
			table := ui.Table(order, func(i int) int { return i }, columns, func(i, col int) {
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
			})
			table.Style(style.Height(row*float32(min(n, 10))+k.theme.Space(8)+1), style.MaxWidth(520), style.Margin(8, 0, 0))
			tableRows(k, table)
			s.readsInner(table.Rows.Element)
		})
	})
}

// dayBars are the columns of the days or the months of st, whose months all
// tell their name where the page is wide.
func dayBars(st library.Stats, wide bool) []chartBar {
	n := len(st.Daily)
	today := recapClock().Format(time.DateOnly)
	bars := make([]chartBar, n)
	for i, d := range st.Daily {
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
			b.axis, b.today = locales.StatsToday(), true
		case n <= 7:
			b.axis = weekdayName(t)
		case (n-1-i)%7 == 0 && (st.Days > 0 || st.From.IsZero()), st.Days == 0 && !st.From.IsZero() && i%7 == 0:
			// The last days count back from today; a month, from its first.
			b.axis = locales.FormatDayMonth(t)
		}
		bars[i] = b
	}
	return bars
}

// tableRow is the height of a row of a table, as MyGo's own, or more for larger
// text.
func (k *look) tableRow() float32 { return max(k.theme.Space(8), k.leading*k.bodySize()) }

// column is w, the width of a table's column of figures, for larger text: its
// title, which needs it, grows less (tableRows).
func (k *look) column(w float32) float32 { return w * max(min(k.scale, 1.5), 1) }

// tableRows gives table rows as high as larger text needs, and keeps the titles
// of its columns, whose height is MyGo's, small enough for it.
func tableRows[K comparable](k *look, table *ui.TableElement[K, K]) {
	if k.tableRow() == k.theme.Space(8) {
		return
	}
	table.RowHeight(k.tableRow())
	table.HeaderCell(func(cell ui.Element, _ int) {
		cell.Style(style.FontSize(min(k.bodySize(), k.theme.Space(8)/k.leading)))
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
	dayS, shownS := tip.sigs()
	// The column the tip is on, which a chart of fewer bars than before
	// clamps.
	dayAt := func() int { return min(dayS.Get(), n-1) }
	peak, most := 0, 0
	for i, b := range bars {
		if b.minutes > most {
			peak, most = i, b.minutes
		}
	}
	top := niceCeil(float64(most))
	ui.Text(locales.FormatMinutes(int(math.Round(top)))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"))
	// How wide the chart is, which its first frame tells.
	wide := ui.NewSignal(ui.Untrack(s.paneWidth) - 2*k.gutter)
	// The chart reads left to right in every language, as it draws, and
	// so do its labels under it.
	plot := ui.Box().Key(key).Direction(ui.LeftToRight).Style(style.Height(160), style.Width(style.Fill), style.BorderColor(k.border), style.BorderWidth(0, 0, k.line, 0), style.Margin(4, 0, 0)).
		Label(label).Description(keys).Focusable().
		Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W != wide.Peek() {
				c.Post(func() { wide.Set(r.W) })
			}
			w := r.W / float32(n)
			on, day := shownS.Peek(), min(dayS.Peek(), n-1)
			for i, b := range bars {
				h := float32(0)
				if top > 0 {
					h = float32(float64(b.minutes)/top) * r.H
				}
				if h > 0 {
					fill := k.accent
					if on && i == day {
						fill = k.accentRaw.Mix(k.text, 0.28)
					}
					p.Fill(ui.Rect{X: r.X + float32(i)*w + max(1, w*0.15), Y: r.Y + r.H - h, W: max(1, w*0.7), H: h}, fill, 0)
				}
				if i == peak && b.minutes > 0 {
					most := p.ShapeText(locales.FormatMinutes(b.minutes), style.Of(style.FontSize(k.captionSize())), 0)
					p.Text(most, min(r.X+float32(i)*w, r.X+r.W-most.Width), r.Y+r.H-h-k.tall(16, k.captionSize()), k.text)
				}
			}
		})
	ui.Effect(func() {
		dayS.Get()
		shownS.Get()
		plot.Repaint()
	})
	// The chart's own shortcuts, which go before the window's arrows.
	for _, nav := range []struct {
		key  ui.Key
		step int
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyHome, -n}, {ui.KeyEnd, n}} {
		plot.OnShortcut(0, nav.key, func() {
			if !shownS.Peek() {
				dayS.Set(n - 1)
			}
			day := min(max(min(dayS.Peek(), n-1)+nav.step, 0), n-1)
			dayS.Set(day)
			shownS.Set(true)
			tip.pointer = false
			c.Announce(bars[day].tip)
		})
	}
	s.keepsClear(plot).OnFocus(func(on bool) {
		switch {
		case on && !tip.focused && !shownS.Peek():
			dayS.Set(n - 1)
			shownS.Set(true)
		case !on && tip.focused && !tip.pointer:
			shownS.Set(false)
		}
		tip.focused = on
	})
	// A column of the plot for each bar, which the pointer comes on and
	// the tip goes above.
	columns := make([]ui.Element, n)
	plot.Children(func() {
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Align(style.Stretch)).Children(func() {
			for i := range bars {
				columns[i] = ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
				pointedAt(columns[i], func(in bool) {
					switch {
					case in:
						tip.over = i + 1
						dayS.Set(i)
						shownS.Set(true)
						tip.pointer = true
					case tip.over == i+1:
						tip.over = 0
						if tip.pointer {
							shownS.Set(false)
							tip.pointer = false
						}
					}
				})
			}
		})
	})
	ui.Show(shownS, func() {
		ui.DynamicOn(dayAt, func(day int) {
			// The tip of a column at an end of the chart goes along it, not
			// past.
			place := ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 6}
			switch f := (float32(day) + 0.5) / float32(n); {
			case f < 0.1:
				place.Align = style.Start
			case f > 0.9:
				place.Align = style.End
			}
			ui.AttachTo(columns[day], place, func(panel ui.Element) {
				panel.Style(style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg)).PassThrough(true).Children(func() {
					ui.Text(bars[day].tip).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
				})
			})
		})
	})
	// The dates, or what else is under the columns.
	text := style.Of(style.Font(k.body), style.FontSize(k.captionSize()))
	shape := func(s string) *ui.TextLayout { return ui.ShapeText(s, text, 0) }
	ui.Box().Direction(ui.LeftToRight).Style(style.Width(style.Fill), style.Height(shape(locales.StatsToday()).Height), style.Margin(4, 0, 12)).Children(func() {
		ui.DynamicOn(wide.Get, func(w float32) {
			// The last may go on into the page's margin.
			for _, d := range chartDates(bars, w, k.gutter-8, shape) {
				ui.Text(d.bar.axis).Style(text, style.TextColor(k.muted), style.NoWrap(true), style.Position(style.Absolute), style.Top(0), style.Left(d.from))
			}
		})
	})
}

// chartDate is what shows under the column bar of a chart: where it starts and
// ends, from the chart's start.
type chartDate struct {
	bar      chartBar
	from, to float32
}

// chartDates are those under the columns of a chart w wide that show, as shape
// lays them out: each from the start of its column, or from before it where it
// would go more than past the chart's end. Of two that run into each other,
// today's shows, or else the later.
func chartDates(bars []chartBar, w, past float32, shape func(string) *ui.TextLayout) []chartDate {
	const apart = 3
	var shown []chartDate
	for _, today := range []bool{true, false} {
		for i, b := range slices.Backward(bars) {
			if b.axis == "" || b.today != today {
				continue
			}
			wide := shape(b.axis).Width
			from := max(min(float32(i)*w/float32(len(bars)), w+past-wide), 0)
			d := chartDate{b, from, from + wide}
			if !slices.ContainsFunc(shown, func(o chartDate) bool { return d.from < o.to+apart && o.from < d.to+apart }) {
				shown = append(shown, d)
			}
		}
	}
	return shown
}

// disclosure draws the arrow of a disclosure as MyGo's Collapsible draws
// its own: pointing right, turned a quarter clockwise while open reports
// true, or right to left mirrored, pointing left.
func disclosure(open func() bool, ink style.Color) {
	mirror := float32(1)
	if lineWay() == ui.RightToLeft {
		mirror = -1
	}
	deg := ui.AnimateTo(func() float32 {
		if open() {
			return 90
		}
		return 0
	}, ui.Smooth)
	arrow := ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
		sin, cos := math.Sincos(float64(deg.Peek()) * math.Pi / 180)
		at := func(x, y float32) (float32, float32) {
			return cx + mirror*(x*float32(cos)-y*float32(sin)), cy + x*float32(sin) + y*float32(cos)
		}
		var path ui.Path
		path.MoveTo(at(-d, -2*d)).LineTo(at(d, 0)).LineTo(at(-d, 2*d))
		p.StrokePath(&path, 1.5, ink)
	})
	ui.Effect(func() {
		deg.Get()
		arrow.Repaint()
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
				l := p.ShapeText(t, style.Of(style.FontSize(k.subtitleSize()), style.FontWeight(300)), 0)
				p.Text(l, x-l.Width/2, cy-l.Height/2, k.text)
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
			b := s.buttonBase().Key("stat-artist-"+count(i)).Style(style.Width(2*r), style.Height(2*r), style.Radius(r), style.Background(k.tile(i)), style.Direction(style.Vertical), style.Align(style.Center), style.Justify(style.Center), style.Padding(4)).Label(locales.StatsArtistPlays(a.Artist.Name, a.Plays)).Tooltip(a.Artist.Name).
				Disabled(a.Artist.ID == "")
			if a.Artist.ID != "" {
				b.Style(style.Cursor(style.CursorPointer))
				b.OnClick(func() {
					s.navigate(artistPath(a.Artist.ID))
				})
			}
			b.Children(func() {
				if r >= 30 {
					ui.Text(a.Artist.Name).Style(style.FontSize(k.captionSize()), style.TextColor(k.tileText), style.SingleLine(true), style.MaxWidth(2*r-12))
				}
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
