package player

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// smartShuffling turns Smart Shuffle on, with a radio of x, y, z and w.
func smartShuffling(f *fakeServices) {
	f.settings.SmartShuffle = true
	f.radio = []media.Track{track("x", "X"), track("y", "Y"), track("z", "Z"), track("w", "W")}
}

// shape is the queue from its current entry on: "o" for an entry of the
// queue's own, "+" for one Smart Shuffle mixed in.
func shape(s State) string {
	var b strings.Builder
	for _, it := range s.Queue[max(s.Index, 0):] {
		if it.Suggested {
			b.WriteByte('+')
		} else {
			b.WriteByte('o')
		}
	}
	return b.String()
}

// suggested are the ids of the entries Smart Shuffle mixed in, in order.
func suggested(s State) []string {
	var out []string
	for _, it := range s.Queue {
		if it.Suggested {
			out = append(out, strings.TrimPrefix(it.Track.ID, "yt:"))
		}
	}
	return out
}

// shaped waits until the queue is shaped so.
func (h *harness) shaped(want string) {
	h.t.Helper()
	h.wait("the queue shaped "+want, func(p *Player) bool { return shape(p.s) == want })
}

// anyPlaying reports whether a track plays.
func anyPlaying(p *Player) bool {
	cur, ok := p.s.Current()
	return ok && p.s.Playing && p.s.Source != nil && p.s.Source.Track.ID == cur.Track.ID
}

// untouched fails the test unless the player neither asked for a radio of
// suggestions nor mixed one in, as a task after the ones before it.
func (h *harness) untouched() {
	h.t.Helper()
	h.on(func(p *Player) {
		if p.smart.asks != 0 || len(suggested(p.s)) != 0 {
			h.t.Errorf("the queue is %s, with %d radios asked for", shape(p.s), p.smart.asks)
		}
	})
}

// smartQueue plays a to h shuffled, with Smart Shuffle on, until its
// first two places are filled.
func smartQueue(t *testing.T, setup ...func(*fakeServices)) (*harness, func() []string) {
	t.Helper()
	h, seeds := newSeedHarness(t, append([]func(*fakeServices){smartShuffling}, setup...)...)
	h.p.PlayAll(tracks("a", "b", "c", "d", "e", "f", "g", "h"), true)
	h.wait("a track playing", anyPlaying)
	h.p.Time(2*time.Second, 200*time.Second)
	h.shaped("ooo+ooo+oo")
	return h, seeds
}

// TestSmartShuffleMixesIn puts a song of the current one's radio after
// every third of the queue's own, the first two places ahead, and keeps
// them out of the queue's own order.
func TestSmartShuffleMixesIn(t *testing.T) {
	h, seeds := smartQueue(t)
	st := h.p.State()
	if got := suggested(st); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf("suggested %v", got)
	}
	if got := seeds(); !slices.Equal(got, []string{current(st)}) {
		t.Errorf("radios of %v, with %s playing", got, current(st))
	}
	h.on(func(p *Player) {
		if slices.ContainsFunc(p.unshuffled, func(it Item) bool { return it.Suggested }) {
			t.Error("a suggestion is in the queue's own order")
		}
	})
	// The next track plays: the places after the two filled wait for it to
	// play a while, and take the songs of the same radio.
	h.p.Next()
	h.wait("the next track playing", func(p *Player) bool { return anyPlaying(p) && p.s.Index == 1 })
	h.p.Time(2*time.Second, 200*time.Second)
	h.shaped("oo+ooo+oo")
	if got := seeds(); len(got) != 1 {
		t.Errorf("radios of %v: the songs found should have served", got)
	}
}

