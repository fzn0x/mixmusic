package main

import (
	"context"
	"hash/maphash"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/libsearch"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestLibrarySearchRecentMixesFilesByTheirTime is #1249: in Recently added
// a file of this computer that came after a like is listed before it, one
// that came before it after, and a song kept before the times were
// recorded after them all.
func TestLibrarySearchRecentMixesFilesByTheirTime(t *testing.T) {
	s := newTestShell(t)
	ctx := context.Background()
	if err := s.svc.Collection.SetLiked(ctx, libraryTrack("yt-old", "Drive Old", "X"), true); err != nil {
		t.Fatal(err)
	}
	like := libraryTrack("yt-like", "Drive Like", "X")
	if err := s.svc.Collection.SetLiked(ctx, like, true); err != nil {
		t.Fatal(err)
	}
	liked := s.svc.Collection.Liked()
	var likedAt int64
	for _, tr := range liked {
		if tr.ID == "yt-like" {
			likedAt = tr.Added
		}
	}
	file := func(id string, added int64) media.Track {
		tr := libraryTrack(id, "Drive "+id, "X")
		tr.Source, tr.Added = media.SourceFile, added
		return tr
	}
	// A liked file came when its file did, which is earlier than its like.
	if err := s.svc.Collection.SetLiked(ctx, file("file-both", 0), true); err != nil {
		t.Fatal(err)
	}
	// A song of Spotify's liked songs, read with no time.
	s.spotifyLiked = []media.Track{libraryTrack("sp-undated", "Drive Undated", "X")}
	s.library.idx = nil
	p := &s.computer
	p.found = media.SearchResults{Tracks: []media.Track{file("file-new", likedAt+60_000), file("file-older", likedAt-60_000), file("file-both", likedAt-120_000)}}
	p.q, p.version, p.searched, p.newest = "drive", s.svc.LocalFiles.Version(), true, true
	s.syncLibrary()
	got := s.libraryFind("drive", libsearch.Recent)
	var order []string
	for _, tr := range got.songs {
		order = append(order, tr.ID)
	}
	// Only the files' places against the like are asserted: the two
	// likes came in the same second.
	i := func(id string) int { return slices.Index(order, id) }
	if i("file-new") != 0 || i("file-older") < i("yt-like") || i("file-both") < i("file-older") ||
		i("sp-undated") != len(order)-1 || len(order) != 6 {
		t.Errorf("order %v: want file-new first, the files after yt-like by their times, sp-undated last", order)
	}
}

// TestHashTracksSeesANewTime: a song liked again keeps its place but takes a
// new time, which the index must take in.
func TestHashTracksSeesANewTime(t *testing.T) {
	l := libraryIndex{seed: maphash.MakeSeed()}
	_, sa := l.hashTracks([]media.Track{{ID: "x", Added: 1}})
	_, sb := l.hashTracks([]media.Track{{ID: "x", Added: 2}})
	if sa == sb {
		t.Error("a new time hashes as the old one")
	}
}
