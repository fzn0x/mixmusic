package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/addons"
)

// TestThemeContrast reads the community's themes, and refuses one of them
// once its muted text no longer reads, telling which it is.
func TestThemeOfASavedLook(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "community", "themes", "paper-mint", "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	const id = "my-mint"
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), bytes.Replace(data, []byte(`"paper-mint"`), []byte(`"`+id+`"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0); err == nil || !strings.Contains(err.Error(), "starts with my-") {
		t.Errorf("the id of a look somebody saved: %v", err)
	}
}

func TestThemeContrast(t *testing.T) {
	community := filepath.Join("..", "..", "community")
	themes, err := collect(community, addons.KindTheme, nil, 0)
	if err != nil || len(themes) == 0 {
		t.Fatalf("%d themes: %v", len(themes), err)
	}
	const id = "paper-mint"
	data, err := os.ReadFile(filepath.Join(community, "themes", id, "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	pale := bytes.Replace(data, []byte("#55665e"), []byte("#95a69e"), 1)
	if bytes.Equal(pale, data) {
		t.Fatal("paper-mint's muted text isn't #55665e any more: change the test's")
	}
	dir := filepath.Join(t.TempDir(), "themes", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.json"), pale, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = collect(filepath.Dir(filepath.Dir(dir)), addons.KindTheme, nil, 0)
	if err == nil || !strings.Contains(err.Error(), "themes/"+id+": text-muted #95a69e on bg") {
		t.Errorf("a theme whose muted text doesn't read: %v", err)
	}
}
