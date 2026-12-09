package library

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// topCount is how many tracks, artists and albums the stats rank.
	topCount = 10
	// dailyAllTime is how many days the daily plays cover for the whole
	// history.
	dailyAllTime = 90
	// sittingGap is how long after a track's end the next play may count
	// for the two to be of one sitting.
	sittingGap = 15 * 60
)

// TrackPlays is a track and how often it was played.
type TrackPlays struct {
	Track media.Track `json:"track"`
	Plays int         `json:"plays"`
	// Minutes is how long its plays sounded, in minutes.
	Minutes int `json:"minutes"`
}

// ArtistPlays is an artist and how often their tracks were played.
type ArtistPlays struct {
	Artist  media.Ref `json:"artist"`
	Plays   int       `json:"plays"`
	Minutes int       `json:"minutes"`
}

// DayPlays is what the user played on one day of their own time zone, or
// in one month of a year's chart.
type DayPlays struct {
	// Date is the day, as 2026-10-19, or the first day of the month.
	Date    string `json:"date"`
	Plays   int    `json:"plays"`
	Minutes int    `json:"minutes"`
}

// DecadePlays is what the user played of the albums of one decade.
type DecadePlays struct {
	// Decade is its first year, as 1990.
	Decade  int `json:"decade"`
	Plays   int `json:"plays"`
	Minutes int `json:"minutes"`
}

// Totals are the sums of a span: its plays, how long they sounded, and
// how many different songs, artists and albums they were of.
type Totals struct {
	Plays   int `json:"plays"`
	Minutes int `json:"minutes"`
	Songs   int `json:"songs"`
	Artists int `json:"artists"`
	Albums  int `json:"albums"`
}

// Ranking is every track, artist and album a span played, the most played
// first. Stats share it: no one changes it.
type Ranking struct {
	Tracks  []TrackPlays
	Artists []ArtistPlays
	Albums  []AlbumPlays
	// Sittings counts the pairs of artists played one after the other.
	Sittings []Sitting
}

// Sitting counts how often two artists played in one sitting: a play of
// the first artist of one track, then of the first artist of another,
// counted within the earlier track's length and fifteen minutes. A comes
// before B by name.
type Sitting struct {
	A, B  media.Ref
	Count int
}

// Stats sums up what the user listened to in a span of their time.
type Stats struct {
	Totals
	// YouTube and Spotify count the plays of each service's tracks.
	YouTube int `json:"youtube"`
	Spotify int `json:"spotify"`
	// The ten most played tracks, artists and albums, as All ranks them.
	TopTracks  []TrackPlays  `json:"topTracks"`
	TopArtists []ArtistPlays `json:"topArtists"`
	TopAlbums  []AlbumPlays  `json:"topAlbums"`
	// All ranks every track, artist and album played.
	All *Ranking `json:"-"`
	// Days is the number of days counted, for the last days; 0 for a
	// span of the calendar, or the whole history.
	Days int `json:"days"`
	// From and Until bound the span, Until left out; From is zero for the
	// whole history.
	From  time.Time `json:"from,omitzero"`
	Until time.Time `json:"until,omitzero"`
	// Daily holds every day of the span, the oldest first, those without
	// plays too, or the last 90 days for the whole history; for a span
	// of Months, every month of it.
	Daily  []DayPlays `json:"daily"`
	Months bool       `json:"months,omitempty"`
	// Hours holds the minutes of the plays that counted in each hour of
	// the day, from midnight, and Weekdays in each day of the week, from
	// Sunday, as time.Weekday counts them: each play in one, by its local
	// time.
	Hours    [24]int `json:"hours"`
	Weekdays [7]int  `json:"weekdays"`
	// Decades holds the plays of the albums whose year is known, by their
	// decade, the earliest first, and Dated counts those plays.
	Decades []DecadePlays `json:"decades"`
	Dated   int           `json:"dated"`
	// Before holds the totals of the span just before, as long, when it
	// has one: the whole history has none.
	Before *Totals `json:"before,omitempty"`
}

// Span is a stretch of the user's own time the stats count.
type Span struct {
	// From and Until bound it, Until left out; a zero From reaches back to
	// the first play.
	From, Until time.Time
	// Before is where the span before it starts, which ends at From, for
	// the change of each total; zero for none.
	Before time.Time
	// Months has the chart count the months of the span, not its days.
	Months bool
}

// Stats sums up the plays of the last days, today's whole and the days
// before, or of all the play log holds when days is 0.
func (l *Library) Stats(days int) Stats {
	now := l.now()
	y, m, d := now.Date()
	sp := Span{Until: time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())}
	if days > 0 {
		sp.From = time.Date(y, m, d-(days-1), 0, 0, 0, 0, now.Location())
		sp.Before = time.Date(y, m, d-(2*days-1), 0, 0, 0, 0, now.Location())
	}
	s := l.StatsOf(sp)
	s.Days = days
	return s
}

