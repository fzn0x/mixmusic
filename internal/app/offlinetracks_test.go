package app

import (
	"context"
	"io"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/subsonic/subsonictest"
)

// TestCachedServerTrack lists a track of the music server the offline
// cache holds, as it recorded it by the name it keeps its audio by (#550).
func TestCachedServerTrack(t *testing.T) {
	srv := subsonictest.New("alice", "sesame")
	defer srv.Close()
	a, _ := serverApp(t)
	a.opts.CacheDir = t.TempDir()
	signIn(t, a, srv)
	flac := media.Track{ID: "srv:s1", Source: media.SourceServer, Title: "BrownSmoke"}
	src, err := playerServices{a}.Prepare(context.Background(), flac)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.openNative(context.Background(), src.URL, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, r)
	r.Close()
	eventually(t, "the track listed", func() bool {
		got := (&Downloads{a}).Cached()
		return len(got) == 1 && got[0].ID == flac.ID
	})
	if key := a.keptVideo(flac); key == "" || key != a.cachedKey(flac) {
		t.Errorf("its lyrics are kept by %q", key)
	}
}
