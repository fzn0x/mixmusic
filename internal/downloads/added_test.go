package downloads

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestDownloadedTracksSayWhenTheyJoined is #1249: the tracks of the
// snapshot carry the time they were asked for, which the library search's
// Recently added sorts by.
func TestDownloadedTracksSayWhenTheyJoined(t *testing.T) {
	f := &fetcher{}
	m := open(t, t.TempDir(), Options{Fetcher: f})
	before := time.Now().UnixMilli()
	m.Add([]media.Track{yt("aaaaaaaaaaa", "One")}, "best")
	after := time.Now().UnixMilli()
	m.Start()
	until(t, "the download", func() bool { return m.Status().Tracks == 1 })
	got := m.Snapshot().Tracks()
	if len(got) != 1 || got[0].Added < before || got[0].Added > after {
		t.Errorf("the track's time is %v, want between %d and %d", got, before, after)
	}
}

// TestMergeKeepsTheEarlierDownloadTime: a track held by both folders keeps
// the time it was first asked for.
func TestMergeKeepsTheEarlierDownloadTime(t *testing.T) {
	early, late := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	mk := func(at time.Time) *index {
		x := newIndex()
		x.Tracks["yt:a"] = &entry{Track: media.Track{ID: "yt:a"}, Pins: []string{"track"}, Added: at}
		return x
	}
	if got := merge(mk(late), mk(early)).Tracks["yt:a"].Added; !got.Equal(early) {
		t.Errorf("the merged time is %v, want %v", got, early)
	}
	if got := merge(mk(early), mk(late)).Tracks["yt:a"].Added; !got.Equal(early) {
		t.Errorf("the merged time is %v, want %v", got, early)
	}
}

// TestRestoredDownloadsKeepTheirTime: a backup's list says when each track
// was first asked for, and downloading it again into a fresh folder keeps
// that time, where Add stamps the moment.
func TestRestoredDownloadsKeepTheirTime(t *testing.T) {
	old := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	src := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
	src.Add([]media.Track{yt("aaaaaaaaaaa", "One")}, "best")
	src.AddCollection(Collection{ID: "playlist:p", Kind: "playlist"}, []media.Track{yt("bbbbbbbbbbb", "Two")}, "best")
	src.mu.Lock()
	for _, e := range src.idx.Tracks {
		e.Added = old
	}
	src.mu.Unlock()
	l := src.Listing()
	if len(l.Tracks) != 1 || l.Tracks[0].Added != old.UnixMilli() || len(l.Collections) != 1 || l.Collections[0].Items[0].Added != old.UnixMilli() {
		t.Fatalf("the listing holds %+v", l)
	}

	fresh := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
	fresh.AddRestored(l.Tracks, "best")
	fresh.AddCollectionRestored(Collection{ID: "playlist:p", Kind: "playlist"}, l.Collections[0].Items, "best")
	// A track that carries a time but isn't restored takes the moment.
	three := yt("ccccccccccc", "Three")
	three.Added = old.UnixMilli()
	fresh.Add([]media.Track{three}, "best")
	fresh.mu.Lock()
	defer fresh.mu.Unlock()
	for id, e := range fresh.idx.Tracks {
		restored := id != "yt:ccccccccccc"
		if restored != e.Added.Equal(old) {
			t.Errorf("%s was added at %v, restored %v", id, e.Added, restored)
		}
	}
	if fresh.restoring {
		t.Error("restoring stayed on")
	}
}
