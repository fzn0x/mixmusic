package player

// Smart Shuffle (#1873). While the queue is shuffled and the setting is
// on, a song like the queue's own joins it after every smartEvery of its
// own songs. The songs come from the radio autoplay would play after the
// current one, as the app filters and ranks it (taste.go), and pass what
// any radio's songs pass (addRadio). They are marked Suggested and stay
// out of the queue's own order, so that shuffle off takes out those that
// haven't played; those that have join it, as the queue's own.
//
// Only the next smartSlots places are filled, and never the one right
// after the current entry, which may be found or fading already. A place
// needs one of the queue's own songs after it, so that the queue still
// ends on one of them and autoplay's radio carries on after it as before.
// A place the user emptied, by removing its suggestion, stays empty, and
// the song removed isn't suggested again in that queue. Episodes and
// stations neither count nor have songs mixed in after them.

import (
	"maps"
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// smartEvery is how many of the queue's own songs come before each
	// suggestion.
	smartEvery = 3
	// smartSlots is how many places ahead are filled at most.
	smartSlots = 2
	// smartUses is how many suggestions one radio gives before the next
	// one is asked of the song that plays then.
	smartUses = 4
)

// smartShuffle is what the player keeps of Smart Shuffle for the queue.
type smartShuffle struct {
	// seed is the UID of the entry pool's radio was asked of, pool its
	// songs not placed yet, and used how many of them were placed.
	seed string
	pool []media.Track
	used int
	// asks counts the radios asked for, asking the one awaited, or 0.
	asks, asking int
	// filled holds the UIDs of the queue's own entries a suggestion was
	// placed after, refused the SongKeys of suggestions the user removed.
	filled  map[string]bool
	refused map[string]bool
	// looked is the UID of the entry that played as places were last
	// filled, on is the setting as last told.
	looked string
	on     bool
}

// smartOn reports whether Smart Shuffle mixes songs into the queue now.
func (p *Player) smartOn() bool {
	return p.s.Shuffle && p.s.Repeat != RepeatOne && p.svc.Settings().SmartShuffle
}

// ownSong reports whether it is one of the queue's own songs that plays.
func ownSong(it Item) bool {
	return it.Skip == "" && !it.Radio && !it.Suggested && !spoken(it.Track) && it.Track.Source != media.SourceRadio
}

// smartReset forgets what Smart Shuffle kept of the queue, which another
// replaced. A radio still asked for is let go.
func (p *Player) smartReset() {
	p.smart = smartShuffle{asks: p.smart.asks, on: p.smart.on}
}

// smartShuffleOff forgets the places filled and the songs found, as
// shuffle or the setting turns off and the suggestions ahead leave: the
// songs the user removed stay out of the queue.
func (p *Player) smartShuffleOff() {
	p.smart = smartShuffle{asks: p.smart.asks, on: p.smart.on, refused: p.smart.refused}
}

// smartPlaces are the indexes in the queue of the entries a suggestion
// goes after: every smartEvery of the queue's own songs from the current
// one, or from a suggestion, the first two at most, each with one of the
// queue's own songs after it.
func (p *Player) smartPlaces() []int {
	q := p.s.Queue
	var at []int
	n := 0
	for i := max(p.s.Index, 0); i < len(q) && len(at) < smartSlots; i++ {
		switch {
		case q[i].Suggested:
			n = 0
			continue
		case !ownSong(q[i]):
			continue
		case p.smart.filled[q[i].UID]:
			// A place filled once, whose suggestion may have been removed:
			// the count starts again after it, and it isn't filled again.
			n = 0
			at = append(at, i)
			continue
		}
		if n++; n < smartEvery {
			continue
		}
		n = 0
		if !slices.ContainsFunc(q[i+1:], ownSong) {
			break
		}
		at = append(at, i)
	}
	return at
}

// smartLook fills the places ahead once for each entry that plays, as it
// has played a while.
func (p *Player) smartLook(uid string) {
	if p.smart.looked == uid {
		return
	}
	p.smart.looked = uid
	p.smartAhead()
}

// smartAhead fills the places ahead that wait for a suggestion, and asks
// for a radio when the songs found run out.
func (p *Player) smartAhead() {
	if p.smartFill() {
		p.smartAsk()
	}
}

// smartFill puts suggestions in the places ahead that wait for one, and
// tells whether one still waits, for want of songs.
func (p *Player) smartFill() (wants bool) {
	if !p.smartOn() || p.s.Index < 0 {
		return false
	}
	// The marks are replaced rather than changed, as a queue held aside
	// shares them.
	filled := maps.Clone(p.smart.filled)
	if filled == nil {
		filled = map[string]bool{}
	}
	var added []Item
	q := p.s.Queue
	for _, i := range p.smartPlaces() {
		i += len(added) // each suggestion added moves the places after it on
		after := q[i]
		if i+1 < len(q) && q[i+1].Suggested || filled[after.UID] {
			continue
		}
		t, ok := p.smartNext(q)
		if !ok {
			wants = true
			break
		}
		it := p.item(t, false)
		it.Suggested = true
		q = slices.Insert(slices.Clone(q), i+1, it)
		filled[after.UID] = true
		added = append(added, it)
	}
	if len(added) == 0 {
		return wants
	}
	p.smart.filled = filled
	cur, _ := p.s.Current()
	p.s.Queue = q
	p.s.Index = p.indexOf(cur.UID)
	p.emit(QueueChange)
	p.checkRadio(added)
	return wants
}