// TestSmartShuffleOnlyShuffled mixes in nothing while the queue plays in
// its own order, nor while the setting is off.
func TestSmartShuffleOnlyShuffled(t *testing.T) {
	t.Run("not shuffled", func(t *testing.T) {
		h, seeds := newSeedHarness(t, smartShuffling)
		h.p.PlayAll(tracks("a", "b", "c", "d", "e", "f", "g", "h"), false)
		h.wait("a playing", playing("a"))
		h.p.Time(2*time.Second, 200*time.Second)
		h.untouched()
		if len(seeds()) != 0 {
			t.Errorf("radios of %v", seeds())
		}
	})
	t.Run("off", func(t *testing.T) {
		h, seeds := newSeedHarness(t, smartShuffling, func(f *fakeServices) { f.settings.SmartShuffle = false })
		h.p.PlayAll(tracks("a", "b", "c", "d", "e", "f", "g", "h"), true)
		h.wait("a track playing", anyPlaying)
		h.p.Time(2*time.Second, 200*time.Second)
		h.untouched()
		if len(seeds()) != 0 {
			t.Errorf("radios of %v", seeds())
		}
	})
}

// TestSmartShuffleNeverLast leaves a place without one of the queue's own
// songs after it empty, so that the queue ends on its own.
func TestSmartShuffleNeverLast(t *testing.T) {
	h, _ := newSeedHarness(t, smartShuffling)
	h.p.PlayAll(tracks("a", "b", "c", "d", "e", "f"), true)
	h.wait("a track playing", anyPlaying)
	h.p.Time(2*time.Second, 200*time.Second)
	h.shaped("ooo+ooo")
	// Both places were looked at as the first was filled: the second, with
	// none of the queue's own songs after it, stays empty.
	h.on(func(p *Player) {
		if got := shape(p.s); got != "ooo+ooo" {
			t.Errorf("the queue is %s", got)
		}
	})
}

// TestSmartShuffleOffThereAndBack takes the suggestions out as shuffle
// turns off, with the queue's own order back, and mixes them in again as
// it turns on.
func TestSmartShuffleOffThereAndBack(t *testing.T) {
	h, _ := smartQueue(t)
	h.p.SetShuffle(false)
	h.wait("the queue's own order", func(p *Player) bool {
		return strings.Join(queueIDs(p.s), " ") == "a b c d e f g h"
	})
	h.p.SetShuffle(true)
	h.wait("suggestions again", func(p *Player) bool { return len(suggested(p.s)) == 2 })
}

// TestSmartShuffleSettingOff takes out the suggestions ahead as the
// setting turns off, and mixes them in again as it turns on.
func TestSmartShuffleSettingOff(t *testing.T) {
	h, _ := smartQueue(t)
	h.svc.with(func(f *fakeServices) { f.settings.SmartShuffle = false })
	h.p.SettingsChanged(h.svc.Settings())
	h.shaped("oooooooo")
	h.svc.with(func(f *fakeServices) { f.settings.SmartShuffle = true })
	h.p.SettingsChanged(h.svc.Settings())
	h.shaped("ooo+ooo+oo")
}

// TestSmartShuffleCurrentStays keeps a suggestion that plays as shuffle
// turns off, after the song of the queue's own it followed, as one of the
// queue's own now.
func TestSmartShuffleCurrentStays(t *testing.T) {
	h, _ := smartQueue(t)
	var before string
	h.on(func(p *Player) { before = strings.TrimPrefix(p.s.Queue[2].Track.ID, "yt:") })
	h.p.PlayAt(3)
	h.wait("x playing", playing("x"))
	h.p.SetShuffle(false)
	h.wait("the queue's own order, with x", func(p *Player) bool { return len(p.s.Queue) == 9 && p.unshuffled == nil })
	ids := queueIDs(h.p.State())
	i := slices.Index(ids, before)
	if i < 0 || i+1 >= len(ids) || ids[i+1] != "x" || current(h.p.State()) != "x" {
		t.Errorf("the queue is %v, with %s playing: x should follow %s", ids, current(h.p.State()), before)
	}
	if got := suggested(h.p.State()); len(got) != 0 {
		t.Errorf("suggested %v", got)
	}
}

