package player

// Several queues (#674). The player keeps up to MaxQueues of them: one is
// active, the player's own State.Queue, and the others are held, each as
// it was when it was left. A switch halts what plays, as a track's end
// does, which also pauses a Spotify Connect device it was playing on,
// holds the queue left with its tracks, current entry, position, shuffle
// and the order it was shuffled from, repeat, and the marks of the radio,
// the entries not played and those chosen; then gives the other back
// paused on its track, at its position, as a hand-over holds a track
// (TakeOver). A queue left paused stays where it was, whatever its
// service: the next Play loads it again.
//
// A queue takes the name of the album, playlist, mix or radio that filled
// it (PlayAllAs, PlayRadioAs); one filled any other way has none, and the
// windows show its current track's title. Playing something replaces the
// active queue, as it always did; PlayAllInNewQueue and
// PlayTracksInNewQueue start another with it.
//
// What the windows, remote control, the programs that control MixMusic and
// plugins see is the active queue, State.Queue, alone. A computer that
// follows the host of a room has its own queue held aside (the app keeps
// it, roomfollow.go) and changes none of the queues meanwhile.

import (
	"slices"
	"strconv"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// MaxQueues is how many queues the player keeps, at most.
const MaxQueues = 10

// QueueInfo is a queue as State lists it: of the active one, only its ID,
// name and Active are kept up to date as the player plays; QueueList
// fills in the rest from the state.
type QueueInfo struct {
	ID string
	// Name is what the album, playlist, mix or radio that filled the queue
	// is called, or "" for a queue that none filled.
	Name string
	// Lead is the title of the track the queue is at, or of its first, or
	// "" for an empty queue: what a queue without a name is shown as.
	Lead string
	// Count is how many tracks the queue holds, and Index the place of the
	// current one, or -1.
	Count, Index int
	Active       bool
}

// QueueList returns the queues, in the order they were made, the active
// one as the state has it now.
func (s State) QueueList() []QueueInfo {
	out := slices.Clone(s.Queues)
	for i := range out {
		if out[i].Active {
			out[i].Count, out[i].Index, out[i].Lead = len(s.Queue), s.Index, leadOf(s.Queue, s.Index)
		}
	}
	return out
}

// leadOf is the title of the entry of q at index, or of its first.
func leadOf(q []Item, index int) string {
	switch {
	case len(q) == 0:
		return ""
	case index >= 0 && index < len(q):
		return q[index].Track.Title
	}
	return q[0].Track.Title
}

// SavedQueues are the queues kept besides the active one's queue.json,
// which the app keeps in queues.json.
type SavedQueues struct {
	Queues []SavedQueue `json:"queues"`
}

// SavedQueue is a queue as it survives a restart.
type SavedQueue struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Used is when the queue was last left, in milliseconds since the
	// epoch: deleting the active queue switches to the one used last.
	Used int64 `json:"used,omitempty"`
	// Saved holds a queue that isn't the active one, as queue.json holds
	// the active one: the same tracks, current track and position, shuffle
	// and repeat, kept the same way (savedWindow).
	Saved *Saved `json:"saved,omitempty"`
}

// Keeper is what the player asks of the app of the queues kept besides the
// active one, when its Services have it too: without, the player keeps one
// queue, as before.
type Keeper interface {
	// Queues returns the queues kept.
	Queues() SavedQueues
	// SaveQueues keeps them.
	SaveQueues(saved SavedQueues)
}

// Locker is what the player asks of the app of whether the queues may
// change, when its Services have it too: not while this computer follows
// the host of a room, whose queue is the host's.
type Locker interface {
	QueuesLocked() bool
}

// queueState is a queue with its place and modes: what a switch keeps of
// the queue it leaves, and gives back.
type queueState struct {
	queue    []Item
	index    int
	position time.Duration
	shuffle  bool
	repeat   Repeat
	// unshuffled is the queue in its own order while it is shuffled, and
	// played the entries that became current: as the player keeps them.
	unshuffled []Item
	played     map[string]bool
	// refused holds the songs of the suggestions the user removed, filled
	// the entries a suggestion was placed after (smartshuffle.go).
	refused, filled map[string]bool
}

// slot is a queue the player keeps. The active one's tracks are the
// player's own, and held is nil; another's are held.
type slot struct {
	id, name string
	// used is when the queue was last left, or made.
	used time.Time
	held *queueState
}

