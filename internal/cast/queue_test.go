package cast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast/casttest"
)

func queueOf(n int) []Media {
	var out []Media
	for i := range n {
		out = append(out, Media{URL: fmt.Sprintf("http://x/%d", i), ContentType: "audio/webm", Title: fmt.Sprint("Song ", i),
			Autoplay: true})
	}
	return out
}

// TestLoadQueue loads a queue: the first item plays from where it starts,
// each loads ahead of its turn, and the device goes on through them by
// itself, which the session hears, item by item.
func TestLoadQueue(t *testing.T) {
	d := casttest.New(t)
	h := newHeard()
	s := open(t, d, h)
	items := queueOf(3)
	items[0].Start = 40 * time.Second
	st, ids, err := s.LoadQueue(context.Background(), items)
	if err != nil {
		t.Fatal(err)
	}
	if st.State != Playing || st.Position != 40*time.Second || len(ids) != 3 || st.Item != ids[0] {
		t.Errorf("loaded %+v as %v", st, ids)
	}
	load := d.Wait(t, "QUEUE_LOAD", 1)
	sent, _ := load.Payload["items"].([]any)
	first, _ := sent[0].(map[string]any)
	second, _ := sent[1].(map[string]any)
	if len(sent) != 3 || load.Float("currentTime") != 40 || load.Payload["repeatMode"] != "REPEAT_OFF" ||
		first["startTime"] != 40.0 || first["autoplay"] != true || second["preloadTime"] != PreloadTime.Seconds() ||
		second["itemId"] != nil {
		t.Errorf("loaded %v", load.Payload)
	}

	d.Finish()
	h.waitMedia(t, "the end of the first, loading the next", func(st MediaStatus) bool {
		return st.State == Idle && st.IdleReason == Finished && st.Loading == ids[1]
	})
	h.waitMedia(t, "the second", func(st MediaStatus) bool { return st.State == Playing && st.Item == ids[1] })

	more, err := s.InsertQueue(context.Background(), queueOf(5)[3:])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveQueue(context.Background(), []int{ids[2]}); err != nil {
		t.Fatal(err)
	}
	urls, cur := d.Queue()
	if want := []string{"http://x/0", "http://x/1", "http://x/3", "http://x/4"}; !slices.Equal(urls, want) || cur != 1 ||
		len(more) != 2 || more[0] <= ids[2] {
		t.Errorf("the device's queue %q at %d, inserted %v", urls, cur, more)
	}
}

// TestQueueItemIDs asks the device for the numbers of its items, whether
// its statuses list them or not.
func TestQueueItemIDs(t *testing.T) {
	d := casttest.New(t)
	d.HideItems()
	s := open(t, d, newHeard())
	_, ids, err := s.LoadQueue(context.Background(), queueOf(2))
	if err != nil || len(ids) != 2 || d.Count("QUEUE_GET_ITEM_IDS") != 1 {
		t.Fatalf("loaded %v, %v, asking %d times", ids, err, d.Count("QUEUE_GET_ITEM_IDS"))
	}
}

// TestQueueListedIDs takes the numbers of the items of a queue from the
// status that answers its load, from a device that doesn't tell them
// otherwise.
func TestQueueListedIDs(t *testing.T) {
	d := casttest.New(t)
	d.RefuseItemIDs()
	s := open(t, d, newHeard())
	if _, ids, err := s.LoadQueue(context.Background(), queueOf(3)); err != nil || len(ids) != 3 {
		t.Fatalf("loaded %v: %v", ids, err)
	}
	d.HideItems()
	if _, _, err := s.LoadQueue(context.Background(), queueOf(3)); err == nil {
		t.Error("loaded a queue whose items it can't tell apart")
	}
}

// TestQueueSessions hears the queue go on to an item in a media session of
// its own as the queue's, not as another sender's media.
func TestQueueSessions(t *testing.T) {
	d := casttest.New(t)
	d.SessionPerItem()
	h := newHeard()
	s := open(t, d, h)
	_, ids, err := s.LoadQueue(context.Background(), queueOf(2))
	if err != nil {
		t.Fatal(err)
	}
	d.GoOn()
	h.waitMedia(t, "the second, in a session of its own", func(st MediaStatus) bool { return st.Item == ids[1] && st.State == Playing })
	if err := s.Pause(context.Background()); err != nil {
		t.Errorf("pausing the second: %v", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, st := range h.media {
		if st.IdleReason == Interrupted {
			t.Errorf("heard the queue's next item as another sender's: %+v", st)
		}
	}
}

// TestQueueMessageSize keeps each message within the protocol's 64 KiB: a
// queue's load holds as many items as fit, the first and three after it at
// least, bare of their metadata if need be, and an insert takes as many
// messages as its items need.
func TestQueueMessageSize(t *testing.T) {
	d := casttest.New(t)
	s := open(t, d, newHeard())
	items := queueOf(100)
	for i := range items {
		items[i].Image = "https://example.com/" + strings.Repeat("c", 1500)
	}
	_, ids, err := s.LoadQueue(context.Background(), items)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) < 4 || len(ids) == 100 {
		t.Fatalf("loaded %d items", len(ids))
	}
	if _, err := s.InsertQueue(context.Background(), items[len(ids):]); err != nil {
		t.Fatal(err)
	}
	if urls, _ := d.Queue(); len(urls) != 100 || d.Count("QUEUE_INSERT") < 2 {
		t.Errorf("queued %d items in %d inserts", len(urls), d.Count("QUEUE_INSERT"))
	}
	for _, m := range d.Messages() {
		if b, _ := json.Marshal(m.Payload); len(b) > maxSent {
			t.Errorf("a %s of %d bytes", m.Type, len(b))
		}
	}

	huge := queueOf(5)
	for i := range huge {
		huge[i].Title = strings.Repeat("t", 20<<10)
	}
	if _, ids, err := s.LoadQueue(context.Background(), huge); err != nil || len(ids) != 4 {
		t.Errorf("loaded %d items of huge titles: %v", len(ids), err)
	}
	if b, _ := json.Marshal(d.Wait(t, "QUEUE_LOAD", 2).Payload); strings.Contains(string(b), "ttttt") {
		t.Error("the items that only fit bare went with their titles")
	}
}

// TestQueueRefused tells a queue the device turns down.
func TestQueueRefused(t *testing.T) {
	d := casttest.New(t)
	d.RefuseQueues()
	s := open(t, d, newHeard())
	_, _, err := s.LoadQueue(context.Background(), queueOf(2))
	var re *RequestError
	if !errors.As(err, &re) || re.Type != "INVALID_REQUEST" {
		t.Errorf("queue load: %v", err)
	}
}
