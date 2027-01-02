package localfiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// albumFile is a test file of tags that plays for seconds.
func albumFile(tags string, seconds int) string {
	return tags + strings.Repeat(" ", seconds-len(tags))
}

// sheetFor is a cue sheet of file, of the album Long Shore by Orin Vale,
// whose tracks start at the minutes given.
func sheetFor(file string, minutes ...int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "REM DATE 1999\nREM GENRE Folk\nPERFORMER \"Orin Vale\"\nTITLE \"Long Shore\"\nFILE \"%s\" WAVE\n", file)
	for i, m := range minutes {
		fmt.Fprintf(&b, "  TRACK %02d AUDIO\n    TITLE \"Song %d\"\n    INDEX 01 %02d:00:00\n", i+1, i+1, m)
	}
	return b.String()
}

// skippedSheets are the sheets the first folder skipped, by their files'
// names, and why.
func skippedSheets(x *Index) map[string]string {
	out := map[string]string{}
	for _, s := range x.Status().Folders[0].Sheets {
		out[filepath.Base(s.Path)] = s.Why
	}
	return out
}

// TestSheetTracks shows an album kept as one file as the tracks of the
// sheet beside it, as tracks, an album, an artist and a folder, and finds
// them by their titles.
func TestSheetTracks(t *testing.T) {
	ti := newIndex(t)
	path := ti.write(t, "Shore/Long Shore.flac", albumFile("Whole|Someone|Other||cover:x", 600), time.Hour)
	ti.write(t, "Shore/Long Shore.cue", strings.Replace(sheetFor("Long Shore.wav", 0, 4, 7), "TITLE \"Song 2\"", "TITLE \"Gulls\"\n    PERFORMER \"Mara Quill\"", 1), time.Hour)
	ti.write(t, "loose.mp3", "Loose|Mara Quill", time.Hour)
	ti.scan(t)

	tracks := ti.Tracks()
	if got, want := titles(tracks), []string{"Loose", "Song 1", "Gulls", "Song 3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tracks %q, want %q", got, want)
	}
	for i, want := range []struct {
		artist string
		ms     int
	}{{"Orin Vale", 240000}, {"Mara Quill", 180000}, {"Orin Vale", 180000}} {
		tr := tracks[i+1]
		if tr.ID != PartID(path, i+1) || tr.ArtistNames() != want.artist || tr.DurationMs != want.ms || tr.TrackNumber != i+1 ||
			tr.Year != "1999" || tr.Album == nil || tr.Album.Name != "Long Shore" || tr.Source != media.SourceFile || len(tr.Artwork) == 0 {
			t.Errorf("track %d is %+v", i+1, tr)
		}
	}
	a, ok := ti.Album(tracks[1].Album.ID)
	if !ok || a.Title != "Long Shore" || a.TrackCount != 3 || len(a.Artists) != 1 || a.Artists[0].Name != "Orin Vale" {
		t.Errorf("the album is %+v", a)
	}
	if got := titles(ti.Search("gulls", 9).Tracks); !reflect.DeepEqual(got, []string{"Gulls"}) {
		t.Errorf("a search finds %q", got)
	}
	if f, ok := ti.Folder(FolderID(filepath.Dir(path))); !ok || !reflect.DeepEqual(titles(f.Own), []string{"Song 1", "Gulls", "Song 3"}) {
		t.Errorf("the folder holds %q", titles(f.Own))
	}
	if st := ti.Status(); st.Tracks != 4 || st.Folders[0].Tracks != 4 || st.Folders[0].Skipped != 0 || len(st.Folders[0].Sheets) != 0 {
		t.Errorf("status %+v", st)
	}
	if e, _ := ti.Entry(path); e.Genre != "Folk" {
		t.Errorf("the genre is %q", e.Genre)
	}
	for n, want := range map[int]Part{1: {path, 0, 4 * time.Minute}, 2: {path, 4 * time.Minute, 7 * time.Minute}, 3: {path, 7 * time.Minute, 0}} {
		if got, ok := ti.Part(PartID(path, n)); !ok || got != want {
			t.Errorf("track %d plays %+v, %v, want %+v", n, got, ok, want)
		}
	}
	if _, ok := ti.Part(PartID(path, 4)); ok || !ti.Missing(PartID(path, 4)) || ti.Missing(PartID(path, 3)) {
		t.Error("a number beyond the sheet plays")
	}
	if n := ti.scan(t); n != 0 {
		t.Errorf("a scan of the same files read %d", n)
	}
}

