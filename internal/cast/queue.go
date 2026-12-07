package cast

// The default media receiver's queue: the media that plays and the media
// after it, which the device plays one after another by itself, each
// loaded a while before the one before it ends, so that it plays on with
// no gap. Google documents the messages its receivers take
// (cast.framework.messages): QUEUE_LOAD loads a queue of QueueItems,
// QUEUE_INSERT adds items, QUEUE_REMOVE takes them out, and
// QUEUE_GET_ITEM_IDS asks for the numbers the device gave them, which
// QUEUE_ITEM_IDS answers. A status tells the item it is of
// (currentItemId), and the one the device loads next (loadingItemId).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// maxSent bounds the size of a message sent: the protocol's are 64 KiB at
// most.
const maxSent = 64 << 10

// queueBudget bounds the JSON of a queue's message, short of maxSent by
// what the message wraps it in, with room to spare.
const queueBudget = maxSent - 1<<10

// minAhead is how many items after the first a queue's load holds at
// least, of those asked, bare of what shows of them on screens when
// that's what takes to fit them.
const minAhead = 3

// PreloadTime is how long before the end of an item of the queue the
// device loads the next one: QueueItem's preloadTime, a hint, which the
// device takes as far as it can.
const PreloadTime = 20 * time.Second

// ErrQueueIDs is why a queue's items can't be told apart: the device
// numbered other items than were sent, as it holds others.
var ErrQueueIDs = errors.New("cast: the device numbered other items of the queue than were sent")

// queueItem is the JSON of m as an item of the queue (QueueItem): it plays
// as it becomes current, from Start, and loads PreloadTime before the item
// before it ends. A queue's first item plays as m.Autoplay asks.
func queueItem(m Media, bare, first bool) json.RawMessage {
	item := map[string]any{"media": mediaInfo(m, bare), "autoplay": m.Autoplay || !first,
		"preloadTime": PreloadTime.Seconds()}
	if m.Start > 0 {
		item["startTime"] = m.Start.Seconds()
	}
	b, _ := json.Marshal(item)
	return b
}

// pack returns the JSON of the leading items that fit in one message with
// room of budget, at least least of them when they fit bare, the first of
// them the queue's first when first is set.
func pack(items []Media, budget, least int, first bool) []json.RawMessage {
	fit := func(bare bool, upTo int) []json.RawMessage {
		var out []json.RawMessage
		size := 2 // the array's brackets
		for i, m := range items[:upTo] {
			b := queueItem(m, bare, first && i == 0)
			if size+len(b)+1 > budget {
				break
			}
			size += len(b) + 1
			out = append(out, b)
		}
		return out
	}
	out := fit(false, len(items))
	if want := min(least, len(items)); len(out) < want {
		if bare := fit(true, want); len(bare) > len(out) {
			return bare
		}
	}
	return out
}

// budgetOf is the room queueBudget leaves for the items of payload, a
// queue's message without them.
func budgetOf(payload map[string]any) int {
	b, _ := json.Marshal(payload)
	return queueBudget - len(b) - len(`,"items":`) - len(`,"requestId":2147483647`)
}

// LoadQueue has the device play the first of items, from its Start, in a
// media session of its own, as Load does, and the others after it, by
// themselves, one after another. It sends those of them one message holds,
// the first and at least the minAhead after it, and returns the device's
// numbers of those, in their order, and the first status.
func (s *Session) LoadQueue(ctx context.Context, items []Media) (MediaStatus, []int, error) {
	if len(items) == 0 {
		return MediaStatus{}, nil, errors.New("cast: a queue of no items")
	}
	payload := map[string]any{"type": "QUEUE_LOAD", "startIndex": 0, "repeatMode": "REPEAT_OFF",
		"currentTime": items[0].Start.Seconds()}
	sent := pack(items, budgetOf(payload), 1+minAhead, true)
	if len(sent) == 0 {
		return MediaStatus{}, nil, errors.New("cast: an item of the queue goes over a message's size")
	}
	payload["items"] = sent
	st, r, err := s.load(ctx, payload)
	if err != nil {
		return MediaStatus{}, nil, err
	}
	// The device numbers the queue's items as QUEUE_GET_ITEM_IDS tells,
	// or as the answer's status lists them, where the device doesn't take
	// that.
	ids, err := s.ItemIDs(ctx)
	if listed, ok := itemIDsOf(r.msg.Payload); err != nil && ok {
		ids, err = listed, nil
	}
	if err != nil {
		return st, nil, err
	}
	if len(ids) != len(sent) {
		return st, nil, fmt.Errorf("%w: %d for %d", ErrQueueIDs, len(ids), len(sent))
	}
	s.know(ids, true)
	return st, ids, nil
}

