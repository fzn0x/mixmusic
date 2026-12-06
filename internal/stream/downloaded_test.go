package stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDownloadedReadsOnlyWhatCame(t *testing.T) {
	size := 3 * chunkSize
	// The download holds at its second chunk: the first is all that came.
	srv, data, holding := heldUpstream(t, size, chunkSize)
	p := testProxy(srv, size)
	if _, err := p.Downloaded(testID); !errors.Is(err, ErrNotDownloaded) {
		t.Fatalf("nothing open: %v", err)
	}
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
	d, err := p.Downloaded(testID)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	buf := make([]byte, 1000)
	if _, err := io.ReadFull(d, buf); err != nil || !bytes.Equal(buf, data[:1000]) {
		t.Fatalf("the start: %v", err)
	}
	// Past what came, it fails at once, and the download stays where it is.
	if _, err := d.Seek(int64(chunkSize)+10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Read(buf); !errors.Is(err, ErrNotDownloaded) {
		t.Errorf("past the download: %v", err)
	}
	if pos, err := d.Seek(-100, io.SeekEnd); err != nil || pos != int64(size)-100 {
		t.Errorf("Seek from the end = %d, %v", pos, err)
	}
	s.mu.Lock()
	at := s.dl.start
	s.mu.Unlock()
	if at != 0 {
		t.Errorf("the download moved to %d", at)
	}
	// Closed, the source is no more to read.
	s.Close()
	if _, err := p.Downloaded(testID); !errors.Is(err, ErrNotDownloaded) {
		t.Errorf("once closed: %v", err)
	}
}

func TestDownloadedReadsTheCache(t *testing.T) {
	p := &Proxy{Cache: NewCache(t.TempDir(), 1<<30)}
	data := []byte("the audio of the video")
	if err := os.WriteFile(filepath.Join(p.Cache.Folder(), testID+".webm"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := p.Downloaded(testID)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got, err := io.ReadAll(d); err != nil || !bytes.Equal(got, data) {
		t.Errorf("read %q, %v", got, err)
	}
}
