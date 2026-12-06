package app

// What keeping a mix in step with its playlist on YouTube Music changes
// (#642), worked out from the mix's videos, the videos last sent and the
// playlist as read, without asking anything: a send's adds, removals and
// moves, and what a bring-back takes in and takes out. A video counts as
// often as it's there, so a song the mix holds twice goes in twice.

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

// stepEntry is an entry of the playlist as a send sees it: its video, its
// place in the playlist (Track.EntryID), and the index, among the videos
// the mix sends, of the one it stands for, or -1 for one added on YouTube
// Music.
type stepEntry struct {
	video, entry string
	mix          int
}

// counted returns how many times each video is in videos.
func counted(videos []string) map[string]int {
	n := map[string]int{}
	for _, v := range videos {
		if v != "" {
			n[v]++
		}
	}
	return n
}

// planSend works out what a send changes of the playlist have, so that it
// holds want, the mix's videos in its order, as sent holds those sent
// last. It takes out only videos it sent that the mix holds fewer times
// now, the last of them first, and of those only entries it can name: the
// songs added on YouTube Music stay. Of the entries it keeps, the first of
// each video stand for the mix's, in order, and the others for songs added
// on YouTube Music; the mix's videos none stands for are added, by their
// index in want.
func planSend(want, sent []string, have []stepEntry) (keep, remove []stepEntry, add []int) {
	m, s, p := counted(want), counted(sent), map[string]int{}
	for _, e := range have {
		p[e.video]++
	}
	drop := map[string]int{}
	for v, n := range p {
		drop[v] = min(max(s[v]-m[v], 0), n)
	}
	gone := make([]bool, len(have))
	for i := len(have) - 1; i >= 0; i-- {
		if e := have[i]; drop[e.video] > 0 && e.entry != "" {
			drop[e.video]--
			gone[i] = true
		}
	}
	// The places, in want, of each video.
	places := map[string][]int{}
	for i, v := range want {
		places[v] = append(places[v], i)
	}
	used := map[string]int{}
	for i, e := range have {
		if gone[i] {
			remove = append(remove, e)
			continue
		}
		e.mix = -1
		if u := used[e.video]; u < len(places[e.video]) {
			e.mix, used[e.video] = places[e.video][u], u+1
		}
		keep = append(keep, e)
	}
	seen := map[string]int{}
	for i, v := range want {
		if seen[v] >= used[v] {
			add = append(add, i)
		}
		seen[v]++
	}
	return keep, remove, add
}

// planMoves works out the moves that put list, the playlist's entries in
// its order, in the mix's: the songs added on YouTube Music keep their
// places, and the mix's fill the others in its order. The longest run of
// entries already in that order stays; each other entry goes just before
// the one that follows it in the end, from the last up. An entry YouTube
// gave no place, or that would go before one with none, stays.
func planMoves(list []stepEntry) []youtube.PlaylistChange {
	n := len(list)
	var mine []int
	for i, e := range list {
		if e.mix >= 0 {
			mine = append(mine, i)
		}
	}
	slices.SortStableFunc(mine, func(a, b int) int { return list[a].mix - list[b].mix })
	// final holds, at each place of the end, the index in list of the
	// entry that goes there; at of each entry, its place.
	final, at := make([]int, n), make([]int, n)
	j := 0
	for i, e := range list {
		final[i] = i
		if e.mix >= 0 {
			final[i] = mine[j]
			j++
		}
	}
	for place, i := range final {
		at[i] = place
	}
	stays := longestRun(at)
	var moves []youtube.PlaylistChange
	for place := n - 1; place >= 0; place-- {
		e := list[final[place]]
		if stays[place] || e.entry == "" {
			continue
		}
		before := ""
		if place+1 < n {
			if before = list[final[place+1]].entry; before == "" {
				continue
			}
		}
		moves = append(moves, youtube.PlaylistChange{Kind: youtube.ChangeMove, VideoID: e.video, Entry: e.entry, Before: before})
	}
	return moves
}

// longestRun returns which of the places in seq, the places entries go to
// in the order they are, are those of a longest increasing run of them:
// the entries that stay.
func longestRun(seq []int) map[int]bool {
	// tails[k] is the index in seq of the least last place of a run of
	// k+1; back the index before each in its run.
	var tails []int
	back := make([]int, len(seq))
	for i, v := range seq {
		k, _ := slices.BinarySearchFunc(tails, v, func(t, v int) int { return seq[t] - v })
		if k > 0 {
			back[i] = tails[k-1]
		} else {
			back[i] = -1
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	stays := map[int]bool{}
	if len(tails) == 0 {
		return stays
	}
	for i := tails[len(tails)-1]; i >= 0; i = back[i] {
		stays[seq[i]] = true
	}
	return stays
}

// backItem is a track of a mix after a bring-back: the mix's own, by its
// index among its tracks, or one of the playlist, by its index there, the
// other being -1.
type backItem struct{ mix, have int }

// planBack works out what a bring-back makes of a mix, whose tracks are
// the videos mix, "" for one that stays out of the playlist, from the
// playlist's videos have, as sent holds those sent last. Videos it sent
// that are gone from the playlist leave the mix, but none it hasn't sent
// yet. The songs added on YouTube Music, beyond those it sent and those
// the mix holds, join the mix, each after the mix's track of the entry
// before it in the playlist, or first when none of the mix's is before
// it: after the mix's last when none of the playlist's entries is the
// mix's. An empty playlist takes nothing out. It reports whether the mix
// changed.
func planBack(mix, sent, have []string) ([]backItem, bool) {
	m, s, p := counted(mix), counted(sent), counted(have)
	// Of each video's tracks, the first the mix sent: those it holds
	// beyond what it sent wait to be sent. Of those sent, the last go.
	drop := map[string]int{}
	if len(have) > 0 {
		for v, n := range s {
			drop[v] = min(max(n-p[v], 0), m[v], n)
		}
	}
	gone := make([]bool, len(mix))
	seen := map[string]int{}
	for i, v := range mix {
		if v == "" {
			continue
		}
		k := seen[v]
		seen[v]++
		sentOf := min(m[v], s[v])
		gone[i] = k >= sentOf-drop[v] && k < sentOf
	}
	var kept []int
	places := map[string][]int{}
	for i, v := range mix {
		if gone[i] {
			continue
		}
		if v != "" {
			places[v] = append(places[v], len(kept))
		}
		kept = append(kept, i)
	}
	// The playlist's entries of each video beyond those sent and the
	// mix's are added there: the last of them.
	after := map[int][]int{}
	anchor, matched, added := -1, false, 0
	seen = map[string]int{}
	for h, v := range have {
		k := seen[v]
		seen[v]++
		if k < len(places[v]) {
			anchor, matched = places[v][k], true
			continue
		}
		if k >= p[v]-max(p[v]-max(s[v], m[v]), 0) {
			after[anchor] = append(after[anchor], h)
			added++
		}
	}
	if !matched && added > 0 {
		after = map[int][]int{len(kept) - 1: after[-1]}
	}
	out := make([]backItem, 0, len(kept)+added)
	for _, h := range after[-1] {
		out = append(out, backItem{mix: -1, have: h})
	}
	for j, i := range kept {
		out = append(out, backItem{mix: i, have: -1})
		for _, h := range after[j] {
			out = append(out, backItem{mix: -1, have: h})
		}
	}
	return out, added > 0 || len(kept) < len(mix)
}