// InsertQueue adds items at the end of the queue, in as many messages as
// they take, and returns the device's numbers of them, in their order.
func (s *Session) InsertQueue(ctx context.Context, items []Media) ([]int, error) {
	for rest := items; len(rest) > 0; {
		s.mu.Lock()
		media := s.media
		s.mu.Unlock()
		sent := pack(rest, budgetOf(map[string]any{"type": "QUEUE_INSERT", "mediaSessionId": media}), 1, false)
		if len(sent) == 0 {
			return nil, errors.New("cast: an item of the queue goes over a message's size")
		}
		if err := s.mediaCommand(ctx, "QUEUE_INSERT", map[string]any{"items": sent}); err != nil {
			return nil, err
		}
		rest = rest[len(sent):]
	}
	ids, err := s.ItemIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) < len(items) {
		return nil, fmt.Errorf("%w: %d in all for %d inserted", ErrQueueIDs, len(ids), len(items))
	}
	// The items inserted end the queue.
	ids = ids[len(ids)-len(items):]
	s.know(ids, true)
	return ids, nil
}

// RemoveQueue takes the items of ids out of the queue. The device plays on
// from the next item when the one that plays is among them.
func (s *Session) RemoveQueue(ctx context.Context, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	if err := s.mediaCommand(ctx, "QUEUE_REMOVE", map[string]any{"itemIds": ids}); err != nil {
		return err
	}
	s.know(ids, false)
	return nil
}

// ItemIDs asks the device for the numbers of the items of its queue, in
// their order.
func (s *Session) ItemIDs(ctx context.Context) ([]int, error) {
	s.mu.Lock()
	media, transport := s.media, s.transport
	s.mu.Unlock()
	if media == 0 {
		return nil, errNoMedia
	}
	r, err := s.c.request(ctx, nsMedia, transport, map[string]any{"type": "QUEUE_GET_ITEM_IDS", "mediaSessionId": media})
	if err != nil {
		return nil, err
	}
	var msg struct {
		Type    string `json:"type"`
		ItemIDs []int  `json:"itemIds"`
	}
	if err := json.Unmarshal(r.msg.Payload, &msg); err != nil {
		return nil, err
	}
	if msg.Type != "QUEUE_ITEM_IDS" {
		return nil, fmt.Errorf("cast: the device answered QUEUE_GET_ITEM_IDS with %s", msg.Type)
	}
	return msg.ItemIDs, nil
}

// know marks the items of ids as the session's queue's, or no longer.
func (s *Session) know(ids []int, ours bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = map[int]bool{}
	}
	for _, id := range ids {
		if ours {
			s.items[id] = true
		} else {
			delete(s.items, id)
		}
	}
}

// itemIDsOf reads the numbers of the items of the queue a status lists, in
// their order, when it lists them.
func itemIDsOf(payload []byte) ([]int, bool) {
	var msg struct {
		Status []struct {
			Items []struct {
				ItemID int `json:"itemId"`
			} `json:"items"`
		} `json:"status"`
	}
	if json.Unmarshal(payload, &msg) != nil || len(msg.Status) == 0 || len(msg.Status[0].Items) == 0 {
		return nil, false
	}
	ids := make([]int, len(msg.Status[0].Items))
	for i, it := range msg.Status[0].Items {
		ids[i] = it.ItemID
	}
	return ids, true
}
