package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// markRoomList is 300 tracks, with the cached song at cachedAt when it's
// not negative.
func markRoomList(cachedAt int) []media.Track {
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

// firstAlbumX draws the list keyed key, showing tracks, and tells where
// its first row's album starts. The column takes its room from the
// title's, before the album's, so a smaller X tells of the column.
func firstAlbumX(t *testing.T, s *shell, key string, tracks []media.Track, cachedBuilt bool) float32 {
	t.Helper()
	tt := partTester(t, s, func() {
		s.trackList(key, tracks, trackListOptions{album: true})
	}, 900, 300)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("Cached album"); ok != cachedBuilt {
		t.Fatalf("the cached row built: %v, want %v", ok, cachedBuilt)
	}
	r, ok := tt.Find("First album")
	if !ok {
		t.Fatal("the first row's album isn't shown")
	}
	return r.X
}

// TestMarkColumnFromTheWholeList lists 300 tracks with nothing downloaded,
// of which only the 201st is in the offline cache (#1370): at the top, far
// from that row, the list keeps the mark column already, where a list
// whose cached row is near the view keeps it, so the columns don't move
// as it scrolls there; a list with none cached keeps none.
func TestMarkColumnFromTheWholeList(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))

	near := firstAlbumX(t, s, "near", markRoomList(1), true)
	none := firstAlbumX(t, s, "none", markRoomList(-1), false)
	if near >= none {
		t.Fatalf("a list whose cached row is in view kept no mark column: album at %v, as with none cached (%v)", near, none)
	}
	if far := firstAlbumX(t, s, "far", markRoomList(200), false); far != near {
		t.Errorf("a list whose only cached row is far from the view has its album at %v, not at %v as when that row is near", far, near)
	}
	if again := firstAlbumX(t, s, "none", markRoomList(-1), false); again != none {
		t.Errorf("a list with none cached moved its album column, %v then %v", none, again)
	}
}

// TestMarkColumnAnswerRefreshes draws a list whose 201st song isn't cached,
// then caches it (#1370): the list, under the same key, takes the mark
// column; with 5.1 on, a stereo copy is no copy of what plays, and the
// column goes again.
func TestMarkColumnAnswerRefreshes(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	// Another song keeps the cache from being empty, which needs no look.
	c.Put("eeeeeeeeeee", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "other track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("eeeeeeeeeee")
	}))

	none := firstAlbumX(t, s, "none", markRoomList(-1), false)
	list := markRoomList(200)
	if before := firstAlbumX(t, s, "far", list, false); before != none {
		t.Fatalf("a list with none of its songs cached has its album at %v, not at %v", before, none)
	}

	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	if after := firstAlbumX(t, s, "far", list, false); after >= none {
		t.Errorf("a list whose 201st song came to be cached kept no mark column: album at %v, as with none cached (%v)", after, none)
	}

	s.setPref(func(st *settings.Settings) { st.Surround = true })
	if surround := firstAlbumX(t, s, "far", list, false); surround != none {
		t.Errorf("with 5.1 on, a list whose only cached copy is stereo kept the mark column: album at %v, not %v", surround, none)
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
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	s.setPref(func(st *settings.Settings) { st.Surround = true })

	playing := testTrack("yt:ccccccccccc", "Playing", "Artist", "Playing album", media.SourceYouTube)
	other := testTrack("yt:ddddddddddd", "Other", "Artist", "Other album", media.SourceYouTube)
	list := []media.Track{playing, other}
	// The song just started: the player doesn't know its source yet.
	s.setPlay(player.State{Queue: []player.Item{{UID: "1", Track: playing}}, Index: 0})
	tt := partTester(t, s, func() {
		s.trackList("list", list, trackListOptions{album: true})
	}, 900, 300)
	redraw(s)
	tt.Frame()
	before, ok := tt.Find("Playing album")
	if !ok {
		t.Fatal("the playing row's album isn't shown")
	}

	s.editPlay(func(st *player.State) {
		st.Source = &player.Source{Mode: player.ModeStream, URL: "http://stream.localhost/yt/ccccccccccc", Track: playing}
	})
	redraw(s)
	tt.Frame()
	a, ok := tt.Find("Playing album")
	b, ok2 := tt.Find("Other album")
	if !ok || !ok2 {
		t.Fatal("the rows' albums aren't shown")
	}
	// The column takes its room from the title's, before the album's.
	if a.X >= before.X {
		t.Errorf("the playing row took no mark once its source came: album at %v, as before (%v)", a.X, before.X)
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
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	tracks := make([]media.Track, 10)
	for i := range tracks {
		tracks[i] = testTrack(fmt.Sprintf("yt:%011d", i), "Song "+count(i), "Artist", "Album "+count(i), media.SourceYouTube)
	}
	shown := tracks
	tt := partTester(t, s, func() {
		s.trackList("top", shown, trackListOptions{album: true})
	}, 900, 600)
	redraw(s)
	tt.Frame()
	before, ok := tt.Find("Album 0")
	if !ok {
		t.Fatal("the first row's album isn't shown")
	}

	// The list reloads, into a new slice, as callers that build it each
	// frame do, with another song in its middle.
	shown = slices.Clone(tracks)
	shown[5] = testTrack("yt:ccccccccccc", "Cached song", "Artist", "Cached album", media.SourceYouTube)
	s.layout.Set(s.layout.Peek() + 1)
	redraw(s)
	after, ok := tt.Find("Album 0")
	if !ok {
		t.Fatal("the first row's album isn't shown")
	}
	if after.X >= before.X {
		t.Errorf("a list that came to hold a cached song in its middle kept no mark column: album at %v, as before (%v)", after.X, before.X)
	}
}

// TestMarkColumnKeptAcrossSongs draws a long list, then plays a song it
// doesn't have (#1370): the list's kept answer stands, and no row is
// looked up again. The answer kept is set to true by hand, which no look
// would give, to tell a kept answer from a new one.
func TestMarkColumnKeptAcrossSongs(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	// Another song keeps the cache from being empty, which needs no look.
	c.Put("eeeeeeeeeee", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "other track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("eeeeeeeeeee")
	}))
	list := markRoomList(-1)
	none := firstAlbumX(t, s, "long", list, false)
	at := s.pagePath + " long"
	kept, ok := s.markRooms[at]
	if !ok || kept.room {
		t.Fatalf("the list's answer kept is %+v, %v; want one without room", kept, ok)
	}
	kept.room = true
	s.markRooms[at] = kept

	elsewhere := testTrack("yt:eeeeeeeeeee", "Elsewhere", "Artist", "Elsewhere album", media.SourceYouTube)
	s.setPlay(player.State{Queue: []player.Item{{UID: "1", Track: elsewhere}}, Index: 0})
	if x := firstAlbumX(t, s, "long", list, false); x >= none {
		t.Errorf("a new song looked the list up again: album at %v, as with no column (%v)", x, none)
	}
	if s.markRooms[at] != kept {
		t.Errorf("a new song changed the list's kept answer: %+v, want %+v", s.markRooms[at], kept)
	}
}

