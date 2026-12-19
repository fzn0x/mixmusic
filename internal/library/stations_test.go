package library

import (
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestStationsSaveMergeAndUnpin(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := media.Station{ID: media.StationID("960e57c5-0601-11e8-ae97-52543be04c81"), Name: "Jazz FM", URL: "http://a.example/live"}
	b := media.Station{ID: media.AddressID("http://b.example/live"), Name: "B"}
	for _, s := range []media.Station{a, b} {
		if err := l.SetStationSaved(s, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.Stations(); len(got) != 2 || got[0].ID != b.ID {
		t.Fatalf("stations = %+v, want the last saved first", got)
	}
	a.Name = "Jazz FM 2"
	l.SetStationSaved(a, true)
	if got := l.Stations(); len(got) != 2 || got[0].Name != "Jazz FM 2" {
		t.Fatalf("saved again = %+v", got)
	}
	if !l.SavedStation(a.ID) {
		t.Error("not saved")
	}
	if err := l.SetPinned(Mark{ID: a.ID, Kind: MarkStation, Title: a.Name}, true); err != nil {
		t.Fatal(err)
	}
	l.SetStationSaved(a, false)
	if l.SavedStation(a.ID) || l.IsPinned(a.ID) {
		t.Error("an unsaved station stays saved or pinned")
	}

	// A backup's stations join the ones here, each once.
	merged, added := MergeData(Data{Stations: []media.Station{b}}, Data{Stations: []media.Station{b, a}})
	if len(merged.Stations) != 2 || added.Stations != 1 {
		t.Errorf("merged %d, added %d", len(merged.Stations), added.Stations)
	}
}
