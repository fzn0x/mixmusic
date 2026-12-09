package stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

// TestSourceAheadReadsWhatCame reads ahead of a Source what it downloaded,
// apart from its own reads, and fails at once past it, the download
// staying where it is, as the engine reads ahead in a silence (#552).
func TestSourceAheadReadsWhatCame(t *testing.T) {
	size := 3 * chunkSize
	srv, data, holding := heldUpstream(t, size, chunkSize)
	p := testProxy(srv, size)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	select {
	case <-holding:
	case <-time.After(5 * time.Second):
		t.Fatal("the download didn't reach its second chunk")
	}
	a, err := s.Ahead()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Seek(5000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1000)
	if _, err := io.ReadFull(a, buf); err != nil || !bytes.Equal(buf, data[5000:6000]) {
		t.Fatalf("ahead: %v", err)
	}
	if _, err := a.Seek(int64(chunkSize)+10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Read(buf); !errors.Is(err, ErrNotDownloaded) {
		t.Errorf("past the download: %v", err)
	}
	s.mu.Lock()
	at, pos := s.dl.start, s.pos
	s.mu.Unlock()
	if at != 0 || pos != 0 {
		t.Errorf("the download moved to %d, the source to %d", at, pos)
	}
}