// TestSheetKept plays a track of a sheet, kept by its ID, after a restart
// and a rescan, as it was, and when the folder left the library.
func TestSheetKept(t *testing.T) {
	ti := newIndex(t)
	path := ti.write(t, "Album.wav", albumFile("", 600), time.Hour)
	ti.write(t, "Album.cue", sheetFor("Album.wav", 0, 5), time.Hour)
	ti.scan(t)
	id := PartID(path, 2)
	want, ok := ti.Part(id)
	if !ok || want.From != 5*time.Minute {
		t.Fatalf("it plays %+v", want)
	}
	dir := filepath.Dir(ti.dir)
	ti.Index = ti.open(t, filepath.Join(dir, "local-files.json"), filepath.Join(dir, "cache", "local-art"))
	if got, ok := ti.Part(id); !ok || got != want || ti.Missing(id) {
		t.Errorf("after a restart, it plays %+v, %v", got, ok)
	}
	if n := ti.scan(t); n != 0 {
		t.Errorf("the scan after it read %d files", n)
	}
	if got, ok := ti.Part(id); !ok || got != want || ti.Missing(id) {
		t.Errorf("after a rescan, it plays %+v, %v", got, ok)
	}
	if err := ti.Scan(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got, ok := ti.Part(id); !ok || got != want || ti.Missing(id) || len(ti.Tracks()) != 0 {
		t.Errorf("out of the library, it plays %+v, %v", got, ok)
	}
	ti.Gone(id)
	if !ti.Missing(PartID(path, 1)) {
		t.Error("the other tracks of a file that went aren't missing")
	}
	ti.Found(id)
	if ti.Missing(PartID(path, 1)) {
		t.Error("the other tracks of a file that's back are missing")
	}
}

// TestSheetSkipped leaves a file whole whose sheet names no file there, or
// doesn't fit it, and counts the sheet, with why, after a restart too.
func TestSheetSkipped(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "a/Past.flac", albumFile("Past|A", 300), time.Hour)
	ti.write(t, "a/Past.cue", sheetFor("Past.flac", 0, 4, 5), time.Hour)
	ti.write(t, "b/Here.flac", albumFile("Here|B", 300), time.Hour)
	ti.write(t, "b/Gone.cue", sheetFor("Gone.wav", 0, 2), time.Hour)
	ti.write(t, "c/Text.wav", albumFile("Text|C", 300), time.Hour)
	ti.write(t, "c/Text.cue", "not a sheet", time.Hour)
	// A sheet of a file of another kind, and one of a file a track, which
	// play as they are, aren't skipped.
	ti.write(t, "d/Tape.mp3", albumFile("Tape|D", 300), time.Hour)
	ti.write(t, "d/Tape.cue", sheetFor("Tape.mp3", 0, 2), time.Hour)
	ti.write(t, "e/1.flac", "One|E|Each||1", time.Hour)
	ti.write(t, "e/2.flac", "Two|E|Each||2", time.Hour)
	ti.write(t, "e/Each.cue", eachSheet("1.wav", "2.wav"), time.Hour)
	// Nor are those of files converted to a kind that plays whole, and of
	// one the library doesn't take, nor what macOS writes beside a sheet.
	ti.write(t, "f/3.mp3", "Three|F|Each||1", time.Hour)
	ti.write(t, "f/4.mp3", "Four|F|Each||2", time.Hour)
	ti.write(t, "f/Each.cue", eachSheet("3.wav", "4.wav"), time.Hour)
	ti.write(t, "g/Renamed.mp3", albumFile("Renamed|G", 300), time.Hour)
	ti.write(t, "g/Renamed.cue", sheetFor("CDImage.wav", 0, 2), time.Hour)
	ti.write(t, "h/Pack.wv", "Pack", time.Hour)
	ti.write(t, "h/Pack.cue", sheetFor("Pack.wv", 0, 2), time.Hour)
	ti.write(t, "h/._Pack.cue", "Mac OS X", time.Hour)
	ti.scan(t)
	want := map[string]string{"Past.cue": SheetBroken, "Gone.cue": SheetNoFile, "Text.cue": SheetBroken}
	check := func(when string) {
		t.Helper()
		if got := skippedSheets(ti.Index); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, the sheets skipped are %v, want %v", when, got, want)
		}
		if got, want := sortedTitles(ti), []string{"Four", "Here", "One", "Past", "Renamed", "Tape", "Text", "Three", "Two"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s, the tracks are %q, want %q", when, got, want)
		}
	}
	check("after a scan")
	dir := filepath.Dir(ti.dir)
	ti.Index = ti.open(t, filepath.Join(dir, "local-files.json"), filepath.Join(dir, "cache", "local-art"))
	if n := ti.scan(t); n != 0 {
		t.Errorf("the scan after a restart read %d files", n)
	}
	check("after a restart")
}

