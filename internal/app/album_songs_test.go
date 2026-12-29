package app

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestAlbumKeepsDownloadedVideos checks an album whose download holds the
// music videos that its page has in the place of its songs (#1833): it
// downloads no songs beside them, nor one for a video whose download was
// removed. An album not downloaded has the songs, also where a video of its
// was downloaded for itself.
func TestAlbumKeepsDownloadedVideos(t *testing.T) {
	a := dislikeApp(t, func(w http.ResponseWriter, r *http.Request) { w.Write(recorded(t, "album-videos")) },
		func(w http.ResponseWriter, r *http.Request) { t.Errorf("asked Spotify for %s", r.URL.Path) })
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{})
	t.Cleanup(a.downloads.Close)
	d := &Downloads{a}
	video := func(id string) media.Track {
		return media.Track{ID: id, Source: media.SourceYouTube, Title: id, Video: true, VideoType: media.VideoOfficial}
	}
	videos := []media.Track{video("yt:rVD-zV6ctoM"), video("yt:Y92toVGxfqs"), video("yt:Ppa3f4X8qQg")}
	col := downloads.Collection{ID: "album:yt:MPREb_0qKgjprFIXF", Kind: "album", Title: "OCTANE"}
	read := func() []media.Track {
		_, tracks, _, err := a.readList(context.Background(), col, nil)
		if err != nil {
			t.Fatal(err)
		}
		return tracks
	}

	d.Add(videos[:1])
	if got, want := trackIDs(read()), []string{"yt:VrLwRDOVQ6U", "yt:JiNxvNtlBPM", "yt:Ppa3f4X8qQg"}; !slices.Equal(got, want) {
		t.Errorf("the album has %q, want %q", got, want)
	}
	d.AddCollection(col, videos)
	d.Remove(videos[0].ID)
	got := read()
	if !slices.Equal(trackIDs(got), trackIDs(videos)) || got[0].TrackNumber != 1 || got[0].Album == nil {
		t.Errorf("downloaded as videos, the album has %q", trackIDs(got))
	}
	if got := d.SyncAdded(col, got); got != (Synced{}) {
		t.Errorf("its check downloads %+v", got)
	}
}
