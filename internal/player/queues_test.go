package player

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// keeping is the app's services that keep the queues besides the active
// one, as the app does in queues.json, and that lock them while told to.
type keeping struct {
	*fakeServices
	mu     sync.Mutex
	set    SavedQueues
	writes []SavedQueues
	locked bool
}

func (k *keeping) Queues() SavedQueues {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.set
}

func (k *keeping) SaveQueues(s SavedQueues) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.set = s
	k.writes = append(k.writes, s)
}

func (k *keeping) QueuesLocked() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.locked
}

func (k *keeping) written() []SavedQueues {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.writes)
}

// keepingHarness is a harness whose services keep the queues.
func keepingHarness(t *testing.T, saved Saved, set SavedQueues) (*harness, *keeping) {
	t.Helper()
	var k *keeping
	h := newHarnessWith(t, saved, func(f *fakeServices) Services {
		k = &keeping{fakeServices: f, set: set}
		return k
	})
	return h, k
}

func idsOfQueues(s State) []string {
	var ids []string
	for _, q := range s.Queues {
		ids = append(ids, q.ID)
	}
	return ids
}

func uidsOf(q []Item) []string {
	out := make([]string, len(q))
	for i, it := range q {
		out[i] = it.UID
	}
	return out
}

// TestSwitchKeepsPlace plays through a queue, shuffled and repeating,
// starts another, and goes back: the first returns paused on its track, at
// its position, in its shuffled order, with its modes, as the other had
// its own.
func TestSwitchKeepsPlace(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayAllAs("Road trip", tracks("a", "b", "c", "d", "e"), true)
	h.wait("a track playing", func(p *Player) bool { return p.s.Playing && !p.s.Buffering })
	h.p.CycleRepeat()
	h.on(func(p *Player) { p.s.Position = 42 * time.Second })
	h.p.Await()
	first := h.p.State()
	if first.QueueID == "" || len(first.Queues) != 1 || first.Queues[0].Name != "Road trip" || !first.Shuffle || first.Repeat != RepeatAll {
		t.Fatalf("first queue %+v", first)
	}
	cur, _ := first.Current()

	h.p.NewQueue()
	h.wait("the new queue", func(p *Player) bool { return len(p.s.Queues) == 2 && p.s.QueueID != first.QueueID })
	empty := h.p.State()
	if len(empty.Queue) != 0 || empty.Index != -1 || empty.Playing || empty.Shuffle || empty.Repeat != RepeatOff {
		t.Errorf("new queue %+v", empty)
	}
	if infos := empty.QueueList(); infos[0].Count != 5 || infos[0].Active || !infos[1].Active || infos[1].Count != 0 {
		t.Errorf("list %+v", infos)
	}

	h.p.PlayAll(tracks("x", "y"), false)
	h.wait("x playing", playing("x"))
	second := h.p.State()
	if second.Shuffle || second.Repeat != RepeatOff || len(second.Queue) != 2 {
		t.Errorf("second queue %+v", second)
	}

	h.p.SwitchQueue(first.QueueID)
	h.wait("first back, held", func(p *Player) bool {
		c, ok := p.s.Current()
		return p.s.QueueID == first.QueueID && ok && c.UID == cur.UID && !p.s.Playing && p.s.Source != nil
	})
	back := h.p.State()
	if !slices.Equal(uidsOf(back.Queue), uidsOf(first.Queue)) || back.Index != first.Index || back.Position != 42*time.Second ||
		!back.Shuffle || back.Repeat != RepeatAll {
		t.Errorf("back %v at %d %v shuffle %v repeat %v, want %v at %d 42s shuffle true repeat all",
			uidsOf(back.Queue), back.Index, back.Position, back.Shuffle, back.Repeat, uidsOf(first.Queue), first.Index)
	}
	if got := h.stream.lastLoad(); got != "load url:"+cur.Track.ID+" 42s false" {
		t.Errorf("loaded %q, want it held paused at 42s", got)
	}
	// Shuffle off puts its own order back: the queue's unshuffled order
	// came along.
	h.p.SetShuffle(false)
	h.wait("unshuffled", func(p *Player) bool { return !p.s.Shuffle })
	order := h.p.State().Queue
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		if order[i].Track.ID != "yt:"+id {
			t.Errorf("own order %d is %s, want %s", i, order[i].Track.ID, id)
		}
	}
	if l := h.p.State().QueueList(); l[1].Count != 2 || l[1].Name != "" {
		t.Errorf("second queue held as %+v", l[1])
	}
}