// queueNow is the active queue as it is.
func (p *Player) queueNow() queueState {
	return queueState{queue: p.s.Queue, index: p.s.Index, position: p.s.Position, shuffle: p.s.Shuffle,
		repeat: p.s.Repeat, unshuffled: p.unshuffled, played: p.played, refused: p.smart.refused,
		filled: p.smart.filled}
}

// queueFrom is the queue a saved one holds, as a restart restores it: the
// current entry plays on, as it was, whatever the queue passes over, but
// one the settings hide, and what comes before it counts as played, unless
// the saved queue says otherwise.
func (p *Player) queueFrom(saved Saved) queueState {
	q := queueState{index: -1, shuffle: saved.Shuffle, repeat: RepeatOff}
	if saved.Repeat == RepeatAll || saved.Repeat == RepeatOne {
		q.repeat = saved.Repeat
	}
	n := len(saved.Tracks)
	if n == 0 {
		return q
	}
	radio := marks(saved.Radio, n)
	suggested := marks(saved.Suggested, n)
	chosen := marks(saved.Chosen, n)
	asVideo := marks(saved.AsVideo, n)
	listedSongs := marks(saved.ListedSongs, n)
	items := make([]Item, n)
	for i, t := range saved.Tracks {
		items[i] = p.item(t, radio[i])
		items[i].Suggested = suggested[i]
		if chosen[i] {
			items[i].Chosen, items[i].Skip = true, p.keptSkip(t)
		}
		if other, ok := saved.Others[i]; ok {
			items[i].Other, items[i].ListedSong = &other, listedSongs[i]
		}
		items[i].AsVideo = asVideo[i]
	}
	q.index = min(max(saved.Index, 0), n-1)
	// The current entry plays on, as it was: the queue passes over a
	// track disliked meanwhile only as it moves on. One the settings hide
	// doesn't play.
	items[q.index].Chosen, items[q.index].Skip = true, p.keptSkip(items[q.index].Track)
	// The position is the saved current track's. A queue kept before the
	// index was kept within its tracks may name one past them: the track
	// held instead starts from its start.
	if saved.Index >= 0 && saved.Index < n {
		q.position = time.Duration(saved.Position) * time.Millisecond
	}
	unplayed := marks(saved.Unplayed, n)
	q.played = map[string]bool{}
	for i, it := range items[:q.index+1] {
		if !unplayed[i] {
			q.played[it.UID] = true
		}
	}
	if q.shuffle && len(saved.Order) > 0 {
		// Smart Shuffle's songs are never in the queue's own order.
		q.unshuffled = slices.DeleteFunc(ordered(items, saved.Order), func(it Item) bool { return it.Suggested })
	}
	q.queue = items
	if p.videos {
		// The settings may show the pictures of music videos since (song.go).
		return p.shownHeld(q)
	}
	return q
}

// install makes q the player's queue, with what the current track plays
// at, without playing it.
func (p *Player) install(q queueState) {
	p.s.Queue, p.s.Index, p.s.Position, p.s.Duration = q.queue, q.index, q.position, 0
	p.s.Shuffle, p.s.Repeat = q.shuffle, q.repeat
	p.unshuffled, p.played = q.unshuffled, q.played
	p.smartReset()
	p.smart.refused, p.smart.filled = q.refused, q.filled
	p.smartSync()
	if cur, ok := p.s.Current(); ok {
		p.s.Duration = ms(cur.Track.DurationMs)
		// Whether it is a live stream, its stream tells once found.
		p.pace(p.svc.Settings(), cur.Track, false)
	}
}

// newQueueID is an ID no queue has.
func (p *Player) newQueueID() string {
	p.uidSeq++
	return "q" + strconv.FormatInt(p.clock().UnixMilli(), 36) + "-" + strconv.Itoa(p.uidSeq)
}

