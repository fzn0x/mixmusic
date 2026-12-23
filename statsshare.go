package main

// Sharing what Stats shows (#544): Save image and Save image for a story
// under every range and period, as Your year has them, make a card of its
// name and days, minutes, plays and top five songs, and on a story its
// top five artists too, in the theme's colours; Save as mix, there and in
// Your year, makes a mix of its most played songs, of every service, in
// the order of their plays: the top 50, or every song it played.

import (
	"fmt"
	"image"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
)

// statsMixTop is how many songs Save as mix takes at first.
const statsMixTop = 50

// statsShare is the share section of a range or a period.
func (s *shell) statsShare(v statsShown) {
	s.sectionTitle(locales.RecapShare())
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Wrap(true)).Margin(0, 0, 24).Children(func() {
		// A phone shares the image through the system's sheet (#911).
		save, story := locales.RecapSaveImage(), locales.RecapSaveStory()
		if onPhone {
			save, story = locales.LyricsShareSend(), locales.LyricsShareSendStory()
		}
		s.button("stats-save", save, true).OnClick(func() {
			s.keepCard(statsFileName(v.name, sharecard.Square), nil, sharecard.Square, statsCardOf(v, s.lk.cardColors()))
		})
		s.button("stats-save-story", story, false).OnClick(func() {
			s.keepCard(statsFileName(v.name, sharecard.Story), nil, sharecard.Story, statsCardOf(v, s.lk.cardColors()))
		})
		s.saveAsMixButton("stats-mix", v.name, v.st.All.Tracks)
	})
}

// statsFileName is what the card of a range or a period named name, in
// size, is called at first, as "MixMusic March 2027": the story's name
// says so, so that both saved in one folder keep apart.
func statsFileName(name string, size sharecard.Size) string {
	if size == sharecard.Story {
		return locales.StatsFileNameStory(name)
	}
	return locales.StatsFileName(name)
}

// cardSection adds a ranking of rows under its title to c, in colors.
func cardSection(c *sharecard.Card, colors sharecard.Colors, title string, rows []recapRow) {
	if len(rows) == 0 {
		return
	}
	c.Lines = append(c.Lines, sharecard.Line{Text: strings.ToUpper(title), Size: 28, Weight: 600, Ink: colors.Accent, Gap: 44})
	for i, row := range rows {
		text := fmt.Sprintf("%d  %s", i+1, row.name)
		c.Lines = append(c.Lines, sharecard.Line{Text: text, Size: 44, Weight: 600, Gap: 16})
		if row.detail != "" {
			c.Lines = append(c.Lines, sharecard.Line{Text: row.detail, Size: 30, Weight: 400, Ink: colors.Muted})
		}
	}
}

// statsCardOf builds the card of what v shows in colors: its name and
// days, minutes, plays and top five songs on a square, and its top five
// artists too on a story, which has the room. The filter doesn't apply.
func statsCardOf(v statsShown, colors sharecard.Colors) cardBuilder {
	return func(_ image.Image, size sharecard.Size) sharecard.Card {
		st := v.st
		c := sharecard.Card{
			Size: size, Colors: colors,
			Lines: []sharecard.Line{{Text: strings.ToUpper(v.name), Size: 34, Weight: 600, Ink: colors.Accent, MaxLines: 2}},
			Foot:  []sharecard.Line{{Text: "MixMusic", Size: 34, Weight: 600, Ink: colors.Accent}},
		}
		if v.dates != "" {
			c.Lines = append(c.Lines, sharecard.Line{Text: v.dates, Size: 30, Weight: 400, Ink: colors.Muted})
		}
		c.Lines = append(c.Lines,
			sharecard.Line{Text: numeral(st.Minutes), Size: 170, Weight: 700, Gap: 10},
			sharecard.Line{Text: locales.RecapCardMinutes(st.Plays), Size: 42, Weight: 400, Ink: colors.Muted, MaxLines: 2})
		var songs, artists []recapRow
		for _, t := range st.TopTracks[:min(len(st.TopTracks), recapCardTop)] {
			songs = append(songs, recapRow{t.Track.Title, names(t.Track.Artists), t.Plays})
		}
		cardSection(&c, colors, locales.RecapTopSongs(), songs)
		if size.H > size.W {
			for _, a := range st.TopArtists[:min(len(st.TopArtists), recapCardTop)] {
				artists = append(artists, recapRow{name: a.Artist.Name, plays: a.Plays})
			}
			cardSection(&c, colors, locales.RecapTopArtists(), artists)
		}
		return c
	}
}

// recapCardTop is how many songs and artists a card ranks.
const recapCardTop = 5

// saveAsMixButton is Save as mix, whose menu makes a mix of the most
// played of tracks, which rank them, named after period: the top 50, or
// every one.
func (s *shell) saveAsMixButton(key, period string, tracks []library.TrackPlays) {
	if len(tracks) == 0 {
		return
	}
	b := s.button(key, locales.StatsSaveAsMix(), false)
	b.Menu(func(m *ui.Menu) {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if len(tracks) > statsMixTop && m.Item(locales.StatsMixTop(statsMixTop)).Chosen() {
			s.saveStatsMix(period, tracks[:statsMixTop])
		}
		m.Item(locales.StatsMixEvery(len(tracks))).OnClick(func() {
			s.saveStatsMix(period, tracks)
		})
	})
}

// saveStatsMix asks for the name of a new mix of tracks, the top songs of
// period to start with, and makes it.
func (s *shell) saveStatsMix(period string, tracks []library.TrackPlays) {
	songs := tracksOf(tracks)
	s.promptName(locales.RailNewMix(), locales.RailName(), locales.StatsMixName(period), locales.RailCreate(), func(name string) {
		s.saveNewMix(name, songs)
	})
}
