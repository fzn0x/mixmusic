package spotify

import (
	"context"
	"testing"
)

// TestTrackYear gives a track the year its album came out, from a whole
// track and from an album's page (#544).
func TestTrackYear(t *testing.T) {
	c, _ := newFake(t, map[string]string{
		"GET /tracks/t2": `{"id": "t2", "name": "Low Tide", "type": "track", "duration_ms": 180000,
			"artists": [{"id": "a9", "name": "Ola Brine"}], "album": {"id": "al9", "name": "Harbour Lights", "release_date": "1997-05-12", "images": []}}`,
		"GET /albums/al9": `{"id": "al9", "name": "Harbour Lights", "album_type": "album", "release_date": "1997", "images": [],
			"artists": [{"id": "a9", "name": "Ola Brine"}],
			"tracks": {"items": [{"id": "t2", "name": "Low Tide", "duration_ms": 180000, "artists": [{"id": "a9", "name": "Ola Brine"}]}]}}`,
	})
	tr, err := c.Track(context.Background(), "t2")
	if err != nil {
		t.Fatal(err)
	}
	al, err := c.Album(context.Background(), "al9")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Year != "1997" || len(al.Tracks) != 1 || al.Tracks[0].Year != "1997" {
		t.Errorf("the track's year %q, the album's track's %+v", tr.Year, al.Tracks)
	}
}