// StatsOf sums up the plays of a span.
func (l *Library) StatsOf(sp Span) Stats {
	v := l.plays.view()
	key := statsKey{from: unixOf(sp.From), until: sp.Until.Unix(), before: unixOf(sp.Before), months: sp.Months,
		loc: sp.Until.Location()}
	return memoized(&l.memo, l.stampOf(v), &l.memo.stats, key, func() Stats {
		s := countStats(v, sp)
		l.completeTracks(s.All.Tracks)
		s.TopTracks = s.All.Tracks[:min(topCount, len(s.All.Tracks))]
		return s
	}).clone()
}

// unixOf returns t in Unix seconds, or MinInt64 for the zero time.
func unixOf(t time.Time) int64 {
	if t.IsZero() {
		return math.MinInt64
	}
	return t.Unix()
}

// FirstPlayed returns when the first play of music the log holds counted,
// and false when it holds none.
func (l *Library) FirstPlayed() (time.Time, bool) {
	v := l.plays.view()
	for _, p := range v.plays {
		if !v.tracks[p.track].IsEpisode() {
			return time.Unix(p.at, 0).In(l.now().Location()), true
		}
	}
	return time.Time{}, false
}

// playMs is how long a play sounded: the time heard, as MixMusic writes
// it since #544, else its track's listed length.
func playMs(p loggedPlay, t *loggedTrack) int {
	if p.heardMs > 0 {
		return int(p.heardMs)
	}
	return t.DurationMs
}

// columns are the columns of a span's chart, by their starts in Unix
// seconds, the oldest first, and the end of the last.
type columns struct {
	days  []DayPlays
	start []int64
	end   int64
}

// columnsOf returns the columns of sp's chart: its days or months, or the
// last dailyAllTime days for the whole history.
func columnsOf(sp Span) columns {
	loc := sp.Until.Location()
	var c columns
	add := func(at time.Time) {
		c.days = append(c.days, DayPlays{Date: at.Format(time.DateOnly)})
		c.start = append(c.start, at.Unix())
	}
	if sp.Months && !sp.From.IsZero() {
		fy, fm, _ := sp.From.Date()
		for i := 0; ; i++ {
			at := time.Date(fy, fm+time.Month(i), 1, 0, 0, 0, 0, loc)
			if !at.Before(sp.Until) {
				break
			}
			add(at)
		}
	} else {
		from := sp.From
		if from.IsZero() {
			y, m, d := sp.Until.Date()
			from = time.Date(y, m, d-dailyAllTime, 0, 0, 0, 0, loc)
		}
		fy, fm, fd := from.Date()
		// Adding days to the calendar date stays right across clock changes.
		for i := 0; ; i++ {
			at := time.Date(fy, fm, fd+i, 0, 0, 0, 0, loc)
			if !at.Before(sp.Until) {
				break
			}
			add(at)
		}
	}
	c.end = sp.Until.Unix()
	return c
}

// at returns the column of a play at t, in Unix seconds, or -1.
func (c columns) at(t int64) int {
	if len(c.start) == 0 || t < c.start[0] || t >= c.end {
		return -1
	}
	return sort.Search(len(c.start), func(i int) bool { return c.start[i] > t }) - 1
}

