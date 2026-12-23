package main

import (
	"image"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
)

// Your year, a tab of the Stats page, looks back at one calendar year of
// the user's own history: its minutes, top songs, artists and albums, and
// a few moments of it. Save image makes a card of it, as a square or a
// story, with the share cards' renderer (internal/sharecard).

// recapLabel is the name of the tab.
func recapLabel() string { return locales.RecapLabel() }

// recapClock is the time the recap goes by; tests set it.
var recapClock = time.Now

// recapMinDays is how many days with plays the current year needs before
// Your year opens it ahead of December (#681), so that a first week of
// listening isn't called a year.
const recapMinDays = 30

// recapYears lists the years whose recap the user can open, the latest
// first: the past years the history has plays of, and the current year
// once it has recapMinDays days with plays, or from December on, whatever
// its days.
func (s *shell) recapYears() []int {
	now := recapClock()
	var years []int
	for _, y := range s.svc.Collection.RecapYears() {
		switch {
		case y < now.Year():
			years = append(years, y)
		case y == now.Year() && (now.Month() == time.December || s.svc.Collection.Recap(y).Days >= recapMinDays):
			years = append(years, y)
		}
	}
	return years
}

// recapSoFar tells whether year is still in course, so that its recap is
// the year so far and says it: until the new year's first moment, the
// recap clock's.
func recapSoFar(year int) bool { return year == recapClock().Year() }

// recapLabelOf is the chip of a year: its number, or "so far" with it for
// the year in course.
func recapLabelOf(year int) string {
	if recapSoFar(year) {
		return locales.RecapYearSoFar(year)
	}
	return strconv.Itoa(year)
}

// recapView is the recap of the year the user chose among years.
func (s *shell) recapView(years []int) {
	k := &s.lk
	if s.recapPick >= len(years) {
		s.recapPick = 0
	}
	if len(years) > 1 {
		labels := make([]string, len(years))
		for i, y := range years {
			labels[i] = recapLabelOf(y)
		}
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Box().Margin(0, 0, 24).Children(func() { s.chips(labels, nil, &s.recapPick) })
	}
	r := s.svc.Collection.Recap(years[s.recapPick])
	// One message, whose bold parts are its placeholders.
	size := k.subtitleSize()
	bold := ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(400))}
	tracks, minutes := mark(0, locales.RecapTracksPlayed(r.Plays)), mark(1, locales.RecapMinutes(r.Minutes))
	headline := locales.RecapHeadline(r.Year, tracks, minutes)
	if recapSoFar(r.Year) {
		headline = locales.RecapHeadlineSoFar(r.Year, tracks, minutes)
	}
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Spans(spansOf(headline, ui.Span{Style: style.Of(style.FontSize(size), style.FontWeight(300))}, bold, bold)).Style(style.MaxWidth(760)).Margin(0, 0, 32)

	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(24), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 40).Children(func() {
		songs := make([]recapRow, len(r.TopTracks))
		for i, t := range r.TopTracks {
			songs[i] = recapRow{t.Track.Title, names(t.Track.Artists), t.Plays}
		}
		artists := make([]recapRow, len(r.TopArtists))
		for i, a := range r.TopArtists {
			artists[i] = recapRow{a.Artist.Name, "", a.Plays}
		}
		albums := make([]recapRow, len(r.TopAlbums))
		for i, a := range r.TopAlbums {
			albums[i] = recapRow{a.Album.Name, a.Artist, a.Plays}
		}
		s.recapList(locales.RecapTopSongs(), songs)
		s.recapList(locales.RecapTopArtists(), artists)
		s.recapList(locales.RecapTopAlbums(), albums)
	})
	// The year's every song and artist, ranked as the stats of the year
	// rank them (#544).
	year := s.svc.Collection.StatsOf(periodSpan(periodYear, time.Date(r.Year, 6, 1, 12, 0, 0, 0, recapClock().Location()), 0))
	s.statsGenres(year.All.Artists)
	s.statsTaste(year.All)

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if facts := recapFacts(r); len(facts) > 0 {
		s.sectionTitle(locales.RecapMoments())
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Column().Style(style.Gap(8)).Margin(0, 0, 40).Children(func() {
			for _, f := range facts {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(f).Style(style.FontSize(k.bodySize()), style.MaxWidth(760))
			}
		})
	}

	s.sectionTitle(locales.RecapShare())
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 24).Children(func() {
		// A phone shares the recap's image through the system's sheet (#911).
		save, story := locales.RecapSaveImage(), locales.RecapSaveStory()
		if onPhone {
			save, story = locales.LyricsShareSend(), locales.LyricsShareSendStory()
		}
		s.button("recap-save", save, true).OnClick(func() {
			s.keepCard(recapFileName(r, sharecard.Square), nil, sharecard.Square, s.recapCard(r))
		})
		s.button("recap-save-story", story, false).OnClick(func() {
			s.keepCard(recapFileName(r, sharecard.Story), nil, sharecard.Story, s.recapCard(r))
		})
		s.saveAsMixButton("recap-mix", recapLabelOf(r.Year), year.All.Tracks)
	})
}

