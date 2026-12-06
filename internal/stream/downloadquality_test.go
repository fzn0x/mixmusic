package stream

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestDownloadInQuality fetches a download in the quality its context
// carries, apart from what playback streams, and in the resolver's
// without one.
func TestDownloadInQuality(t *testing.T) {
	var minGen atomic.Int32
	size := chunkSize + 99
	srv, data, _ := recordRanges(t, size, &minGen)
	var mu sync.Mutex
	var asked []string
	r := NewResolver(nil, "")
	r.Run = func(_ context.Context, args ...string) ([]byte, error) {
		if i := slices.Index(args, "-f"); i >= 0 && i+1 < len(args) {
			mu.Lock()
			asked = append(asked, args[i+1])
			mu.Unlock()
		}
		return fmt.Appendf(nil, `{"url": "%s/a?gen=1&expire=%d", "ext": "webm", "acodec": "opus", "filesize": %d}`,
			srv.URL, time.Now().Add(6*time.Hour).Unix(), size), nil
	}
	p := NewProxy(r)
	formatsAsked := func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := slices.Clone(asked)
		asked = nil
		return out
	}

	var buf bytes.Buffer
	if _, err := p.Download(InQuality(context.Background(), QualitySaver), testID, fromStart, &buf, nil); err != nil || !bytes.Equal(buf.Bytes(), data) {
		t.Fatalf("%d bytes of %d: %v", buf.Len(), size, err)
	}
	if got := formatsAsked(); len(got) == 0 || !slices.Contains(got, formats[QualitySaver]) || slices.Contains(got, formats[QualityBest]) {
		t.Errorf("a download in data saver asked for %q", got)
	}
	if r.Fresh(testID) {
		t.Error("the stream of a download in another quality was kept for playback")
	}

	buf.Reset()
	if _, err := p.Download(context.Background(), testID, fromStart, &buf, nil); err != nil {
		t.Fatal(err)
	}
	if got := formatsAsked(); !slices.Contains(got, formats[QualityBest]) || slices.Contains(got, formats[QualitySaver]) {
		t.Errorf("a download in the resolver's quality asked for %q", got)
	}

	buf.Reset()
	if _, err := p.Download(InQuality(context.Background(), QualityBest), testID, fromStart, &buf, nil); err != nil {
		t.Fatal(err)
	}
	if got := formatsAsked(); len(got) != 0 {
		t.Errorf("a download in the resolver's quality, its stream found, asked again for %q", got)
	}
}
