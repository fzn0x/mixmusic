package app

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// TestIdentifyFileKinds reads the files of every kind the library takes,
// and the videos of Matroska and QuickTime.
func TestIdentifyFileKinds(t *testing.T) {
	for _, e := range append(localfiles.Extensions(), "mkv", "mov") {
		if !slices.Contains(IdentifyFileKinds, "."+e) {
			t.Errorf("a take doesn't read .%s files", e)
		}
	}
}
