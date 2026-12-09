package library

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestPlaysByMonth counts a song's plays of the last 30 days apart from
// those before, one song across its uploads, and leaves episodes out.
func TestPlaysByMonth(t *testing.T) {
	l := openIn(t, t.TempDir())
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	song := func(id, title string) media.Track {
		return media.Track{ID: id, Title: title, Artists: []media.Ref{{Name: "Band"}}}
	}
	day := func(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }
	episode := song("yt:e", "Episode")
	episode.Episode = &media.Episode{}
	withLog(t, l, []Play{
		{Track: song("yt:a", "Song"), PlayedAt: day(200)},
		{Track: song("yt:a", "Song"), PlayedAt: day(100)},
		{Track: song("yt:a2", "Song (Official Video)"), PlayedAt: day(60)},
		{Track: song("yt:a", "Song"), PlayedAt: day(3)},
		{Track: song("yt:b", "Other"), PlayedAt: day(2)},
		{Track: episode, PlayedAt: day(1)},
	})
	got := l.PlaysByMonth(now)
	if m := got[media.SongKey(song("", "Song"))]; m.Recent != 1 || m.Before != 3 {
		t.Errorf("Song: %+v", m)
	}
	if m := got[media.SongKey(song("", "Other"))]; m.Recent != 1 || m.Before != 0 {
		t.Errorf("Other: %+v", m)
	}
	if len(got) != 2 {
		t.Errorf("%d songs, the episode among them: %+v", len(got), got)
	}
	n := 0
	l.EachPlay(func(LoggedPlay) bool { n++; return n < 2 })
	if n != 2 {
		t.Errorf("EachPlay went on past false: %d", n)
	}
}
