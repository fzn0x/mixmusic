package addons

import (
	"image/color"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/colors"
)

// readableTheme is a theme with colours that read, to save.
func readableTheme(t *testing.T, name string) Theme {
	t.Helper()
	th, err := ParseTheme([]byte(validTheme))
	if err != nil {
		t.Fatal(err)
	}
	return Theme{Name: name, Scheme: th.Scheme, Colors: th.Colors, Fonts: Fonts{Body: "'Segoe UI', sans-serif"}, Radius: "4px"}
}

// TestSaveTheme writes a theme the manager then lists, over none that is
// there, and leaves nothing else in the folder.
func TestSaveTheme(t *testing.T) {
	m := testManager(t)
	want := readableTheme(t, "Été à la mer & co")
	id, err := m.SaveTheme(want)
	if err != nil || id != "my-ete-a-la-mer-co" {
		t.Fatalf("saved as %q, %v", id, err)
	}
	data, err := os.ReadFile(filepath.Join(m.Dir, "themes", id, "theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseTheme(data)
	if err != nil {
		t.Fatalf("%v in %s", err, data)
	}
	want.ID, want.Version, want.Author, want.Files = id, "1.0.0", SavedAuthor, []string{"theme.json"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrote %+v, want %+v", got, want)
	}
	// For the user to read: in the docs' order, a colour a line, and no \u0026.
	text := string(data)
	at := -1
	for _, part := range []string{`{` + "\n" + `  "id"`, `"name": "Été à la mer & co"`, `"scheme"`, "\n    \"bg\"", "\n    \"surface\"", "\n    \"tile-text\"", `"fonts"`, `"radius"`, `"files"`} {
		next := strings.Index(text, part)
		if next <= at {
			t.Errorf("%q isn't after what precedes it in %s", part, text)
		}
		at = next
	}

	again, err := m.SaveTheme(want)
	if err != nil || again != id+"-2" {
		t.Errorf("saved again as %q, %v", again, err)
	}
	if third, err := m.SaveTheme(want); err != nil || third != id+"-3" {
		t.Errorf("saved a third time as %q, %v", third, err)
	}
	entries, err := os.ReadDir(filepath.Join(m.Dir, "themes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("%s is left behind", e.Name())
		}
	}
	found := 0
	for _, th := range m.List().Themes {
		if strings.HasPrefix(th.ID, id) {
			found++
		}
	}
	if found != 3 {
		t.Errorf("the manager lists %d of the three saved", found)
	}
}

// TestSaveThemeInvalid writes nothing of a theme that wouldn't load.
func TestSaveThemeInvalid(t *testing.T) {
	m := testManager(t)
	long, blank, colourless := readableTheme(t, strings.Repeat("a", MaxName+1)), readableTheme(t, " "), readableTheme(t, "No accent")
	delete(colourless.Colors, "accent")
	before, _ := os.ReadDir(filepath.Join(m.Dir, "themes"))
	for _, th := range []Theme{long, blank, colourless} {
		if id, err := m.SaveTheme(th); err == nil {
			t.Errorf("%q is saved as %q", th.Name, id)
		}
	}
	if after, _ := os.ReadDir(filepath.Join(m.Dir, "themes")); len(after) != len(before) {
		t.Errorf("the folder went from %d entries to %d", len(before), len(after))
	}
	// A name's length is in characters, not in bytes.
	if _, err := m.SaveTheme(readableTheme(t, strings.Repeat("夏", MaxName))); err != nil {
		t.Error(err)
	}
}

func TestSavedID(t *testing.T) {
	for name, want := range map[string]string{
		"Night drive":             "my-night-drive",
		"My look":                 "my-look",
		"my":                      "my-theme",
		"  Çığ, 2026!  ":          "my-c-g-2026",
		"夏の夜":                     "my-theme",
		"夏 Summer":                "my-summer",
		"CON":                     "my-con",
		"../../etc":               "my-etc",
		strings.Repeat("ab ", 40): "my-" + strings.TrimSuffix(strings.Repeat("ab-", 17), "-"),
	} {
		if got := savedID(name); got != want {
			t.Errorf("%q gives %q, want %q", name, got, want)
		}
	}
}

// TestReadable has the words of any colours read, and leaves colours that do
// as they are.
func TestReadable(t *testing.T) {
	fine := readableTheme(t, "Fine")
	fine.Colors["surface"], fine.Colors["accent"], fine.Colors["accent-text"] = "rgba(255, 255, 255, 0.04)", "#00bde3", "#000"
	if got, changed := fine.Readable(); changed || !reflect.DeepEqual(got, fine) {
		t.Errorf("colours that read changed: %v", got.Colors)
	}
	r := rand.New(rand.NewPCG(16, 36))
	for range 300 {
		th := Theme{Colors: map[string]string{}}
		for _, key := range ColorKeys {
			c := color.NRGBA{R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256)), A: 255}
			if r.IntN(3) == 0 {
				c.A = uint8(r.IntN(256))
			}
			th.Colors[key] = Hex(c)
		}
		bad := th.CheckContrast() != nil
		got, changed := th.Readable()
		if err := got.CheckContrast(); err != nil || changed != bad {
			t.Fatalf("%v, changed: %v, of %v:\n%v", got.Colors, changed, th.Colors, err)
		}
		if got.Colors["bg"] != th.Colors["bg"] || got.Colors["accent"] != th.Colors["accent"] {
			t.Fatalf("the ground or the accent changed: %v of %v", got.Colors, th.Colors)
		}
	}
}

// TestReadableTiles darkens the tiles under white words, which stay white,
// and lightens them under black ones.
func TestReadableTiles(t *testing.T) {
	for ink, darker := range map[string]bool{"#ffffff": true, "#000000": false} {
		th := readableTheme(t, "Tiles")
		th.Colors["tile-text"] = ink
		for i, c := range []string{"#00bde3", "#e6007e", "#7a7a7a", "#3b3b3b"} {
			th.Colors["tile-"+string(rune('1'+i))] = c
		}
		got, changed := th.Readable()
		if !changed || got.Colors["tile-text"] != ink {
			t.Errorf("%s words on tiles turned %s", ink, got.Colors["tile-text"])
		}
		moved := 0
		for _, key := range []string{"tile-1", "tile-2", "tile-3", "tile-4"} {
			was, _ := colors.Parse(th.Colors[key])
			is, _ := colors.Parse(got.Colors[key])
			switch {
			case was == is:
			case (colors.Luminance(is) < colors.Luminance(was)) != darker:
				t.Errorf("under %s, %s went from %v to %v", ink, key, was, is)
			default:
				moved++
			}
		}
		if moved == 0 || moved == 4 {
			t.Errorf("under %s, %d of the tiles changed: %v", ink, moved, got.Colors)
		}
	}
}