// countStats sums up the plays of v in sp.
func countStats(v playsView, sp Span) Stats {
	loc := sp.Until.Location()
	s := Stats{TopTracks: []TrackPlays{}, TopArtists: []ArtistPlays{}, TopAlbums: []AlbumPlays{}, Decades: []DecadePlays{},
		From: sp.From, Until: sp.Until, Months: sp.Months}
	from, until := unixOf(sp.From), sp.Until.Unix()
	cols := columnsOf(sp)
	colMs := make([]int, len(cols.days))
	counts := make([]int, len(v.tracks))
	heard := make([]int, len(v.tracks))
	var order []int32
	var hourMs [24]int
	var weekdayMs [7]int
	decades := map[int]*DecadePlays{}
	decadeMs := map[int]int{}
	sittings := map[string]*Sitting{}
	// later is the play counted next after the one at hand, in the span.
	var later *loggedPlay
	ms := 0
	// The latest plays first, as the history had them: each sum shows its
	// track and artists as the latest play had them.
	for _, p := range slices.Backward(v.plays) {
		t := &v.tracks[p.track]
		if p.at < from || p.at >= until || t.IsEpisode() {
			continue // the stats are of music; the log keeps episodes for the Plays sort
		}
		n := playMs(p, t)
		s.Plays++
		ms += n
		if i := cols.at(p.at); i >= 0 {
			cols.days[i].Plays++
			colMs[i] += n
		}
		local := time.Unix(p.at, 0).In(loc)
		hourMs[local.Hour()] += n
		weekdayMs[local.Weekday()] += n
		if y, err := strconv.Atoi(t.Year); err == nil && y > 0 {
			s.Dated++
			dp := decades[y/10*10]
			if dp == nil {
				dp = &DecadePlays{Decade: y / 10 * 10}
				decades[dp.Decade] = dp
			}
			dp.Plays++
			decadeMs[dp.Decade] += n
		}
		switch t.Source {
		case media.SourceYouTube:
			s.YouTube++
		case media.SourceSpotify:
			s.Spotify++
		}
		if counts[p.track] == 0 {
			order = append(order, p.track)
		}
		counts[p.track]++
		heard[p.track] += n
		if later != nil {
			noteSitting(sittings, v, p, *later)
		}
		later = &p
	}
	s.Minutes = ms / 60000
	for i := range cols.days {
		cols.days[i].Minutes = colMs[i] / 60000
	}
	s.Daily = cols.days
	for i, m := range hourMs {
		s.Hours[i] = m / 60000
	}
	for i, m := range weekdayMs {
		s.Weekdays[i] = m / 60000
	}
	for _, d := range slices.Sorted(maps.Keys(decades)) {
		dp := *decades[d]
		dp.Minutes = decadeMs[d] / 60000
		s.Decades = append(s.Decades, dp)
	}
	s.All = rank(v, counts, heard, order)
	s.All.Sittings = ranked(sittings, func(a, b *Sitting) int {
		return cmp.Or(cmp.Compare(a.A.Name, b.A.Name), cmp.Compare(a.B.Name, b.B.Name))
	})
	s.Songs, s.Artists, s.Albums = len(s.All.Tracks), len(s.All.Artists), len(s.All.Albums)
	s.TopArtists = s.All.Artists[:min(topCount, len(s.All.Artists))]
	s.TopAlbums = s.All.Albums[:min(topCount, len(s.All.Albums))]
	if !sp.Before.IsZero() && sp.Before.Before(sp.From) {
		t := countTotals(v, sp.Before.Unix(), from)
		s.Before = &t
	}
	return s
}

// noteSitting counts the artists of two plays in a row, the second of
// which, later, counted within the first's track's length and fifteen
// minutes after it, as one sitting of them: the first artists of the two
// tracks, when they are not the same artist.
func noteSitting(sittings map[string]*Sitting, v playsView, earlier, later loggedPlay) {
	a, b := &v.tracks[earlier.track], &v.tracks[later.track]
	if len(a.Artists) == 0 || len(b.Artists) == 0 || later.at-earlier.at > int64(a.DurationMs/1000+sittingGap) {
		return
	}
	x, y := a.Artists[0], b.Artists[0]
	if x.Name == y.Name {
		return
	}
	if y.Name < x.Name {
		x, y = y, x
	}
	key := x.Name + " / " + y.Name
	if st := sittings[key]; st != nil {
		st.Count++
		return
	}
	sittings[key] = &Sitting{A: x, B: y, Count: 1}
}

// countTotals sums up the plays of music of v from from up to until.
func countTotals(v playsView, from, until int64) Totals {
	var t Totals
	songs, artists, albums := map[string]bool{}, map[string]bool{}, map[string]bool{}
	seen := make([]bool, len(v.tracks))
	ms := 0
	for _, p := range v.plays {
		tr := &v.tracks[p.track]
		if p.at < from || p.at >= until || tr.IsEpisode() {
			continue
		}
		t.Plays++
		ms += playMs(p, tr)
		if seen[p.track] {
			continue
		}
		seen[p.track] = true
		songs[tr.ID] = true
		for _, a := range tr.Artists {
			artists[a.Name] = true
		}
		if al := tr.Album; al != nil && al.Name != "" {
			albums[cmp.Or(al.ID, al.Name)] = true
		}
	}
	t.Minutes = ms / 60000
	t.Songs, t.Artists, t.Albums = len(songs), len(artists), len(albums)
	return t
}

