package library

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestStats(t *testing.T) {
	l := open(t)
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("sp:b", media.SourceSpotify, "B")
	l.RecordPlay(a)
	l.RecordPlay(b)
	l.RecordPlay(a)
	s := l.Stats(0)
	if s.Plays != 3 || s.YouTube != 2 || s.Spotify != 1 || s.Minutes != 9 {
		t.Errorf("stats = %+v", s)
	}
	if s.TopTracks[0].Track.ID != "yt:a" || s.TopTracks[0].Plays != 2 || s.TopArtists[0].Artist.Name != "A" {
		t.Errorf("top = %+v %+v", s.TopTracks, s.TopArtists)
	}
	now = now.AddDate(0, 0, 10)
	if s := l.Stats(7); s.Plays != 0 {
		t.Errorf("plays older than a week counted: %+v", s)
	}
}

func TestStatsDaily(t *testing.T) {
	l := open(t)
	zone := time.FixedZone("UTC+7", 7*60*60)
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, zone)
	l.now = func() time.Time { return now }
	a := tr("yt:a", media.SourceYouTube, "A")
	// Two plays on the 16th, local time; one just after midnight of the 18th.
	now = time.Date(2026, 10, 16, 9, 0, 0, 0, zone)
	l.RecordPlay(a)
	l.RecordPlay(a)
	now = time.Date(2026, 10, 18, 0, 30, 0, 0, zone)
	l.RecordPlay(a)
	now = time.Date(2026, 10, 18, 12, 0, 0, 0, zone)

	s := l.Stats(7)
	if len(s.Daily) != 7 || s.Daily[0].Date != "2026-10-12" || s.Daily[6].Date != "2026-10-18" {
		t.Fatalf("daily days = %+v", s.Daily)
	}
	if d := s.Daily[4]; d.Date != "2026-10-16" || d.Plays != 2 || d.Minutes != 6 {
		t.Errorf("the 16th = %+v", d)
	}
	if d := s.Daily[6]; d.Plays != 1 || d.Minutes != 3 {
		t.Errorf("the 18th = %+v", d)
	}
	if d := s.Daily[5]; d.Plays != 0 || d.Minutes != 0 {
		t.Errorf("a day without plays = %+v", d)
	}
	if all := l.Stats(0); len(all.Daily) != 90 || all.Daily[89].Plays != 1 {
		t.Errorf("all time covers %d days, last %+v", len(all.Daily), all.Daily[len(all.Daily)-1])
	}
}

// TestStatsSittings counts the first artists of two plays in a row as one
// sitting when the second counted within the first's length and fifteen
// minutes, and not for the same artist twice or a long wait.
func TestStatsSittings(t *testing.T) {
	l := open(t)
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	a, b, c := tr("yt:a", media.SourceYouTube, "A"), tr("yt:b", media.SourceYouTube, "B"), tr("yt:c", media.SourceYouTube, "C")
	a2 := tr("yt:a2", media.SourceYouTube, "A")
	play := func(t media.Track, after time.Duration) {
		now = now.Add(after)
		if err := l.RecordPlay(t); err != nil {
			panic(err)
		}
	}
	play(b, 0)
	play(a, 5*time.Minute)                // B then A: one sitting
	play(a2, time.Minute)                 // A then A: not a pair
	play(c, 3*time.Minute+16*time.Minute) // within 3 min length + 15 min is 18: this is 19
	play(b, 10*time.Minute)               // C then B: one sitting
	got := l.Stats(0).All.Sittings
	if len(got) != 2 || got[0].A.Name != "A" || got[0].B.Name != "B" || got[0].Count != 1 ||
		got[1].A.Name != "B" || got[1].B.Name != "C" || got[1].Count != 1 {
		t.Errorf("sittings = %+v", got)
	}
}