// TestMarkColumnWhenMatchesChange draws a list of Spotify songs, one of
// whose recordings is cached, as matches.json keeps it (#1370), then drops
// that match, as the song menu's item that finds another match does: the
// matches change with no change to the cache, and the list looks again and
// lets the column go. Matches learned, as saving the list to YouTube Music
// learns them, move the same version the other way.
func TestMarkColumnWhenMatchesChange(t *testing.T) {
	s := newTestShellOf(t, func(o *app.Options) {
		found := `{"spotify:cached": {"id": "yt:ccccccccccc", "source": "youtube", "title": "Cached"}}`
		if err := os.WriteFile(filepath.Join(o.CacheDir, "matches.json"), []byte(found), 0o644); err != nil {
			t.Fatal(err)
		}
	})
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	list := markRoomList(-1)
	for i := range list {
		list[i].ID = fmt.Sprintf("spotify:%011d", i)
		list[i].Source = media.SourceSpotify
	}
	list[200] = testTrack("spotify:cached", "Cached song", "Artist", "Cached album", media.SourceSpotify)
	none := firstAlbumX(t, s, "none", markRoomList(-1), false)
	if marked := firstAlbumX(t, s, "spotify", list, false); marked >= none {
		t.Fatalf("a list with a matched, cached song kept no mark column: album at %v, as with none (%v)", marked, none)
	}

	if err := s.svc.Player.ForgetMatch("spotify:cached"); err != nil {
		t.Fatal(err)
	}
	if x := firstAlbumX(t, s, "spotify", list, false); x != none {
		t.Errorf("a list whose only cached song lost its match kept the mark column: album at %v, want %v", x, none)
	}
}

