package player

import (
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// blocklistOf is the blocklist of the artists named, by name alone.
func blocklistOf(names ...string) *media.Blocklist {
	var list []media.BlockedArtist
	for _, n := range names {
		list = append(list, media.BlockedArtist{Name: n})
	}
	return media.NewBlocklist(list)
}

// blocking has the fake services block the artists named, as the app's
// library keeps them, while the settings skip no dislikes: a block works
// whatever they say.
func blocking(names ...string) func(*fakeServices) {
	return func(f *fakeServices) {
		f.settings.SkipDisliked = false
		f.blocked = blocklistOf(names...)
	}
}

// TestSkipBlocked passes over the entries of a blocked artist as the queue
// moves on, the entries of a song that features them too, but plays one the
// user chose.
func TestSkipBlocked(t *testing.T) {
	h := newHarness(t, Saved{}, blocking("Artist b", "Artist c"))
	list := tracks("a", "b", "c", "d", "e")
	list[3] = track("d", "Artist d", "Artist c")
	h.p.PlayTracks(list, 0)
	h.wait("a playing", playing("a"))
	if got := skips(h.p.State()); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Fatalf("the queue passes over %v", got)
	}
	if why := h.p.State().Queue[1].Skip; why != SkipBlocked {
		t.Errorf("b is passed over for %q", why)
	}
	h.p.Next()
	h.wait("e playing", playing("e"))
	// A song of theirs the user picks plays, and the queue moves on from it.
	h.p.PlayAt(1)
	h.wait("b playing, chosen", playing("b"))
	if got := skips(h.p.State()); !slices.Equal(got, []string{"c", "d"}) {
		t.Errorf("with b chosen, the queue passes over %v", got)
	}
	h.p.Next()
	h.wait("e playing after b", playing("e"))
}

// TestBlockCurrent moves on from the song of the artist the user blocks as
// it plays, playing or paused as it was, passes over the entries of the
// artist's other songs, those the user chose too, and takes it all back
// with the block, where undo goes back to the song.
func TestBlockCurrent(t *testing.T) {
	h := newHarness(t, Saved{}, blocking())
	h.p.PlayTracks(tracks("a", "b", "c", "d"), 0)
	h.wait("a playing", playing("a"))
	h.p.PlayAt(2)
	h.wait("c playing, chosen", playing("c"))
	h.p.Time(42*time.Second, 200*time.Second)
	uid := h.p.State().Queue[2].UID
	h.svc.with(func(f *fakeServices) { f.blocked = blocklistOf("Artist c", "Artist a") })
	h.p.BlocksChanged()
	h.wait("d playing", playing("d"))
	if got := skips(h.p.State()); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("the queue passes over %v", got)
	}
	for _, it := range h.p.State().Queue {
		if it.Chosen && it.Skip == SkipBlocked {
			t.Errorf("%s is chosen and passed over", it.Track.ID)
		}
	}
	// Unblocking, and undo, go back to the song where it was.
	h.svc.with(func(f *fakeServices) { f.blocked = nil })
	h.p.BlocksChanged()
	h.p.Return(uid, 42*time.Second, true)
	h.wait("c playing again", playing("c"))
	if got := h.stream.lastLoad(); got != "load url:yt:c 42s true" {
		t.Errorf("undo loaded %q", got)
	}
	if got := skips(h.p.State()); len(got) != 0 {
		t.Errorf("after the unblock, the queue passes over %v", got)
	}
}

// TestBlockPaused holds the next song paused where the current one was.
func TestBlockPaused(t *testing.T) {
	h := newHarness(t, Saved{}, blocking())
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.Pause()
	h.wait("a paused", func(p *Player) bool { return !p.s.Playing })
	h.svc.with(func(f *fakeServices) { f.blocked = blocklistOf("Artist a") })
	h.p.BlocksChanged()
	h.wait("b held", func(*Player) bool { return h.stream.lastLoad() == "load url:yt:b 0s false" })
	if s := h.p.State(); s.Index != 1 || s.Playing {
		t.Errorf("index %d, playing %v", s.Index, s.Playing)
	}
}

// TestUnblockKeepsDislike leaves an entry passed over for a dislike so,
// while the settings skip those, when its artist is unblocked.
func TestUnblockKeepsDislike(t *testing.T) {
	h := newHarness(t, Saved{}, func(f *fakeServices) {
		f.settings.SkipDisliked = true
		f.disliked = map[string]bool{"yt:b": true}
		f.blocked = blocklistOf("Artist b")
	})
	h.p.PlayTracks(tracks("a", "b", "c"), 0)
	h.wait("a playing", playing("a"))
	h.svc.with(func(f *fakeServices) { f.blocked = nil })
	h.p.BlocksChanged()
	h.on(func(*Player) {})
	if why := h.p.State().Queue[1].Skip; why != SkipDisliked {
		t.Errorf("b is passed over for %q, not for the dislike", why)
	}
}

// TestPlayAllBlocked tells why nothing plays when a list is all of a
// blocked artist's.
func TestPlayAllBlocked(t *testing.T) {
	h := newHarness(t, Saved{}, blocking("Artist a", "Artist b"))
	h.p.PlayAll(tracks("a", "b"), false)
	h.on(func(*Player) {})
	if got := blockedPassedOver([]Item{{Skip: SkipBlocked}, {Skip: SkipBlocked}}); got == "" {
		t.Error("no notice of a list all blocked")
	}
	if got := blockedPassedOver([]Item{{Skip: SkipBlocked}, {}}); got == "" {
		t.Error("no notice of a list blocked in part")
	}
	if got := blockedPassedOver([]Item{{Skip: SkipDisliked}}); got != "" {
		t.Errorf("a notice of blocked artists for dislikes: %q", got)
	}
	if s := h.p.State(); s.Playing {
		t.Error("it plays a list of blocked songs")
	}
}
