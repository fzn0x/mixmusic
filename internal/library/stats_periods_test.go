package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestStatsSentenceAndChartCoverTheSameDays counts the last days as their
// chart has them, whole days of the calendar: a play late on the day
// before the chart's first counts in neither (#544).
func TestStatsSentenceAndChartCoverTheSameDays(t *testing.T) {
	l := open(t)
	now := time.Date(2026, 10, 12, 23, 30, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	l.RecordPlay(tr("yt:a", media.SourceYouTube, "A")) // the day before the chart
	now = time.Date(2026, 10, 13, 0, 10, 0, 0, time.UTC)
	l.RecordPlay(tr("yt:b", media.SourceYouTube, "B")) // the chart's first day
	now = time.Date(2026, 10, 19, 23, 50, 0, 0, time.UTC)
	s := l.Stats(7)
	chart := 0
	for _, d := range s.Daily {
		chart += d.Plays
	}
	if s.Plays != 1 || chart != 1 || s.Daily[0].Date != "2026-10-13" {
		t.Errorf("the sentence counts %d plays and the chart %d from %s, want 1 and 1 from 2026-10-13", s.Plays, chart, s.Daily[0].Date)
	}
	if s.Before == nil || s.Before.Plays != 1 {
		t.Errorf("the 7 days before = %+v, want the play of the 12th", s.Before)
	}
}

// TestStatsOfCalendarSpans counts a week, a month and a year, the year's
// chart by its months, with the totals of the span before for the change
// of each.
func TestStatsOfCalendarSpans(t *testing.T) {
	l := open(t)
	zone := time.FixedZone("UTC+7", 7*60*60)
	var now time.Time
	l.now = func() time.Time { return now }
	play := func(at time.Time, track media.Track) {
		now = at
		if err := l.RecordPlay(track); err != nil {
			t.Fatal(err)
		}
	}
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("sp:b", media.SourceSpotify, "B")
	play(time.Date(2026, 2, 27, 10, 0, 0, 0, zone), a)
	play(time.Date(2026, 3, 2, 10, 0, 0, 0, zone), a) // a Monday
	play(time.Date(2026, 3, 8, 23, 0, 0, 0, zone), b) // its Sunday
	play(time.Date(2026, 3, 9, 0, 30, 0, 0, zone), b) // the next Monday
	play(time.Date(2026, 12, 31, 22, 0, 0, 0, zone), a)
	now = time.Date(2027, 1, 5, 12, 0, 0, 0, zone)

	week := l.StatsOf(Span{From: time.Date(2026, 3, 2, 0, 0, 0, 0, zone), Until: time.Date(2026, 3, 9, 0, 0, 0, 0, zone),
		Before: time.Date(2026, 2, 23, 0, 0, 0, 0, zone)})
	if week.Plays != 2 || len(week.Daily) != 7 || week.Daily[0].Plays != 1 || week.Daily[6].Plays != 1 {
		t.Errorf("the week of March 2: %d plays, days %+v", week.Plays, week.Daily)
	}
	if week.Before == nil || week.Before.Plays != 1 || week.Before.Songs != 1 {
		t.Errorf("the week before = %+v", week.Before)
	}
	month := l.StatsOf(Span{From: time.Date(2026, 3, 1, 0, 0, 0, 0, zone), Until: time.Date(2026, 4, 1, 0, 0, 0, 0, zone)})
	if month.Plays != 3 || len(month.Daily) != 31 || month.Songs != 2 || month.Artists != 2 || month.Before != nil {
		t.Errorf("March: %d plays over %d days, %d songs, %d artists, before %+v", month.Plays, len(month.Daily), month.Songs,
			month.Artists, month.Before)
	}
	year := l.StatsOf(Span{From: time.Date(2026, 1, 1, 0, 0, 0, 0, zone), Until: time.Date(2027, 1, 1, 0, 0, 0, 0, zone),
		Before: time.Date(2025, 1, 1, 0, 0, 0, 0, zone), Months: true})
	if year.Plays != 5 || len(year.Daily) != 12 || year.Daily[1].Plays != 1 || year.Daily[2].Plays != 3 || year.Daily[11].Plays != 1 {
		t.Errorf("2026: %d plays, months %+v", year.Plays, year.Daily)
	}
	if year.Daily[2].Date != "2026-03-01" {
		t.Errorf("March's column is dated %s", year.Daily[2].Date)
	}
	if year.Before == nil || year.Before.Plays != 0 {
		t.Errorf("2025 = %+v, want a span of no plays", year.Before)
	}
	if first, ok := l.FirstPlayed(); !ok || !first.Equal(time.Date(2026, 2, 27, 10, 0, 0, 0, zone)) {
		t.Errorf("the first play counted at %v, %v", first, ok)
	}
}

// TestStatsCountTheTimeHeard counts the minutes each play sounded, as
// MixMusic writes them, the listed length of the plays written before, and
// the time a live stream played.
func TestStatsCountTheTimeHeard(t *testing.T) {
	l := open(t)
	a := tr("yt:a", media.SourceYouTube, "A") // 3 minutes long
	live := tr("yt:live", media.SourceYouTube, "Radio")
	live.DurationMs = 0
	l.RecordPlay(a)                         // before #544: its 3 minutes
	l.RecordPlayHeard(a, 31*time.Second)    // skipped after 31 seconds
	l.RecordPlayHeard(live, 40*time.Second) // a live stream, which plays on
	if err := l.Heard(live.ID, 20*time.Minute); err != nil {
		t.Fatal(err)
	}
	s := l.Stats(0)
	// 180 s + 31 s + 1,200 s
	if s.Minutes != 23 {
		t.Errorf("%d minutes, want 23", s.Minutes)
	}
	if top := s.All.Tracks; len(top) != 2 || top[0].Track.ID != a.ID || top[0].Minutes != 3 || top[1].Minutes != 20 {
		t.Errorf("tracks %+v", top)
	}
	// Heard never takes time away, and leaves an older play alone.
	l.Heard(live.ID, time.Minute)
	l.Heard("yt:never", time.Hour)
	if s := l.Stats(0); s.Minutes != 23 {
		t.Errorf("%d minutes after a smaller time and an unknown track", s.Minutes)
	}
}

// TestStatsHabits counts the different songs, artists and albums, the
// minutes by hour, weekday and the decade of each album, each play once
// by its local time.
func TestStatsHabits(t *testing.T) {
	l := open(t)
	zone := time.FixedZone("UTC-5", -5*60*60)
	var now time.Time
	l.now = func() time.Time { return now }
	old := tr("yt:old", media.SourceYouTube, "A")
	old.Album, old.Year = &media.Ref{ID: "al1", Name: "First"}, "1994"
	duet := tr("sp:duet", media.SourceSpotify, "B")
	duet.Artists = append(duet.Artists, media.Ref{Name: "C"})
	duet.Album, duet.Year = &media.Ref{ID: "al2", Name: "Second"}, "2021"
	undated := tr("yt:new", media.SourceYouTube, "A")
	for _, p := range []struct {
		at time.Time
		t  media.Track
	}{
		{time.Date(2026, 6, 1, 22, 15, 0, 0, zone), old},   // a Monday, 22:00
		{time.Date(2026, 6, 2, 22, 40, 0, 0, zone), old},   // a Tuesday, 22:00
		{time.Date(2026, 6, 6, 8, 0, 0, 0, zone), duet},    // a Saturday, 8:00
		{time.Date(2026, 6, 7, 8, 5, 0, 0, zone), undated}, // a Sunday, 8:00
	} {
		now = p.at
		l.RecordPlay(p.t)
	}
	s := l.Stats(0)
	if s.Songs != 3 || s.Artists != 3 || s.Albums != 2 {
		t.Errorf("%d songs, %d artists, %d albums, want 3, 3, 2", s.Songs, s.Artists, s.Albums)
	}
	if s.Hours[22] != 6 || s.Hours[8] != 6 || s.Hours[3] != 0 {
		t.Errorf("hours %v", s.Hours)
	}
	if s.Weekdays[time.Monday] != 3 || s.Weekdays[time.Saturday] != 3 || s.Weekdays[time.Sunday] != 3 || s.Weekdays[time.Friday] != 0 {
		t.Errorf("weekdays %v", s.Weekdays)
	}
	if s.Dated != 3 || len(s.Decades) != 2 || s.Decades[0] != (DecadePlays{Decade: 1990, Plays: 2, Minutes: 6}) ||
		s.Decades[1].Decade != 2020 {
		t.Errorf("%d dated, decades %+v", s.Dated, s.Decades)
	}
	if len(s.TopAlbums) != 2 || s.TopAlbums[0].Album.Name != "First" || s.TopAlbums[0].Minutes != 6 || s.TopAlbums[0].Artist != "A" {
		t.Errorf("albums %+v", s.TopAlbums)
	}
	if len(s.TopArtists) != 3 || s.TopArtists[0].Artist.Name != "A" || s.TopArtists[0].Plays != 3 || s.TopArtists[0].Minutes != 9 {
		t.Errorf("artists %+v", s.TopArtists)
	}
}

// TestStatsRankTenAndAll ranks the ten most played tracks, artists and
// albums, and every one in All.
func TestStatsRankTenAndAll(t *testing.T) {
	l := open(t)
	for i := range 12 {
		song := tr("yt:"+string(rune('a'+i)), media.SourceYouTube, "Artist "+string(rune('a'+i)))
		song.Album = &media.Ref{ID: "al" + song.ID, Name: "Album " + song.ID}
		for range 12 - i {
			l.RecordPlay(song)
		}
	}
	s := l.Stats(0)
	if len(s.TopTracks) != 10 || len(s.TopArtists) != 10 || len(s.TopAlbums) != 10 {
		t.Errorf("%d top tracks, %d artists, %d albums, want 10 each", len(s.TopTracks), len(s.TopArtists), len(s.TopAlbums))
	}
	if len(s.All.Tracks) != 12 || len(s.All.Artists) != 12 || len(s.All.Albums) != 12 || s.All.Tracks[11].Plays != 1 {
		t.Errorf("all: %d tracks, %d artists, %d albums", len(s.All.Tracks), len(s.All.Artists), len(s.All.Albums))
	}
	if s.TopAlbums[0].Plays != 12 || s.TopAlbums[0].Album.Name != "Album yt:a" {
		t.Errorf("the top album = %+v", s.TopAlbums[0])
	}
}

// TestPlayLogKeepsTheTimeHeard writes the time a play sounded with it, and
// as it ends in a line of its own, which a restart reads, and a whole
// write folds into the play's line.
func TestPlayLogKeepsTheTimeHeard(t *testing.T) {
	dir := t.TempDir()
	l := openIn(t, dir)
	a := tr("yt:a", media.SourceYouTube, "A")
	a.Year = "2003"
	if err := l.RecordPlayHeard(a, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := l.Heard(a.ID, 95*time.Second); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, playLogName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"heardMs":30000`) || !strings.Contains(lines[0], `"year":"2003"`) ||
		!strings.HasPrefix(lines[1], `{"heard":"`) || !strings.Contains(lines[1], `"heardMs":95000`) {
		t.Fatalf("the log holds %q", lines)
	}
	again := openIn(t, dir)
	if s := again.Stats(0); s.Minutes != 1 || s.Plays != 1 || s.All.Tracks[0].Track.Year != "2003" {
		t.Errorf("after a restart: %d plays of %d minutes, year %q", s.Plays, s.Minutes, s.All.Tracks[0].Track.Year)
	}
	if again.plays.plays[0].heardMs != 95000 {
		t.Errorf("heard %d ms, want 95000", again.plays.plays[0].heardMs)
	}
	// A whole write keeps the time in the play's own line.
	if _, err := again.RemoveFromStats("yt:none"); err != nil {
		t.Fatal(err)
	}
	again.RecordPlay(tr("yt:b", media.SourceYouTube, "B"))
	if _, err := again.RemoveFromStats("yt:b"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, playLogName))
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 1 || !strings.Contains(lines[0], `"heardMs":95000`) {
		t.Errorf("written whole, the log holds %q", lines)
	}
}

// TestRemoveFromStats takes a song's plays out of the play log, which the
// stats, Your year and the Plays sort no longer count, after a restart
// too; the history keeps them.
func TestRemoveFromStats(t *testing.T) {
	dir := t.TempDir()
	l := openIn(t, dir)
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("yt:b", media.SourceYouTube, "B")
	l.RecordPlay(a)
	l.RecordPlay(b)
	l.RecordPlay(a)
	v := l.Version()
	n, err := l.RemoveFromStats(a.ID)
	if err != nil || n != 2 {
		t.Fatalf("removed %d plays: %v", n, err)
	}
	if l.Version() == v {
		t.Error("the library's version stayed, as the Plays sort would")
	}
	if s := l.Stats(0); s.Plays != 1 || s.TopTracks[0].Track.ID != b.ID {
		t.Errorf("stats after removing: %+v", s.TopTracks)
	}
	if c := l.PlayCounts(); c[a.ID] != 0 || c[b.ID] != 1 {
		t.Errorf("play counts %v", c)
	}
	if r := l.Recap(time.Now().Year()); r.Plays != 1 {
		t.Errorf("the recap counts %d plays", r.Plays)
	}
	if h := l.History(0); len(h) != 3 {
		t.Errorf("the history holds %d plays, want 3", len(h))
	}
	if got := loggedIDs(openIn(t, dir)); len(got) != 1 || got[0] != b.ID {
		t.Errorf("after a restart, the log holds %q", got)
	}
}
