package stream

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"
)

// shortWindows makes audio of a few chunks long, with a window of one
// chunk behind the read and one ahead.
func shortWindows(t *testing.T) {
	t.Helper()
	a, b, c, d := longAudio, longBehind, longAhead, longSlack
	longAudio, longBehind, longAhead, longSlack = chunkSize, chunkSize/4, chunkSize/2, chunkSize/8
	t.Cleanup(func() { longAudio, longBehind, longAhead, longSlack = a, b, c, d })
}

// held is how many bytes the source holds in memory.
func held(s *Source) (n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sp := range s.spans {
		n += int64(len(sp.data))
	}
	return n
}

// TestLongSourceHoldsAWindow reads long audio to its end: it is read
// whole and right, and memory never held more than the window.
func TestLongSourceHoldsAWindow(t *testing.T) {
	shortWindows(t)
	size := 5*chunkSize + 777
	srv, data, _, release := gatedUpstream(t, size, -1)
	close(release)
	p := testProxy(srv, size)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got bytes.Buffer
	buf := make([]byte, 64<<10)
	most := int64(0)
	within(t, "reading long audio", func() error {
		for {
			n, err := s.Read(buf)
			got.Write(buf[:n])
			most = max(most, held(s))
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	})
	if !bytes.Equal(got.Bytes(), data) {
		t.Fatal("long audio read back other bytes")
	}
	if limit := longBehind + longAhead + 2*longSlack + 2*chunkSize/8; most > limit {
		t.Errorf("the source held %d bytes, the window is %d", most, limit)
	}
	if size64 := int64(size); most >= size64 {
		t.Errorf("the source held the whole %d bytes", size)
	}
}

// TestLongSourceReadsBehindItsWindow goes back to the start after the
// window moved on: the download starts again there.
func TestLongSourceReadsBehindItsWindow(t *testing.T) {
	shortWindows(t)
	size := 4*chunkSize + 10
	srv, data, _, release := gatedUpstream(t, size, -1)
	close(release)
	p := testProxy(srv, size)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	skip := make([]byte, 3*chunkSize)
	within(t, "reading on", func() error { _, err := io.ReadFull(s, skip); return err })
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	back := make([]byte, 1000)
	within(t, "reading back", func() error { _, err := io.ReadFull(s, back); return err })
	if !bytes.Equal(back, data[:1000]) {
		t.Fatal("the start came back as other bytes")
	}
}

// TestLongSourceWaitsForTheRead has the download wait while the read
// doesn't come, rather than bring the whole audio into memory.
func TestLongSourceWaitsForTheRead(t *testing.T) {
	shortWindows(t)
	size := 5 * chunkSize
	srv, _, _, release := gatedUpstream(t, size, -1)
	close(release)
	p := testProxy(srv, size)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	time.Sleep(500 * time.Millisecond)
	if n := held(s); n >= int64(size)/2 {
		t.Errorf("an unread download held %d of %d bytes", n, size)
	}
}

func TestLongCacheTakesNone(t *testing.T) {
	shortWindows(t)
	c := NewCache(t.TempDir(), 1<<30)
	if w := c.Begin("short", "audio/webm", chunkSize-1); w == nil {
		t.Error("the cache refused audio that isn't long")
	} else {
		w.Abort()
	}
	if w := c.Begin("long", "audio/webm", chunkSize); w != nil {
		t.Error("the cache took long audio")
		w.Abort()
	}
}
