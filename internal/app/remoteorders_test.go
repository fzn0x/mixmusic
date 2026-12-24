package app

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/fzn0x/mixmusic/internal/remote"
)

// TestRemoteOrders sends the commands to a slow computer one at a time and
// in order, the newest volume in place of those that wait beside it.
func TestRemoteOrders(t *testing.T) {
	var q remoteOrders
	gone := errors.New("gone")
	var failed []error
	order := func(c remote.Command) remoteOrder {
		return remoteOrder{command: c, failed: func(err error) { failed = append(failed, err) }}
	}
	vol := func(v float64) remote.Command { return remote.Command{Op: remote.OpVolume, Volume: v} }
	seek := func(ms int64) remote.Command { return remote.Command{Op: remote.OpSeek, PositionMs: ms} }
	next := remote.Command{Op: remote.OpNext}
	if !q.add("desk", order(vol(0.1))) {
		t.Fatal("nobody sends the first command")
	}
	var sent []remote.Command
	q.run("desk", func(c remote.Command) error {
		if len(sent) == 0 {
			// The first is on its way as the others are given.
			for _, c := range []remote.Command{vol(0.2), vol(0.3), next, next, vol(0.4), vol(0.5), seek(10), seek(20), vol(0.6)} {
				if q.add("desk", order(c)) {
					t.Errorf("%+v would be sent beside the others", c)
				}
			}
			if !q.add("laptop", order(next)) {
				t.Error("another computer waits for this one")
			}
		}
		sent = append(sent, c)
		if c.Op == remote.OpSeek {
			return gone
		}
		return nil
	})
	if want := []remote.Command{vol(0.1), vol(0.3), next, next, vol(0.5), seek(20), vol(0.6)}; !slices.Equal(sent, want) {
		t.Errorf("sent %+v, want %+v", sent, want)
	}
	if !slices.Equal(failed, []error{gone}) {
		t.Errorf("told of %v", failed)
	}
	if !q.add("desk", order(next)) {
		t.Error("once all are sent, nobody sends the next")
	}
}

// TestRemoteOrdersAtOnce gives commands from many goroutines: one sends
// them all, and none is lost.
func TestRemoteOrdersAtOnce(t *testing.T) {
	var q remoteOrders
	var mu sync.Mutex
	sending, sent := 0, 0
	send := func(remote.Command) error {
		mu.Lock()
		sending++
		if sending > 1 {
			t.Error("two commands are sent at once")
		}
		mu.Unlock()
		mu.Lock()
		sending--
		sent++
		mu.Unlock()
		return nil
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if q.add("desk", remoteOrder{command: remote.Command{Op: remote.OpNext}}) {
				q.run("desk", send)
			}
		})
	}
	wg.Wait()
	if sent != 50 {
		t.Errorf("sent %d of 50", sent)
	}
}
