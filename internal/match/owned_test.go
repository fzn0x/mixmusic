package match

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestOwnedNotLookedFor looks no track of the user's music server for on
// YouTube Music, as no file of this computer is: they go to no service.
func TestOwnedNotLookedFor(t *testing.T) {
	m := New(nil, nil)
	server := media.Track{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke", Artists: []media.Ref{{Name: "Synthetic"}}}
	if _, err := m.Match(context.Background(), server); !errors.Is(err, ErrLocal) {
		t.Errorf("Match of a server's track = %v, want ErrLocal", err)
	}
	if _, ok := m.Matched(server); ok {
		t.Error("a server's track has a match")
	}
}
