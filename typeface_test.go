package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestTypefaceLook sets the text and the titles apart in the faces chosen,
// in place of the theme's, with the layout's weights (#602); a face the
// computer lacks leaves the theme's.
func TestTypefaceLook(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	look := func(text, title string) look {
		st := settings.Default()
		st.FollowSystem, st.Theme, st.Layout = false, "mix", settings.LayoutCrate
		st.TextFont, st.TitleFont = text, title
		return newLook(st, s.inv.Themes, true, "", colorfile.Colors{})
	}
	theirs := look("", "")
	for _, c := range []struct {
		text, title   string
		body, display string
	}{
		{"Quicksand", "", faceRound, theirs.display},
		{"", "archivo semicondensed", theirs.body, faceArchivo},
		{"Roboto Flex", "Quicksand", faceMaterial, faceRound},
		{"No Such Face 7", "No Such Face 8", theirs.body, theirs.display},
	} {
		k := look(c.text, c.title)
		if k.body != c.body || k.display != c.display {
			t.Errorf("%q and %q: text in %q, titles in %q; want %q and %q", c.text, c.title, k.body, k.display, c.body, c.display)
		}
		if k.displayWeight() != theirs.displayWeight() || k.titleWeight() != theirs.titleWeight() {
			t.Errorf("%q and %q change the titles' weights", c.text, c.title)
		}
	}
}

// TestFaceChoices offers the theme's face first, MixMusic's own next, a
// face chosen that the computer lacks, and a font file last.
func TestFaceChoices(t *testing.T) {
	registerFonts()
	got := faceChoices("The theme's", "Font file…", "Gone Face")
	if got[0] != "The theme's" || !slices.Equal(got[1:5], ownFaces) || got[len(got)-1] != "Font file…" {
		t.Errorf("the faces are %q", got)
	}
	if !slices.Contains(got, "Gone Face") || slices.Contains(got, faceSemilight) {
		t.Errorf("the faces are %q", got)
	}
}

// TestChooseFontFile copies the font file chosen into the data folder and
// sets the text in its family; a file that isn't a font says so.
func TestChooseFontFile(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	src := filepath.Join(t.TempDir(), "Round.ttf")
	b, err := os.ReadFile("fonts/quicksand-regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, b, 0o644); err != nil {
		t.Fatal(err)
	}
	chose := make(chan mygo.OpenDialogOptions, 2)
	path := src
	dialog := openFileDialog
	openFileDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		chose <- opts
		return []string{path}, nil
	}
	t.Cleanup(func() { openFileDialog = dialog })
	s.chooseFontFile(&s.set.TextFont)
	if opts := <-chose; opts.Title != "Choose a font file" || len(opts.Filters) != 1 {
		t.Errorf("the dialog: %+v", opts)
	}
	for deadline := time.Now().Add(5 * time.Second); s.svc.Preferences.Get().TextFont == "" && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
		s.drain()
	}
	if got := s.svc.Preferences.Get().TextFont; got != faceRound {
		t.Errorf("the text's face is %q", got)
	}
	if files := s.svc.System.FontFiles(); len(files) != 1 || files[0].Family != faceRound {
		t.Errorf("the data folder holds %d font files", len(files))
	}

	path = filepath.Join(t.TempDir(), "notes.ttf")
	if err := os.WriteFile(path, []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.chooseFontFile(&s.set.TitleFont)
	<-chose
	want := "Couldn't add the font file: the file isn't a TrueType or OpenType font"
	for deadline := time.Now().Add(5 * time.Second); !slices.ContainsFunc(s.notes, func(n player.Notice) bool { return n.Message == want }); {
		if time.Now().After(deadline) {
			t.Fatalf("no toast: %+v", s.notes)
		}
		time.Sleep(5 * time.Millisecond)
		s.drain()
	}
	if got := s.svc.Preferences.Get().TitleFont; got != "" {
		t.Errorf("the titles' face is %q", got)
	}
}
