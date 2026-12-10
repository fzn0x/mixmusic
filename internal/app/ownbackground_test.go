package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/ownbg"
)

// TestChooseBackground copies the picture into the data folder's
// background folder under a name of its own, so that the original can move,
// keeps only the copy the settings name, and words what it refuses.
func TestChooseBackground(t *testing.T) {
	data := t.TempDir()
	s := &System{a: &App{opts: Options{DataDir: data}}}
	src := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	pic := filepath.Join(src, "wall.png")
	os.WriteFile(pic, b.Bytes(), 0o644)

	first, info, err := s.ChooseBackground(pic)
	if err != nil || info.Kind != ownbg.PNG {
		t.Fatalf("chose %q, %+v, %v", first, info, err)
	}
	os.Remove(pic)
	path := s.BackgroundFile(first)
	if _, err := ownbg.Open(path); err != nil || filepath.Dir(path) != filepath.Join(data, BackgroundDir) {
		t.Errorf("the copy at %s: %v", path, err)
	}
	// Another picture takes the place of the first.
	pic = filepath.Join(src, "other.png")
	img.SetRGBA(1, 1, color.RGBA{1, 2, 3, 255})
	b.Reset()
	png.Encode(&b, img)
	os.WriteFile(pic, b.Bytes(), 0o644)
	second, _, err := s.ChooseBackground(pic)
	if err != nil || second == first {
		t.Fatalf("chose %q after %q: %v", second, first, err)
	}
	s.KeepBackground(second)
	if entries, _ := os.ReadDir(filepath.Join(data, BackgroundDir)); len(entries) != 1 || entries[0].Name() != second {
		t.Errorf("the folder holds %d files after the first was dropped", len(entries))
	}
	// A file that isn't a picture leaves the picture, and says why.
	text := filepath.Join(src, "notes.png")
	os.WriteFile(text, []byte("words"), 0o644)
	_, _, err = s.ChooseBackground(text)
	if !errors.Is(err, ownbg.ErrNotPicture) || ErrorText(err) != "it isn't a PNG, JPEG, WebP or GIF picture" {
		t.Errorf("a text file: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(data, BackgroundDir)); len(entries) != 1 {
		t.Errorf("a refused file left %d files", len(entries))
	}
	// Names that aren't a copy's reach no file.
	if got := s.BackgroundFile("../settings.json"); got != "" {
		t.Errorf("a path outside the folder: %q", got)
	}
}
