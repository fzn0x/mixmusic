package export

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/tagwrite"
)

// TestPlace lays copies out as each layout asks (#550), the first artist
// in place of an album's artist the export doesn't know, without the
// number it doesn't know.
func TestPlace(t *testing.T) {
	dir := filepath.Join("C:", "Music")
	for _, c := range []struct {
		name    string
		p       Placing
		folders []string
		file    string
	}{
		{"one folder", Placing{Layout: OneFolder, Artists: []string{"Ola Brine"}, Title: "Slow Ferry", Album: "Harbour"},
			nil, "Ola Brine - Slow Ferry"},
		{"by artist", Placing{Layout: ByArtist, Artists: []string{"Ola Brine", "Tam Reed"}, Title: "Slow Ferry"},
			[]string{"Ola Brine"}, "Ola Brine, Tam Reed - Slow Ferry"},
		{"by artist, of none", Placing{Layout: ByArtist, Title: "Tin Roof Rain"}, nil, "Tin Roof Rain"},
		{"by album", Placing{Layout: ByAlbum, Artists: []string{"Tam Reed"}, Title: "Gulls: at Dawn", AlbumArtist: "Various Artists",
			Album: "Sea/Shore", Number: 3}, []string{"Various Artists", "Sea-Shore"}, "03 - Gulls- at Dawn"},
		{"by album, of no album artist nor number", Placing{Layout: ByAlbum, Artists: []string{"Tam Reed", "Ola Brine"},
			Title: "Gulls", Album: "Shore"}, []string{"Tam Reed", "Shore"}, "Gulls"},
		{"by album, of no album", Placing{Layout: ByAlbum, Artists: []string{"Tam Reed"}, Title: "Gulls", Number: 2},
			[]string{"Tam Reed"}, "02 - Gulls"},
		{"by playlist", Placing{Layout: ByPlaylist, Artists: []string{"Ola Brine"}, Title: "Slow Ferry", Playlist: "Road trip?"},
			[]string{"Road trip"}, "Ola Brine - Slow Ferry"},
		{"by playlist, from another page", Placing{Layout: ByPlaylist, Artists: []string{"Ola Brine"}, Title: "Slow Ferry"},
			nil, "Ola Brine - Slow Ferry"},
	} {
		folders, name := Place(dir, c.p)
		if !slices.Equal(folders, c.folders) || name != c.file {
			t.Errorf("%s: %q, %q, want %q, %q", c.name, folders, name, c.folders, c.file)
		}
	}
}

// TestPlaceFitsWindows keeps a path within what Windows takes, shortening
// the album's folder first, as much as it must, then the name.
func TestPlaceFitsWindows(t *testing.T) {
	dir := filepath.Join("C:", "Users", strings.Repeat("u", 120), "Music")
	fits := func(folders []string, name string) {
		t.Helper()
		path := filepath.Join(append(append([]string{dir}, folders...), name)...)
		if n := units(path) + suffixRoom; n > maxPath {
			t.Errorf("the path takes %d units: %q", n, path)
		}
	}
	p := Placing{Layout: ByAlbum, Artists: []string{"Ola Brine"}, Title: "Short", Album: strings.Repeat("a", 150), Number: 1}
	folders, name := Place(dir, p)
	fits(folders, name)
	if name != "01 - Short" || folders[0] != "Ola Brine" || len(folders[1]) >= 150 || len(folders[1]) <= minPart {
		t.Errorf("the album's folder alone is to give way: %q, %q", folders, name)
	}

	dir = filepath.Join("C:", "Users", strings.Repeat("u", 180), "Music")
	p.Title = strings.Repeat("灯", 120)
	folders, name = Place(dir, p)
	fits(folders, name)
	if units(folders[1]) != minPart || !strings.HasPrefix(name, "01 - 灯") {
		t.Errorf("the album's folder, then the name, are to give way: %q, %q", folders, name)
	}

	p = Placing{Layout: OneFolder, Artists: []string{"Ola"}, Title: "Ferry"}
	if _, name := Place(dir, p); name != "Ola - Ferry" {
		t.Errorf("a short path was cut to %q", name)
	}
}