// smartNext takes the next song of the radio found that q doesn't hold,
// the user didn't remove, and the queue doesn't pass over. The radio's
// songs are let go once its seed left the queue, or gave smartUses.
func (p *Player) smartNext(q []Item) (media.Track, bool) {
	s := &p.smart
	if indexIn(q, s.seed) < 0 || s.used >= smartUses {
		s.pool = nil
	}
	queued := make([]media.Track, len(q))
	for i, it := range q {
		queued[i] = it.Track
	}
	for len(s.pool) > 0 {
		t := s.pool[0]
		s.pool = s.pool[1:]
		if s.refused[SongKey(t)] || p.skipOf(t) != "" || len(radioTracks([]media.Track{t}, queued, t.Video)) == 0 {
			continue
		}
		s.used++
		return t, true
	}
	return media.Track{}, false
}

// smartSeed is the entry the radio of the suggestions is asked of: the
// current one, or the last of the queue's own songs before it.
func (p *Player) smartSeed() (Item, bool) {
	for i := min(p.s.Index, len(p.s.Queue)-1); i >= 0; i-- {
		if it := p.s.Queue[i]; ownSong(it) && p.radioFor(it.Track) {
			return it, true
		}
	}
	return Item{}, false
}

// smartAsk asks for the radio of the suggestions, one at a time, and not
// while the network is known gone: the next entry that plays asks again.
func (p *Player) smartAsk() {
	if p.smart.asking != 0 {
		return
	}
	if o, ok := p.svc.(Offline); ok && o.Offline() {
		return
	}
	seed, ok := p.smartSeed()
	if !ok {
		return
	}
	p.smart.asks++
	id := p.smart.asks
	p.smart.asking = id
	await(p, p.autoRadio(seed.Track), func(found []media.Track, err error) {
		if p.smart.asking != id {
			return // let go, as the queue was replaced
		}
		p.smart.asking = 0
		if err != nil || p.indexOf(seed.UID) < 0 || !p.smartOn() {
			return
		}
		tracks, _ := p.withoutLabeled(RadioTracks(found, p.queuedTracks()))
		p.smart.seed, p.smart.pool, p.smart.used = seed.UID, tracks, 0
		p.smartFill()
	})
}

// smartSetting hears the setting, as the settings change: on, it fills
// the places ahead; off, the suggestions ahead that haven't played leave.
func (p *Player) smartSetting(on bool) {
	if on == p.smart.on {
		return
	}
	p.smart.on = on
	if on {
		p.smartAhead()
		return
	}
	p.smartDrop(func(i int, it Item) bool { return i > p.s.Index && !p.played[it.UID] })
	p.smartShuffleOff()
}

// smartSync takes out the suggestions ahead that haven't played, of a
// queue restored or switched to while the setting is off.
func (p *Player) smartSync() {
	if !p.svc.Settings().SmartShuffle {
		p.smartDrop(func(i int, it Item) bool { return i > p.s.Index && !p.played[it.UID] })
	}
}

// smartDrop takes out the suggestions drop says, but the current one.
func (p *Player) smartDrop(drop func(i int, it Item) bool) {
	cur, hasCur := p.s.Current()
	q := make([]Item, 0, len(p.s.Queue))
	for i, it := range p.s.Queue {
		if it.Suggested && !(hasCur && it.UID == cur.UID) && drop(i, it) {
			continue
		}
		q = append(q, it)
	}
	if len(q) == len(p.s.Queue) {
		return
	}
	p.s.Queue = q
	if hasCur {
		p.s.Index = p.indexOf(cur.UID)
	}
	p.emit(QueueChange)
}

// smartOrder is order, the queue's own order as shuffle turns off, with
// the suggestions of q, the shuffled queue, that played or play now: each
// goes after the entry it followed there, and becomes one of the queue's
// own. Those that haven't played leave.
func (p *Player) smartOrder(q, order []Item) []Item {
	cur, hasCur := p.s.Current()
	at := indexIn(q, cur.UID)
	var first []Item
	after := map[string][]Item{}
	anchor := ""
	for i, it := range q {
		if !it.Suggested {
			anchor = it.UID
			continue
		}
		if !hasCur || i != at && !p.played[it.UID] {
			continue
		}
		it.Suggested = false
		if anchor == "" {
			first = append(first, it)
		} else {
			after[anchor] = append(after[anchor], it)
		}
	}
	out := append(make([]Item, 0, len(order)+len(first)), first...)
	for _, it := range order {
		if it.Suggested {
			continue
		}
		out = append(out, it)
		out = append(out, after[it.UID]...)
		delete(after, it.UID)
	}
	for _, rest := range after {
		out = append(out, rest...) // followed an entry the own order lost
	}
	return out
}

// smartPutBack forgets that the user removed the suggestion it, which
// Undo put back. The marks are replaced rather than changed, as a queue
// held aside shares them.
func (p *Player) smartPutBack(it Item) {
	if key := SongKey(it.Track); it.Suggested && p.smart.refused[key] {
		refused := maps.Clone(p.smart.refused)
		delete(refused, key)
		p.smart.refused = refused
	}
}

// smartRemoved notes the songs of the suggestions the user removed, which
// aren't suggested again in the queue, in new marks, as smartPutBack.
func (p *Player) smartRemoved(items []Item) {
	for _, it := range items {
		if !it.Suggested {
			continue
		}
		refused := maps.Clone(p.smart.refused)
		if refused == nil {
			refused = map[string]bool{}
		}
		refused[SongKey(it.Track)] = true
		p.smart.refused = refused
	}
}
