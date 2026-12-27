package main

// The lists of Stats (#544): the top songs, artists and albums of a range
// or a period, each with Show all, which lists every one it played with
// its plays and minutes; a filter that keeps them to the artists the user
// picks; and Remove from stats, in a song's menu, which takes its plays
// out of the play log after asking.

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// statsTop is how many songs, artists and albums the lists show
	// before Show all.
	statsTop = 10
	// statsFilterArtists is how many of the most played artists the
	// filter's menu offers, besides those picked.
	statsFilterArtists = 50
)

// statsPeriodNav shows the period of kind back periods before the current
// one, with arrows that step back to the one of the first play counted,
// and forward to the current one, and returns its span.
func (s *shell) statsPeriodNav(kind statsPeriod, first time.Time, played bool) library.Span {
	k := &s.lk
	now := recapClock()
	back := &s.statsBack[kind]
	most := 0
	if played {
		most = periodsBack(kind, first, now)
	}
	*back = min(max(*back, 0), most)
	sp := periodSpan(kind, now, *back)
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(0, 0, 24)).Children(func() {
		earlier := s.iconButton("stats-earlier", "back", locales.StatsEarlier(), false, 18).Disabled(*back >= most)
		if *back >= most {
			earlier.Style(style.Opacity(0.4))
		}
		earlier.OnClick(func() {
			if *back < most {
				*back++
				s.statsDay = dayTip{}
				s.touch()
			}
		})
		ui.Text(periodLabel(kind, sp)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.FontFeatures("tnum"), style.MinWidth(0), style.Shrink(1))
		later := s.iconButton("stats-later", "forward", locales.StatsLater(), false, 18).Disabled(*back == 0)
		if *back == 0 {
			later.Style(style.Opacity(0.4))
		}
		later.OnClick(func() {
			if *back > 0 {
				*back--
				s.statsDay = dayTip{}
				s.touch()
			}
		})
	})
	return sp
}

// pickedArtist reports whether the filter keeps a track, artist or album
// of the artists names: all, while it picks none.
func (s *shell) pickedArtist(names ...string) bool {
	if len(s.statsArtists) == 0 {
		return true
	}
	return slices.ContainsFunc(names, func(n string) bool { return s.statsArtists[n] })
}