// TestPutFolders writes a copy in the folders of its place, which it
// makes.
func TestPutFolders(t *testing.T) {
	dir := t.TempDir()
	src := testdata(t, "webm/testdata/stereo-cues-front.webm")
	c, err := Put(dir, Track{Path: src, Title: "Gulls", Folders: []string{"Tam Reed", "Shore"}, Name: "03 - Gulls"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "Tam Reed", "Shore", "03 - Gulls.opus"); c.Path != want || c.There {
		t.Errorf("wrote %+v, want %s", c, want)
	}
}

// TestPutAgain keeps a copy made before as it is: a file of the copy's
// name whose tags tell its title and artists, and that plays as long,
// within 2 seconds, less what the copy leaves out. Another file of that
// name gets a copy of its own beside it.
func TestPutAgain(t *testing.T) {
	dir := t.TempDir()
	src := testdata(t, "webm/testdata/stereo-cues-front.webm")
	plays := 200 * time.Second
	probe := func(io.ReadSeeker) (time.Duration, error) { return plays, nil }
	tr := Track{Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns", Length: 201 * time.Second, Probe: probe,
		Tags: tagwrite.Tags{Title: "Paper Lanterns", Artists: []string{"Ola Brine"}}}
	first, err := Put(dir, tr)
	if err != nil || first.There {
		t.Fatalf("%+v: %v", first, err)
	}
	before, _ := os.Stat(first.Path)
	again, err := Put(dir, tr)
	if err != nil || !again.There || again.Path != first.Path {
		t.Errorf("exported again: %+v, %v", again, err)
	}
	if after, _ := os.Stat(first.Path); !after.ModTime().Equal(before.ModTime()) {
		t.Error("the copy made before was written again")
	}

	// Less what's left out: 201 s less 10 s is 191, which 200 isn't.
	cut := tr
	// The test's audio is a few seconds long: what's left out of it is
	// nothing.
	cut.Leave = func(length time.Duration) []tagwrite.Cut {
		if length < time.Minute {
			return nil
		}
		return []tagwrite.Cut{{From: 0, To: 10 * time.Second}}
	}
	if c, err := Put(t.TempDir(), cut); err != nil || c.There {
		t.Fatalf("%+v: %v", c, err)
	}
	other := filepath.Join(t.TempDir())
	if c, _ := Put(other, cut); c.There {
		t.Error("a first copy was taken for one made before")
	}
	plays = 191 * time.Second
	if c, err := Put(other, cut); err != nil || !c.There {
		t.Errorf("a copy that leaves 10 s out, exported again: %+v, %v", c, err)
	}

	for name, changed := range map[string]Track{
		"another title":   {Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns", Name: "x", Tags: tagwrite.Tags{Title: "Gulls", Artists: []string{"Ola Brine"}}},
		"another artist":  {Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns", Name: "x", Tags: tagwrite.Tags{Title: "Paper Lanterns", Artists: []string{"Tam Reed"}}},
		"another length":  {Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns", Name: "x", Tags: tagwrite.Tags{Title: "Paper Lanterns", Artists: []string{"Ola Brine"}}},
		"no length known": {Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns", Name: "x", Tags: tagwrite.Tags{Title: "Paper Lanterns", Artists: []string{"Ola Brine"}}},
	} {
		d := t.TempDir()
		plays = 200 * time.Second
		if _, err := Put(d, changed); err != nil {
			t.Fatal(err)
		}
		mine := tr
		mine.Name = "x"
		switch name {
		case "another length":
			mine.Length = 203 * time.Second
		case "no length known":
			mine.Length = 0
		}
		c, err := Put(d, mine)
		if err != nil || c.There || filepath.Base(c.Path) != "x (2).opus" {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
}