// TestSheetNames finds the file of a sheet by its name in either case, by
// its name but for the extension, and by the sheet's own, and takes the
// sheet that names it best.
func TestSheetNames(t *testing.T) {
	for name, tc := range map[string]struct {
		file, sheet, names string
		whole              bool
	}{
		"its name":               {"Disc.flac", "x.cue", "disc.FLAC", false},
		"a path":                 {"Disc.flac", "x.cue", `C:\Rips\Disc.flac`, false},
		"another extension":      {"Disc.flac", "x.cue", "Disc.wav", false},
		"the sheet's":            {"Disc.flac", "Disc.cue", "CDImage.wav", false},
		"the sheet's, with both": {"Disc.flac", "Disc.flac.cue", "CDImage.wav", false},
		"no name":                {"Disc.flac", "Disc.cue", "", false},
		"none":                   {"Disc.flac", "x.cue", "CDImage.wav", true},
	} {
		t.Run(name, func(t *testing.T) {
			ti := newIndex(t)
			ti.write(t, tc.file, albumFile("", 300), time.Hour)
			ti.write(t, tc.sheet, sheetFor(tc.names, 0, 1, 2), time.Hour)
			ti.scan(t)
			if got := len(ti.Tracks()); (got == 1) != tc.whole || !tc.whole && got != 3 {
				t.Errorf("%d tracks", got)
			}
		})
	}
	ti := newIndex(t)
	ti.write(t, "Disc.flac", albumFile("", 300), time.Hour)
	ti.write(t, "Disc.wav", albumFile("", 300), time.Hour)
	ti.write(t, "a.cue", sheetFor("Disc.ape", 0, 1), time.Hour)
	ti.write(t, "b.cue", sheetFor("Disc.flac", 0, 1, 2), time.Hour)
	ti.write(t, "c.cue", sheetFor("Disc.wav", 0, 1, 2, 3), time.Hour)
	ti.scan(t)
	for name, want := range map[string]int{"Disc.flac": 3, "Disc.wav": 4} {
		if e, _ := ti.Entry(filepath.Join(ti.dir, name)); len(e.Sheet) != want {
			t.Errorf("%s shows as %d tracks, want %d", name, len(e.Sheet), want)
		}
	}
}

// TestSheetLegacy reads a sheet in Shift JIS, of a file named in it.
func TestSheetLegacy(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "夜.flac", albumFile("", 300), time.Hour)
	text := strings.ReplaceAll(sheetFor("夜.flac", 0, 2), "Long Shore", "長い渚")
	b, err := japanese.ShiftJIS.NewEncoder().String(text)
	if err != nil {
		t.Fatal(err)
	}
	ti.write(t, "sheet.cue", b, time.Hour)
	ti.scan(t)
	if tracks := ti.Tracks(); len(tracks) != 2 || tracks[0].Album.Name != "長い渚" {
		t.Errorf("the tracks are %+v", tracks)
	}
}

// TestSheetTag shows a FLAC file as the tracks of the sheet its tags hold,
// unless one beside it lists them, and passes over that of a file split
// from the album.
func TestSheetTag(t *testing.T) {
	ti := newIndex(t)
	tag := map[string]string{}
	ti.readTags = func(r io.ReadSeeker) (tags.Tags, error) {
		got, err := fakeTags(r)
		got.CueSheet = tag[got.Title]
		return got, err
	}
	tag["Held"] = sheetFor("CDImage.wav", 0, 1, 2)
	tag["Both"] = sheetFor("CDImage.wav", 0, 1, 2)
	tag["Mended"] = sheetFor("CDImage.wav", 0, 1, 2)
	tag["Split"] = sheetFor("CDImage.wav", 0, 4, 8)
	tag["Each"] = "FILE a WAVE\nTRACK 01 AUDIO\nINDEX 01 00:00:00\nFILE b WAVE\nTRACK 02 AUDIO\nINDEX 01 00:00:00\n"
	tag["Wave"] = sheetFor("CDImage.wav", 0, 1, 2)
	for _, name := range []string{"Held.flac", "Both.flac", "Mended.flac", "Split.flac", "Each.flac", "Other.flac"} {
		ti.write(t, name, albumFile(strings.TrimSuffix(name, ".flac")+"|Mara Quill", 300), time.Hour)
	}
	ti.write(t, "Both.cue", sheetFor("Both.flac", 0, 3), time.Hour)
	ti.write(t, "Mended.cue", sheetFor("Mended.flac", 0, 9), time.Hour)
	ti.scan(t)
	for name, want := range map[string]int{"Held": 3, "Both": 2, "Mended": 3, "Split": 0, "Each": 0, "Other": 0} {
		if e, _ := ti.Entry(filepath.Join(ti.dir, name+".flac")); len(e.Sheet) != want {
			t.Errorf("%s shows as the %d tracks of a sheet, want %d", name, len(e.Sheet), want)
		}
	}
	if got, want := skippedSheets(ti.Index), map[string]string{"Split.flac": SheetBroken, "Mended.cue": SheetBroken}; !reflect.DeepEqual(got, want) {
		t.Errorf("the sheets skipped are %v, want %v", got, want)
	}
}

