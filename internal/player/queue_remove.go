package player

import "slices"

// RemoveEntries takes the entries of the queue named by uids out of it at
// once, as the selection of Up next's Remove from the queue does (#640),
// but the current one, which plays on. The queue's own order, under
// shuffle, loses them too.
func (p *Player) RemoveEntries(uids []string) {
	gone := make(map[string]bool, len(uids))
	for _, uid := range uids {
		gone[uid] = true
	}
	p.do(func() {
		cur, hasCur := p.s.Current()
		if hasCur {
			delete(gone, cur.UID)
		}
		drop := func(it Item) bool { return gone[it.UID] }
		if !slices.ContainsFunc(p.s.Queue, drop) {
			return
		}
		p.smartRemoved(slices.DeleteFunc(slices.Clone(p.s.Queue), func(it Item) bool { return !gone[it.UID] }))
		p.s.Queue = slices.DeleteFunc(slices.Clone(p.s.Queue), drop)
		if u := p.unshuffled; u != nil {
			p.unshuffled = slices.DeleteFunc(slices.Clone(u), drop)
		}
		if hasCur {
			p.s.Index = p.indexOf(cur.UID)
		}
		p.emit(QueueChange)
	})
}
