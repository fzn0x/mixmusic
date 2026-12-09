package sources

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestReaderAheadReadsWhatCame reads ahead of a Reader what came of a
// transcode that holds partway, apart from the Reader's own reads, and
// fails at once past it, as the engine reads ahead in a silence (#552).
func TestReaderAheadReadsWhatCame(t *testing.T) {
	data := audio(64 << 10)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/flac")
		w.Write(data[:32<<10])
		w.(http.Flusher).Flush()
		<-release
		w.Write(data[32<<10:])
	}))
	defer srv.Close()
	defer close(release)
	r := open(t, Stream{URL: srv.URL}, Options{})
	got := make([]byte, 32<<10)
	if _, err := io.ReadFull(r, got); err != nil || !bytes.Equal(got, data[:32<<10]) {
		t.Fatalf("the Reader read %v", err)
	}
	a, err := r.Ahead()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.Seek(1000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 100)
	if _, err := io.ReadFull(a, b); err != nil || !bytes.Equal(b, data[1000:1100]) {
		t.Errorf("ahead read %v", err)
	}
	if _, err := a.Seek(40<<10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Read(b); !errors.Is(err, ErrNotDownloaded) {
		t.Errorf("past what came: %v", err)
	}
	// The Reader's own position stays where it read to.
	if pos, _ := r.Seek(0, io.SeekCurrent); pos != 32<<10 {
		t.Errorf("the Reader is at %d", pos)
	}
}
