package localfiles

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The songs here are made up, as in index_test.go.

// addedOrder are the titles of the tracks of x, newest first.
func addedOrder(x *Index) []string {
	tracks := x.Tracks()
	ranks := x.AddedRanks()
	slices.SortFunc(tracks, func(a, b media.Track) int { return ranks[a.ID] - ranks[b.ID] })
	return titles(tracks)
}

// TestAdded stamps each file with when a scan, or the watch, first saw it,
// which it keeps as the file changes, and ranks the tracks by it, newest
// first: those that came at once by their times of change, and those
// indexed before the stamp by their times of change alone.
func TestAdded(t *testing.T) {
	ti := newIndex(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ti.now = func() time.Time { return now }
	a := ti.write(t, "a.mp3", "Slow Tide|Orin Vale", 3*time.Hour)
	ti.write(t, "b.mp3", "Low Water|Orin Vale", 2*time.Hour)
	ti.scan(t)
	if e, _ := ti.Entry(a); e.Added != now.UnixNano() {
		t.Errorf("added %d, want %d", e.Added, now.UnixNano())
	}
	if got, want := addedOrder(ti.Index), []string{"Low Water", "Slow Tide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("of one scan %q, want %q, the one changed last first", got, want)
	}

	// A day on: a new file comes first, and one changed keeps its day.
	now = now.Add(24 * time.Hour)
	ti.write(t, "c.mp3", "Gulls at Noon|Orin Vale", 5*time.Hour)
	ti.write(t, "a.mp3", "Slow Tide (edit)|Orin Vale", time.Minute)
	ti.scan(t)
	if e, _ := ti.Entry(a); e.Added != now.Add(-24*time.Hour).UnixNano() {
		t.Error("a file changed took a new time of its coming")
	}
	if got, want := addedOrder(ti.Index), []string{"Gulls at Noon", "Slow Tide (edit)", "Low Water"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a day on %q, want %q", got, want)
	}

	// The watch stamps the files it finds new too.
	now = now.Add(time.Hour)
	d := ti.write(t, "d.mp3", "Paper Kites|Ada Field", 10*time.Hour)
	ti.update(context.Background(), map[string]bool{d: true})
	if got := addedOrder(ti.Index); got[0] != "Paper Kites" {
		t.Errorf("after the watch %q, want Paper Kites first", got)
	}
	came := now
	now = now.Add(time.Hour)
	ti.Reread([]string{d})
	if e, _ := ti.Entry(d); e.Added != came.UnixNano() {
		t.Error("a file read again took a new time of its coming")
	}

	// Files indexed before the stamp sort by their times of change.
	x := ti.open(t, filepath.Join(t.TempDir(), "local-files.json"), filepath.Join(t.TempDir(), "art"))
	x.entries = map[string]Entry{}
	for _, e := range []Entry{
		{Path: filepath.Join(ti.dir, "x.mp3"), Title: "Old", Modified: 1},
		{Path: filepath.Join(ti.dir, "y.mp3"), Title: "Newer", Modified: 3},
		{Path: filepath.Join(ti.dir, "z.mp3"), Title: "Stamped", Modified: 2, Added: 2},
	} {
		x.entries[e.Path] = e
	}
	if got, want := addedOrder(x), []string{"Newer", "Stamped", "Old"}; !reflect.DeepEqual(got, want) {
		t.Errorf("of files indexed before %q, want %q", got, want)
	}
}

// TestSearchSaysWhenFilesCame is #1249: the tracks a search finds carry the
// time their files came, in milliseconds.
func TestSearchSaysWhenFilesCame(t *testing.T) {
	ti := newIndex(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ti.now = func() time.Time { return now }
	ti.write(t, "a.mp3", "Slow Tide|Orin Vale", 3*time.Hour)
	ti.scan(t)
	got := ti.Search("slow", 10).Tracks
	if len(got) != 1 || got[0].Added != now.UnixMilli() {
		t.Errorf("found %+v, want the time %d", got, now.UnixMilli())
	}
}

// TestSearchNewestPicksTheLatestFiles: of more matches than the limit, the
// newest comes, though it sorts last by its title, and first.
func TestSearchNewestPicksTheLatestFiles(t *testing.T) {
	ti := newIndex(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ti.now = func() time.Time { return now }
	for i := 0; i < 59; i++ {
		ti.write(t, fmt.Sprintf("t%02d.mp3", i), fmt.Sprintf("Tune %02d|Orin Vale", i), time.Hour)
	}
	ti.scan(t)
	now = now.Add(24 * time.Hour)
	ti.write(t, "t59.mp3", "Tune 59|Orin Vale", time.Hour)
	ti.scan(t)
	if got := ti.Search("tune", 50).Tracks; len(got) != 50 || got[len(got)-1].Title == "Tune 59" {
		t.Fatalf("Search holds the last title: %d tracks", len(got))
	}
	got := ti.SearchNewest("tune", 50).Tracks
	if len(got) != 50 || got[0].Title != "Tune 59" || got[0].Added != now.UnixMilli() {
		t.Errorf("SearchNewest found %d tracks, the first %+v", len(got), got[0])
	}
}
