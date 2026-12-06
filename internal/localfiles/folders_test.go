package localfiles

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// The songs here are made up, as in index_test.go: "title|artist|album|
// album artist|track".

// TestTrackFolders lists the folders that hold tracks, after the folders they
// are in, with their paths under their music folder, how many tracks they
// play with those of the folders in them, and their first cover; and a
// folder's page its folders, its own tracks in the order of their numbers
// and names, and all it plays, the folders' first.
func TestTrackFolders(t *testing.T) {
	ti := newIndex(t)
	path := func(name string) string { return filepath.Join(ti.dir, filepath.FromSlash(name)) }
	ti.write(t, "loose.mp3", "Loose|Orin Vale", time.Hour)
	ti.write(t, "Orin Vale/Shore/b.mp3", "Low Water|Orin Vale|||2", time.Hour)
	ti.write(t, "Orin Vale/Shore/a.mp3", "Slow Tide|Orin Vale|||1", time.Hour)
	ti.write(t, "Orin Vale/Shore/bonus 10.mp3", "Bonus Ten|Orin Vale", time.Hour)
	ti.write(t, "Orin Vale/Shore/bonus 9.mp3", "Bonus Nine|Orin Vale", time.Hour)
	ti.write(t, "Orin Vale/Shore/CD 2/1.mp3", "Gulls at Noon|Orin Vale|||1cover:gull", time.Hour)
	ti.write(t, "Orin Vale/Live/1.mp3", "Set One|Orin Vale", time.Hour)
	ti.write(t, "Orin Vale/Live/.trash/1.mp3", "Hidden|Orin Vale", time.Hour)
	ti.scan(t)

	var got []string
	for _, f := range ti.Folders() {
		got = append(got, f.Under+" "+strconv.Itoa(f.Tracks))
	}
	want := []string{
		" 7",
		filepath.FromSlash("Orin Vale/Live") + " 1",
		filepath.FromSlash("Orin Vale/Shore") + " 5",
		filepath.FromSlash("Orin Vale/Shore/CD 2") + " 1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("folders %q, want %q", got, want)
	}
	shore := ti.Folders()[2]
	if shore.Name != "Shore" || shore.ID != FolderID(path("Orin Vale/Shore")) || len(shore.Artwork) != 1 || !IsFolder(shore.ID) {
		t.Errorf("Shore %+v", shore)
	}

	page, ok := ti.Folder(FolderID(path("Orin Vale")))
	if !ok {
		t.Fatal("no page of a folder that holds only folders")
	}
	var folders []string
	for _, f := range page.Folders {
		folders = append(folders, f.Name)
	}
	if !reflect.DeepEqual(folders, []string{"Live", "Shore"}) || len(page.Tracks) != 0 {
		t.Errorf("Orin Vale's folders %q and tracks %q", folders, titles(page.Tracks))
	}
	if want := []string{"Set One", "Gulls at Noon", "Slow Tide", "Low Water", "Bonus Nine", "Bonus Ten"}; !reflect.DeepEqual(titles(page.All), want) {
		t.Errorf("Orin Vale plays %q, want %q", titles(page.All), want)
	}
	page, _ = ti.Folder(shore.ID)
	if want := []string{"Slow Tide", "Low Water", "Bonus Nine", "Bonus Ten"}; !reflect.DeepEqual(titles(page.Tracks), want) {
		t.Errorf("Shore's tracks %q, want %q", titles(page.Tracks), want)
	}
	// A folder's name never becomes an album's title.
	for _, tr := range page.Tracks {
		if tr.Album != nil {
			t.Errorf("%s has the album %q", tr.Title, tr.Album.Name)
		}
	}
	if _, ok := ti.Folder(FolderID(path("Orin Vale/Live/.trash"))); ok {
		t.Error("a hidden folder has a page")
	}

	// Folders left out leave the list.
	ti.SetLeaveOut(LeaveOut{Folders: []string{path("Orin Vale/Shore")}})
	if n := len(ti.Folders()); n != 2 {
		t.Errorf("%d folders with Shore left out, want 2", n)
	}
	if _, ok := ti.Folder(shore.ID); ok {
		t.Error("a folder left out has a page")
	}
}
