package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/youtube"
)

// stepPlaylist is a playlist on YouTube Music as changes change it: its
// entries in order, each given a place of its own as it's added.
type stepPlaylist struct {
	entries []stepEntry
	made    int
	title   string
}

// newStepPlaylist is a playlist of videos.
func newStepPlaylist(videos ...string) *stepPlaylist {
	p := &stepPlaylist{}
	for _, v := range videos {
		p.add(v)
	}
	return p
}

func (p *stepPlaylist) add(video string) string {
	p.made++
	entry := fmt.Sprintf("set-%d", p.made)
	p.entries = append(p.entries, stepEntry{video: video, entry: entry, mix: -1})
	return entry
}

// change makes changes as YouTube Music does, and returns the places of
// the videos added.
func (p *stepPlaylist) change(t *testing.T, changes []youtube.PlaylistChange) []string {
	t.Helper()
	var added []string
	for _, ch := range changes {
		at := slices.IndexFunc(p.entries, func(e stepEntry) bool { return e.entry == ch.Entry })
		switch ch.Kind {
		case youtube.ChangeAdd:
			added = append(added, p.add(ch.VideoID))
		case youtube.ChangeRemove:
			if at < 0 || p.entries[at].video != ch.VideoID {
				t.Fatalf("removed %+v, not there", ch)
			}
			p.entries = slices.Delete(p.entries, at, at+1)
		case youtube.ChangeMove:
			if at < 0 {
				t.Fatalf("moved %+v, not there", ch)
			}
			e := p.entries[at]
			p.entries = slices.Delete(p.entries, at, at+1)
			to := len(p.entries)
			if ch.Before != "" {
				if to = slices.IndexFunc(p.entries, func(e stepEntry) bool { return e.entry == ch.Before }); to < 0 {
					t.Fatalf("moved before %q, not there", ch.Before)
				}
			}
			p.entries = slices.Insert(p.entries, to, e)
		case youtube.ChangeRename:
			p.title = ch.Title
		}
	}
	return added
}

func (p *stepPlaylist) videos() []string {
	var out []string
	for _, e := range p.entries {
		out = append(out, e.video)
	}
	return out
}

// send sends want to p as a send does, and returns the moves it made, and
// the entries it took for songs added on YouTube Music.
func (p *stepPlaylist) send(t *testing.T, want, sent []string) ([]youtube.PlaylistChange, map[string]bool) {
	t.Helper()
	keep, remove, add := planSend(want, sent, slices.Clone(p.entries))
	theirs := map[string]bool{}
	for _, e := range keep {
		if e.mix < 0 {
			theirs[e.entry] = true
		}
	}
	var changes []youtube.PlaylistChange
	for _, e := range remove {
		changes = append(changes, youtube.PlaylistChange{Kind: youtube.ChangeRemove, VideoID: e.video, Entry: e.entry})
	}
	for _, i := range add {
		changes = append(changes, youtube.PlaylistChange{Kind: youtube.ChangeAdd, VideoID: want[i]})
	}
	entries := p.change(t, changes)
	list := slices.Clone(keep)
	for k, i := range add {
		list = append(list, stepEntry{video: want[i], entry: entries[k], mix: i})
	}
	moves := planMoves(list)
	p.change(t, moves)
	return moves, theirs
}

// TestPlanSend sends a mix to its playlist: what it no longer holds of
// what it sent goes, the songs added on YouTube Music stay where they
// are, and the mix's videos come in its order, as many times as it holds
// them.
func TestPlanSend(t *testing.T) {
	for _, tc := range []struct {
		name             string
		have, sent, want []string
		after            string
		moves            int
	}{
		{"a new playlist", nil, nil, []string{"a", "b", "a"}, "a b a", 0},
		{"an add", []string{"a", "b"}, []string{"a", "b"}, []string{"a", "b", "c"}, "a b c", 0},
		{"a removal", []string{"a", "b", "c"}, []string{"a", "b", "c"}, []string{"a", "c"}, "a c", 0},
		{"a move", []string{"a", "b", "c", "d"}, []string{"a", "b", "c", "d"}, []string{"a", "d", "b", "c"}, "a d b c", 1},
		{"a move to the end", []string{"a", "b", "c"}, []string{"a", "b", "c"}, []string{"b", "c", "a"}, "b c a", 1},
		{"one of two goes", []string{"a", "b", "a"}, []string{"a", "b", "a"}, []string{"b", "a"}, "b a", 1},
		{"songs added there stay", []string{"a", "x", "b", "y"}, []string{"a", "b"}, []string{"b", "a"}, "b x a y", 2},
		{"a song of the mix added there too", []string{"a", "c"}, []string{"a"}, []string{"a", "c"}, "a c", 0},
		{"one taken out there comes back", []string{"a"}, []string{"a", "b"}, []string{"a", "b"}, "a b", 0},
		{"a second one added there", []string{"a", "a"}, []string{"a"}, []string{"a"}, "a a", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newStepPlaylist(tc.have...)
			moves, _ := p.send(t, tc.want, tc.sent)
			if got := strings.Join(p.videos(), " "); got != tc.after {
				t.Errorf("the playlist holds %q, want %q", got, tc.after)
			}
			if len(moves) != tc.moves {
				t.Errorf("%d moves, want %d: %+v", len(moves), tc.moves, moves)
			}
		})
	}
}

