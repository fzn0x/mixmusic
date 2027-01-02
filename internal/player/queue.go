package player

import (
	"context"
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The queue's slice is never changed in place: State shares it.

// PlayTracks replaces the queue with tracks, and plays the one at start,
// which the user chose: though the queue would pass over it.
func (p *Player) PlayTracks(tracks []media.Track, start int) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.playTracks(tracks, start) })
}

// PlayWithRadio replaces the queue with t, which the user chose, and plays
// it at once. With autoplay on, t's radio follows it in the queue as soon
// as it is found, rather than once t ends; a queue replaced meanwhile gets
// none of it.
func (p *Player) PlayWithRadio(t media.Track) {
	p.do(func() {
		if p.refuses(t) {
			return
		}
		p.playTracks([]media.Track{t}, 0)
		if len(p.s.Queue) == 0 || !p.svc.Settings().Autoplay || spoken(t) || media.Owned(t.Source) {
			return
		}
		seed := p.s.Queue[0]
		await(p, func(ctx context.Context) ([]media.Track, error) { return p.svc.Radio(ctx, t) }, func(found []media.Track, err error) {
			if err == nil && indexIn(p.s.Queue, seed.UID) >= 0 {
				p.addRadio(found)
			}
		})
	})
}

// PlayRadio replaces the queue with t, which the user chose, and plays it
// at once, with found, the radio of t, after it as the radio's entries: so
// what the user adds afterwards goes before them, as after autoplay's.
func (p *Player) PlayRadio(t media.Track, found []media.Track) {
	found = slices.Clone(found)
	p.do(func() { p.playRadio(t, found) })
}

// playRadio is PlayRadio on the player's goroutine.
func (p *Player) playRadio(t media.Track, found []media.Track) {
	if p.refuses(t) {
		return
	}
	p.playTracks([]media.Track{t}, 0)
	if len(p.s.Queue) > 0 {
		p.addRadio(found)
	}
}

// PlayAll replaces the queue with tracks, and plays them from the first
// the queue doesn't pass over, as a collection's play button does;
// shuffled, from one of those at random, shuffle on. When it would pass
// over all of them, nothing changes, and the user is told why. One whose
// label of AI the app doesn't know yet is checked first.
func (p *Player) PlayAll(tracks []media.Track, shuffled bool) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.playAll(tracks, shuffled) })
}

// playAll is PlayAll on the player's goroutine. It returns the entries it
// queued, none when it changed nothing.
func (p *Player) playAll(tracks []media.Track, shuffled bool) []Item {
	if len(tracks) == 0 {
		return nil
	}
	items := p.items(tracks)
	var open []int
	for i, it := range items {
		if it.Skip == "" {
			open = append(open, i)
		}
	}
	if len(open) == 0 {
		p.notify(Notice{Message: allPassedOver(items), Settings: true})
		return nil
	}
	first := open[0]
	if shuffled {
		first = open[rand.IntN(len(open))]
		p.s.Shuffle = true
	}
	p.playItems(items, first, true)
	return items
}

// PlayNext puts tracks right after the current one. A track put there by
// itself is one the user chose, which plays though the queue would pass
// over it.
func (p *Player) PlayNext(tracks []media.Track) {
	tracks = slices.Clone(tracks)
	p.do(func() {
		items := p.chosenItems(tracks)
		if p.unshuffled != nil {
			// In the queue's own order too, they follow the current entry.
			p.unshuffled = slices.Insert(slices.Clone(p.unshuffled), p.ownAfter(p.unshuffled), items...)
		}
		p.s.Queue = slices.Insert(slices.Clone(p.s.Queue), p.s.Index+1, items...)
		p.emit(QueueChange)
		if p.s.Index < 0 {
			if i := p.s.nextIndex(); i >= 0 {
				p.playAt(i, 0, true)
			}
		}
	})
}

