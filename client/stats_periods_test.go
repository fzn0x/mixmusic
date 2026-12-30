package main

import (
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharecard"
	"github.com/fzn0x/mixmusic/locales"
)

// statsNow is the day the tests of the periods run on: a Wednesday.
var statsNow = time.Date(2026, 3, 18, 12, 0, 0, 0, time.Local)

// statsSongs are the made-up songs of statsPlays: an album of 1994 and
// one of 2021, and one without a year.
func statsSongs() []media.Track {
	song := func(id, title, artist, album, year string) media.Track {
		t := media.Track{ID: id, Source: media.SourceYouTube, Title: title, Artists: []media.Ref{{Name: artist}}, DurationMs: 4 * 60000,
			Year: year}
		if album != "" {
			t.Album = &media.Ref{ID: "al-" + album, Name: album}
		}
		return t
	}
	return []media.Track{
		song("yt:glass", "Glass Harbor", "North Pier", "Paper Lanterns", "1994"),
		song("yt:moss", "Moss Garden", "Quiet Tide", "Slow Orchard", "2021"),
		song("yt:kite", "Kite Weather", "Low Orchard", "Slow Orchard", "2021"),
		song("yt:ferry", "Old Ferry", "North Pier", "", ""),
	}
}

// statsPlays are the plays of the tests of the periods, the latest first:
// in the week of statsNow, the week before, February, and 2025.
func statsPlays() []library.Play {
	sg := statsSongs()
	glass, moss, kite, ferry := sg[0], sg[1], sg[2], sg[3]
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, time.Local) }
	return []library.Play{
		{Track: glass, PlayedAt: at(3, 17, 21)},
		{Track: glass, PlayedAt: at(3, 16, 21)},
		{Track: moss, PlayedAt: at(3, 16, 8)},
		{Track: kite, PlayedAt: at(3, 12, 21)},
		{Track: ferry, PlayedAt: at(3, 10, 21)},
		{Track: moss, PlayedAt: at(2, 20, 8)},
		{Track: glass, PlayedAt: time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)},
	}
}

