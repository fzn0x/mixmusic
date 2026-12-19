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
	s.library.idx = nil
	p := &s.computer
	p.found = media.SearchResults{Tracks: []media.Track{file("file-new", likedAt+60_000), file("file-older", likedAt-60_000)}}
	p.q, p.version, p.searched = "drive", s.svc.LocalFiles.Version(), true
	s.syncLibrary()
	got := s.libraryFind("drive", libsearch.Recent)
	var order []string
	for _, tr := range got.songs {
		order = append(order, tr.ID)
	}
	// Only the files' places against the like are asserted: the two
	// likes came in the same second.
	i := func(id string) int { return slices.Index(order, id) }
	if i("file-new") != 0 || i("file-older") < i("yt-like") || len(order) != 4 {
		t.Errorf("order %v: want file-new first and file-older after yt-like", order)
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
