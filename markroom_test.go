package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestMarkColumnFromTheWholeList lists 300 tracks with nothing downloaded,
// of which only the 201st is in the offline cache (#1370): at the top, far
// from that row, the list keeps the mark column already, so the columns
// don't move as it scrolls there; a list with none cached keeps none.
func TestMarkColumnFromTheWholeList(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	s.cacheSnap = waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	})

	list := func(cachedAt int) []media.Track {
		tracks := make([]media.Track, 300)
		for i := range tracks {
			album := "Album " + count(i)
			if i == 0 {
				album = "First album"
			}
			tracks[i] = testTrack(fmt.Sprintf("yt:%011d", i), "Song "+count(i), "Artist", album, media.SourceYouTube)
		}
		if cachedAt >= 0 {
			tracks[cachedAt] = testTrack("yt:ccccccccccc", "Cached song", "Artist", "Cached album", media.SourceYouTube)
		}
		return tracks
	}
	firstAlbumX := func(key string, tracks []media.Track) float32 {
		t.Helper()
		tt := ui.NewTester(func(ctx *ui.Context) {
			s.trackList(ctx, key, tracks, trackListOptions{album: true})
		}, 900, 300)
		tt.Frame()
		tt.Frame()
		if _, ok := tt.Find("Cached album"); ok {
			t.Fatal("the cached row, 200 rows down, was built at the top of the list")
		}
		r, ok := tt.Find("First album")
		if !ok {
			t.Fatal("the first row's album isn't shown")
		}
		return r.X
	}

	none := firstAlbumX("none", list(-1))
	far := firstAlbumX("far", list(200))
	// The column takes its room from the title's, before the album's.
	if far >= none {
		t.Errorf("a list whose only cached row is far from the view kept no mark column at its top: album at %v, as with none cached (%v)", far, none)
	}
	if again := firstAlbumX("none", list(-1)); again != none {
		t.Errorf("a list with none cached moved its album column, %v then %v", none, again)
	}
}

// TestMarkColumnWhenThePlayingSourceComes plays a cached stereo song with
// 5.1 on (#1370): until the player knows its source, the song asks for the
// 5.1 copy, which isn't cached, and the list keeps no mark column; once the
// stereo stream is known the song shows its mark, and the list makes room
// for it in every row, so the playing row stays in line with the others.
func TestMarkColumnWhenThePlayingSourceComes(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	s.cacheSnap = waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	})
	s.set.Surround = true

	playing := testTrack("yt:ccccccccccc", "Playing", "Artist", "Playing album", media.SourceYouTube)
	other := testTrack("yt:ddddddddddd", "Other", "Artist", "Other album", media.SourceYouTube)
	list := []media.Track{playing, other}
	// The song just started: the player doesn't know its source yet.
	s.st = player.State{Queue: []player.Item{{UID: "1", Track: playing}}, Index: 0}
	tt := ui.NewTester(func(ctx *ui.Context) {
		s.trackList(ctx, "list", list, trackListOptions{album: true})
	}, 900, 300)
	tt.Frame()
	tt.Frame()

	s.st.Source = &player.Source{Mode: player.ModeStream, URL: "http://stream.localhost/yt/ccccccccccc", Track: playing}
	tt.Frame()
	tt.Frame()
	a, ok := tt.Find("Playing album")
	b, ok2 := tt.Find("Other album")
	if !ok || !ok2 {
		t.Fatal("the rows' albums aren't shown")
	}
	if a.X != b.X {
		t.Errorf("the playing row, marked once its source came, is out of line: album at %v, the other row's at %v", a.X, b.X)
	}
}

// TestMarkColumnWhenTheListsMiddleChanges draws a list of ten songs, none
// cached, then the same list with a cached song in its middle: the same
// length and ends, as a top ten that reloads may have (#1370). The second
// list keeps the mark column.
func TestMarkColumnWhenTheListsMiddleChanges(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	s.cacheSnap = waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	})
	tracks := make([]media.Track, 10)
	for i := range tracks {
		tracks[i] = testTrack(fmt.Sprintf("yt:%011d", i), "Song "+count(i), "Artist", "Album "+count(i), media.SourceYouTube)
	}
	shown := tracks
	tt := ui.NewTester(func(ctx *ui.Context) {
		s.trackList(ctx, "top", shown, trackListOptions{album: true})
	}, 900, 600)
	tt.Frame()
	tt.Frame()
	before, ok := tt.Find("Album 0")
	if !ok {
		t.Fatal("the first row's album isn't shown")
	}

	// The list reloads, into a new slice, as callers that build it each
	// frame do, with another song in its middle.
	shown = slices.Clone(tracks)
	shown[5] = testTrack("yt:ccccccccccc", "Cached song", "Artist", "Cached album", media.SourceYouTube)
	tt.Frame()
	tt.Frame()
	after, ok := tt.Find("Album 0")
	if !ok {
		t.Fatal("the first row's album isn't shown")
	}
	if after.X >= before.X {
		t.Errorf("a list that came to hold a cached song in its middle kept no mark column: album at %v, as before (%v)", after.X, before.X)
	}
}