// recapRow is a row of a ranking: its name, what goes with it and its
// plays.
type recapRow struct {
	name, detail string
	plays        int
}

// recapList shows a ranking, the first row first, under its title unless
// it's "".
func (s *shell) recapList(title string, rows []recapRow) {
	k := &s.lk
	ui.Column().Style(style.Grow(1), style.Basis(240), style.MinWidth(0), style.Gap(10)).Children(func() {
		if title != "" {
			s.sectionTitle(title)
		}
		if len(rows) == 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RecapNothingToRank()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		for i, row := range rows {
			ui.Row().Style(style.Gap(12), style.Align(style.Start)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strconv.Itoa(i+1)).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(20))
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(row.name).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
					detail := locales.RecapPlays(row.plays)
					if row.detail != "" {
						detail = locales.RecapDetail(row.detail, row.plays)
					}
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(detail).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
				})
			})
		}
	})
}

// recapFacts tells the moments of the year in sentences.
func recapFacts(r library.Recap) []string {
	var out []string
	if r.BusiestMonth > 0 {
		month := time.Date(r.Year, r.BusiestMonth, 1, 12, 0, 0, 0, recapClock().Location())
		out = append(out, locales.RecapBusiest(month, r.BusiestMinutes))
	}
	if r.First != nil {
		out = append(out, locales.RecapBegan(quoted(r.First.Track.Title, names(r.First.Track.Artists)),
			r.First.PlayedAt.In(recapClock().Location())))
	}
	if rp := r.Repeated; rp != nil {
		if day, err := time.ParseInLocation(time.DateOnly, rp.Date, recapClock().Location()); err == nil {
			out = append(out, locales.RecapRepeated(quoted(rp.Track.Title, names(rp.Track.Artists)), rp.Plays, day))
		}
	}
	if r.NewKnown {
		out = append(out, locales.RecapFound(r.NewArtists))
	}
	return out
}

// quoted writes a song as "Title" by Artist.
func quoted(title, artist string) string {
	if artist == "" {
		return "\u201c" + title + "\u201d"
	}
	return locales.RecapSongBy(title, artist)
}

// recapFileName is what the card of r in size is called at first: the
// story's name says so, so that both saved in one folder keep apart, and
// the year in course says it is the year so far.
func recapFileName(r library.Recap, size sharecard.Size) string {
	switch {
	case size == sharecard.Story && recapSoFar(r.Year):
		return locales.RecapFileNameStorySoFar(r.Year)
	case size == sharecard.Story:
		return locales.RecapFileNameStory(r.Year)
	case recapSoFar(r.Year):
		return locales.RecapFileNameSoFar(r.Year)
	}
	return locales.RecapFileName(r.Year)
}

// recapCard builds the card of r in the colours of the current theme: the
// year's minutes and top five songs on a square, and its top artists and
// albums too on a story, which has the room. The year in course says it is
// the year so far, and the day it runs to, today.
func (s *shell) recapCard(r library.Recap) cardBuilder {
	var until time.Time
	if recapSoFar(r.Year) {
		until = recapClock()
	}
	return recapCardOf(r, s.lk.cardColors(), until)
}

// recapCardOf is recapCard in colors. A card of the year so far has the day
// until, which it runs to; a zero until is a year that is over.
func recapCardOf(r library.Recap, colors sharecard.Colors, until time.Time) cardBuilder {
	return func(_ image.Image, size sharecard.Size) sharecard.Card {
		heading := locales.RecapCardHeading(r.Year)
		if !until.IsZero() {
			heading = locales.RecapCardHeadingSoFar(r.Year)
		}
		c := sharecard.Card{
			Size: size, Colors: colors,
			Lines: []sharecard.Line{
				{Text: heading, Size: 34, Weight: 600, Ink: colors.Accent},
				{Text: numeral(r.Minutes), Size: 170, Weight: 700, Gap: 10},
				{Text: locales.RecapCardMinutes(r.Plays), Size: 42, Weight: 400, Ink: colors.Muted, MaxLines: 2},
			},
			Foot: []sharecard.Line{{Text: "MixMusic", Size: 34, Weight: 600, Ink: colors.Accent}},
		}
		if !until.IsZero() {
			from := time.Date(r.Year, time.January, 1, 12, 0, 0, 0, until.Location())
			c.Lines = append(c.Lines, sharecard.Line{Text: locales.RecapCardSpan(from, until), Size: 34, Weight: 400, Ink: colors.Muted})
		}
		section := func(title string, rows []recapRow) { cardSection(&c, colors, title, rows) }
		var songs, artists, albums []recapRow
		for _, t := range r.TopTracks {
			songs = append(songs, recapRow{t.Track.Title, names(t.Track.Artists), t.Plays})
		}
		section(locales.RecapTopSongs(), songs)
		if size.H > size.W {
			for _, a := range r.TopArtists {
				artists = append(artists, recapRow{name: a.Artist.Name, plays: a.Plays})
			}
			for _, a := range r.TopAlbums {
				albums = append(albums, recapRow{a.Album.Name, a.Artist, a.Plays})
			}
			section(locales.RecapTopArtists(), artists)
			section(locales.RecapTopAlbums(), albums)
		}
		return c
	}
}
