package player

import "slices"

// Taken is an entry taken out of the queue by TakeEntry, with the entries
// it followed, so that PutBack can return it to its place: After in the
// queue as it was shown, and Own in the queue's own order, which differs
// from it while the queue is shuffled. Either is empty when the entry
// followed none.
type Taken struct {
	Item       Item
	After, Own string
}

// TakeEntry takes the entry uid out of the queue, as RemoveEntry does,
// the queue's own order too, and reports what it took for PutBack, on the
// player's goroutine; ok is false, and nothing changes, when uid names no
// entry after the current one.
func (p *Player) TakeEntry(uid string, done func(t Taken, ok bool)) {
	p.do(func() {
		i := p.indexOf(uid)
		if i < 0 || i <= p.s.Index {
			if done != nil {
				done(Taken{}, false)
			}
			return
		}
		t := Taken{Item: p.s.Queue[i]}
		if i > 0 {
			t.After = p.s.Queue[i-1].UID
		}
		p.s.Queue = slices.Delete(slices.Clone(p.s.Queue), i, i+1)
		p.smartRemoved([]Item{t.Item})
		if u := p.unshuffled; u != nil {
			if j := indexIn(u, uid); j >= 0 {
				if j > 0 {
					t.Own = u[j-1].UID
				}
				p.unshuffled = slices.Delete(slices.Clone(u), j, j+1)
			}
		}
		p.emit(QueueChange)
		if done != nil {
			done(t, true)
		}
	})
}

// PutBack returns an entry TakeEntry took to the queue, after the entry it
// followed, in the queue's own order too while it is shuffled, and reports
// whether it did, on the player's goroutine. It does not when the queue
// moved on: that entry left the queue or already played, or the entry is
// in the queue again.
func (p *Player) PutBack(t Taken, done func(ok bool)) {
	p.do(func() {
		ok := p.putBack(t)
		if done != nil {
			done(ok)
		}
	})
}

func (p *Player) putBack(t Taken) bool {
	if indexIn(p.s.Queue, t.Item.UID) >= 0 {
		return false
	}
	if t.Item.Suggested && !p.smartOn() {
		return false // Smart Shuffle, or shuffle, went off since
	}
	at := p.s.Index + 1
	if t.After != "" {
		i := indexIn(p.s.Queue, t.After)
		if i < 0 || i < p.s.Index {
			return false
		}
		at = i + 1
	} else if p.s.Index >= 0 {
		return false
	}
	p.s.Queue = slices.Insert(slices.Clone(p.s.Queue), at, t.Item)
	p.smartPutBack(t.Item)
	if u := p.unshuffled; u != nil && !t.Item.Suggested {
		// In the queue's own order, after the entry it followed there, or
		// failing that the one it followed in the queue shown, or the
		// current entry.
		own := p.ownAfter(u)
		for _, uid := range []string{t.Own, t.After} {
			if i := indexIn(u, uid); i >= 0 {
				own = i + 1
				break
			}
		}
		p.unshuffled = slices.Insert(slices.Clone(u), own, t.Item)
	}
	p.emit(QueueChange)
	return true
}
