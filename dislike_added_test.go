package main

import (
	"context"
	"testing"
	"time"
)

// TestUndoOfADislikeKeepsTheTimeOfTheLike is #1249: a liked song disliked
// through one of its copies, and taken back, is liked at the time it was.
// It runs the dislike beside the toast's undo, for -race.
func TestUndoOfADislikeKeepsTheTimeOfTheLike(t *testing.T) {
	undoOfADislike(t)
}

// TestUndoOfADislikeKeptFirst runs the dislike at once, as a busy computer
// can: the library takes the like back before setDisliked goes on to its
// toast. The undo still likes the song again, at the time it was liked.
func TestUndoOfADislikeKeptFirst(t *testing.T) {
	old := dislikeBeside
	dislikeBeside = func(work func()) { work() }
	t.Cleanup(func() { dislikeBeside = old })
	undoOfADislike(t)
}

// undoOfADislike likes a song through one of its copies, dislikes it, and
// takes the dislike back with the toast's undo.
func undoOfADislike(t *testing.T) {
	t.Helper()
	s, _ := copiesShell(t)
	song := kitesSong(t, s)
	if len(song.Copies) != 2 {
		t.Fatalf("the song's copies are %+v", song.Copies)
	}
	copyTrack := song.Copies[1].Track
	songID := ""
	for _, tr := range s.svc.LocalFiles.Tracks() {
		if tr.Title == "Paper Kites" {
			songID = tr.ID
		}
	}
	if s.a.IsLiked(copyTrack.ID) {
		t.Fatal("liked from the start")
	}
	if err := s.svc.Collection.SetLiked(context.Background(), copyTrack, true); err != nil {
		t.Fatal(err)
	}
	liked := s.svc.Collection.LikedTime(copyTrack.ID)
	if liked == 0 || liked != s.svc.Collection.LikedTime(songID) {
		t.Fatalf("the like's time is %d, the song's %d", liked, s.svc.Collection.LikedTime(songID))
	}
	time.Sleep(20 * time.Millisecond)
	s.setDisliked(copyTrack, true)
	eventually(t, s, "the dislike", func() bool { return s.a.IsDisliked(copyTrack.ID) && !s.a.IsLiked(copyTrack.ID) })
	if len(s.actionToasts) == 0 {
		t.Fatal("no toast to undo")
	}
	s.actionToasts[len(s.actionToasts)-1].run()
	eventually(t, s, "the like back", func() bool { return s.a.IsLiked(copyTrack.ID) })
	if got := s.svc.Collection.LikedTime(copyTrack.ID); got != liked {
		t.Errorf("the like's time after the undo is %d, want %d", got, liked)
	}
}