// TestSwitchPausesWhatPlays has the queue left keep playing nothing: what
// plays stops, and the track stays current there.
func TestSwitchPausesWhatPlays(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayTracks(tracks("a", "b"), 0)
	h.wait("a playing", playing("a"))
	h.p.NewQueue()
	h.wait("silent", func(p *Player) bool { return len(p.s.Queues) == 2 && !p.s.Playing && p.s.Index == -1 })
	if !h.stream.has("unload") {
		t.Errorf("the engine kept the track: %q", h.stream.copy())
	}
	h.p.Play()
	h.p.Await()
	if s := h.p.State(); s.Playing || s.Loading {
		t.Errorf("an empty queue plays: %+v", s)
	}
	old := h.p.State().Queues[0]
	if old.Count != 2 || old.Index != 0 {
		t.Errorf("queue left %+v", old)
	}
}

// TestNewQueueAtTheLimit starts queues up to MaxQueues, and the next one
// tells the user, and changes nothing.
func TestNewQueueAtTheLimit(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayTracks(tracks("a"), 0)
	for i := 1; i < MaxQueues; i++ {
		h.p.NewQueue()
	}
	h.wait("all made", func(p *Player) bool { return len(p.s.Queues) == MaxQueues })
	before := h.p.State().QueueID
	h.p.NewQueue()
	h.p.PlayAllInNewQueue("Album", tracks("x"), false)
	h.p.PlayTracksInNewQueue("", tracks("y"), 0)
	h.p.Await()
	s := h.p.State()
	if len(s.Queues) != MaxQueues || s.QueueID != before || len(s.Queue) != 0 {
		t.Errorf("past the limit: %d queues, active %s, %d tracks", len(s.Queues), s.QueueID, len(s.Queue))
	}
	notes := 0
	for _, n := range h.notices() {
		if n.Message != "" {
			notes++
		}
	}
	if notes != 3 {
		t.Errorf("%d notices %+v, want 3 that the queues are full", notes, h.notices())
	}
}

// TestDeleteQueue deletes a queue that isn't active, then the active one,
// which switches to the one used last, and never the last queue left.
func TestDeleteQueue(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayAllAs("One", tracks("a"), false)
	h.wait("a", playing("a"))
	one := h.p.State().QueueID
	h.p.NewQueue()
	h.p.PlayAllAs("Two", tracks("b"), false)
	h.wait("b", playing("b"))
	two := h.p.State().QueueID
	h.p.NewQueue()
	h.p.PlayAllAs("Three", tracks("c"), false)
	h.wait("c", playing("c"))
	three := h.p.State().QueueID
	// Used last: two, left for three; then one is switched to and left.
	h.p.SwitchQueue(one)
	h.wait("one", func(p *Player) bool { return p.s.QueueID == one && p.s.Source != nil })
	h.p.SwitchQueue(three)
	h.wait("three", func(p *Player) bool { return p.s.QueueID == three && p.s.Source != nil })

	h.p.DeleteQueue(two)
	h.p.Await()
	if got := idsOfQueues(h.p.State()); !slices.Equal(got, []string{one, three}) {
		t.Fatalf("queues %v after deleting %s", got, two)
	}
	h.p.DeleteQueue(three)
	h.wait("back to one", func(p *Player) bool { return p.s.QueueID == one && p.s.Source != nil && !p.s.Playing })
	s := h.p.State()
	if got := idsOfQueues(s); !slices.Equal(got, []string{one}) || s.Queue[0].Track.ID != "yt:a" || s.Queues[0].Name != "One" {
		t.Errorf("after deleting the active one: %v %+v", got, s.Queues)
	}
	h.p.DeleteQueue(one)
	h.p.Await()
	if got := idsOfQueues(h.p.State()); len(got) != 1 {
		t.Errorf("the last queue was deleted: %v", got)
	}
}

// TestQueueNames names a queue by what fills it, which another play
// renames; a play of tracks names none; Rename changes it.
func TestQueueNames(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	name := func() string { return h.p.State().QueueList()[0].Name }
	h.p.PlayAllAs("Late night", tracks("a", "b"), false)
	h.wait("a", playing("a"))
	if name() != "Late night" {
		t.Errorf("named %q", name())
	}
	h.p.PlayRadioAs("Song a radio", track("r", "R"), tracks("s", "t"))
	h.wait("r", playing("r"))
	if name() != "Song a radio" {
		t.Errorf("radio named %q", name())
	}
	id := h.p.State().QueueID
	h.p.RenameQueue(id, "Mine")
	h.p.Await()
	if name() != "Mine" {
		t.Errorf("renamed %q", name())
	}
	h.p.PlayTracks(tracks("z"), 0)
	h.wait("z", playing("z"))
	if l := h.p.State().QueueList()[0]; l.Name != "" || l.Lead != "Song z" {
		t.Errorf("a track played leaves %+v, want no name and its title as the lead", l)
	}
}

