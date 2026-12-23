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
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
		earlier := s.iconButton("stats-earlier", "back", locales.StatsEarlier(), false, 18).Disabled(*back >= most)
		if *back >= most {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			earlier.Style(ui.LiveOpacity(0.4))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if earlier.Clicked() && *back < most {
			*back++
			s.statsDay = dayTip{}
		}
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(periodLabel(kind, sp)).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.FontFeatures("tnum"), style.MinWidth(0), style.Shrink(1))
		later := s.iconButton("stats-later", "forward", locales.StatsLater(), false, 18).Disabled(*back == 0)
		if *back == 0 {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			later.Style(ui.LiveOpacity(0.4))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if later.Clicked() && *back > 0 {
			*back--
			s.statsDay = dayTip{}
		}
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
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(32), style.Padding(0, 16, 0, 16), style.Radius(k.round(32)), style.Cursor(style.CursorPointer), style.AlignSelf(style.Start)).Label(label)

	fill := k.surface2
	if len(s.statsArtists) > 0 {
		fill = k.selected
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		fill = fill.Mix(k.text, 0.08)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Background(fill)
	b.Menu(func(m *ui.Menu) {
		// TODO(mygo 1.0): this handler changes s.statsArtists, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.StatsFilterAll()).Checked(len(s.statsArtists) == 0).OnClick(func() {
			s.statsArtists = nil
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
			// TODO(mygo 1.0): this handler changes s.statsArtists[name], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(name).Checked(s.statsArtists[name]).OnClick(func() {
				if s.statsArtists[name] {
					delete(s.statsArtists, name)
				} else {
					if s.statsArtists == nil {
						s.statsArtists = map[string]bool{}
					}
					s.statsArtists[name] = true
				}
			})
		}
	})
	ink := k.text
	if len(s.statsArtists) > 0 {
		ink = k.selectedText
	}
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		t := ui.Text(k.sentence(label)).Style(style.FontSize(k.smallSize()), style.TextColor(ink), style.SingleLine(true))
		k.labelWeight(t)
	})
}

// statsLists shows the top songs, artists and albums of st, as the filter
// keeps them, each with Show all.
func (s *shell) statsLists(st library.Stats) {
	k := &s.lk
	all := st.All
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(12), style.Wrap(true), style.Align(style.Center)).Margin(0, 0, 24).Children(func() {
		s.statsFilter(all.Artists)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(s.statsArtists) > 0 {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.StatsFilterNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	})

	s.sectionTitle(locales.StatsTopTracks())
	tracks := s.keptTracks(all.Tracks, 0)
	s.trackList("top-tracks", tracksOf(tracks[:min(len(tracks), statsTop)]), trackListOptions{art: true, album: true,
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(2 * time.Second)
	}
	if len(top) == 0 {
		return
	}
	rows := make([]recapRow, len(top))
	for i, g := range top {
		rows[i] = recapRow{name: g.Genre, plays: g.Plays}
	}
	ui.Row().Children(func() { s.recapList(locales.StatsTopGenres(), rows) })
	// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(locales.StatsGenresFrom()).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted)).Margin(8, 0, 40)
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.statsAll[key] {
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Box().Margin(8, 0, 40).Children(func() {
			if s.link("stats-all-"+key, locales.StatsShowAll(len(rows))) {
				if s.statsAll == nil {
					s.statsAll = map[string]bool{}
				}
				s.statsAll[key] = true
			}
		})
		return
	}
	if s.statsRowsOf == nil {
		// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
		s.statsRowsOf = map[string]*ui.ListState{}
	}
	state := s.statsRowsOf[key]
	if state == nil {
		state = &ui.ListState{}
		s.statsRowsOf[key] = state
	}
	n := len(rows)
	columns := []ui.TableColumn{{Title: "#", Width: 48, Align: style.End}, {Title: what},
		{Title: locales.StatsColPlays(), Width: 80, Align: style.End}, {Title: locales.StatsColMinutes(), Width: 90, Align: style.End}}
	row := k.theme.Space(8)
	// TODO(mygo 1.0): .Height(row*float32(min(n, 12)+1) + 1) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Table(state, columns, n, func(i, col int) {
		r := rows[i]
		switch col {
		case 0:
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	}).Key("stats-table-"+key).
		Style(style.Height(row*float32(min(n, 12)+1)+1)).Margin(8, 0, 0)
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Box().Margin(8, 0, 40).Children(func() {
		if s.link("stats-top-"+key, locales.StatsShowTop(statsTop)) {
			delete(s.statsAll, key)
		}
	})
}

// removeFromStatsItem is Remove from stats, in the menu of t on Stats: it
// asks, then takes every play of t out of the play log, which Stats, Your
// year and the Plays sort count.
func (s *shell) removeFromStatsItem(m *ui.Menu, t media.Track) {
	m.Separator()
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if !m.Item(locales.StatsRemove()).Chosen() {
		return
	}
	s.ask(locales.StatsRemoveTitle(), locales.StatsRemoveQuestion(t.Title), locales.LibraryRemove(), func() {
		go func() {
			_, err := s.svc.Collection.RemoveFromStats(t.ID)
			s.update(func() {
				if err != nil {
					s.notes = append(s.notes, noticeOf(err))
				}
			})
		}()
	})
}
