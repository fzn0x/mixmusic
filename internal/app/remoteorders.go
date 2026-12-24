package app

import (
	"sync"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// remoteOrders are the commands the windows give the computers they
// control, which wait to be sent: one at a time to each computer, in the
// order given, so that the last volume of a slider dragged is the one the
// computer ends at. Sent each on a goroutine of its own, two could arrive
// in either order (#1584).
type remoteOrders struct {
	mu sync.Mutex
	// waiting are those that wait, by the computer's ID. A computer in it,
	// with none waiting too, has a goroutine that sends (run).
	waiting map[string][]remoteOrder
}

// remoteOrder is a command that waits, and what is told as it fails.
type remoteOrder struct {
	command remote.Command
	failed  func(error)
}

// add has o wait for the computer id, and reports whether the caller is to
// run its sending. The newest volume, or place in the track, takes the
// place of one that still waits right before it: only where a drag got to
// matters to a computer slower than the hand.
func (q *remoteOrders) add(id string, o remoteOrder) (first bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	waiting, running := q.waiting[id]
	last := len(waiting) - 1
	if op := o.command.Op; last >= 0 && waiting[last].command.Op == op && (op == remote.OpVolume || op == remote.OpSeek) {
		waiting[last] = o
		return false
	}
	if q.waiting == nil {
		q.waiting = map[string][]remoteOrder{}
	}
	q.waiting[id] = append(waiting, o)
	return !running
}

// next takes the command that waited longest for the computer id: with
// none left, the sending of it ends.
func (q *remoteOrders) next(id string) (o remoteOrder, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	waiting := q.waiting[id]
	if len(waiting) == 0 {
		delete(q.waiting, id)
		return remoteOrder{}, false
	}
	q.waiting[id] = waiting[1:]
	return waiting[0], true
}

// run sends the commands that wait for the computer id with send, until
// none does.
func (q *remoteOrders) run(id string, send func(remote.Command) error) {
	for {
		o, ok := q.next(id)
		if !ok {
			return
		}
		if err := send(o.command); err != nil && o.failed != nil {
			o.failed(err)
		}
	}
}

// Ask sends a command to the computer id, whose page shows, as Do does,
// but without waiting for it: after those asked before it, on a goroutine
// that calls failed when it couldn't.
func (rc *Remote) Ask(id string, c remote.Command, failed func(error)) {
	q := &rc.a.remote.orders
	if q.add(id, remoteOrder{command: c, failed: failed}) {
		go q.run(id, func(c remote.Command) error { return rc.Do(id, c) })
	}
}
