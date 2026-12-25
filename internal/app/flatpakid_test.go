package app

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// In a Flatpak, GLib gets its ID, which WebKitGTK names the processes of
// web pages after (#1726). Elsewhere it gets none.
func TestNameFlatpak(t *testing.T) {
	const id = "io.github.fzn0x.mixmusic"
	for _, c := range []struct {
		name    string
		flatpak bool
		id      string
		want    []string
	}{
		{"in a Flatpak", true, id, []string{id}},
		{"in a Flatpak that tells no ID", true, "", nil},
		{"started by a Flatpak, outside its sandbox", false, id, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			useFakeDesktop(t, c.flatpak)
			t.Setenv("FLATPAK_ID", c.id)
			saved := nameApp
			t.Cleanup(func() { nameApp = saved })
			var named []string
			nameApp = func(id string) error {
				named = append(named, id)
				return nil
			}
			nameFlatpak()
			if !slices.Equal(named, c.want) {
				t.Errorf("GLib was given %q, not %q", named, c.want)
			}
		})
	}
}

// Start, which no test runs, gives GLib the ID before it opens the first
// window, as a web view may open with it: after, it would come too late.
func TestNameFlatpakFirst(t *testing.T) {
	src, err := os.ReadFile("desktop.go")
	if err != nil {
		t.Fatal(err)
	}
	_, start, _ := strings.Cut(string(src), "\nfunc (a *App) Start() {")
	start, _, _ = strings.Cut(start, "\n}")
	named, opened := strings.Index(start, "\tnameFlatpak()"), strings.Index(start, "a.openMain(")
	if named < 0 || opened < 0 || named > opened {
		t.Errorf("Start doesn't call nameFlatpak before openMain: at %d and %d", named, opened)
	}
}
