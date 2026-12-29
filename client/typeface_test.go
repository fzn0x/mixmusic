package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/colorfile"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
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
	got := faceChoices("The theme's", "Font file…", "Gone Face", ownFaces)
	if got[0] != "The theme's" || !slices.Equal(got[1:5], ownFaces) || got[len(got)-1] != "Font file…" {
		t.Errorf("the faces are %q", got)
	}
	if !slices.Contains(got, "Gone Face") || slices.Contains(got, faceSemilight) || slices.Contains(got, faceInter) {
		t.Errorf("the faces are %q", got)
	}
	// The lyrics' bold cut of Inter Display doesn't hide a computer's own.
	for _, f := range ui.FontFamilies() {
		if f.Registered && f.Name == "Inter Display" {
			t.Error("MixMusic registers a cut as the whole of Inter Display")
		}
	}
}

// TestPhoneTypeface leaves the themes' faces out on a phone, for every theme
// to put things in the same places (#1572): the text and the titles take
// MixMusic's own, or the face the user chose, and the menus offer no
// theme's. A computer keeps the themes' faces.
func TestPhoneTypeface(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	look := func(theme, text, title string) look {
		st := settings.Default()
		st.FollowSystem, st.Theme, st.TextFont, st.TitleFont = false, theme, text, title
		return newLook(st, s.inv.Themes, true, "", colorfile.Colors{})
	}
	if k := look("mochi", "", ""); k.body != faceRound || k.display != faceRound {
		t.Errorf("Mochi's faces on a computer are %q and %q, want %q", k.body, k.display, faceRound)
	}
	if got := defaultFace(); got != locales.AppearanceTypefaceTheme() {
		t.Errorf("a computer's menus start with %q", got)
	}
	asDevice(t, "android", 390, 844)
	for _, th := range s.inv.Themes {
		if k := look(th.ID, "", ""); k.body != face || k.display != face {
			t.Errorf("%s: the faces on a phone are %q and %q, want %q", th.ID, k.body, k.display, face)
		}
	}
	if k := look("mochi", "Roboto Flex", "Archivo SemiCondensed"); k.body != faceMaterial || k.display != faceArchivo {
		t.Errorf("the faces chosen are %q and %q on a phone", k.body, k.display)
	}
	if got := faceChoices(defaultFace(), "Font file…", "", ownFaces); !slices.Equal(got[:len(ownFaces)], ownFaces) || slices.Contains(got[1:], face) {
		t.Errorf("a phone's menus offer %q", got)
	}
}

// TestChooseFontFile copies the font file chosen into the data folder and
// sets the text in its family; a file that isn't a font says so.
func TestChooseFontFile(t *testing.T) {
	registerFonts()
	s := newTestShell(t)
	src := filepath.Join(t.TempDir(), "Round.ttf")
	b, err := os.ReadFile("../fonts/quicksand-regular.ttf")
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
		drain(s)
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
		drain(s)
	}
	if got := s.svc.Preferences.Get().TitleFont; got != "" {
		t.Errorf("the titles' face is %q", got)
	}
}
