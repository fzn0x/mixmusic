package export

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// TestWriteAACFile copies a .aac file with its tags, as a .aac file.
func TestWriteAACFile(t *testing.T) {
	dir := t.TempDir()
	tg := tagwrite.Tags{Title: "Gulls at Dawn", Artists: []string{"Ola Brine"}}
	src := filepath.Join(t.TempDir(), "x.aac")
	data, err := os.ReadFile(testdata(t, "aac/testdata/stereo-44k-clicks.aac"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Write(dir, Track{Path: src, Artists: tg.Artists, Title: tg.Title, Tags: tg})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "Ola Brine - Gulls at Dawn.aac" {
		t.Errorf("wrote %s", filepath.Base(p))
	}
	if got := readBack(t, p); got.Title != tg.Title {
		t.Errorf("the copy reads back as %+v", got)
	}
}