// TestPlayInNewQueueKeepsTheOne has Play in a new queue leave the queue
// that played as it was, paused, and play in another that takes the
// name.
func TestPlayInNewQueueKeepsTheOne(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayAll(tracks("a", "b", "c"), false)
	h.wait("a", playing("a"))
	first := h.p.State().QueueID
	h.p.PlayAllInNewQueue("Album", tracks("x", "y"), false)
	h.wait("x", playing("x"))
	s := h.p.State()
	if len(s.Queues) != 2 || s.QueueID == first || s.Queues[1].Name != "Album" || len(s.Queue) != 2 {
		t.Fatalf("state %+v", s)
	}
	if l := s.QueueList()[0]; l.Count != 3 || l.Index != 0 || l.Lead != "Song a" {
		t.Errorf("the first queue is %+v", l)
	}
	h.p.PlayTracksInNewQueue("", tracks("m", "n"), 1)
	h.wait("n", playing("n"))
	if s := h.p.State(); len(s.Queues) != 3 || len(s.Queue) != 2 || s.Index != 1 {
		t.Errorf("tracks in a new queue: %+v", s)
	}
}

// TestSwitchSavesAndRestores keeps the queues, each with its place, and
// has a new player come up with them: the active one as queue.json holds
// it, the others as queues.json does.
func TestSwitchSavesAndRestores(t *testing.T) {
	h, k := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayAllAs("Album", tracks("a", "b", "c"), false)
	h.wait("a", playing("a"))
	h.p.PlayAt(1)
	h.wait("b", playing("b"))
	h.p.NewQueue()
	h.p.PlayAllAs("Mix", tracks("x", "y"), true)
	h.wait("shuffled", func(p *Player) bool { return p.s.Playing && p.s.Shuffle })
	h.p.Flush()
	set := k.Queues()
	if len(set.Queues) != 2 || set.Queues[0].Saved == nil || set.Queues[1].Saved != nil {
		t.Fatalf("kept %+v", set)
	}
	held := set.Queues[0].Saved
	if len(held.Tracks) != 3 || held.Index != 1 || held.ID != set.Queues[0].ID {
		t.Errorf("the queue left kept as %+v", held)
	}
	var active Saved
	h.svc.with(func(f *fakeServices) { active = f.saved[len(f.saved)-1] })
	if active.ID != set.Queues[1].ID || len(active.Tracks) != 2 || !active.Shuffle {
		t.Errorf("the active queue kept as %+v", active)
	}

	// A restart.
	h2, _ := keepingHarness(t, active, set)
	s := h2.p.State()
	if got := idsOfQueues(s); !slices.Equal(got, []string{set.Queues[0].ID, set.Queues[1].ID}) || s.QueueID != active.ID ||
		s.Queues[0].Name != "Album" || s.Queues[1].Name != "Mix" || !s.Shuffle || len(s.Queue) != 2 {
		t.Fatalf("restored %+v", s)
	}
	h2.p.SwitchQueue(set.Queues[0].ID)
	h2.wait("album back", func(p *Player) bool { return p.s.QueueID == set.Queues[0].ID && p.s.Source != nil })
	if s := h2.p.State(); s.Index != 1 || len(s.Queue) != 3 || s.Queue[1].Track.ID != "yt:b" {
		t.Errorf("album restored at %d of %d", s.Index, len(s.Queue))
	}
}

// TestOldQueueBecomesTheFirst opens a queue.json kept before there were
// several, with no queues.json: it is the one queue, named by nothing.
func TestOldQueueBecomesTheFirst(t *testing.T) {
	old := Saved{Tracks: tracks("a", "b"), Index: 1, Position: 5000}
	h, _ := keepingHarness(t, old, SavedQueues{})
	s := h.p.State()
	if len(s.Queues) != 1 || s.QueueID == "" || !s.Queues[0].Active || len(s.Queue) != 2 || s.Index != 1 || s.Position != 5*time.Second {
		t.Errorf("state %+v", s)
	}
}

