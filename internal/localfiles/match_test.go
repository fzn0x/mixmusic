package localfiles

import (
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// ofService is a track of a service of these tags, lasting seconds.
func ofService(title, artist, album string, seconds float64) media.Track {
	t := media.Track{ID: spotifyID, Source: media.SourceSpotify, Title: title, DurationMs: int(seconds * 1000),
		Artists: []media.Ref{{Name: artist}}}
	if album != "" {
		t.Album = &media.Ref{Name: album}
	}
	return t
}

// TestLengthDiffers warns past 2 s or 1% of the track's length, whichever
// is larger.
func TestLengthDiffers(t *testing.T) {
	for _, c := range []struct {
		track, file int
		want        bool
	}{
		{200000, 200000, false},
		{200000, 202000, false},
		{200000, 202001, true},
		{600000, 605900, false},
		{600000, 606100, true},
		{600000, 593900, true},
		{600000, 594100, false},
		{0, 5000, false},
		{5000, 0, false},
	} {
		if got := LengthDiffers(c.track, c.file); got != c.want {
			t.Errorf("track %d, file %d: %v, want %v", c.track, c.file, got, c.want)
		}
	}
}

// TestMatchWithin keeps the length a match may differ by between 0.5 s and
// 2 s, 0.5% of the track's between them.
func TestMatchWithin(t *testing.T) {
	for _, c := range []struct{ track, want int }{{60000, 500}, {100000, 500}, {200000, 1000}, {400000, 2000}, {900000, 2000}} {
		if got := matchWithin(c.track); got != c.want {
			t.Errorf("a track of %d ms: %d, want %d", c.track, got, c.want)
		}
	}
}

// TestMatchOneFile finds the file of a track only when exactly one file is
// that song.
func TestMatchOneFile(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 200), time.Hour)
	ti.write(t, "Other/01.flac", tagged(t, "Paper Planes", "Ada Field", "Kites", 200), time.Hour)
	ti.scan(t)
	if got, ok := ti.Match(ofService("paper  kites", "ADA FIELD", "Kites", 200.4)); !ok || got != a {
		t.Errorf("the song's file is %q %v, want %q", got, ok, a)
	}
	for name, tr := range map[string]media.Track{
		"another title":   ofService("Paper Boats", "Ada Field", "Kites", 200),
		"another artist":  ofService("Paper Kites", "Bo Reed", "Kites", 200),
		"too long":        ofService("Paper Kites", "Ada Field", "Kites", 201.2),
		"too short":       ofService("Paper Kites", "Ada Field", "Kites", 198.8),
		"another album":   ofService("Paper Kites", "Ada Field", "Live", 200),
		"no length":       ofService("Paper Kites", "Ada Field", "Kites", 0),
		"no title":        ofService("", "Ada Field", "Kites", 200),
		"a file's track":  {ID: TrackID(a), Source: media.SourceFile, Title: "Paper Kites", DurationMs: 200000, Artists: []media.Ref{{Name: "Ada Field"}}},
		"without artists": {ID: spotifyID, Source: media.SourceSpotify, Title: "Paper Kites", DurationMs: 200000},
	} {
		if got, ok := ti.Match(tr); ok {
			t.Errorf("%s: matched %q", name, got)
		}
	}
	// An album one of them doesn't name doesn't tell them apart.
	if _, ok := ti.Match(ofService("Paper Kites", "Ada Field", "", 200)); !ok {
		t.Error("a track with no album found no file")
	}
}

// TestMatchAmbiguous finds the best copy of a song whose files are copies
// of it, and none once the user takes one apart, as two files are then.
func TestMatchAmbiguous(t *testing.T) {
	ti := newIndex(t)
	a := ti.write(t, "Kites/01.flac", tagged(t, "Paper Kites", "Ada Field", "Kites", 200), time.Hour)
	b := ti.write(t, "Live/01.mp3", tagged(t, "Paper Kites", "Ada Field", "Live", 200), time.Hour)
	ti.scan(t)
	track := ofService("Paper Kites", "Ada Field", "", 200)
	if got, ok := ti.Match(track); !ok || got != a {
		t.Errorf("copies of one song: %q %v, want its best, %q", got, ok, a)
	}
	if got, ok := ti.Match(ofService("Paper Kites", "Ada Field", "Live", 200)); !ok || got != b {
		t.Errorf("the album tells them apart: %q %v, want %q", got, ok, b)
	}
	if err := ti.Unlink(TrackID(b)); err != nil {
		t.Fatal(err)
	}
	if got, ok := ti.Match(track); ok {
		t.Errorf("two files of the song matched %q", got)
	}
}
