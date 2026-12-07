package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestAddFont copies a font file into the data folder's fonts, once for the
// same bytes, numbered beside another file of its name, and reads its
// family; a file that isn't a font isn't kept.
func TestAddFont(t *testing.T) {
	data := t.TempDir()
	s := &System{a: &App{opts: Options{DataDir: data}}}
	src := t.TempDir()
	copyTo := func(from, name string) string {
		t.Helper()
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(src, name)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	round := copyTo("../../fonts/quicksand-regular.ttf", "Round.ttf")
	f, err := s.AddFont(round)
	if err != nil || f.Family != "Quicksand" || len(f.Data) == 0 {
		t.Fatalf("added %q, %d bytes, %v", f.Family, len(f.Data), err)
	}
	if _, err := s.AddFont(round); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	b, _ := os.ReadFile("../../fonts/archivo-semicondensed-extrabold.ttf")
	if err := os.WriteFile(filepath.Join(other, "Round.ttf"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if f, err := s.AddFont(filepath.Join(other, "Round.ttf")); err != nil || f.Family != "Archivo SemiCondensed" && f.Family != "Archivo" {
		t.Errorf("another file of the name: %q, %v", f.Family, err)
	}
	entries, _ := os.ReadDir(filepath.Join(data, "fonts"))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 || names[0] != "Round-2.ttf" || names[1] != "Round.ttf" {
		t.Errorf("the data folder's fonts hold %q", names)
	}
	files := s.FontFiles()
	if len(files) != 2 || files[1].Family != "Quicksand" {
		t.Errorf("the font files read are %d", len(files))
	}

	notFont := filepath.Join(src, "notes.ttf")
	if err := os.WriteFile(notFont, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddFont(notFont); !errors.Is(err, errNotFont) || ErrorText(err) != "the file isn't a TrueType or OpenType font" {
		t.Errorf("a file that isn't a font: %v", err)
	}
	if _, err := s.AddFont(copyTo("../../fonts/OFL.txt", "license.txt")); !errors.Is(err, errNotFont) {
		t.Errorf("a text file: %v", err)
	}
	if len(s.FontFiles()) != 2 {
		t.Error("a file that isn't a font was kept")
	}
}