// Enqueue adds tracks at the end of the queue, before the tracks of the
// radio. A track added by itself is one the user chose, as for PlayNext.
func (p *Player) Enqueue(tracks []media.Track) {
	tracks = slices.Clone(tracks)
	p.do(func() { p.enqueue(p.chosenItems(tracks)) })
}

// enqueue is Enqueue of items on the player's goroutine. It returns where
// in the queue they went.
func (p *Player) enqueue(items []Item) int {
	if u := p.unshuffled; u != nil {
		// In the queue's own order too.
		cur, _ := p.s.Current()
		p.unshuffled = slices.Insert(slices.Clone(u), enqueueAt(u, indexIn(u, cur.UID)), items...)
	}
	q := p.s.Queue
	at := enqueueAt(q, p.s.Index)
	p.s.Queue = slices.Insert(slices.Clone(q), at, items...)
	p.emit(QueueChange)
	return at
}

// enqueueAt is where tracks added to q go: at its end, before the entries
// of the radio after the one at cur.
func enqueueAt(q []Item, cur int) int {
	at := len(q)
	for at > cur+1 && q[at-1].Radio {
		at--
	}
	return at
}

// ownAfter is where an entry that follows the current one goes in u, the
// queue's own order: after the current entry, or when u doesn't hold it,
// as it holds no suggestion, after the last entry before it that u holds.
func (p *Player) ownAfter(u []Item) int {
	for i := min(p.s.Index, len(p.s.Queue)-1); i >= 0; i-- {
		if j := indexIn(u, p.s.Queue[i].UID); j >= 0 {
			return j + 1
		}
	}
	return 0
}

// indexIn is the index in q of the entry uid, or -1.
func indexIn(q []Item, uid string) int {
	if uid == "" {
		return -1
	}
	return slices.IndexFunc(q, func(it Item) bool { return it.UID == uid })
}

// RemoveAt takes the entry at i out of the queue, but the current one.
func (p *Player) RemoveAt(i int) {
	p.do(func() {
		if i == p.s.Index || i < 0 || i >= len(p.s.Queue) {
			return
		}
		p.smartRemoved(p.s.Queue[i : i+1])
		p.s.Queue = slices.Delete(slices.Clone(p.s.Queue), i, i+1)
		if i < p.s.Index {
			p.s.Index--
		}
		p.emit(QueueChange)
	})
}

// Move moves the entry at from to to.
func (p *Player) Move(from, to int) {
	p.do(func() {
		q := p.s.Queue
		if from == to || from < 0 || from >= len(q) {
			return
		}
		cur, hasCur := p.s.Current()
		moved := q[from]
		q = slices.Delete(slices.Clone(q), from, from+1)
		q = slices.Insert(q, min(max(to, 0), len(q)), moved)
		p.s.Queue = q
		if hasCur {
			p.s.Index = p.indexOf(cur.UID)
		}
		p.emit(QueueChange)
	})
}

// ClearUpcoming empties the queue after the current track.
func (p *Player) ClearUpcoming() {
	p.do(func() {
		p.s.Queue = slices.Clone(p.s.Queue[:p.s.Index+1])
		p.emit(QueueChange)
	})
}

// SetShuffle keeps the current track and what played before it, and
// shuffles the rest of the queue after it; off, it puts the queue back in
// its own order.
func (p *Player) SetShuffle(on bool) { p.do(func() { p.setShuffle(on) }) }

// ToggleShuffle shuffles or unshuffles.
func (p *Player) ToggleShuffle() { p.do(func() { p.setShuffle(!p.s.Shuffle) }) }

// CycleRepeat repeats the queue, then the track, then nothing. A queue
// that repeats has no radio after it: the radio found ahead leaves it
// (radioahead.go).
func (p *Player) CycleRepeat() {
	p.do(func() {
		switch p.s.Repeat {
		case RepeatOff:
			p.s.Repeat = RepeatAll
		case RepeatAll:
			p.s.Repeat = RepeatOne
		default:
			p.s.Repeat = RepeatOff
		}
		if p.s.Repeat != RepeatOff {
			p.dropRadioAhead()
		}
		p.report()
		p.emit(StateChange)
	})
}