// keptArtists returns the first n of artists the filter keeps, all for n
// 0.
func (s *shell) keptArtists(artists []library.ArtistPlays, n int) []library.ArtistPlays {
	var out []library.ArtistPlays
	for _, a := range artists {
		if s.pickedArtist(a.Artist.Name) {
			out = append(out, a)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// keptTracks returns the first n of tracks the filter keeps, all for n 0.
func (s *shell) keptTracks(tracks []library.TrackPlays, n int) []library.TrackPlays {
	var out []library.TrackPlays
	for _, t := range tracks {
		names := make([]string, len(t.Track.Artists))
		for i, a := range t.Track.Artists {
			names[i] = a.Name
		}
		if s.pickedArtist(names...) {
			out = append(out, t)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// keptAlbums returns the first n of albums the filter keeps, by their
// artists, all for n 0.
func (s *shell) keptAlbums(albums []library.AlbumPlays, n int) []library.AlbumPlays {
	var out []library.AlbumPlays
	for _, a := range albums {
		if s.pickedArtist(a.Artist) {
			out = append(out, a)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// statsFilter is Filter, whose menu picks the artists the lists keep: the
// most played of the span, and those picked already.
func (s *shell) statsFilter(artists []library.ArtistPlays) {
	k := &s.lk
	label := locales.StatsFilter()
	if n := len(s.statsArtists); n > 0 {
		label = locales.StatsFilterPicked(n)
	}
	// Its colour is the accent's while it keeps some artists, which a
	// hover leaves as it is.
	fill, lit := k.surface2, k.surface2.Mix(k.text, 0.08)
	if len(s.statsArtists) > 0 {
		fill, lit = k.selected, k.selected
	}
	b := s.buttonBase().Key("stats-filter").Style(k.oneLine(32), style.Padding(0, 16, 0, 16), style.Cursor(style.CursorPointer), style.AlignSelf(style.Start),
		style.Background(fill), s.hover(style.Background(lit))).Label(label)
	s.menuOn(b, func(m *ui.Menu) {
		m.Item(locales.StatsFilterAll()).Checked(len(s.statsArtists) == 0).OnClick(func() {
			s.statsArtists = nil
			s.touch()
		})
		m.Separator()
		var names []string
		for name := range s.statsArtists {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, a := range artists[:min(len(artists), statsFilterArtists)] {
			if !s.statsArtists[a.Artist.Name] {
				names = append(names, a.Artist.Name)
			}
		}
		for _, name := range names {
			m.Item(name).Checked(s.statsArtists[name]).OnClick(func() {
				if s.statsArtists[name] {
					delete(s.statsArtists, name)
				} else {
					if s.statsArtists == nil {
						s.statsArtists = map[string]bool{}
					}
					s.statsArtists[name] = true
				}
				s.touch()
			})
		}
	})
	ink := k.text
	if len(s.statsArtists) > 0 {
		ink = k.selectedText
	}
	b.Children(func() {
		t := ui.Text(k.sentence(label)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
		k.labelWeight(t)
	})
}

// statsLists shows the top songs, artists and albums of st, as the filter
// keeps them, each with Show all.
func (s *shell) statsLists(st library.Stats) {
	k := &s.lk
	all := st.All
	ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center), style.Margin(0, 0, 24)).Children(func() {
		s.statsFilter(all.Artists)
		if len(s.statsArtists) > 0 {
			ui.Text(locales.StatsFilterNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	})

	s.sectionTitle(locales.StatsTopTracks())
	tracks := s.keptTracks(all.Tracks, 0)
	s.trackList("top-tracks", tracksOf(tracks[:min(len(tracks), statsTop)]), trackListOptions{art: true, album: true, name: locales.StatsTopTracks(),
		menu: func(m *ui.Menu, _ int, t media.Track) { s.removeFromStatsItem(m, t) }})
	rows := make([]statsRow, len(tracks))
	for i, t := range tracks {
		rows[i] = statsRow{t.Track.Title, names(t.Track.Artists), t.Plays, t.Minutes}
	}
	s.statsShowAll("tracks", locales.StatsColSong(), rows)

	s.sectionTitle(locales.RecapTopAlbums())
	albums := s.keptAlbums(all.Albums, 0)
	rows = make([]statsRow, len(albums))
	for i, a := range albums {
		rows[i] = statsRow{a.Album.Name, a.Artist, a.Plays, a.Minutes}
	}
	if !s.statsAll["albums"] {
		top := make([]recapRow, min(len(rows), statsTop))
		for i := range top {
			top[i] = recapRow{rows[i].name, rows[i].detail, rows[i].plays}
		}
		ui.Row().Children(func() { s.recapList("", top) })
	}
	s.statsShowAll("albums", locales.StatsColAlbum(), rows)
	s.statsGenres(all.Artists)
}

// statsGenres shows the five genres the artists of a span played most, as
// MusicBrainz gives each artist's, once some are known; while their
// lookups run, it looks again every few seconds.
func (s *shell) statsGenres(artists []library.ArtistPlays) {
	c := ui.Current()
	k := &s.lk
	top, waits := s.svc.Collection.TopGenres(artists)
	if waits {
		ui.OnCleanup(c.After(2*time.Second, s.touch))
	}
	if len(top) == 0 {
		return
	}
	rows := make([]recapRow, len(top))
	for i, g := range top {
		rows[i] = recapRow{name: g.Genre, plays: g.Plays}
	}
	ui.Row().Children(func() { s.recapList(locales.StatsTopGenres(), rows) })
	ui.Text(locales.StatsGenresFrom()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.Margin(8, 0, 40))
}

// statsAllArtists is Show all under the top artists' circles.
func (s *shell) statsAllArtists(st library.Stats) {
	artists := s.keptArtists(st.All.Artists, 0)
	rows := make([]statsRow, len(artists))
	for i, a := range artists {
		rows[i] = statsRow{name: a.Artist.Name, plays: a.Plays, minutes: a.Minutes}
	}
	s.statsShowAll("artists", locales.StatsColArtist(), rows)
}

// statsRow is a row of a list of Stats: its name, what goes with it, and
// its plays and minutes.
type statsRow struct {
	name, detail   string
	plays, minutes int
}

// statsShowAll is Show all, under a list of more than statsTop rows,
// which shows every row of it as a table with its plays and minutes, the
// title of whose first column is what; and, once it shows, the link back
// to the top ones.
func (s *shell) statsShowAll(key, what string, rows []statsRow) {
	k := &s.lk
	if len(rows) <= statsTop {
		ui.Box().Style(style.Height(32))
		return
	}
	if !s.statsAll[key] {
		ui.Box().Style(style.Margin(8, 0, 40)).Children(func() {
			s.link("stats-all-"+key, locales.StatsShowAll(len(rows)), func() {
				if s.statsAll == nil {
					s.statsAll = map[string]bool{}
				}
				s.statsAll[key] = true
				s.touch()
			})
		})
		return
	}
	n := len(rows)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	columns := []ui.TableColumn{{Title: "#", Width: k.column(48), Align: style.End}, {Title: what},
		{Title: locales.StatsColPlays(), Width: k.column(80), Align: style.End}, {Title: locales.StatsColMinutes(), Width: k.column(90), Align: style.End}}
	row := k.tableRow()
	table := ui.Table(order, func(i int) int { return i }, columns, func(i, col int) {
		r := rows[i]
		switch col {
		case 0:
			ui.Text(strconv.Itoa(i+1)).Style(style.FontFeatures("tnum"), style.TextColor(k.muted))
		case 1:
			name := r.name
			if r.detail != "" {
				name = r.name + " · " + r.detail
			}
			ui.Text(name).Style(style.SingleLine(true))
		case 2:
			ui.Text(numeral(r.plays)).Style(style.FontFeatures("tnum"))
		case 3:
			ui.Text(numeral(r.minutes)).Style(style.FontFeatures("tnum"))
		}
	})
	table.Key("stats-table-"+key).
		Style(style.Height(row*float32(min(n, 12))+k.theme.Space(8)+1), style.Margin(8, 0, 0))
	tableRows(k, table)
	s.readsInner(table.Rows.Element)
	ui.Box().Style(style.Margin(8, 0, 40)).Children(func() {
		s.link("stats-top-"+key, locales.StatsShowTop(statsTop), func() {
			delete(s.statsAll, key)
			s.touch()
		})
	})
}

// removeFromStatsItem is Remove from stats, in the menu of t on Stats: it
// asks, then takes every play of t out of the play log, which Stats, Your
// year and the Plays sort count.
func (s *shell) removeFromStatsItem(m *ui.Menu, t media.Track) {
	m.Separator()
	m.Item(locales.StatsRemove()).OnClick(func() {
		s.ask(locales.StatsRemoveTitle(), locales.StatsRemoveQuestion(t.Title), locales.LibraryRemove(), func() {
			go func() {
				_, err := s.svc.Collection.RemoveFromStats(t.ID)
				s.update(func() {
					if err != nil {
						s.tell(noticeOf(err))
					}
				})
			}()
		})
	})
}