// initQueues makes the list of the queues of the active one, which
// saved is, and those kept besides it.
func (p *Player) initQueues(saved Saved) {
	var set SavedQueues
	if k, ok := p.svc.(Keeper); ok {
		set = k.Queues()
	}
	// A queue.json kept before there were several names no queue: the one
	// queues.json keeps no tracks of is the active one. Where they
	// disagree, queue.json wins, as it is written last.
	active := saved.ID
	if active == "" {
		for _, e := range set.Queues {
			if e.ID != "" && e.Saved == nil {
				active = e.ID
				break
			}
		}
	}
	if active == "" {
		active = p.newQueueID()
	}
	seen := false
	for _, e := range set.Queues {
		if e.ID == "" || slices.ContainsFunc(p.slots, func(s slot) bool { return s.id == e.ID }) || len(p.slots) >= MaxQueues {
			continue
		}
		sl := slot{id: e.ID, name: e.Name}
		if e.Used > 0 {
			sl.used = time.UnixMilli(e.Used)
		}
		switch {
		case e.ID == active:
			seen = true
		case e.Saved != nil:
			q := p.queueFrom(*e.Saved)
			sl.held = &q
		default:
			continue
		}
		p.slots = append(p.slots, sl)
	}
	if !seen {
		p.slots = append(p.slots, slot{id: active})
	}
	p.activeID = active
	p.syncQueues()
}

// slotOf is the index of the queue id in the list, or -1.
func (p *Player) slotOf(id string) int {
	return slices.IndexFunc(p.slots, func(s slot) bool { return s.id == id })
}

// syncQueues has State list the queues as they are, and makes what the
// app keeps of them for the next write.
func (p *Player) syncQueues() {
	infos := make([]QueueInfo, len(p.slots))
	set := SavedQueues{Queues: make([]SavedQueue, len(p.slots))}
	for i, sl := range p.slots {
		info := QueueInfo{ID: sl.id, Name: sl.name, Active: sl.id == p.activeID, Index: -1}
		e := SavedQueue{ID: sl.id, Name: sl.name}
		if !sl.used.IsZero() {
			e.Used = sl.used.UnixMilli()
		}
		if h := sl.held; h != nil {
			info.Count, info.Index, info.Lead = len(h.queue), h.index, leadOf(h.queue, h.index)
			saved := savedOf(State{Queue: h.queue, Index: h.index, Position: h.position, Shuffle: h.shuffle, Repeat: h.repeat, QueueID: sl.id},
				h.unshuffled, h.played)
			e.Saved = &saved
		}
		infos[i] = info
		set.Queues[i] = e
	}
	p.s.Queues, p.s.QueueID = infos, p.activeID
	p.set = set
	p.setSeq++
	p.emit(QueueChange)
}

// queuesLocked reports whether the queues may not change, and tells the
// user why.
func (p *Player) queuesLocked() bool {
	if l, ok := p.svc.(Locker); ok && l.QueuesLocked() {
		p.notify(Notice{Message: locales.QueuesLocked()})
		return true
	}
	return false
}

// setQueueName names the active queue.
func (p *Player) setQueueName(name string) {
	i := p.slotOf(p.activeID)
	if i < 0 || p.slots[i].name == name {
		return
	}
	p.slots = slices.Clone(p.slots)
	p.slots[i].name = name
	p.syncQueues()
}

// SwitchQueue makes the queue id the active one: what plays pauses, and
// stays in the queue left, which keeps its place; the queue switched to
// comes back paused on its track, at its position.
func (p *Player) SwitchQueue(id string) {
	p.do(func() {
		i := p.slotOf(id)
		if i < 0 || id == p.activeID || p.queuesLocked() {
			return
		}
		p.leaveQueue()
		p.enterQueue(i)
	})
}

// NewQueue switches to an empty queue: what plays pauses, and stays in the
// queue left. At MaxQueues it tells the user, and changes nothing.
func (p *Player) NewQueue() { p.do(func() { p.newQueue() }) }

// newQueue is NewQueue on the player's goroutine, and reports whether it
// made one.
func (p *Player) newQueue() bool {
	if p.queuesLocked() {
		return false
	}
	if len(p.slots) >= MaxQueues {
		p.notify(Notice{Message: locales.QueuesFull(MaxQueues)})
		return false
	}
	p.leaveQueue()
	p.slots = append(slices.Clone(p.slots), slot{id: p.newQueueID(), used: p.clock(), held: &queueState{index: -1, repeat: RepeatOff}})
	p.enterQueue(len(p.slots) - 1)
	return true
}

