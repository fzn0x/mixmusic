package localfiles

// When each file came to the library (#645): a scan stamps the files it
// sees first with the time, which Songs sorts by, newest first. The field
// is new to the entries, and needs no new version of the index: those
// indexed before it have none, and sort by their time of change.

import (
	"cmp"
	"slices"
	"time"
)

// stamp gives each entry of read, the files a scan or the watch read, the
// time it had in old, the index as it was, and one of a file new to the
// index now, when the index first saw it.
func stamp(read, old map[string]Entry, now time.Time) {
	for path, e := range read {
		if o, ok := old[path]; ok {
			e.Added = o.Added
		} else {
			e.Added = now.UnixNano()
		}
		read[path] = e
	}
}

// addedAt is when e came to the library, as far as the index knows: when
// a scan first saw it, else its time of change.
func (e Entry) addedAt() int64 {
	if e.Added != 0 {
		return e.Added
	}
	return e.Modified
}

// addedRanks ranks tracks, those of entries, by when their files came to
// the library, newest first: of those that came at once, as the files of
// a folder added, the one changed last first, then in the order of the
// list. It returns each track's rank, by its ID.
func addedRanks(tracks []string, entries []Entry) map[string]int {
	order := make([]int, len(tracks))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ea, eb := entries[a], entries[b]
		return cmp.Or(cmp.Compare(eb.addedAt(), ea.addedAt()), cmp.Compare(eb.Modified, ea.Modified))
	})
	ranks := make(map[string]int, len(tracks))
	for rank, i := range order {
		ranks[tracks[i]] = rank
	}
	return ranks
}

// AddedRanks ranks the tracks of the library by when their files came to
// it, newest first, by their IDs, as Tracks has them: Songs sorts by it.
func (x *Index) AddedRanks() map[string]int { return x.view().added }