// TestSavedQueuesAreCapped keeps a queue of more than savedMax tracks as
// the window around its current track, in the active slot and in a held
// one, and a list kept past MaxQueues comes back as MaxQueues.
func TestSavedQueuesAreCapped(t *testing.T) {
	big := make([]media.Track, savedMax+300)
	for i := range big {
		big[i] = track("t" + string(rune('A'+i%26)) + string(rune('a'+i/26%26)) + string(rune('0'+i/676)))
	}
	h, k := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayTracks(big, 400)
	h.wait("playing", func(p *Player) bool { return p.s.Playing })
	h.p.NewQueue()
	h.p.Await()
	h.p.Flush()
	held := k.Queues().Queues[0].Saved
	if held == nil || len(held.Tracks) != savedMax {
		t.Fatalf("held queue kept %d tracks, want %d", len(held.Tracks), savedMax)
	}
	// 400 of 800 keeps 300 to 799: 100 before it, the 400 after it that
	// the window has room for.
	if held.Index != 100 || held.Tracks[held.Index].ID != big[400].ID {
		t.Errorf("held queue's place %d is %s, want 100 on %s", held.Index, held.Tracks[held.Index].ID, big[400].ID)
	}
	// The queue is whole while it runs.
	h.p.SwitchQueue(h.p.State().Queues[0].ID)
	h.wait("back", func(p *Player) bool { return len(p.s.Queue) == len(big) })

	var many SavedQueues
	for i := 0; i < MaxQueues+4; i++ {
		id := string(rune('a' + i))
		many.Queues = append(many.Queues, SavedQueue{ID: id, Saved: &Saved{Tracks: tracks("a")}})
	}
	h3, _ := keepingHarness(t, Saved{ID: "d", Tracks: tracks("b")}, many)
	if n := len(h3.p.State().Queues); n != MaxQueues {
		t.Errorf("%d queues restored, want %d", n, MaxQueues)
	}
}

// TestQueuesStayWhileFollowing changes no queue while the services lock
// them, as they do while the player follows the host of a room, and tells
// the user.
func TestQueuesStayWhileFollowing(t *testing.T) {
	h, k := keepingHarness(t, Saved{}, SavedQueues{})
	h.p.PlayAll(tracks("a", "b"), false)
	h.wait("a", playing("a"))
	k.mu.Lock()
	k.locked = true
	k.mu.Unlock()
	h.p.NewQueue()
	h.p.PlayAllInNewQueue("Album", tracks("x"), false)
	h.p.RenameQueue(h.p.State().QueueID, "No")
	h.p.DeleteQueue(h.p.State().QueueID)
	h.p.Await()
	s := h.p.State()
	if len(s.Queues) != 1 || s.Queues[0].Name != "" || !s.Playing || len(s.Queue) != 2 {
		t.Errorf("a queue changed while locked: %+v", s)
	}
	if len(h.notices()) == 0 {
		t.Error("the user was told nothing")
	}
}

// TestSwitchSilencesTheSpotifyDevice has a Spotify track play on
// MixMusic's own device, and a new queue stop it there.
func TestSwitchSilencesTheSpotifyDevice(t *testing.T) {
	quickDevice(t)
	h, _ := func() (*harness, *keeping) {
		var k *keeping
		h := newHarnessWith(t, Saved{}, func(f *fakeServices) Services {
			k = &keeping{fakeServices: f}
			return k
		}, func(f *fakeServices) { f.prepare = here })
		return h, k
	}()
	own := &aheadDevice{}
	h.p.SpotifyHere(own)
	h.p.PlayTracks([]media.Track{spotifyTrack("1"), spotifyTrack("2")}, 0)
	h.wait("1 on the device", func(p *Player) bool { return p.connect.active() && p.s.Playing })
	h.p.NewQueue()
	h.wait("the device stopped", func(p *Player) bool {
		return !p.connect.active() && !p.s.Playing && !sounding(&own.fakeDevice)
	})
	first := h.p.State().Queues[0]
	if first.Count != 2 || first.Index != 0 {
		t.Errorf("queue left %+v", first)
	}
	h.p.SwitchQueue(first.ID)
	h.wait("1 held", func(p *Player) bool {
		cur, ok := p.s.Current()
		return ok && cur.Track.ID == "spotify:1" && !p.s.Playing
	})
	if sounding(&own.fakeDevice) {
		t.Error("the device plays after a switch back that holds the track paused")
	}
}

// TestRadioForAQueueLeftIsNotAdded has a radio asked for a track, found
// after the user switched to another queue: its tracks don't join it.
func TestRadioForAQueueLeftIsNotAdded(t *testing.T) {
	h, _ := keepingHarness(t, Saved{}, SavedQueues{})
	h.svc.with(func(f *fakeServices) { f.radio = tracks("r1", "r2") })
	h.p.PlayTracks(tracks("a"), 0)
	h.wait("a", playing("a"))
	h.on(func(p *Player) {
		seed, _ := p.s.Current()
		p.extendWithRadio(seed, func(bool, error) {})
		p.newQueue()
	})
	time.Sleep(100 * time.Millisecond)
	h.p.Await()
	if n := len(h.p.State().Queue); n != 0 {
		t.Errorf("the new queue holds %d tracks of a radio found for another", n)
	}
	if first := h.p.State().Queues[0]; first.Count != 1 {
		t.Errorf("the queue left holds %d tracks, want its own 1", first.Count)
	}
}
