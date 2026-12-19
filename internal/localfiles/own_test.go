package localfiles

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// spotifyID and youtubeID are tracks of services, the kind that can play
// a file of their own.
var (
	spotifyID = media.ID(media.SourceSpotify, "4uLU6hMCjMI75M1A2tKUQC")
	youtubeID = media.ID(media.SourceYouTube, "dQw4w9WgXcQ")
)

// TestOwnChosen keeps the file chosen for a track of a service, tells
// whether it can play, and takes the choice back.
func TestOwnChosen(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 60), time.Hour)
	ti.scan(t)
	if o := ti.Own(spotifyID); o.Status != OwnNone {
		t.Fatalf("a track with no choice has %+v", o)
	}
	if err := ti.SetOwn(spotifyID, TrackID(a)); err != nil {
		t.Fatal(err)
	}
	if o := ti.Own(spotifyID); o.Path != a || o.Status != OwnReady {
		t.Errorf("chosen, it is %+v", o)
	}
	if o := ti.Own(youtubeID); o.Status != OwnNone {
		t.Errorf("another track has %+v", o)
	}
	// The choice outlives the index, as the data folder keeps it.
	again := ti.open(t, filepath.Join(filepath.Dir(ti.dir), "local-files.json"), filepath.Join(filepath.Dir(ti.dir), "cache", "local-art"))
	if o := again.Own(spotifyID); o.Path != a || o.Status != OwnReady {
		t.Errorf("reopened, it is %+v", o)
	}
	if err := ti.ClearOwn(spotifyID); err != nil {
		t.Fatal(err)
	}
	if o := ti.Own(spotifyID); o.Status != OwnNone {
		t.Errorf("taken back, it is %+v", o)
	}
	if saved := keptLinks(t, ti); len(saved.Own) != 0 {
		t.Errorf("taken back, the file keeps %+v", saved.Own)
	}
}

// TestOwnGivesWay tells a file that changed, and one that is gone.
func TestOwnGivesWay(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 60), time.Hour)
	ti.scan(t)
	if err := ti.SetOwn(youtubeID, TrackID(a)); err != nil {
		t.Fatal(err)
	}
	// Written again, to the same size, at another time.
	at := time.Now().Add(-time.Minute)
	if err := os.Chtimes(a, at, at); err != nil {
		t.Fatal(err)
	}
	if o := ti.Own(youtubeID); o.Status != OwnChanged {
		t.Errorf("a file touched is %+v", o)
	}
	if err := os.WriteFile(a, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o := ti.Own(youtubeID); o.Status != OwnChanged {
		t.Errorf("a file rewritten is %+v", o)
	}
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if o := ti.Own(youtubeID); o.Status != OwnGone || o.Path != a {
		t.Errorf("a file removed is %+v", o)
	}
}

// TestOwnRefuses leaves a file's own track alone, and a file the index
// doesn't hold.
func TestOwnRefuses(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 60), time.Hour)
	b := ti.write(t, "Kites/02.flac", "broken", time.Hour)
	ti.scan(t)
	if err := ti.SetOwn(TrackID(a), TrackID(a)); err != errOwnTrack {
		t.Errorf("a file given a file: %v", err)
	}
	if err := ti.SetOwn(spotifyID, TrackID(filepath.Join(t.TempDir(), "outside.mp3"))); err != ErrNotOwnFile {
		t.Errorf("a file beyond the folders: %v", err)
	}
	if err := ti.SetOwn(spotifyID, TrackID(b)); err != ErrNotOwnFile {
		t.Errorf("a file that can't play: %v", err)
	}
	if o := ti.Own(spotifyID); o.Status != OwnNone {
		t.Errorf("after those, it is %+v", o)
	}
}

// TestOwnStaysWithLinks keeps the files chosen as the songs with copies
// are grouped again, and reads a file written before they were kept.
func TestOwnStaysWithLinks(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 60), time.Hour)
	b := ti.write(t, "Single/01.mp3", tagged(t, "Paper Kites", "Ada Field", "Single", 61), time.Hour)
	ti.scan(t)
	if err := ti.SetOwn(spotifyID, TrackID(a)); err != nil {
		t.Fatal(err)
	}
	if err := ti.Unlink(TrackID(b)); err != nil {
		t.Fatal(err)
	}
	ti.scan(t)
	if o := ti.Own(spotifyID); o.Path != a || o.Status != OwnReady {
		t.Errorf("after the copies changed, it is %+v", o)
	}
	if saved := keptLinks(t, ti); len(saved.Own) != 1 || saved.Own[0].Track != spotifyID {
		t.Errorf("the file keeps %+v", saved.Own)
	}
	// What was written before: no choices.
	old := `{"version":1,"songs":[{"id":"file:song:x","copies":["` + filepath.ToSlash(a) + `"],"key":"k"}]}`
	var s savedLinks
	if err := json.Unmarshal([]byte(old), &s); err != nil || len(s.Own) != 0 || len(s.Songs) != 1 {
		t.Errorf("the old shape reads as %+v, %v", s, err)
	}
}

// TestOwnMoves has MoveLinks map the paths of the files chosen, as of
// songs on this computer, and leave the tracks' IDs.
func TestOwnMoves(t *testing.T) {
	from, to := filepath.Join(t.TempDir(), "old"), filepath.Join(t.TempDir(), "new")
	old := filepath.Join(from, "a.flac")
	links, _ := json.Marshal(savedLinks{Version: 1, Own: []savedOwn{{Track: spotifyID, Path: old, Size: 5, Modified: 7}}})
	data, err := MoveLinks(links, func(p string) (string, bool) {
		if rest, ok := strings.CutPrefix(p, from); ok {
			return to + rest, true
		}
		return "", false
	})
	if err != nil {
		t.Fatal(err)
	}
	var s savedLinks
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s = decodePaths(s)
	if len(s.Own) != 1 || s.Own[0].Track != spotifyID || s.Own[0].Path != filepath.Join(to, "a.flac") || s.Own[0].Size != 5 {
		t.Errorf("moved to %s", data)
	}
}
