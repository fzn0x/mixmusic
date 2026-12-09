package library

import (
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestBlockArtists keeps the artists blocked in the file, the last blocked
// first, with no limit, and the blocklist the lists ask of follows them.
func TestBlockArtists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.BlockedArtists()) != 0 || !l.Blocklist().Empty() {
		t.Fatalf("a new library blocks %v", l.BlockedArtists())
	}
	a := media.BlockedArtist{ID: "yt:UCa", Source: media.SourceYouTube, Name: "A"}
	b := media.BlockedArtist{ID: "sp:b", Source: media.SourceSpotify, Name: "B"}
	for _, x := range []media.BlockedArtist{a, b, a} {
		if err := l.SetArtistBlocked(x, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.BlockedArtists(); len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("BlockedArtists = %v, want a blocked again first, then b", got)
	}
	first := l.Blocklist()
	if !first.Track(tr("yt:1", media.SourceYouTube, "A")) || !l.IsBlocked(media.Artist{Name: "b"}) {
		t.Error("the blocklist misses the artists blocked")
	}
	if l.Blocklist() != first {
		t.Error("the blocklist changed without a change")
	}
	// Blocking many.
	for i := 0; i < 300; i++ {
		if err := l.SetArtistBlocked(media.BlockedArtist{ID: "yt:" + count(i), Source: media.SourceYouTube, Name: "Artist " + count(i)}, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(l.BlockedArtists()); got != 302 {
		t.Errorf("%d artists blocked, want 302", got)
	}
	// It lasts.
	l2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(l2.BlockedArtists()); got != 302 || !l2.IsBlocked(media.Artist{ID: "yt:UCa"}) {
		t.Errorf("after a restart, %d artists blocked", got)
	}
	// An unblock takes one block back, by the same artist's name too.
	if err := l2.SetArtistBlocked(media.BlockedArtist{Name: "a"}, false); err != nil {
		t.Fatal(err)
	}
	if l2.IsBlocked(media.Artist{ID: "yt:UCa", Source: media.SourceYouTube, Name: "A"}) || len(l2.BlockedArtists()) != 301 {
		t.Errorf("A is blocked still, or more went: %d left", len(l2.BlockedArtists()))
	}
	if l.IsBlocked(media.Artist{Name: "Nobody"}) {
		t.Error("an artist nobody blocked is blocked")
	}
}

func count(i int) string {
	return string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676))
}

// TestMergeKeepsBlocks joins the artists a backup blocked with those
// blocked here.
func TestMergeKeepsBlocks(t *testing.T) {
	here := Data{BlockedArtists: []media.BlockedArtist{{ID: "yt:1", Name: "One"}}}
	file := Data{BlockedArtists: []media.BlockedArtist{{ID: "yt:1", Name: "One"}, {ID: "yt:2", Name: "Two"}}}
	out, _ := MergeData(here, file)
	if len(out.BlockedArtists) != 2 || out.BlockedArtists[0].ID != "yt:1" || out.BlockedArtists[1].ID != "yt:2" {
		t.Errorf("merged blocks %v", out.BlockedArtists)
	}
}