func (p *Player) items(tracks []media.Track) []Item {
	items := make([]Item, len(tracks))
	for i, t := range tracks {
		items[i] = p.item(t, false)
	}
	return items
}

// chosenItems are the entries of tracks the user queued: one queued by
// itself is chosen.
func (p *Player) chosenItems(tracks []media.Track) []Item {
	items := p.items(tracks)
	if len(items) == 1 {
		items[0].Chosen, items[0].Skip = true, p.keptSkip(items[0].Track)
	}
	return items
}

func (p *Player) playTracks(tracks []media.Track, start int) {
	if len(tracks) == 0 {
		return
	}
	items := p.items(tracks)
	first := min(max(start, 0), len(items)-1)
	// The queue stays as it was when the settings hide the track chosen.
	if p.refuses(items[first].Track) {
		return
	}
	items[first].Chosen, items[first].Skip = true, ""
	p.playItems(items, first, false)
}

// playItems replaces the queue with items, and plays the one at first, or,
// for a list played, the first from there that it doesn't pass over, once
// checked.
func (p *Player) playItems(items []Item, first int, list bool) {
	// The queue takes the name of what fills it, or none.
	p.setQueueName(p.nameFor)
	p.unshuffled = nil
	p.played = nil
	p.smartReset()
	if p.s.Shuffle {
		p.unshuffled = items
		items = p.shuffledFrom(items, first)
		first = 0
	}
	// Nothing of the new queue is current until it plays: the index of the
	// queue before would name one of its entries, which then wouldn't
	// become current, as an episode resumes as it does (#275).
	p.s.Queue, p.s.Index = items, -1
	p.emit(QueueChange)
	if !list || !p.skipsAI() {
		p.playAt(first, 0, true)
		return
	}
	// What played stops, and nothing of the new queue is current, until its
	// first track to play is found.
	p.s.Index, p.s.Position, p.s.Duration = -1, 0, 0
	p.hold()
	p.step(&move{dir: 1, held: true}, first)
}

func (p *Player) setShuffle(on bool) {
	if on == p.s.Shuffle {
		return
	}
	cur, hasCur := p.s.Current()
	q := p.s.Queue
	if on {
		p.unshuffled = q
		p.s.Queue = p.shuffledFrom(q, p.s.Index)
	} else if p.unshuffled != nil {
		// The entries come back in their own order as the queue has them
		// now, chosen or passed over since they were shuffled.
		live := make(map[string]Item, len(q))
		for _, it := range q {
			live[it.UID] = it
		}
		order := make([]Item, 0, len(q))
		for _, it := range p.unshuffled {
			if l, ok := live[it.UID]; ok {
				order = append(order, l)
				delete(live, it.UID)
			}
		}
		for _, it := range q {
			if _, ok := live[it.UID]; ok {
				order = append(order, it)
			}
		}
		p.s.Queue = p.smartOrder(q, order)
		p.unshuffled = nil
		p.smartShuffleOff()
	}
	p.s.Shuffle = on
	if hasCur {
		p.s.Index = p.indexOf(cur.UID)
	}
	p.emit(QueueChange)
	p.smartAhead()
	p.report()
}

// shuffledFrom is q shuffled around its entry at, or -1: the entries
// before it that played stay before it, in their order, and the rest of q
// follows it in random order, the entries before it that haven't played
// included, as a list started in its middle leaves them. The user's own
// entries come first, then the radio's, so that what they add still goes
// before the radio's.
func (p *Player) shuffledFrom(q []Item, at int) []Item {
	out := make([]Item, 0, len(q))
	var own, radio []Item
	for i, it := range q {
		switch {
		case i == at:
		case i < at && p.played[it.UID]:
			out = append(out, it)
		case it.Radio:
			radio = append(radio, it)
		default:
			own = append(own, it)
		}
	}
	if at >= 0 && at < len(q) {
		out = append(out, q[at])
	}
	shuffle(own)
	shuffle(radio)
	out = append(out, own...)
	return append(out, radio...)
}