// TestSmartShufflePlayedStays keeps a suggestion that played as shuffle
// turns off, after the song it followed, whether it is before the current
// entry or after it, and takes out the one that hasn't played.
func TestSmartShufflePlayedStays(t *testing.T) {
	for _, back := range []bool{false, true} {
		t.Run(map[bool]string{false: "before", true: "ahead"}[back], func(t *testing.T) { playedStays(t, back) })
	}
}

func playedStays(t *testing.T, back bool) {
	h, _ := smartQueue(t)
	var before string
	h.on(func(p *Player) { before = strings.TrimPrefix(p.s.Queue[2].Track.ID, "yt:") })
	h.p.PlayAt(3)
	h.wait("x playing", playing("x"))
	h.p.Next()
	h.wait("the next track playing", func(p *Player) bool { return anyPlaying(p) && p.s.Index == 4 })
	if back {
		// Back before x, which played: it lies ahead now.
		h.p.PlayAt(0)
		h.wait("the first track playing", func(p *Player) bool { return anyPlaying(p) && p.s.Index == 0 })
	}
	h.p.SetShuffle(false)
	h.wait("the queue's own order", func(p *Player) bool { return p.unshuffled == nil })
	ids := queueIDs(h.p.State())
	if i := slices.Index(ids, before); len(ids) != 9 || i < 0 || i+1 >= len(ids) || ids[i+1] != "x" || slices.Contains(ids, "y") {
		t.Errorf("the queue is %v: x should follow %s, and y be gone", ids, before)
	}
}

// TestSmartShufflePlayNextOnSuggestion has Play next, while a suggestion
// plays, follow it in the queue's own order too.
func TestSmartShufflePlayNextOnSuggestion(t *testing.T) {
	h, _ := smartQueue(t)
	h.p.PlayAt(3)
	h.wait("x playing", playing("x"))
	h.p.PlayNext([]media.Track{track("t", "T")})
	h.p.SetShuffle(false)
	h.wait("the queue's own order", func(p *Player) bool { return p.unshuffled == nil })
	ids := queueIDs(h.p.State())
	if i := slices.Index(ids, "x"); i < 0 || i+1 >= len(ids) || ids[i+1] != "t" || current(h.p.State()) != "x" {
		t.Errorf("the queue is %v, with %s playing: t should follow x", ids, current(h.p.State()))
	}
}

// TestSmartShufflePlayNext makes a suggestion moved with Play next the
// user's own: it stays as shuffle turns off.
func TestSmartShufflePlayNext(t *testing.T) {
	h, _ := smartQueue(t)
	h.p.PlayNextAt(3)
	h.wait("x next, as the user's", func(p *Player) bool {
		return len(p.s.Queue) > 1 && p.s.Queue[1].Track.ID == "yt:x" && !p.s.Queue[1].Suggested
	})
	h.p.SetShuffle(false)
	h.wait("the queue's own order, with x", func(p *Player) bool { return p.unshuffled == nil })
	if ids := queueIDs(h.p.State()); !slices.Contains(ids, "x") || slices.Contains(ids, "y") {
		t.Errorf("the queue is %v", ids)
	}
}

// TestSmartShuffleRemovedStaysOut leaves the place of a suggestion the
// user removed empty, and never suggests its song again in the queue.
func TestSmartShuffleRemovedStaysOut(t *testing.T) {
	h, _ := smartQueue(t)
	took := make(chan bool, 1)
	h.p.TakeEntry(h.p.State().Queue[3].UID, func(_ Taken, ok bool) { took <- ok })
	if !<-took {
		t.Fatal("x wasn't taken")
	}
	h.shaped("oooooo+oo")
	// The next track plays a while: the place emptied stays so, and the
	// count goes on from it.
	h.p.Next()
	h.wait("the next track playing", func(p *Player) bool { return anyPlaying(p) && p.s.Index == 1 })
	h.p.Time(2*time.Second, 200*time.Second)
	h.on(func(p *Player) {
		if got := shape(p.s); got != "ooooo+oo" {
			t.Errorf("after the next track, the queue is %s", got)
		}
	})
	h.p.SetShuffle(false)
	h.p.SetShuffle(true)
	h.wait("the places filled again", func(p *Player) bool { return len(suggested(p.s)) == 2 })
	if got := suggested(h.p.State()); slices.Contains(got, "x") {
		t.Errorf("suggested %v: x was removed", got)
	}
}

