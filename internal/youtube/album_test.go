package youtube

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

func TestParseAlbum(t *testing.T) {
	a, err := parseAlbum(fixture(t, "album"), "MPREb_I0lA998lMLT")
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "Q-ENA II" || a.ID != "yt:MPREb_I0lA998lMLT" {
		t.Errorf("album = %q %s", a.Title, a.ID)
	}
	if a.Kind != media.AlbumKindAlbum {
		t.Errorf("kind = %q", a.Kind)
	}
	if len(a.Artists) != 1 || a.Artists[0].Name != "DJT" {
		t.Errorf("artists = %+v", a.Artists)
	}
	if a.TrackCount != 8 {
		t.Errorf("track count = %d", a.TrackCount)
	}
	if len(a.Tracks) == 0 {
		t.Fatal("no tracks")
	}
	first := a.Tracks[0]
	if first.Title != "GG" || first.DurationMs != 148000 {
		t.Errorf("first track = %q %d", first.Title, first.DurationMs)
	}
	if first.Album == nil || first.Album.ID != a.ID || len(first.Artists) == 0 || len(first.Artwork) == 0 {
		t.Errorf("track not completed from the album: %+v", first)
	}
	if a.Year == "" || first.Year != a.Year {
		t.Errorf("the track's year %q, the album's %q", first.Year, a.Year)
	}
}

// TestAlbumTrackNumbers numbers an album's tracks by their rows, from 1:
// a row MixMusic leaves out keeps its number.
func TestAlbumTrackNumbers(t *testing.T) {
	n := fixture(t, "album")
	a, err := parseAlbum(n, "MPREb_I0lA998lMLT")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Tracks) != 6 {
		t.Fatalf("%d tracks", len(a.Tracks))
	}
	for i, tr := range a.Tracks {
		if tr.TrackNumber != i+1 || tr.DiscNumber != 0 {
			t.Errorf("track %d is number %d of disc %d", i, tr.TrackNumber, tr.DiscNumber)
		}
	}
	_, shelf := secondaryShelf(n)
	delete(shelf.get("contents", 1, "musicResponsiveListItemRenderer").v.(map[string]any), "flexColumns")
	a, err = parseAlbum(n, "MPREb_I0lA998lMLT")
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, tr := range a.Tracks {
		got = append(got, tr.TrackNumber)
	}
	if want := []int{1, 3, 4, 5, 6}; !slices.Equal(got, want) {
		t.Errorf("numbers %v without the second row, not %v", got, want)
	}
}

// TestAlbumHasSongs reads an album whose rows play its songs' music videos,
// with the songs' lengths: E85 lasts 2:34, and its video 2:59 (#1833). Its
// tracks are the songs, which the credits in the rows' menus name, and
// Videos has what the rows play. A row that names no other song stays as it
// is.
func TestAlbumHasSongs(t *testing.T) {
	a, err := parseAlbum(fixture(t, "album-videos"), "MPREb_0qKgjprFIXF")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Tracks) != 3 || len(a.Videos) != 2 {
		t.Fatalf("%d tracks, %d videos", len(a.Tracks), len(a.Videos))
	}
	for i, want := range []struct{ title, song, video string }{{"E85", "VrLwRDOVQ6U", "rVD-zV6ctoM"}, {"Body", "JiNxvNtlBPM", "Y92toVGxfqs"}} {
		s := a.Tracks[i]
		if s.Title != want.title || s.ID != "yt:"+want.song || s.URL != "https://music.youtube.com/watch?v="+want.song || s.Video || s.VideoType != "" {
			t.Errorf("track %d = %q %s %s, a video: %v %q", i, s.Title, s.ID, s.URL, s.Video, s.VideoType)
		}
		v := a.Videos[s.ID]
		if v.ID != "yt:"+want.video || !v.MusicVideo() || v.TrackNumber != i+1 || v.Album == nil || len(v.Artwork) == 0 {
			t.Errorf("the video of %s = %+v", s.Title, v)
		}
	}
	if first := a.Tracks[0]; first.DurationMs != 154000 || !first.Explicit || first.TrackNumber != 1 || first.Album == nil || first.Plays == 0 {
		t.Errorf("the first track = %+v", first)
	}
	if last := a.Tracks[2]; last.ID != "yt:Ppa3f4X8qQg" || !last.Video {
		t.Errorf("the row without credits = %s, a video: %v", last.ID, last.Video)
	}
}
