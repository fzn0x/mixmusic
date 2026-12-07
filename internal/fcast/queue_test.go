package fcast

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/fcast/fcasttest"
)

// TestSessionQueue loads a queue on a v4 receiver, which goes on through
// it by itself: with no gap, or after telling its item ended; the session
// hears each item by its number, adds items at the end and takes them
// out. A v3 receiver, which has no queue, turns one down.
func TestSessionQueue(t *testing.T) {
	fake := fcasttest.New(t, fcasttest.Options{})
	srv := audio(t)
	h := newHeard()
	s, err := Open(context.Background(), receiverOf(fake, 4), h.options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(false)
	ctx := context.Background()
	items := []cast.Media{{URL: srv.URL + "/a", ContentType: "audio/webm", Title: "A", Autoplay: true, Start: 5 * time.Second},
		{URL: srv.URL + "/b", ContentType: "audio/webm", Title: "B", Duration: time.Minute, Autoplay: true},
		{URL: srv.URL + "/c", ContentType: "audio/webm", Title: "C", Autoplay: true}}
	st, ids, err := s.LoadQueue(ctx, items)
	if err != nil {
		t.Fatal(err)
	}
	if st.State != cast.Playing || len(ids) != 3 || st.Item != ids[0] {
		t.Errorf("loaded %+v as %v", st, ids)
	}
	load := fake.Wait(t, "Load", 1)
	if load.URL != srv.URL+"/a" || load.Start != 5*time.Second || load.Title != "A" ||
		!slices.Equal(load.URLs, []string{srv.URL + "/a", srv.URL + "/b", srv.URL + "/c"}) {
		t.Errorf("loaded %+v", load)
	}

	fake.GoOn(false)
	h.wait(t, "the end of a", func(st cast.MediaStatus) bool {
		return st.State == cast.Idle && st.IdleReason == cast.Finished && st.Item == ids[0]
	})
	h.wait(t, "b", func(st cast.MediaStatus) bool {
		return st.State == cast.Playing && st.Item == ids[1] && st.ContentID == srv.URL+"/b" && st.Duration == time.Minute
	})
	more, err := s.InsertQueue(ctx, []cast.Media{{URL: srv.URL + "/d", ContentType: "audio/webm"}})
	if err != nil || len(more) != 1 || more[0] <= ids[2] {
		t.Fatalf("inserted %v: %v", more, err)
	}
	if err := s.RemoveQueue(ctx, []int{ids[0], ids[2]}); err != nil {
		t.Fatal(err)
	}
	fake.Wait(t, "QueueInsert", 1)
	fake.Wait(t, "QueueRemove", 2)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		urls, cur := fake.Queue()
		if slices.Equal(urls, []string{srv.URL + "/b", srv.URL + "/d"}) && cur == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the receiver holds %q at %d", urls, cur)
		}
	}
	fake.GoOn(true)
	h.wait(t, "d, with no gap", func(st cast.MediaStatus) bool { return st.State == cast.Playing && st.Item == more[0] })

	old := fcasttest.New(t, fcasttest.Options{Version: 3})
	s3, err := Open(context.Background(), receiverOf(old, 3), newHeard().options())
	if err != nil {
		t.Fatal(err)
	}
	defer s3.Close(false)
	var re *cast.RequestError
	if _, _, err := s3.LoadQueue(ctx, items); !errors.As(err, &re) || re.Type != "INVALID_REQUEST" {
		t.Errorf("a queue on v3: %v", err)
	}
}

// TestSessionQueueRefused fails a queue's load a v4 receiver turns down,
// as turned down: the media loads alone then.
func TestSessionQueueRefused(t *testing.T) {
	fake := fcasttest.New(t, fcasttest.Options{NoQueue: true})
	srv := audio(t)
	s, err := Open(context.Background(), receiverOf(fake, 4), newHeard().options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(false)
	m := cast.Media{URL: srv.URL + "/a", ContentType: "audio/webm", Autoplay: true}
	var re *cast.RequestError
	if _, _, err := s.LoadQueue(context.Background(), []cast.Media{m, m}); !errors.As(err, &re) || re.Type != "INVALID_REQUEST" {
		t.Errorf("a queue turned down: %v", err)
	}
	if _, err := s.Load(context.Background(), m); err != nil {
		t.Errorf("alone: %v", err)
	}
}