// TestSmartShufflePlayNextAtOnSuggestion has an entry moved with Play
// next, while a suggestion plays, follow it in the queue's own order too.
func TestSmartShufflePlayNextAtOnSuggestion(t *testing.T) {
	h, _ := smartQueue(t)
	var moved string
	h.on(func(p *Player) { moved = strings.TrimPrefix(p.s.Queue[5].Track.ID, "yt:") })
	h.p.PlayAt(3)
	h.wait("x playing", playing("x"))
	h.p.PlayNextAt(5)
	h.p.SetShuffle(false)
	h.wait("the queue's own order", func(p *Player) bool { return p.unshuffled == nil })
	ids := queueIDs(h.p.State())
	if i := slices.Index(ids, "x"); i < 0 || i+1 >= len(ids) || ids[i+1] != moved {
		t.Errorf("the queue is %v: %s should follow x", ids, moved)
	}
}

// TestSmartShuffleRemoteRemove refuses a suggestion removed from a paired
// phone's queue, as from the window's.
func TestSmartShuffleRemoteRemove(t *testing.T) {
	h, _ := smartQueue(t)
	h.p.RemoveEntry(h.p.State().Queue[3].UID)
	h.shaped("oooooo+oo")
	h.p.SetShuffle(false)
	h.p.SetShuffle(true)
	h.wait("the places filled again", func(p *Player) bool { return len(suggested(p.s)) == 2 })
	if got := suggested(h.p.State()); slices.Contains(got, "x") {
		t.Errorf("suggested %v: x was removed", got)
	}
}

// TestSmartShuffleEmptiedAfterSwitch keeps a place the user emptied empty
// once the queue is switched to again.
func TestSmartShuffleEmptiedAfterSwitch(t *testing.T) {
	h, _ := smartQueue(t)
	h.p.RemoveEntries([]string{h.p.State().Queue[3].UID})
	h.shaped("oooooo+oo")
	id := h.p.State().QueueID
	h.p.NewQueue()
	h.wait("a new queue", func(p *Player) bool { return p.s.QueueID != id })
	h.p.SwitchQueue(id)
	h.wait("the queue back", func(p *Player) bool { return p.s.QueueID == id && len(p.s.Queue) == 9 })
	h.p.Play()
	h.wait("a track playing", anyPlaying)
	h.p.Time(2*time.Second, 200*time.Second)
	h.on(func(p *Player) {
		if got := shape(p.s); got != "oooooo+oo" {
			t.Errorf("the queue is %s", got)
		}
	})
}

// TestSmartShuffleUndoAfterOff puts no suggestion back once shuffle is
// off: the queue plays in its own order then.
func TestSmartShuffleUndoAfterOff(t *testing.T) {
	h, _ := smartQueue(t)
	var taken Taken
	took := make(chan bool, 1)
	h.p.TakeEntry(h.p.State().Queue[3].UID, func(t Taken, ok bool) { taken = t; took <- ok })
	if !<-took {
		t.Fatal("x wasn't taken")
	}
	h.p.SetShuffle(false)
	// From the first entry, every entry the suggestion followed is ahead:
	// only shuffle off keeps it from going back.
	h.p.PlayAt(0)
	h.wait("the first track playing", func(p *Player) bool { return anyPlaying(p) && p.s.Index == 0 && p.unshuffled == nil })
	back := make(chan bool, 1)
	h.p.PutBack(taken, func(ok bool) { back <- ok })
	if <-back {
		t.Errorf("x was put back in the queue's own order: %v", queueIDs(h.p.State()))
	}
}