func shuffle(items []Item) {
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
}

// markPlayed notes that the entry uid became current. It replaces the
// marks rather than change them, as what is published shares them.
func (p *Player) markPlayed(uid string) {
	if p.played[uid] {
		return
	}
	played := maps.Clone(p.played)
	if played == nil {
		played = map[string]bool{}
	}
	played[uid] = true
	p.played = played
}

// radioSeed is the entry the radio at the end of the queue starts from:
// the current one, or when the queue passes over it, as one the user just
// disliked, the last before it that it doesn't.
func (p *Player) radioSeed() (Item, bool) {
	for i := min(p.s.Index, len(p.s.Queue)-1); i >= 0; i-- {
		if p.s.Queue[i].Skip == "" {
			return p.s.Queue[i], true
		}
	}
	return Item{}, false
}

// extendWithRadio adds tracks like seed's to the queue, and then tells
// whether it added any, or why it couldn't find them.
func (p *Player) extendWithRadio(seed Item, then func(added bool, err error)) {
	gen := p.queueGen
	await(p, p.autoRadio(seed.Track), func(found []media.Track, err error) {
		// A radio found for a queue left isn't the active queue's.
		if gen != p.queueGen {
			then(false, nil)
			return
		}
		if err != nil {
			then(false, err)
			return
		}
		then(p.addRadio(found))
	})
}

// addRadio adds, of the tracks a radio found, those it keeps at the end
// of the queue, as the radio's entries, and tells whether it added any,
// or that all it would have added YouTube labels as made with AI.
func (p *Player) addRadio(found []media.Track) (added bool, err error) {
	queued := make([]media.Track, len(p.s.Queue))
	for i, it := range p.s.Queue {
		queued[i] = it.Track
	}
	tracks, labeled := p.withoutLabeled(RadioTracks(found, queued))
	tracks = tracks[:min(len(tracks), radioMax)]
	if len(tracks) == 0 {
		if labeled {
			return false, errOnlyLabeled
		}
		return false, nil
	}
	items := make([]Item, len(tracks))
	for i, t := range tracks {
		items[i] = p.item(t, true)
	}
	p.s.Queue = append(slices.Clone(p.s.Queue), items...)
	if p.unshuffled != nil {
		p.unshuffled = append(slices.Clone(p.unshuffled), items...)
	}
	p.emit(QueueChange)
	p.passing.radios++
	p.checkRadio(items)
	return true, nil
}

// SongKey names a song across its uploads and versions: its title without
// what marks an upload, and its first artist, in letters and digits.
func SongKey(t media.Track) string { return media.SongKey(t) }

// plain keeps the letters and digits of s, in lower case.
func plain(s string) string { return media.Letters(s) }

// RadioTracks keeps, of what a radio suggests, the songs not queued yet:
// neither the same upload nor another of the same song. It leaves out the
// music videos, uploads and episodes a radio suggests beside its songs,
// and keeps them only when it has no song left to add, so that the music
// carries on.
func RadioTracks(found, queued []media.Track) []media.Track {
	if songs := radioTracks(found, queued, false); len(songs) > 0 {
		return songs
	}
	return radioTracks(found, queued, true)
}

// radioTracks keeps, of what a radio suggests, the songs not queued yet,
// or the videos.
func radioTracks(found, queued []media.Track, videos bool) []media.Track {
	ids := map[string]bool{}
	songs := map[string]bool{}
	for _, t := range queued {
		ids[t.ID] = true
		songs[SongKey(t)] = true
	}
	var out []media.Track
	for _, t := range found {
		if t.Video != videos {
			continue
		}
		key := SongKey(t)
		if ids[t.ID] || songs[key] {
			continue
		}
		ids[t.ID], songs[key] = true, true
		out = append(out, t)
	}
	return out
}
