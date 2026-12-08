package library

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestRemovePlay takes one play out of the history and the play log, the
// other plays of its track staying, and the stats counting them alone,
// after a restart too (#662).
func TestRemovePlay(t *testing.T) {
	dir := t.TempDir()
	l := openIn(t, dir)
	clockFrom(l, time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC))
	a, b := tr("yt:a", media.SourceYouTube, "A"), tr("yt:b", media.SourceYouTube, "B")
	l.RecordPlay(a)
	l.RecordPlay(b)
	l.RecordPlay(a)
	h := l.History(0)
	if len(h) != 3 {
		t.Fatalf("the history holds %d plays", len(h))
	}
	v := l.Version()
	// The first play of A, the last of the history.
	if err := l.RemovePlay(h[2]); err != nil {
		t.Fatal(err)
	}
	if l.Version() == v {
		t.Error("the library's version stayed, as the windows would")
	}
	got := l.History(0)
	if len(got) != 2 || got[0].Track.ID != a.ID || !got[0].PlayedAt.Equal(h[0].PlayedAt) || got[1].Track.ID != b.ID {
		t.Errorf("the history holds %+v", got)
	}
	if c := l.PlayCounts(); c[a.ID] != 1 || c[b.ID] != 1 {
		t.Errorf("play counts %v", c)
	}
	if s := l.Stats(0); s.Plays != 2 {
		t.Errorf("the stats count %d plays, want 2", s.Plays)
	}
	if ids := loggedIDs(openIn(t, dir)); len(ids) != 2 || ids[0] != b.ID || ids[1] != a.ID {
		t.Errorf("after a restart, the log holds %q", ids)
	}

	// A play that's gone already changes nothing.
	if err := l.RemovePlay(h[2]); err != nil {
		t.Fatal(err)
	}
	if c := l.PlayCounts(); c[a.ID] != 1 || len(l.History(0)) != 2 {
		t.Errorf("removed again: counts %v", c)
	}
}