// TestSmartShuffleUndo puts a suggestion removed back as one, out of the
// queue's own order, and may suggest its song again.
func TestSmartShuffleUndo(t *testing.T) {
	h, _ := smartQueue(t)
	var taken Taken
	took := make(chan bool, 1)
	h.p.TakeEntry(h.p.State().Queue[3].UID, func(t Taken, ok bool) { taken = t; took <- ok })
	if !<-took {
		t.Fatal("x wasn't taken")
	}
	back := make(chan bool, 1)
	h.p.PutBack(taken, func(ok bool) { back <- ok })
	if !<-back {
		t.Fatal("x wasn't put back")
	}
	h.on(func(p *Player) {
		if got := shape(p.s); got != "ooo+ooo+oo" || p.smart.refused[SongKey(track("x", "X"))] {
			t.Errorf("the queue is %s, refusing %v", got, p.smart.refused)
		}
		if slices.ContainsFunc(p.unshuffled, func(it Item) bool { return it.Suggested }) {
			t.Error("the suggestion put back is in the queue's own order")
		}
	})
}

// TestSmartShuffleFilters suggests no song the queue passes over, nor one
// it holds.
func TestSmartShuffleFilters(t *testing.T) {
	h, _ := smartQueue(t, disliking("x"), func(f *fakeServices) {
		f.radio = []media.Track{track("x", "X"), track("c", "Artist c"), track("y", "Y"), track("z", "Z")}
	})
	if got := suggested(h.p.State()); !slices.Equal(got, []string{"y", "z"}) {
		t.Errorf("suggested %v", got)
	}
}

// TestSmartShuffleRepeatOne mixes nothing in while one track repeats.
func TestSmartShuffleRepeatOne(t *testing.T) {
	h, seeds := newSeedHarness(t, smartShuffling)
	h.p.PlayAll(tracks("a", "b", "c", "d", "e", "f", "g", "h"), true)
	h.wait("a track playing", anyPlaying)
	h.p.SetRepeat(RepeatOne)
	h.p.Time(2*time.Second, 200*time.Second)
	h.untouched()
	if len(seeds()) != 0 {
		t.Errorf("radios of %v", seeds())
	}
}

// TestSmartShuffleSaved keeps the suggestions over a restart, out of the
// queue's own order, and takes those ahead out of a queue restored while
// the setting is off.
func TestSmartShuffleSaved(t *testing.T) {
	h, _ := smartQueue(t)
	var saved Saved
	h.on(func(p *Player) { saved = savedOf(p.s, p.unshuffled, p.played) })
	if !slices.Equal(saved.Suggested, []int{3, 7}) || len(saved.Order) != 8 {
		t.Fatalf("saved suggestions %v, order %v", saved.Suggested, saved.Order)
	}
	t.Run("on", func(t *testing.T) {
		h := newHarness(t, saved, smartShuffling)
		if got := shape(h.p.State()); got != "ooo+ooo+oo" {
			t.Errorf("restored %s", got)
		}
		h.p.SetShuffle(false)
		h.wait("the queue's own order", func(p *Player) bool {
			return strings.Join(queueIDs(p.s), " ") == "a b c d e f g h"
		})
	})
	t.Run("off", func(t *testing.T) {
		h := newHarness(t, saved, smartShuffling, func(f *fakeServices) { f.settings.SmartShuffle = false })
		if got := shape(h.p.State()); got != "oooooooo" {
			t.Errorf("restored %s", got)
		}
	})
	t.Run("repeat one", func(t *testing.T) {
		one := saved
		one.Repeat = RepeatOne
		h := newHarness(t, one, smartShuffling)
		if got := shape(h.p.State()); got != "ooo+ooo+oo" {
			t.Errorf("restored %s", got)
		}
	})
}