// TestSheetFromBefore reads the FLAC files of an index of a version that
// read no sheets once, for those in their tags, and keeps when they came.
func TestSheetFromBefore(t *testing.T) {
	ti := newIndex(t)
	flac := ti.write(t, "a.flac", "A|Orin Vale", time.Hour)
	ti.write(t, "b.wav", "B|Orin Vale", time.Hour)
	ti.write(t, "c.mp3", "C|Orin Vale", time.Hour)
	ti.scan(t)
	for p, e := range ti.entries {
		e.Cue, e.Added = "", 7
		ti.entries[p] = e
	}
	if n := ti.scan(t); n != 1 {
		t.Errorf("the scan read %d files, want the FLAC file", n)
	}
	if e, _ := ti.Entry(flac); e.Cue != noSheets || e.Added != 7 {
		t.Errorf("its entry is %+v", e)
	}
}

// TestSheetChanges follows a sheet added, changed and removed, and the
// file it names, both by a scan and as the folder's watch tells.
func TestSheetChanges(t *testing.T) {
	for name, see := range map[string]func(t *testing.T, ti *testIndex, path string){
		"a scan": func(t *testing.T, ti *testIndex, _ string) { ti.scan(t) },
		"the watch": func(t *testing.T, ti *testIndex, path string) {
			ti.update(context.Background(), map[string]bool{path: true})
		},
		"the watch, of its folder": func(t *testing.T, ti *testIndex, path string) {
			ti.update(context.Background(), map[string]bool{filepath.Dir(path): true})
		},
	} {
		t.Run(name, func(t *testing.T) {
			ti := newIndex(t)
			ti.write(t, "Shore/Disc.flac", albumFile("Whole|Orin Vale", 300), time.Hour)
			ti.write(t, "Shore/other.mp3", "Other|Orin Vale", time.Hour)
			ti.scan(t)
			step := func(what string, path string, tracks int, skipped map[string]string) {
				t.Helper()
				see(t, ti, path)
				f := ti.Status().Folders[0]
				if len(ti.Tracks()) != tracks || f.Tracks != tracks {
					t.Errorf("%s: %q, and the folder counts %d, want %d", what, heldTitles(ti.Index), f.Tracks, tracks)
				}
				if got := skippedSheets(ti.Index); !reflect.DeepEqual(got, skipped) {
					t.Errorf("%s: the sheets skipped are %v, want %v", what, got, skipped)
				}
			}
			none := map[string]string{}
			cue := ti.write(t, "Shore/Disc.cue", sheetFor("Disc.wav", 0, 1, 2), time.Hour)
			step("added", cue, 4, none)
			ti.write(t, "Shore/Disc.cue", sheetFor("Disc.wav", 0, 1), time.Minute)
			step("changed", cue, 3, none)
			ti.write(t, "Shore/Disc.cue", sheetFor("Disc.wav", 0, 9), time.Second)
			step("broken", cue, 2, map[string]string{"Disc.cue": SheetBroken})
			ti.write(t, "Shore/Disc.cue", sheetFor("Disc.wav", 0, 1, 2), 2*time.Second)
			step("mended", cue, 4, none)
			moved := filepath.Join(filepath.Dir(cue), "Disc.old")
			if err := os.Rename(cue, moved); err != nil {
				t.Fatal(err)
			}
			step("removed", cue, 2, none)
			if err := os.Rename(moved, cue); err != nil {
				t.Fatal(err)
			}
			step("back", cue, 4, none)
			flac := filepath.Join(filepath.Dir(cue), "Disc.flac")
			if err := os.Remove(flac); err != nil {
				t.Fatal(err)
			}
			step("without its file", flac, 1, map[string]string{"Disc.cue": SheetNoFile})
			if n := ti.scan(t); n != 0 {
				t.Errorf("a scan after read %d files", n)
			}
			step("scanned", cue, 1, map[string]string{"Disc.cue": SheetNoFile})
		})
	}
}

// eachSheet is a sheet of an album with a file for each of its tracks.
func eachSheet(files ...string) string {
	var b strings.Builder
	for i, f := range files {
		fmt.Fprintf(&b, "FILE \"%s\" WAVE\n  TRACK %02d AUDIO\n    INDEX 01 00:00:00\n", f, i+1)
	}
	return b.String()
}

