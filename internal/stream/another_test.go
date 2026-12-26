package stream

import (
	"context"
	"testing"
)

// TestAnotherLive has a song that turned out live, as it's found again, play on
// as it is: no live stream is another file of it.
func TestAnotherLive(t *testing.T) {
	p := &Proxy{}
	if other, err := p.Another(context.Background(), Path("aaaaaaaaaaa"), "aaaaaaaaaaa", Stream{URL: "https://example.com/live", Live: true}); other || err != nil {
		t.Errorf("a live stream is another file: %v, %v", other, err)
	}
}
