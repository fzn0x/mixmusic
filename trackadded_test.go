package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestTrackSortAdded sorts tracks by when their files came, newest first,
// by the ranks given, those unranked last, and turns any sort the other
// way.
func TestTrackSortAdded(t *testing.T) {
	tracks := []media.Track{{ID: "a", Title: "Bravo"}, {ID: "b", Title: "Alpha"}, {ID: "c", Title: "Charlie"}, {ID: "d", Title: "Delta"}}
	ranks := map[string]int{"c": 0, "a": 1, "b": 2}
	for _, c := range []struct {
		sort    string
		reverse bool
		want    []int
	}{
		{addedSort, false, []int{2, 0, 1, 3}},
		{addedSort, true, []int{3, 1, 0, 2}},
		{"title", true, []int{3, 2, 0, 1}},
		{"order", true, []int{3, 2, 1, 0}},
	} {
		if v := viewTracksOf(tracks, c.sort, "", ranks, c.reverse); !slices.Equal(v.indices, c.want) {
			t.Errorf("%s, reversed %v: %v, want %v", c.sort, c.reverse, v.indices, c.want)
		}
	}
}