// RenameQueue gives the queue id a name; an empty one has it shown by its
// current track again.
func (p *Player) RenameQueue(id, name string) {
	p.do(func() {
		i := p.slotOf(id)
		if i < 0 || p.slots[i].name == name || p.queuesLocked() {
			return
		}
		p.slots = slices.Clone(p.slots)
		p.slots[i].name = name
		p.syncQueues()
	})
}

// DeleteQueue deletes the queue id, but the last one. Deleting the active
// queue switches to the one used last, as a switch does.
func (p *Player) DeleteQueue(id string) {
	p.do(func() {
		i := p.slotOf(id)
		if i < 0 || len(p.slots) <= 1 || p.queuesLocked() {
			return
		}
		if id != p.activeID {
			p.slots = slices.Delete(slices.Clone(p.slots), i, i+1)
			p.syncQueues()
			return
		}
		last := -1
		for j, sl := range p.slots {
			if j != i && (last < 0 || !sl.used.Before(p.slots[last].used)) {
				last = j
			}
		}
		// What plays stops with its queue, which isn't kept.
		p.stopForSwitch()
		p.slots = slices.Delete(slices.Clone(p.slots), i, i+1)
		if last > i {
			last--
		}
		p.enterQueue(last)
	})
}

// leaveQueue holds the active queue as it is, and stops what plays: the
// position is the one heard before it stops.
func (p *Player) leaveQueue() {
	now := p.queueNow()
	p.slots = slices.Clone(p.slots)
	i := p.slotOf(p.activeID)
	p.slots[i].held, p.slots[i].used = &now, p.clock()
	p.stopForSwitch()
}

// stopForSwitch stops what plays, as the end of a queue does, and lets go
// of what was asked for the queue left: its radio, which would add its
// tracks to the queue now active.
func (p *Player) stopForSwitch() {
	p.halt()
	p.radioAhead = nil
	p.queueGen++
	p.s.Error, p.s.Source, p.s.Live = "", nil, false
	p.clearParts()
	p.s.Mix = nil
}

// enterQueue makes the held queue at i the active one, paused on its
// track, at its position.
func (p *Player) enterQueue(i int) {
	p.slots = slices.Clone(p.slots)
	sl := &p.slots[i]
	q := *sl.held
	sl.held, sl.used = nil, p.clock()
	p.activeID = sl.id
	p.install(q)
	p.reflag()
	p.syncQueues()
	if p.s.Index >= 0 {
		p.playAt(p.s.Index, p.s.Position, false)
		return
	}
	p.emit(TrackChange)
	p.report()
}

// PlayAllAs is PlayAll, whose queue takes the name of the album, playlist
// or mix it plays.
func (p *Player) PlayAllAs(name string, tracks []media.Track, shuffled bool) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.named(name, func() { p.playAll(tracks, shuffled) }) })
}

// PlayRadioAs is PlayRadio, whose queue takes the name of the radio.
func (p *Player) PlayRadioAs(name string, t media.Track, found []media.Track) {
	found = slices.Clone(found)
	p.do(func() { p.named(name, func() { p.playRadio(t, found) }) })
}

// named runs a play that replaces the queue, which takes name.
func (p *Player) named(name string, play func()) {
	p.nameFor = name
	play()
	p.nameFor = ""
}

// PlayAllInNewQueue is PlayAll in a new queue: the active queue stays as
// it was, with a notice instead when MaxQueues are kept already, or all
// of tracks would be passed over.
func (p *Player) PlayAllInNewQueue(name string, tracks []media.Track, shuffled bool) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		if len(tracks) == 0 || p.queuesLocked() {
			return
		}
		items := p.items(tracks)
		if !slices.ContainsFunc(items, func(it Item) bool { return it.Skip == "" }) {
			p.notify(Notice{Message: allPassedOver(items), Settings: true})
			return
		}
		if p.newQueue() {
			p.named(name, func() { p.playAll(tracks, shuffled) })
		}
	})
}

// PlayTracksInNewQueue is PlayTracks in a new queue: the active queue
// stays as it was, with a notice instead when MaxQueues are kept already,
// or the settings hide the track chosen.
func (p *Player) PlayTracksInNewQueue(name string, tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		if len(tracks) == 0 || p.queuesLocked() || p.refuses(tracks[min(max(start, 0), len(tracks)-1)]) {
			return
		}
		if p.newQueue() {
			p.named(name, func() { p.playTracks(tracks, start) })
		}
	})
}
