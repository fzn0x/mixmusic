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