// statsShell is a test shell whose history is statsPlays, on statsNow.
func statsShell(t *testing.T) *shell {
	t.Helper()
	was := recapClock
	recapClock = func() time.Time { return statsNow }
	t.Cleanup(func() { recapClock = was })
	return newTestShellOf(t, func(o *app.Options) {
		data, err := json.Marshal(library.Data{History: statsPlays()})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(o.DataDir, "library.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	})
}

// TestPeriodSpans bounds weeks from Monday to Sunday, months and years in
// local time, back from the current one, and counts how far back the
// first play's goes.
func TestPeriodSpans(t *testing.T) {
	zone := time.FixedZone("UTC+7", 7*60*60)
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, zone) // a Sunday
	for _, tc := range []struct {
		kind        statsPeriod
		back        int
		from, until string
		months      bool
	}{
		{periodWeek, 0, "2026-02-23", "2026-03-02", false},
		{periodWeek, 1, "2026-02-16", "2026-02-23", false},
		{periodMonth, 0, "2026-03-01", "2026-04-01", false},
		{periodMonth, 3, "2025-12-01", "2026-01-01", false},
		{periodYear, 1, "2025-01-01", "2026-01-01", true},
	} {
		sp := periodSpan(tc.kind, now, tc.back)
		if got := sp.From.Format(time.DateOnly); got != tc.from || sp.Until.Format(time.DateOnly) != tc.until || sp.Months != tc.months ||
			sp.From.Location() != zone || sp.From.Hour() != 0 {
			t.Errorf("%d back %d: %v to %v, months %v", tc.kind, tc.back, sp.From, sp.Until, sp.Months)
		}
		if !sp.Before.Before(sp.From) {
			t.Errorf("%d back %d: the span before starts %v", tc.kind, tc.back, sp.Before)
		}
	}
	first := time.Date(2025, 12, 31, 23, 0, 0, 0, zone) // a Wednesday
	if got := periodsBack(periodWeek, first, now); got != 8 {
		t.Errorf("%d weeks back, want 8", got)
	}
	if got := periodsBack(periodMonth, first, now); got != 3 {
		t.Errorf("%d months back, want 3", got)
	}
	if got := periodsBack(periodYear, first, now); got != 1 {
		t.Errorf("%d years back, want 1", got)
	}
}

// TestStatsPeriods steps back through the weeks to the first play's, and
// forward to the current one, which shows first; a month and a year
// count theirs, the year by its months.
func TestStatsPeriods(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/stats")
	for _, want := range []string{"last 7 days", "last 30 days", "all time", "week", "month", "year"} {
		if !tt.HasText(want) {
			t.Fatalf("no %q pivot: %q", want, tt.Texts())
		}
	}
	click(t, s, tt, "week")
	week := periodLabel(periodWeek, periodSpan(periodWeek, statsNow, 0))
	if !tt.HasText(week) || !tt.HasText("Glass Harbor") || tt.HasText("Kite Weather") {
		t.Fatalf("the current week isn't %q: %q", week, tt.Texts())
	}
	tt.Click(locales.StatsLater()) // there's no week after the current one
	drain(s)
	tt.Frame()
	if !tt.HasText(week) {
		t.Errorf("Later went past the current week: %q", tt.Texts())
	}
	click(t, s, tt, locales.StatsEarlier())
	if before := periodLabel(periodWeek, periodSpan(periodWeek, statsNow, 1)); !tt.HasText(before) || !tt.HasText("Kite Weather") {
		t.Errorf("the week before isn't %q: %q", before, tt.Texts())
	}
	// The first play's week is the farthest back.
	most := periodsBack(periodWeek, time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local), statsNow)
	for range most - 1 {
		click(t, s, tt, locales.StatsEarlier())
	}
	tt.Click(locales.StatsEarlier())
	drain(s)
	tt.Frame()
	if first := periodLabel(periodWeek, periodSpan(periodWeek, statsNow, most)); most != 42 || !tt.HasText(first) {
		t.Errorf("the arrows went past the first play's week %q: %q", first, tt.Texts())
	}

	click(t, s, tt, "month")
	if !tt.HasText(dateIn(statsNow, "yMMMM")) || !tt.HasText(locales.StatsTotalSongs(4)) {
		t.Errorf("March doesn't count its 4 songs: %q", tt.Texts())
	}
	click(t, s, tt, "year")
	if !tt.HasText("2026") || !tt.HasText(locales.StatsMinutesEachMonth()) || !tt.HasText(dateIn(statsNow, "MMM")) {
		t.Errorf("2026 has no chart by month: %q", tt.Texts())
	}
	st := s.svc.Collection.StatsOf(periodSpan(periodYear, statsNow, 0))
	if len(st.Daily) != 12 || st.Plays != 6 {
		t.Errorf("2026 counts %d plays in %d columns", st.Plays, len(st.Daily))
	}
}

// TestStatsChange shows each total's change from the period before, and
// none where it had no plays.
func TestStatsChange(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	// March's 5 plays against February's 1.
	if !tt.HasText(changeOf(5, 1)) || !tt.HasText(locales.StatsChangeFrom("month")) {
		t.Errorf("March's change from February doesn't show: %q", tt.Texts())
	}
	click(t, s, tt, locales.StatsEarlier())
	if tt.HasText(locales.StatsChangeFrom("month")) {
		t.Errorf("February shows changes from January, which had no plays: %q", tt.Texts())
	}
}

// TestStatsHabits names the peak hour, and shows the decades once half
// the plays have a year.
func TestStatsHabits(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 2600)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	if want := locales.StatsPeakHour(hourAt(21)); !tt.HasText(want) {
		t.Errorf("no %q: %q", want, tt.Texts())
	}
	for _, want := range []string{locales.StatsByHour(), locales.StatsByWeekday(), locales.StatsByDecade()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if st := s.svc.Collection.StatsOf(periodSpan(periodMonth, statsNow, 0)); st.Dated != 4 || !decadesShown(st) {
		t.Errorf("March: %d of %d plays dated", st.Dated, st.Plays)
	}
	if !decadesShown(library.Stats{Totals: library.Totals{Plays: 5}, Dated: 3, Decades: []library.DecadePlays{{Decade: 1990}}}) ||
		decadesShown(library.Stats{Totals: library.Totals{Plays: 5}, Dated: 2, Decades: []library.DecadePlays{{Decade: 1990}}}) {
		t.Error("the decades show with fewer than half the plays dated, or not with more")
	}
}

// TestStatsShowAllAndFilter lists every song of a span on Show all, and
// keeps the lists to the artists the filter picks.
func TestStatsShowAllAndFilter(t *testing.T) {
	s := newTestShellOf(t, func(o *app.Options) {
		var plays []library.Play
		for i := range 12 {
			artist := "Artist " + string(rune('A'+i%3))
			tr := media.Track{ID: "yt:s" + string(rune('a'+i)), Source: media.SourceYouTube, Title: "Song " + string(rune('A'+i)),
				Artists: []media.Ref{{Name: artist}}, DurationMs: 180000}
			plays = append(plays, library.Play{Track: tr, PlayedAt: time.Now().Add(-time.Duration(i+1) * time.Minute)})
		}
		data, _ := json.Marshal(library.Data{History: plays})
		os.WriteFile(filepath.Join(o.DataDir, "library.json"), data, 0o644)
	})
	tt := testerOf(t, s, 1280, 3200)
	show(s, tt, "/stats")
	if tt.HasText("Song L · Artist C") {
		t.Fatal("the table shows before Show all")
	}
	click(t, s, tt, s.lk.sentence(locales.StatsShowAll(12)))
	tt.Advance(time.Second)
	if !tt.HasText("Song L · Artist C") {
		t.Errorf("Show all doesn't list the 12th song: %q", tt.Texts())
	}
	click(t, s, tt, s.lk.sentence(locales.StatsShowTop(10)))

	click(t, s, tt, locales.StatsFilter())
	if err := tt.ChooseMenuItem("Artist B"); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	drain(s)
	tt.Frame()
	if !tt.HasText("Song B") || tt.HasText("Song A") || !tt.HasText(locales.StatsFilterPicked(1)) {
		t.Errorf("the filter keeps more than Artist B's songs: %q", tt.Texts())
	}
}

// TestStatsRemoveFromStats takes a song's plays out of the stats after
// asking, from its menu among the top songs.
func TestStatsRemoveFromStats(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/stats")
	click(t, s, tt, "all time")
	if err := tt.RightClick("Glass Harbor"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.StatsRemove()); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	drain(s)
	tt.Frame()
	if !tt.HasText(locales.StatsRemoveQuestion("Glass Harbor")) {
		t.Fatalf("Remove from stats doesn't ask: %q", tt.Texts())
	}
	click(t, s, tt, locales.LibraryRemove())
	eventually(t, s, "the plays gone", func() bool {
		drain(s)
		return s.svc.Collection.Stats(0).Plays == 4
	})
	if n := s.svc.Collection.PlayCounts()["yt:glass"]; n != 0 {
		t.Errorf("the Plays sort counts %d plays of it", n)
	}
}

// TestStatsSave saves a period as a square and as a story, named after
// it, and makes a mix of its songs in the order of their plays.
func TestStatsSave(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 2600)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	month := dateIn(statsNow, "yMMMM")
	dir := t.TempDir()
	for _, tc := range []struct {
		button string
		size   sharecard.Size
		name   string
	}{{locales.RecapSaveImage(), sharecard.Square, "MixMusic " + month + ".png"},
		{locales.RecapSaveStory(), sharecard.Story, "MixMusic " + month + " story.png"}} {
		path := filepath.Join(dir, sizeName(tc.size)+".png")
		asked := savesTo(t, path)
		click(t, s, tt, tc.button)
		select {
		case opts := <-asked:
			if opts.DefaultPath != tc.name {
				t.Errorf("%s: the dialog proposes %q, want %q", tc.button, opts.DefaultPath, tc.name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s opened no save dialog", tc.button)
		}
		if got := decodedCard(t, s, path).Bounds().Size(); got != image.Pt(tc.size.W, tc.size.H) {
			t.Errorf("%s: %v", tc.button, got)
		}
	}
	card := statsCardOf(statsShown{st: s.svc.Collection.StatsOf(periodSpan(periodMonth, statsNow, 0)), name: month, dates: "Mar 1 – Mar 18, 2026"},
		s.lk.cardColors())(nil, sharecard.Story)
	var lines []string
	for _, l := range card.Lines {
		lines = append(lines, l.Text)
	}
	for _, want := range []string{strings.ToUpper(month), "Mar 1 – Mar 18, 2026", "1  Glass Harbor", strings.ToUpper(locales.RecapTopArtists())} {
		if !slices.Contains(lines, want) {
			t.Errorf("the story lacks %q: %q", want, lines)
		}
	}

	click(t, s, tt, locales.StatsSaveAsMix())
	if err := tt.ChooseMenuItem(locales.StatsMixEvery(4)); err != nil {
		t.Fatalf("%v: the menu holds %q", err, tt.Menu())
	}
	tt.Frame()
	if s.naming.Peek() == nil || s.naming.Peek().value.Peek() != locales.StatsMixName(month) {
		t.Fatalf("the name asked starts as %+v", s.naming)
	}
	click(t, s, tt, "create")
	eventually(t, s, "the new mix", func() bool {
		drain(s)
		return len(s.svc.Collection.Playlists()) == 1
	})
	mix, err := s.svc.Catalog.Playlist(context.Background(), s.svc.Collection.Playlists()[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tr := range mix.Tracks {
		ids = append(ids, tr.ID)
	}
	if ids[0] != "yt:glass" || len(ids) != 4 {
		t.Errorf("the mix holds %q, Glass Harbor first", ids)
	}
}

// TestStatsOnAPhone fits Stats in a phone's width: the period, the totals
// and the charts show whole.
func TestStatsOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	for _, size := range [][2]int{{392, 3200}, {360, 3200}} {
		s := statsShell(t)
		tt := testerOf(t, s, size[0], size[1])
		show(s, tt, "/stats")
		click(t, s, tt, "week")
		click(t, s, tt, locales.StatsEarlier())
		label := periodLabel(periodWeek, periodSpan(periodWeek, statsNow, 1))
		r, ok := tt.Find(label)
		if !ok || r.X+r.W > float32(size[0]) {
			t.Errorf("%v: the week %q is at %+v", size, label, r)
		}
		for _, want := range []string{locales.StatsTotalMinutes(8), locales.StatsTotalAlbums(1), locales.StatsByHour(), locales.LyricsShareSend()} {
			got, ok := tt.Find(want)
			if !ok || got.X+got.W > float32(size[0])+1 {
				t.Errorf("%v: %q is at %+v, of %q", size, want, got, tt.Texts())
			}
		}
		if dir := os.Getenv("MIXMUSIC_RENDER"); dir != "" {
			renderTo(t, s, tt, dir, "stats-phone-"+string(rune('0'+size[0]/100)))
		}
	}
}

// TestStatsRender renders Stats' month, for a look at it.
func TestStatsRender(t *testing.T) {
	dir := os.Getenv("MIXMUSIC_RENDER")
	if dir == "" {
		t.Skip("MIXMUSIC_RENDER names no folder")
	}
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	tt.MoveTo(pt(10, 10))
	tt.Frame()
	renderTo(t, s, tt, dir, "stats-month")
}

// TestStatsGenres ranks the genres of the artists whose genres are known,
// with their credit, and shows none before any is known.
func TestStatsGenres(t *testing.T) {
	s := statsShell(t)
	tt := testerOf(t, s, 1280, 3000)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	if tt.HasText(locales.StatsGenresFrom()) {
		t.Fatalf("genres show before any is known: %q", tt.Texts())
	}

	was := recapClock
	s = newTestShellOf(t, func(o *app.Options) {
		data, _ := json.Marshal(library.Data{History: statsPlays()})
		os.WriteFile(filepath.Join(o.DataDir, "library.json"), data, 0o644)
		genres := `{"north pier": {"name": "North Pier", "mbid": "m1", "genres": ["shoegaze", "dream pop"], "asked": "2026-03-01T00:00:00Z"},
			"quiet tide": {"name": "Quiet Tide", "mbid": "m2", "genres": ["r&b"], "asked": "2026-03-01T00:00:00Z"}}`
		os.MkdirAll(o.CacheDir, 0o755)
		os.WriteFile(filepath.Join(o.CacheDir, "artist-genres.json"), []byte(genres), 0o644)
	})
	recapClock = func() time.Time { return statsNow }
	t.Cleanup(func() { recapClock = was })
	tt = testerOf(t, s, 1280, 3000)
	show(s, tt, "/stats")
	click(t, s, tt, "month")
	for _, want := range []string{"Shoegaze", "Dream pop", "R&B", locales.StatsGenresFrom()} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	got, _ := s.svc.Collection.TopGenres(s.svc.Collection.StatsOf(periodSpan(periodMonth, statsNow, 0)).All.Artists)
	if len(got) != 3 || got[0].Genre != "Dream pop" || got[0].Plays != 3 {
		t.Errorf("March's genres %+v", got)
	}
}