// TestSheetBeforeFile skips a sheet no longer once its file is there, of
// any kind, after a restart too.
func TestSheetBeforeFile(t *testing.T) {
	for _, file := range []string{"Tape.mp3", "Tape.flac", "Tape.ape"} {
		for name, see := range map[string]func(ti *testIndex, path string){
			"a scan": func(ti *testIndex, _ string) { ti.scan(t) },
			"a scan after a restart": func(ti *testIndex, _ string) {
				dir := filepath.Dir(ti.dir)
				ti.Index = ti.open(t, filepath.Join(dir, "local-files.json"), filepath.Join(dir, "cache", "local-art"))
				ti.scan(t)
			},
			"the watch": func(ti *testIndex, path string) { ti.update(context.Background(), map[string]bool{path: true}) },
		} {
			t.Run(file+", "+name, func(t *testing.T) {
				ti := newIndex(t)
				ti.write(t, "a/Tape.cue", sheetFor(file, 0, 2), time.Hour)
				ti.scan(t)
				lost := map[string]string{"Tape.cue": SheetNoFile}
				if got := skippedSheets(ti.Index); !reflect.DeepEqual(got, lost) {
					t.Fatalf("before the file, the sheets skipped are %v", got)
				}
				path := ti.write(t, "a/"+file, albumFile("Tape|D", 300), time.Hour)
				see(ti, path)
				if got := skippedSheets(ti.Index); len(got) != 0 {
					t.Errorf("with the file there, the sheets skipped are %v", got)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				see(ti, path)
				if got := skippedSheets(ti.Index); !reflect.DeepEqual(got, lost) {
					t.Errorf("with the file gone, the sheets skipped are %v", got)
				}
			})
		}
	}
}

// TestSheetReads reads a file again only as the sheets that list its
// tracks change, not with each file or sheet added to its folder.
func TestSheetReads(t *testing.T) {
	ti := newIndex(t)
	for i := range 6 {
		ti.write(t, fmt.Sprintf("%d.flac", i), albumFile(fmt.Sprintf("Own %d|Orin Vale", i), 300), time.Hour)
	}
	ti.write(t, "Disc.flac", albumFile("Disc|Orin Vale", 300), time.Hour)
	cue := ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 2), time.Hour)
	ti.scan(t)
	step := func(what string, want int, paths ...string) {
		t.Helper()
		changed := map[string]bool{}
		for _, p := range paths {
			changed[p] = true
		}
		before := ti.reads.Load()
		ti.update(context.Background(), changed)
		if n := int(ti.reads.Load() - before); n != want {
			t.Errorf("%s, the watch read %d files, want %d", what, n, want)
		}
		if n := ti.scan(t); n != 0 {
			t.Errorf("%s, the scan after it read %d files", what, n)
		}
	}
	step("with a file more", 1, ti.write(t, "6.flac", albumFile("Own 6|Orin Vale", 300), time.Hour))
	step("with a sheet of another file", 1, ti.write(t, "3.cue", sheetFor("3.flac", 0, 1), time.Hour))
	ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 1, 2), time.Minute)
	step("with its sheet changed", 1, cue)
	dir := filepath.Dir(ti.dir)
	ti.Index = ti.open(t, filepath.Join(dir, "local-files.json"), filepath.Join(dir, "cache", "local-art"))
	if n := ti.scan(t); n != 0 {
		t.Errorf("the scan after a restart read %d files", n)
	}
	if n := len(ti.Tracks()); n != 6+2+3 {
		t.Errorf("%d tracks: %q", n, heldTitles(ti.Index))
	}
}

// TestSheetOpened reads a file opened, which no folder holds, once for all
// that asks of its tracks, until it changes or opens again.
func TestSheetOpened(t *testing.T) {
	ti := newIndex(t)
	ti.scan(t)
	dir := t.TempDir()
	flac, cue := filepath.Join(dir, "Disc.flac"), filepath.Join(dir, "Disc.cue")
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(flac, albumFile("Disc|Orin Vale", 300))
	write(cue, sheetFor("Disc.flac", 0, 2))
	reads := func(what string, want int, do func()) {
		t.Helper()
		before := ti.reads.Load()
		do()
		if n := int(ti.reads.Load() - before); n != want {
			t.Errorf("%s read the file %d times, want %d", what, n, want)
		}
	}
	parts := func(want time.Duration) func() {
		return func() {
			t.Helper()
			for range 3 {
				if p, ok := ti.Part(PartID(flac, 2)); !ok || p.From != want {
					t.Errorf("the second track plays %+v, %v, want it from %v", p, ok, want)
				}
			}
		}
	}
	reads("opening", 1, func() {
		if e, err := ti.ReadFile(flac); err != nil || len(e.Sheet) != 2 {
			t.Errorf("opened %+v, %v", e, err)
		}
	})
	reads("playing", 0, parts(2*time.Minute))
	write(cue, sheetFor("Disc.flac", 0, 3))
	reads("opening again", 1, func() { _, _ = ti.ReadFile(flac) })
	reads("playing then", 0, parts(3*time.Minute))
	write(flac, albumFile("Disc|Orin Vale", 320))
	reads("playing it changed", 1, parts(3*time.Minute))
	if err := os.Remove(flac); err != nil {
		t.Fatal(err)
	}
	if p, ok := ti.Part(PartID(flac, 2)); ok {
		t.Errorf("gone, the second track plays %+v", p)
	}
}

