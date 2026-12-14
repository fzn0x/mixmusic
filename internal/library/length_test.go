package library

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestSetLength: a track a shelf listed without its length takes the one
// its stream told, in the liked songs and every mix that holds it, and a
// track liked or added afterwards has it at once (#1232).
func TestSetLength(t *testing.T) {
	l := open(t)
	bare := tr("yt:gaqian", media.SourceYouTube, "A")
	bare.DurationMs = 0
	known := tr("yt:known", media.SourceYouTube, "B")
	l.SetLiked(bare, true)
	l.SetLiked(known, true)
	mix, err := l.CreatePlaylist("Tes", "", []media.Track{known, bare})
	if err != nil {
		t.Fatal(err)
	}

	if err := l.SetLength("yt:gaqian", 282000); err != nil {
		t.Fatal(err)
	}
	if err := l.SetLength("yt:known", 1000); err != nil {
		t.Fatal(err)
	}
	for _, x := range l.Liked() {
		if want := map[string]int{"yt:gaqian": 282000, "yt:known": 180000}[x.ID]; x.DurationMs != want {
			t.Errorf("liked %s lasts %d ms, want %d", x.ID, x.DurationMs, want)
		}
	}
	_, mixID, _ := media.ParseID(mix.ID)
	p, err := l.Playlist(mixID)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Tracks[1].DurationMs; got != 282000 {
		t.Errorf("the mix's track lasts %d ms, want 282000", got)
	}
	if got := p.Tracks[0].DurationMs; got != 180000 {
		t.Errorf("a length the mix held changed to %d", got)
	}

	// Liked again after its length was told, from a row without one.
	l.SetLiked(bare, false)
	l.SetLiked(bare, true)
	if got := l.Liked()[0].DurationMs; got != 282000 {
		t.Errorf("a track liked after its length was told lasts %d ms, want 282000", got)
	}
	other, err := l.CreatePlaylist("Other", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, otherID, _ := media.ParseID(other.ID)
	if err := l.AddToPlaylist(otherID, []media.Track{bare}); err != nil {
		t.Fatal(err)
	}
	if p, _ := l.Playlist(otherID); p.Tracks[0].DurationMs != 282000 {
		t.Errorf("a track added to a mix lasts %d ms, want 282000", p.Tracks[0].DurationMs)
	}
}