// rank sums up the plays counted of each track of v, by its ID, of each
// artist, by name, and of each album, and ranks them: counts holds the
// plays of each track of v and heard how long they sounded, in
// milliseconds, and order the tracks counted, by their latest play first,
// whose track and artists the sums show, as the history newest first had
// them.
func rank(v playsView, counts, heard []int, order []int32) *Ranking {
	tracks, artists := tops(v, counts, order)
	trackMs, artistMs := map[string]int{}, map[string]int{}
	albums := map[string]*AlbumPlays{}
	albumMs := map[string]int{}
	for _, i := range order {
		t, n, ms := v.tracks[i].Track, counts[i], heard[i]
		trackMs[t.ID] += ms
		for _, a := range t.Artists {
			artistMs[a.Name] += ms
		}
		if al := t.Album; al != nil && al.Name != "" {
			key := cmp.Or(al.ID, al.Name)
			if ap := albums[key]; ap != nil {
				ap.Plays += n
			} else {
				ap := &AlbumPlays{Album: *al, Plays: n}
				if len(t.Artists) > 0 {
					ap.Artist = t.Artists[0].Name
				}
				albums[key] = ap
			}
			albumMs[key] += ms
		}
	}
	for id, tp := range tracks {
		tp.Minutes = trackMs[id] / 60000
	}
	for name, ap := range artists {
		ap.Minutes = artistMs[name] / 60000
	}
	for key, ap := range albums {
		ap.Minutes = albumMs[key] / 60000
	}
	return &Ranking{
		Tracks:  ranked(tracks, byTrackPlays),
		Artists: ranked(artists, byArtistPlays),
		Albums:  ranked(albums, byAlbumPlays),
	}
}

// byTrackPlays ranks tracks by their plays, then by title and ID; artists
// and albums rank alike, by their plays and then their names, as Your
// year ranks them.
func byTrackPlays(a, b *TrackPlays) int {
	return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Track.Title, b.Track.Title), cmp.Compare(a.Track.ID, b.Track.ID))
}

func byArtistPlays(a, b *ArtistPlays) int {
	return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Artist.Name, b.Artist.Name))
}

func byAlbumPlays(a, b *AlbumPlays) int {
	return cmp.Or(b.Plays-a.Plays, cmp.Compare(a.Album.Name, b.Album.Name), cmp.Compare(a.Album.ID, b.Album.ID))
}

// ranked returns the sums of m in the order of rank.
func ranked[V any](m map[string]*V, rank func(a, b *V) int) []V {
	all := slices.SortedFunc(maps.Values(m), rank)
	out := make([]V, len(all))
	for i, v := range all {
		out[i] = *v
	}
	return out
}

// topOf returns the first n of the sums of m, in the order of rank: of
// years of plays, it sorts thousands of tracks, and keeps ten.
func topOf[V any](m map[string]*V, n int, rank func(a, b *V) int) []V {
	all := ranked(m, rank)
	return all[:min(n, len(all))]
}

// tops sums up the plays counted of each track of v, by its ID, and of
// each artist, by name: counts holds the plays of each track of v, and
// order the tracks counted, by their latest play first, whose track and
// artists the sums show, as the history newest first had them.
func tops(v playsView, counts []int, order []int32) (map[string]*TrackPlays, map[string]*ArtistPlays) {
	tracks := map[string]*TrackPlays{}
	artists := map[string]*ArtistPlays{}
	for _, i := range order {
		t, n := v.tracks[i].Track, counts[i]
		if tp := tracks[t.ID]; tp != nil {
			tp.Plays += n
		} else {
			tracks[t.ID] = &TrackPlays{Track: t, Plays: n}
		}
		for _, a := range t.Artists {
			// Services spell the same artist alike, not with the same ID.
			if ap := artists[a.Name]; ap != nil {
				ap.Plays += n
			} else {
				artists[a.Name] = &ArtistPlays{Artist: a, Plays: n}
			}
		}
	}
	return tracks, artists
}

// completeTracks gives the tracks of tops what the play log leaves out of
// them, as their covers: each as the history, the liked or disliked songs
// or a mix holds it. One the library no longer holds stays as the log has
// it; the year the log keeps stays where the library's has none.
func (l *Library) completeTracks(tops []TrackPlays) {
	want := make(map[string]int, len(tops))
	for i, tp := range tops {
		want[tp.Track.ID] = i
	}
	take := func(t media.Track) bool {
		if i, ok := want[t.ID]; ok {
			t.Year = cmp.Or(t.Year, tops[i].Track.Year)
			tops[i].Track = t
			delete(want, t.ID)
		}
		return len(want) == 0
	}
	if len(want) == 0 {
		return
	}
	d := l.file.Get()
	for _, p := range d.History {
		if take(p.Track) {
			return
		}
	}
	lists := [][]media.Track{d.Liked, d.Disliked}
	for _, p := range d.Playlists {
		lists = append(lists, p.Tracks)
	}
	for _, list := range lists {
		if slices.ContainsFunc(list, take) {
			return
		}
	}
}
