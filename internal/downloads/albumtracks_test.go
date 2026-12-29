package downloads

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestAlbumTracks tells the tracks of an album that has music videos of two
// of its three songs (#1833): a video is in its song's place where the
// album's download lists the video and not the song, while anything of that
// download is left.
func TestAlbumTracks(t *testing.T) {
	one, two, three := yt("aaaaaaaaaaa", "One"), yt("bbbbbbbbbbb", "Two"), yt("ccccccccccc", "Three")
	clip1, clip2 := yt("ddddddddddd", "One"), yt("eeeeeeeeeee", "Two")
	album := media.Album{ID: "yt:x", Tracks: []media.Track{one, two, three}, Videos: map[string]media.Track{one.ID: clip1, two.ID: clip2}}
	for _, c := range []struct {
		name        string
		alone, held []media.Track
		then        func(m *Manager)
		want        []media.Track
	}{
		{"not downloaded", nil, nil, nil, album.Tracks},
		{"a video downloaded alone", []media.Track{clip1}, nil, nil, album.Tracks},
		{"downloaded as songs", nil, album.Tracks, nil, album.Tracks},
		{"as songs, and a video alone", []media.Track{clip1}, album.Tracks, nil, album.Tracks},
		{"as videos", nil, []media.Track{clip1, clip2, three}, nil, []media.Track{clip1, clip2, three}},
		{"as a video, before the second was there", nil, []media.Track{clip1}, nil, []media.Track{clip1, two, three}},
		{"as a song and its video", nil, []media.Track{clip1, one, clip2}, nil, []media.Track{one, clip2, three}},
		{"as videos, one removed", nil, []media.Track{clip1, clip2}, func(m *Manager) { m.Remove(clip1.ID) }, []media.Track{clip1, clip2, three}},
		{"as videos, each removed", nil, []media.Track{clip1, clip2}, func(m *Manager) { m.Remove(clip1.ID, clip2.ID) }, album.Tracks},
		{"as videos, cancelled", nil, []media.Track{clip1, clip2}, (*Manager).CancelAll, album.Tracks},
	} {
		m := open(t, t.TempDir(), Options{Fetcher: &fetcher{}})
		m.Add(c.alone, "best")
		if c.held != nil {
			m.AddCollection(Collection{ID: "album:yt:x", Kind: "album"}, c.held, "best")
		}
		if c.then != nil {
			c.then(m)
		}
		ids := func(tracks []media.Track) (out []string) {
			for _, tr := range tracks {
				out = append(out, tr.ID)
			}
			return out
		}
		if got := m.Snapshot().AlbumTracks(album); !slices.Equal(ids(got), ids(c.want)) {
			t.Errorf("%s: %q, want %q", c.name, ids(got), ids(c.want))
		}
	}
	if album.Tracks[0].ID != one.ID {
		t.Error("the album's own tracks changed")
	}
}