// TestMarkColumnPlayingElsewhere plays a cached song that a list doesn't
// hold (#1370): the playing song's mark counts only in the lists that show
// it, so a list with none of its rows cached keeps no column.
func TestMarkColumnPlayingElsewhere(t *testing.T) {
	s := newTestShell(t)
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	none := firstAlbumX(t, s, "none", markRoomList(-1), false)

	playing := testTrack("yt:ccccccccccc", "Playing", "Artist", "Playing album", media.SourceYouTube)
	s.setPlay(player.State{Queue: []player.Item{{UID: "1", Track: playing}}, Index: 0,
		Source: &player.Source{Mode: player.ModeStream, URL: "http://stream.localhost/yt/ccccccccccc", Track: playing}})
	if !s.hasOfflineMark(playing, s.playingSource(playing)) {
		t.Fatal("the playing song has no mark")
	}
	if x := firstAlbumX(t, s, "other", markRoomList(-1), false); x != none {
		t.Errorf("a list without the playing song took the mark column for it: album at %v, want %v", x, none)
	}
}

// TestMarkColumnWhenSourcesChange lists a plugin's song whose recording is
// cached, as matches.json keeps it (#1370): while its plugin's source
// isn't there, the song doesn't play from the recording, and the list
// keeps no column; once the source comes, the same list, with the cache
// as it was, takes the column.
func TestMarkColumnWhenSourcesChange(t *testing.T) {
	seaside := seasideSource()
	song := media.ID(seaside.Source(), "t1")
	s := newTestShellOf(t, func(o *app.Options) {
		found, err := json.Marshal(map[string]media.Track{song: {ID: "yt:ccccccccccc", Source: media.SourceYouTube, Title: "Cached"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(o.CacheDir, "matches.json"), found, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	list := markRoomList(-1)
	list[200] = testTrack(song, "Cached song", "Artist", "Cached album", seaside.Source())
	none := firstAlbumX(t, s, "none", markRoomList(-1), false)
	if x := firstAlbumX(t, s, "plugin", list, false); x != none {
		t.Fatalf("without its plugin's source, a list with its song took the mark column: album at %v, want %v", x, none)
	}

	s.a.AddMusicSource(seaside)
	if x := firstAlbumX(t, s, "plugin", list, false); x >= none {
		t.Errorf("a plugin's source that came left its song's list without the mark column: album at %v, as with none (%v)", x, none)
	}
}

// TestMarksFollowTheConnection draws again the marks of the rows shown, and the
// room they take, as the connection turns metered, over which some copies the
// cache keeps play that don't elsewhere (#1620). Here a plugin's source, which
// came with no word to the window, changes which play.
func TestMarksFollowTheConnection(t *testing.T) {
	seaside := seasideSource()
	song := media.ID(seaside.Source(), "t1")
	s := newTestShellOf(t, func(o *app.Options) {
		found, err := json.Marshal(map[string]media.Track{song: {ID: "yt:ccccccccccc", Source: media.SourceYouTube, Title: "Cached"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(o.CacheDir, "matches.json"), found, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	c := stream.NewCache(t.TempDir(), 1<<20)
	t.Cleanup(c.Close)
	c.Put("ccccccccccc", "audio/webm", []byte("audio"))
	setCache(s, waitLocalCache(t, c, "cached track", func(snap *stream.CacheSnapshot) bool {
		return snap.Has("ccccccccccc")
	}))
	// Its row is near, beside one marked already, and far from the rows shown.
	theirs := testTrack(song, "Theirs", "Artist", "Their album", seaside.Source())
	near, far := markRoomList(1), markRoomList(-1)
	near[2], far[200] = theirs, theirs
	shows := func(key string, list []media.Track) *ui.Tester {
		return partTester(t, s, func() { s.trackList(key, list, trackListOptions{album: true}) }, 900, 300)
	}
	marks, room := shows("near", near), shows("far", far)
	// read counts the rows whose name says the mark, to a screen reader.
	seen := func() (marked, read int, albumX float32) {
		t.Helper()
		marks.Frame()
		room.Frame()
		for _, text := range marks.Texts() {
			if text == locales.DownloadsMarkCached() {
				marked++
			}
		}
		for _, a := range marks.AccessAll() {
			if a.Role == ui.RoleListItem && strings.Contains(a.Name, locales.DownloadsMarkCached()) {
				read++
			}
		}
		r, ok := room.Find("First album")
		if !ok {
			t.Fatal("the first row's album isn't shown")
		}
		return marked, read, r.X
	}
	_, _, none := seen()
	s.a.AddMusicSource(seaside)
	if n, read, x := seen(); n != 1 || read != 1 || x != none {
		t.Fatalf("before the connection changed, %d rows are marked, %d read so, and the album is at %v, not %v", n, read, x, none)
	}
	s.metered.Set(true)
	if n, read, x := seen(); n != 2 || read != 2 || x >= none {
		t.Errorf("%d rows are marked, and %d read so, not 2; the album is at %v, as with no column at %v", n, read, x, none)
	}
}