// TestPlanSendAny sends mixes of any order to playlists of any order: the
// mix's videos come in its order, the songs added on YouTube Music keep
// their places, and only what was sent goes.
func TestPlanSendAny(t *testing.T) {
	r := rand.New(rand.NewPCG(642, 1))
	pick := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = string(rune('a' + r.IntN(6)))
		}
		return out
	}
	for range 500 {
		sent, want := pick(r.IntN(8)), pick(r.IntN(10))
		// The playlist: what was sent, some taken out there, some added
		// there, in any order.
		have := slices.Clone(sent)
		r.Shuffle(len(have), func(i, j int) { have[i], have[j] = have[j], have[i] })
		if len(have) > 0 && r.IntN(3) == 0 {
			have = slices.Delete(have, 0, 1)
		}
		have = append(have, pick(r.IntN(3))...)
		p := newStepPlaylist(have...)
		before := slices.Clone(p.entries)
		_, theirs := p.send(t, want, sent)

		// Without the songs added on YouTube Music, the playlist holds the
		// mix's videos in its order; those songs keep their places.
		var mine []string
		for i, e := range p.entries {
			if !theirs[e.entry] {
				mine = append(mine, e.video)
			} else if i >= len(before) || before[i].entry != e.entry {
				// Their place among the entries kept is theirs still.
				kept := slices.DeleteFunc(slices.Clone(before), func(b stepEntry) bool {
					return !slices.ContainsFunc(p.entries, func(x stepEntry) bool { return x.entry == b.entry })
				})
				if j := slices.IndexFunc(kept, func(b stepEntry) bool { return b.entry == e.entry }); j != i {
					t.Fatalf("have %q, sent %q, want %q: %s moved from %d to %d", have, sent, want, e.video, j, i)
				}
			}
		}
		if !slices.Equal(mine, want) {
			t.Fatalf("have %q, sent %q, want %q: the playlist holds %q", have, sent, want, p.videos())
		}
		// Only what was sent, and the mix no longer holds, went.
		s, m := counted(sent), counted(want)
		for v, n := range counted(have) {
			if gone := n - (counted(p.videos())[v] - max(m[v]-(n-min(max(s[v]-m[v], 0), n)), 0)); gone != min(max(s[v]-m[v], 0), n) {
				t.Fatalf("have %q, sent %q, want %q: %d of %s went", have, sent, want, gone, v)
			}
		}
	}
}

// TestPlanBack brings back what changed on YouTube Music: songs added
// there join the mix where they are in the playlist, and songs it sent
// that are gone leave it, but nothing it hasn't sent yet.
func TestPlanBack(t *testing.T) {
	for _, tc := range []struct {
		name            string
		mix, sent, have []string
		after           string
		changed         bool
	}{
		{"one added there", []string{"a", "b"}, []string{"a", "b"}, []string{"a", "b", "c"}, "a b c", true},
		{"one added between", []string{"a", "b"}, []string{"a", "b"}, []string{"a", "c", "b"}, "a c b", true},
		{"one added first", []string{"a", "b"}, []string{"a", "b"}, []string{"c", "a", "b"}, "c a b", true},
		{"one taken out there", []string{"a", "b"}, []string{"a", "b"}, []string{"a"}, "a", true},
		{"one of two taken out there", []string{"a", "b", "a"}, []string{"a", "b", "a"}, []string{"a", "b"}, "a b", true},
		{"one not sent yet stays", []string{"a", "b", "x"}, []string{"a", "b"}, []string{"a", "b"}, "a b x", false},
		{"one taken out here stays out", []string{"a"}, []string{"a", "b"}, []string{"a", "b"}, "a", false},
		{"one added on both", []string{"a", "x"}, []string{"a"}, []string{"a", "x"}, "a x", false},
		{"a second added there", []string{"a"}, []string{"a"}, []string{"a", "a"}, "a a", true},
		{"an empty answer takes nothing out", []string{"a", "b"}, []string{"a", "b"}, nil, "a b", false},
		{"by a track of this computer", []string{"a", "", "b"}, []string{"a", "b"}, []string{"a", "c", "b"}, "a c _ b", true},
		{"none of the mix's there", []string{"", ""}, nil, []string{"c"}, "_ _ c", true},
		{"taken out there, and here", []string{"a", "a"}, []string{"a", "a", "a"}, []string{"a"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, changed := planBack(tc.mix, tc.sent, tc.have)
			var got []string
			for _, it := range items {
				switch {
				case it.mix >= 0 && tc.mix[it.mix] == "":
					got = append(got, "_")
				case it.mix >= 0:
					got = append(got, tc.mix[it.mix])
				default:
					got = append(got, tc.have[it.have])
				}
			}
			if s := strings.Join(got, " "); s != tc.after || changed != tc.changed {
				t.Errorf("the mix holds %q, changed %v; want %q, %v", s, changed, tc.after, tc.changed)
			}
		})
	}
}