// TestSheetSearchFiles finds the files of a search past however many
// tracks of sheets it finds too.
func TestSheetSearchFiles(t *testing.T) {
	ti := newIndex(t)
	minutes := make([]int, 60)
	for i := range minutes {
		minutes[i] = i
	}
	ti.write(t, "Disc.flac", albumFile("|Orin Vale|A Shore", 3700), time.Hour)
	ti.write(t, "Disc.cue", sheetFor("Disc.flac", minutes...), time.Hour)
	ti.write(t, "own.mp3", "Own|Orin Vale|Zenith", time.Hour)
	ti.scan(t)
	if n := len(ti.Search("orin vale", 50).Tracks); n != 50 {
		t.Errorf("the search finds %d tracks, want the 50 asked for", n)
	}
	if got := titles(ti.SearchFiles("orin vale", 50)); !reflect.DeepEqual(got, []string{"Own"}) {
		t.Errorf("the files found are %q", got)
	}
}

// TestSheetOrder lists the tracks of an album in the order of their
// numbers, whether its sheet is of several files, or a song of it has a
// file of its own.
func TestSheetOrder(t *testing.T) {
	ti := newIndex(t)
	var b strings.Builder
	b.WriteString("PERFORMER \"Orin Vale\"\nTITLE \"Long Shore\"\n")
	for i, f := range []string{"One", "Two", "Three"} {
		fmt.Fprintf(&b, "FILE \"%s.flac\" WAVE\n", f)
		for j := range 2 {
			fmt.Fprintf(&b, "  TRACK %02d AUDIO\n    TITLE \"T%d\"\n    INDEX 01 0%d:00:00\n", 2*i+j+1, 2*i+j+1, j)
		}
		ti.write(t, f+".flac", albumFile("", 300), time.Hour)
	}
	ti.write(t, "Shore.cue", b.String(), time.Hour)
	ti.write(t, "Bonus.flac", albumFile("T7|Orin Vale|Long Shore|Orin Vale|7", 300), time.Hour)
	ti.scan(t)
	want := []string{"T1", "T2", "T3", "T4", "T5", "T6", "T7"}
	if got := titles(ti.Tracks()); !reflect.DeepEqual(got, want) {
		t.Errorf("the tracks are %q, want %q", got, want)
	}
	if as := ti.Albums(); len(as) != 1 {
		t.Errorf("%d albums", len(as))
	} else if a, _ := ti.Album(as[0].ID); !reflect.DeepEqual(titles(a.Tracks), want) {
		t.Errorf("the album lists %q, want %q", titles(a.Tracks), want)
	}
	if f, _ := ti.Folder(FolderID(ti.dir)); !reflect.DeepEqual(titles(f.Own), want) {
		t.Errorf("the folder lists %q, want %q", titles(f.Own), want)
	}
}

// TestSheetOrderBothWays lists the songs of an album that have files of
// their own before those of its one file, when it's kept both ways.
func TestSheetOrderBothWays(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "Disc.flac", albumFile("", 300), time.Hour)
	ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 1, 2), time.Hour)
	for i := 1; i <= 4; i++ {
		ti.write(t, fmt.Sprintf("%d.flac", i), albumFile(fmt.Sprintf("Own %d|Orin Vale|Long Shore|Orin Vale|%d", i, i), 300), time.Hour)
	}
	ti.scan(t)
	want := []string{"Own 1", "Own 2", "Own 3", "Own 4", "Song 1", "Song 2", "Song 3"}
	if got := titles(ti.Tracks()); !reflect.DeepEqual(got, want) {
		t.Errorf("the tracks are %q, want %q", got, want)
	}
	if f, _ := ti.Folder(FolderID(ti.dir)); !reflect.DeepEqual(titles(f.Own), want) {
		t.Errorf("the folder lists %q, want %q", titles(f.Own), want)
	}
}

