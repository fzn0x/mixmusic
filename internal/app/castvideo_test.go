package app

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestVideoOfSignedOut casts a track that started with the stream found
// signed out (stream.SignedOutPath), as a signed-in listener's often
// does: a cast device was told the track's audio couldn't play there.
func TestVideoOfSignedOut(t *testing.T) {
	const id = "dQw4w9WgXcQ"
	for _, c := range []struct {
		url      string
		surround bool
	}{
		{signedOutURL(id), false},
		{"http://127.0.0.1" + stream.SignedOutPath(id), false},
		{streamURL(id), false},
		{"http://127.0.0.1" + stream.Path(id) + stream.SurroundSuffix, true},
	} {
		videoID, surround, err := videoOf(c.url)
		if err != nil || videoID != id || surround != c.surround {
			t.Errorf("videoOf(%q) = %q, %v, %v", c.url, videoID, surround, err)
		}
	}
	if _, _, err := videoOf("http://127.0.0.1" + stream.SignedOutPath(id) + stream.SurroundSuffix); err == nil {
		t.Error("a path the proxy doesn't serve was taken")
	}
}
