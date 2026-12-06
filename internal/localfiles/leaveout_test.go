package localfiles

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The songs here are made up, as in index_test.go. A file's length is a
// second for each of its bytes there.

// TestLeaveOutFolders passes over the folders left out, in a scan and in
// the watch's updates, counting their music files, and reads them once
// they're no longer left out.
func TestLeaveOutFolders(t *testing.T) {
	ti := newIndex(t)
	path := func(name string) string { return filepath.Join(ti.dir, filepath.FromSlash(name)) }
	ti.write(t, "Shore/1.mp3", "Slow Tide|Orin Vale", time.Hour)
	ti.write(t, "Samples/kick.wav", "Kick|Drum Kit", time.Hour)
	ti.write(t, "Samples/Snares/snare.wav", "Snare|Drum Kit", time.Hour)
	ti.write(t, "Samples/readme.txt", "not music", time.Hour)
	ti.scan(t)
	if got := len(ti.Tracks()); got != 3 {
		t.Fatalf("%d tracks before, want 3", got)
	}

	// Left out, its tracks leave the views at once, and the index with
	// the scan that follows, which doesn't read them.
	if !ti.SetLeaveOut(LeaveOut{Folders: []string{path("Samples")}}) {
		t.Error("leaving a folder out didn't ask for a scan")
	}
	if got, want := heldTitles(ti.Index), []string{"Slow Tide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks before the scan %q, want %q", got, want)
	}
	ti.write(t, "Samples/hat.wav", "Hat|Drum Kit", time.Hour)
	if n := ti.scan(t); n != 0 {
		t.Errorf("the scan read %d files of the folder left out", n)
	}
	if _, ok := ti.Entry(path("Samples/kick.wav")); ok {
		t.Error("the index still holds a file of the folder left out")
	}
	st := ti.Status()
	if want := []LeftOut{{Path: path("Samples"), Tracks: 3}}; !reflect.DeepEqual(st.Folders[0].LeftOut, want) || st.Folders[0].Tracks != 1 {
		t.Errorf("folder %+v, want 1 track and %+v left out", st.Folders[0], want)
	}

	// The watch passes over it too.
	ti.write(t, "Samples/clap.wav", "Clap|Drum Kit", time.Hour)
	ti.write(t, "Shore/2.mp3", "Low Water|Orin Vale", time.Hour)
	ctx := context.Background()
	ti.update(ctx, map[string]bool{path("Samples/clap.wav"): true, path("Samples"): false, path("Shore/2.mp3"): true})
	if got, want := heldTitles(ti.Index), []string{"Low Water", "Slow Tide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks after the watch %q, want %q", got, want)
	}
	// And a folder copied in passes over one left out inside it.
	ti.SetLeaveOut(LeaveOut{Folders: []string{path("Samples"), path("Live/Takes")}})
	ti.write(t, "Live/1.mp3", "Set One|Orin Vale", time.Hour)
	ti.write(t, "Live/Takes/1.mp3", "Take One|Orin Vale", time.Hour)
	ti.update(ctx, map[string]bool{path("Live"): true})
	if got, want := heldTitles(ti.Index), []string{"Low Water", "Set One", "Slow Tide"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks after a folder came %q, want %q", got, want)
	}

	// Back in the library, the scan reads its files.
	if !ti.SetLeaveOut(LeaveOut{}) {
		t.Error("taking a folder out of those left out didn't ask for a scan")
	}
	if ti.SetLeaveOut(LeaveOut{}) {
		t.Error("the same folders left out asked for a scan")
	}
	ti.scan(t)
	if got := len(ti.Tracks()); got != 8 {
		t.Errorf("%d tracks once nothing is left out, want 8: %q", got, heldTitles(ti.Index))
	}
	if st := ti.Status(); len(st.Folders[0].LeftOut) != 0 {
		t.Errorf("folders left out %+v, want none", st.Folders[0].LeftOut)
	}
}

// TestLeaveOutShort leaves out the tracks shorter than the setting's
// length, by the lengths the index keeps, without reading a file again,
// and counts them.
func TestLeaveOutShort(t *testing.T) {
	ti := newIndex(t)
	ti.write(t, "memo.m4a", "Memo|Me", time.Hour)                                               // 7 s
	ti.write(t, "song.mp3", "A Long Enough Song|Orin Vale|"+strings.Repeat(".", 40), time.Hour) // 69 s
	ti.scan(t)
	reads := ti.reads.Load()
	ti.SetLeaveOut(LeaveOut{Shorter: 15 * time.Second})
	if got, want := heldTitles(ti.Index), []string{"A Long Enough Song"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks %q, want %q", got, want)
	}
	if n := ti.Short(); n != 1 {
		t.Errorf("%d tracks left out as short, want 1", n)
	}
	if got := ti.Search("memo", 10).Tracks; len(got) != 0 {
		t.Errorf("a search finds the track left out: %q", titles(got))
	}
	if n := ti.reads.Load() - reads; n != 0 {
		t.Errorf("%d files read again", n)
	}
	// A file hidden isn't counted again as short.
	ti.SetLeaveOut(LeaveOut{Shorter: 15 * time.Second, Files: []string{filepath.Join(ti.dir, "memo.m4a")}})
	if n := ti.Short(); n != 0 {
		t.Errorf("%d tracks left out as short, of a hidden one, want 0", n)
	}
	ti.SetLeaveOut(LeaveOut{})
	if n := len(ti.Tracks()); n != 2 || ti.Short() != 0 {
		t.Errorf("%d tracks, %d short, with nothing left out", n, ti.Short())
	}
}

// TestLeaveOutFiles leaves out the files hidden one by one, which the
// index keeps: of a song with copies, the next copy shows.
func TestLeaveOutFiles(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "a.mp3", "Slow Tide|Orin Vale|Shore", time.Hour)
	ti.write(t, "b.mp3", "Low Water|Orin Vale|Shore", time.Hour)
	c := ti.write(t, "Live/c.mp3", "Slow Tide (live)|Orin Vale", time.Hour)
	ti.scan(t)
	if err := ti.Link([]string{TrackID(a), TrackID(c)}); err != nil {
		t.Fatal(err)
	}
	ti.SetLeaveOut(LeaveOut{Files: []string{a}})
	if got, want := heldTitles(ti.Index), []string{"Low Water", "Slow Tide (live)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks %q, want %q", got, want)
	}
	if al := ti.Albums(); len(al) != 1 || al[0].TrackCount != 1 {
		t.Errorf("albums %+v, want Shore of 1 track", al)
	}
	if _, ok := ti.Entry(a); !ok {
		t.Error("the index dropped the file hidden")
	}
	ti.SetLeaveOut(LeaveOut{Files: []string{a, c}})
	if got, want := heldTitles(ti.Index), []string{"Low Water"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tracks with both copies hidden %q, want %q", got, want)
	}
}