// TestSheetUnreadable finds the tracks of a sheet that couldn't be read,
// as while another program holds it, at the next scan, and as the file
// opens again.
func TestSheetUnreadable(t *testing.T) {
	old := openSheet
	t.Cleanup(func() { openSheet = old })
	held := func(is bool) {
		if openSheet = old; is {
			openSheet = func(string) (*os.File, error) { return nil, errors.New("another program holds it") }
		}
	}
	tracks := func(ti *testIndex, when string, want int) {
		t.Helper()
		if got := ti.Tracks(); len(got) != want {
			t.Errorf("%s, the tracks are %q, want %d", when, titles(got), want)
		}
	}
	ti := newIndex(t)
	ti.write(t, "Disc.flac", albumFile("Disc|Orin Vale", 300), time.Hour)
	ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 1, 2), time.Hour)
	held(true)
	ti.scan(t)
	tracks(ti, "first held", 1)
	if got := skippedSheets(ti.Index); !reflect.DeepEqual(got, map[string]string{"Disc.cue": SheetBroken}) {
		t.Errorf("held, the sheets skipped are %v", got)
	}
	held(false)
	ti.scan(t)
	tracks(ti, "free", 3)
	flac := ti.write(t, "Disc.flac", albumFile("Disc|Orin Vale", 320), time.Minute)
	held(true)
	ti.update(context.Background(), map[string]bool{flac: false})
	tracks(ti, "held as the file changes", 1)
	held(false)
	ti.scan(t)
	tracks(ti, "free again", 3)
	if got := skippedSheets(ti.Index); len(got) != 0 {
		t.Errorf("free, the sheets skipped are %v", got)
	}

	// A file opened, which no folder holds.
	dir := t.TempDir()
	path := filepath.Join(dir, "Disc.flac")
	for p, text := range map[string]string{path: albumFile("Disc|Orin Vale", 300), filepath.Join(dir, "Disc.cue"): sheetFor("Disc.flac", 0, 1)} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		held bool
		want int
	}{{true, 0}, {false, 2}} {
		held(c.held)
		if e, err := ti.ReadFile(path); err != nil || len(e.Sheet) != c.want {
			t.Errorf("held: %v, the file opens with %d tracks, %v, want %d", c.held, len(e.Sheet), err, c.want)
		}
	}
}

// TestSheetKnown doesn't read a folder's sheets again while nothing there
// changed, after a restart too: one that changed with its size and its
// time the same isn't seen.
func TestSheetKnown(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "Disc.flac", albumFile("Disc|Orin Vale", 300), time.Hour)
	cue := ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 1, 2), time.Hour)
	ti.scan(t)
	opened := 0
	old := openSheet
	t.Cleanup(func() { openSheet = old })
	openSheet = func(path string) (*os.File, error) { opened++; return old(path) }
	ti.scan(t)
	dir := filepath.Dir(ti.dir)
	ti.Index = ti.open(t, filepath.Join(dir, "local-files.json"), filepath.Join(dir, "cache", "local-art"))
	ti.scan(t)
	if opened != 0 {
		t.Errorf("the sheet was opened %d times more", opened)
	}
	ti.write(t, "Disc.cue", sheetFor("Disc.flac", 0, 1), time.Minute)
	ti.update(context.Background(), map[string]bool{cue: false})
	if opened != 1 || len(ti.Tracks()) != 2 {
		t.Errorf("changed, the sheet was opened %d times, and tells %d tracks", opened, len(ti.Tracks()))
	}
}

// TestSheetEncodingSettled reads the titles of a file again once another
// file tells the encoding of the sheet of both.
func TestSheetEncodingSettled(t *testing.T) {
	ti := newIndex(t)
	sheet := "PERFORMER \"北京\"\nTITLE \"北京\"\n"
	for i, f := range []string{"CD1.flac", "北京.flac"} {
		sheet += fmt.Sprintf("FILE \"%s\" WAVE\n  TRACK %02d AUDIO\n    TITLE \"北京\"\n    INDEX 01 00:00:00\n  TRACK %02d AUDIO\n    TITLE \"北京\"\n    INDEX 01 01:00:00\n", f, 2*i+1, 2*i+2)
	}
	data, err := simplifiedchinese.GBK.NewEncoder().String(sheet)
	if err != nil {
		t.Fatal(err)
	}
	ti.write(t, "Both.cue", data, time.Hour)
	ti.write(t, "CD1.flac", albumFile("", 300), time.Hour)
	ti.scan(t)
	ti.write(t, "北京.flac", albumFile("", 300), time.Hour)
	ti.scan(t)
	if got, want := titles(ti.Tracks()), []string{"北京", "北京", "北京", "北京"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the tracks are %q, want %q", got, want)
	}
}

