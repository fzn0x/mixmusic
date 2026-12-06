package fcast

// The queue of a v4 receiver (#553): a Load of a Queue, whose items the
// receiver plays one after another by itself (autoplay), QueueInsert and
// QueueRemove, which change it, and QueueItemSelected, which the receiver
// tells as it goes on to an item, by its index, as docs.fcast.org tells
// them. A v4 receiver ends an item it doesn't go on to without a gap with
// Ended, before it selects the next. The protocol numbers the items by
// their place alone: the session numbers them itself, as cast.Session's
// queue does, for the cast output to tell them apart as they move.

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
)

// maxQueue is how many items a queue holds at most, as the protocol's
// indexes are bytes.
const maxQueue = 256

// errNoQueue is why a receiver of protocol v3, which has no queue, plays
// no queue: the request is turned down as a cast device's would be.
var errNoQueue = &cast.RequestError{Type: "INVALID_REQUEST", Reason: "the receiver has no queue"}

// errQueueBroken is why the queue changes no more once the receiver turned
// a change down: it may hold other items than the session knows.
var errQueueBroken = errors.New("fcast: the receiver turned a change of its queue down")

// LoadQueue has the receiver play the first of items, as Load does, and
// the others after it, by themselves, one after another. It returns the
// session's numbers of them, as cast.Session's LoadQueue does, and the
// first status.
func (s *Session) LoadQueue(ctx context.Context, items []cast.Media) (cast.MediaStatus, []int, error) {
	if s.version < firstVersionOfTLS {
		return cast.MediaStatus{}, nil, errNoQueue
	}
	if len(items) == 0 {
		return cast.MediaStatus{}, nil, errors.New("fcast: a queue of no items")
	}
	items = items[:min(len(items), maxQueue)]
	s.mu.Lock()
	s.queued, s.queue, s.cur, s.medias, s.broken = true, nil, 0, map[int]media{}, false
	ids := s.number(items)
	s.mu.Unlock()
	st, err := s.load(ctx, items)
	return st, ids, err
}

// number numbers items, at the end of the queue, and returns their
// numbers. s.mu is held.
func (s *Session) number(items []cast.Media) []int {
	ids := make([]int, len(items))
	for i, m := range items {
		s.lastID++
		ids[i] = s.lastID
		s.queue = append(s.queue, s.lastID)
		s.medias[s.lastID] = mediaOf(m, 0)
	}
	return ids
}

// InsertQueue adds items at the end of the queue, and returns the
// session's numbers of them.
func (s *Session) InsertQueue(_ context.Context, items []cast.Media) ([]int, error) {
	s.mu.Lock()
	if err := s.queueErr(len(items)); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	ids := s.number(items)
	s.mu.Unlock()
	for _, m := range items {
		if err := s.write(opFlatbuf, v4QueueInsert(mediaOf(m, 0))); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// RemoveQueue takes the items of ids out of the queue, but the one that
// plays, which the receiver keeps.
func (s *Session) RemoveQueue(_ context.Context, ids []int) error {
	s.mu.Lock()
	if err := s.queueErr(0); err != nil {
		s.mu.Unlock()
		return err
	}
	// The last first: those before them keep their indexes.
	var at []int
	for i := len(s.queue) - 1; i >= 0; i-- {
		if i != s.cur && slices.Contains(ids, s.queue[i]) {
			at = append(at, i)
			delete(s.medias, s.queue[i])
			s.queue = slices.Delete(s.queue, i, i+1)
			if i < s.cur {
				s.cur--
			}
		}
	}
	s.mu.Unlock()
	for _, i := range at {
		if err := s.write(opFlatbuf, v4QueueRemove(i)); err != nil {
			return err
		}
	}
	return nil
}

// queueErr is why the queue can't take adding n items, or nil. s.mu is
// held.
func (s *Session) queueErr(n int) error {
	switch {
	case !s.queued:
		return errNoQueue
	case s.broken:
		return errQueueBroken
	case len(s.queue)+n > maxQueue:
		return errors.New("fcast: the queue is full")
	}
	return nil
}

// selected takes in the receiver going on to the item at index i of its
// queue, -1 for its last: the media that plays is that item's from then
// on, in the session's media session, as statuses tell by its number.
func (s *Session) selected(i int) {
	s.mu.Lock()
	if i < 0 {
		i = len(s.queue) - 1
	}
	if !s.queued || i < 0 || i >= len(s.queue) || i == s.cur && !s.idle {
		s.mu.Unlock()
		return
	}
	m := s.medias[s.queue[i]]
	s.cur, s.uri = i, m.url
	s.idle, s.played, s.holding = false, false, false
	s.pos, s.posAt, s.duration, s.state = m.start, time.Now(), m.duration, cast.Buffering
	st := s.statusLocked()
	s.mu.Unlock()
	s.emit(st)
}

// queueRefused takes in an error of kind the receiver told, when it is of
// the queue: a queue's load waiting fails of it, as turned down, which
// plays alone then, and the queue changes no more.
func (s *Session) queueRefused(kind uint8) bool {
	switch kind {
	case errorMalformedBody, errorInvalidState, errorQueueOutOfRange, errorQueueRemovePlays, errorQueueFull, errorInvalidPayload:
	default:
		return false
	}
	s.mu.Lock()
	if !s.queued {
		s.mu.Unlock()
		return false
	}
	s.broken = true
	ch := s.loaded
	s.loaded = nil
	s.mu.Unlock()
	if ch != nil {
		ch <- &cast.RequestError{Type: "INVALID_REQUEST", Reason: "the receiver turned the queue down"}
	}
	return true
}