// TestSheetWatched splits a file as its sheet is written beside it, as the
// system tells.
func TestSheetWatched(t *testing.T) {
	fastWatch(t, 50*time.Millisecond, time.Second)
	ti, _, _ := watchedIndex(t)
	saw := func() any { return heldTitles(ti.Index) }
	ti.write(t, "Shore/Disc.flac", albumFile("Whole|Orin Vale", 300), time.Hour)
	waitFor(t, "the file", func() bool { return len(ti.Tracks()) == 3 }, saw)
	cue := ti.write(t, "Shore/Disc.cue", "REM", time.Hour)
	waitFor(t, "the sheet", func() bool { return len(ti.Status().Folders[0].Sheets) == 1 }, saw)
	if err := os.WriteFile(cue, []byte(sheetFor("Disc.flac", 0, 1, 2)), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the sheet written", func() bool { return len(ti.Tracks()) == 5 }, saw)
}

// TestSheetAlone keeps a file of a sheet out of what is for one song: the
// copies of a song, the file of a service's track, and the shortest
// length, which is of each of its tracks.
func TestSheetAlone(t *testing.T) {
	ti := newIndex(t)
	path := ti.write(t, "a/Disc.flac", albumFile("Same|Orin Vale", 300), time.Hour)
	ti.write(t, "b/Same.mp3", albumFile("Same|Orin Vale", 300), time.Hour)
	ti.scan(t)
	if len(ti.Tracks()) != 1 {
		t.Fatalf("the copies show as %q", titles(ti.Tracks()))
	}
	song := ti.Tracks()[0].ID
	ti.write(t, "a/Disc.cue", sheetFor("Disc.flac", 0, 1), time.Hour)
	ti.scan(t)
	if got, want := sortedTitles(ti), []string{"Same", "Song 1", "Song 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the tracks are %q, want %q", got, want)
	}
	if s, ok := ti.Song(song); !ok || len(s.Copies) != 1 {
		t.Errorf("the song has %d copies", len(s.Copies))
	}
	if p, ok := ti.Match(ofService("Same", "Orin Vale", "", 300)); !ok || p == path {
		t.Errorf("a track of a service matches %s, %v", p, ok)
	}
	for _, id := range []string{PartID(path, 1), TrackID(path)} {
		if err := ti.SetOwn("yt:abc", id); err == nil {
			t.Errorf("%s is chosen for a track of a service", id)
		}
	}
	if err := ti.Link([]string{PartID(path, 1), TrackID(filepath.Join(ti.dir, "b", "Same.mp3"))}); err == nil {
		t.Error("a track of a sheet is linked as a copy")
	}
	ti.SetLeaveOut(LeaveOut{Shorter: 2 * time.Minute})
	if got, want := sortedTitles(ti), []string{"Same", "Song 2"}; !reflect.DeepEqual(got, want) || ti.Short() != 1 {
		t.Errorf("without the short ones, the tracks are %q, want %q", got, want)
	}
}

// TestSheetDiscs lists the discs of an album whose sheets tell no numbers
// of discs one after another.
func TestSheetDiscs(t *testing.T) {
	ti := newIndex(t)
	for _, disc := range []string{"CD2", "CD10", "CD1"} {
		ti.write(t, disc+".flac", albumFile("", 300), time.Hour)
		ti.write(t, disc+".cue", strings.ReplaceAll(sheetFor(disc+".flac", 0, 1), "Song ", disc+" Song "), time.Hour)
	}
	ti.scan(t)
	want := []string{"CD1 Song 1", "CD1 Song 2", "CD2 Song 1", "CD2 Song 2", "CD10 Song 1", "CD10 Song 2"}
	if got := titles(ti.Tracks()); !reflect.DeepEqual(got, want) {
		t.Errorf("the tracks are %q, want %q", got, want)
	}
	if got := titles(ti.Albums()[0].Tracks); len(ti.Albums()) != 1 || got != nil {
		t.Errorf("%d albums", len(ti.Albums()))
	}
	if f, _ := ti.Folder(FolderID(ti.dir)); !reflect.DeepEqual(titles(f.Own), want) {
		t.Errorf("the folder lists %q, want %q", titles(f.Own), want)
	}
}

// TestPartID tells the IDs of the tracks of a sheet from the others, and
// moves them as their file moves.
func TestPartID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.flac")
	id := PartID(path, 12)
	if p, n, ok := PartOf(id); !ok || p != path || n != 12 {
		t.Errorf("%s names %q, %d, %v", id, p, n, ok)
	}
	if _, ok := PathOf(id); ok || IsAlbum(id) || IsArtist(id) || IsSong(id) || IsFolder(id) || IsShareTrack(id) {
		t.Errorf("%s is taken for another kind of ID", id)
	}
	for _, other := range []string{TrackID(path), SongID(path), albumID("x"), FolderID(dir), "file:cue:0:" + b64.EncodeToString([]byte(path)),
		"file:cue:1:", "file:cue:x", "file:cue:1:" + b64.EncodeToString([]byte("a.flac")), "yt:cue:1:x"} {
		if IsPart(other) {
			t.Errorf("%s is taken for a track of a sheet", other)
		}
	}
	to := filepath.Join(dir, "b.flac")
	if got, ok := MoveID(id, func(p string) (string, bool) { return to, p == path }); !ok || got != PartID(to, 12) {
		t.Errorf("moved to %s, %v", got, ok)
	}
}
