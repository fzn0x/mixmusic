package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/libsearch"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestAlbumDownloadedAsVideos opens an album whose download holds the music
// videos that its page had in the place of its songs (#1833): it shows and
// plays those, and downloads no songs beside them, also where the page
// loaded before the download was there, as that of a folder that was away.
// With the download removed, the page has the songs, and downloads them; a
// video downloaded for itself then changes nothing.
func TestAlbumDownloadedAsVideos(t *testing.T) {
	const id = "album:al-1"
	album := media.Album{ID: "al-1", Title: "Night Drives", Source: media.SourceYouTube, Videos: map[string]media.Track{}}
	var songs, clips []string
	var videos []media.Track
	for i, title := range []string{"Neon Orchard", "Glass Harbor"} {
		song := testTrack("yt:ssssssssss"+count(i), title, "Made-up Band", album.Title, media.SourceYouTube)
		video := song
		video.ID, video.Video, video.VideoType = "yt:vvvvvvvvvv"+count(i), true, media.VideoOfficial
		album.Tracks, album.Videos[song.ID] = append(album.Tracks, song), video
		videos, songs, clips = append(videos, video), append(songs, song.ID), append(clips, video.ID)
	}
	s := newTestShell(t)
	// Saved in the library too, whose search finds its tracks.
	s.loads["youtube:albums"] = &loaded[[]media.Album]{done: true, answers: 1, value: []media.Album{{ID: album.ID, Title: album.Title, Source: album.Source}}}
	s.loads[id] = &loaded[media.Album]{done: true, answers: 1, value: album}
	tt := testerOf(t, s, 1280, 844)
	show(s, tt, "/album/al-1")
	holds := func(when string, want []string) {
		t.Helper()
		redraw(s)
		tt.Frame()
		if c, _ := s.kept.Collection(id); !slices.Equal(c.Tracks, want) {
			t.Errorf("%s, the album's download lists %q, want %q", when, c.Tracks, want)
		}
		s.syncLibrary()
		if hits, _ := s.library.idx.Tracks(libsearch.Query{Text: "orchard"}); len(hits) != 1 || hits[0].Track.ID != want[0] {
			t.Errorf("%s, the library's search finds %+v, want %s", when, hits, want[0])
		}
	}
	plays := func(when, want string) {
		t.Helper()
		s.settle(t, func(st player.State) bool {
			e, ok := st.Current()
			return ok && e.Track.ID == want
		})
		if e, _ := s.p.State().Current(); e.Track.ID != want {
			t.Errorf("%s, the page plays %s, want %s", when, e.Track.ID, want)
		}
	}
	click(t, s, tt, "play")
	plays("not downloaded", songs[0])

	col := downloads.Collection{ID: id, Kind: "album", Title: album.Title, Source: album.Source}
	s.svc.Downloads.AddCollection(col, videos)
	holds("downloaded as videos", clips)
	if a, b := s.albumTracks(album), s.albumTracks(album); &a[0] != &b[0] {
		t.Error("the page's tracks are another slice each time, as another answer")
	}
	click(t, s, tt, "play")
	plays("downloaded as videos", clips[0])
	s.p.Next()
	plays("on the next track", clips[1])
	s.playAlbum("al-1")
	plays("downloaded as videos, from its tile", clips[0])

	s.svc.Downloads.RemoveCollection(id)
	drain(s)
	tt.Frame()
	click(t, s, tt, "download")
	holds("downloaded again", songs)
	s.svc.Downloads.RemoveCollection(id)
	s.svc.Downloads.AddCollection(col, videos[:1])
	drain(s)
	s.downloadAlbumOf(album)
	holds("half as videos, the rest from its tile", []string{clips[0], songs[1]})

	// Each of its downloads removed, none is left to keep the video.
	s.svc.Downloads.Remove(clips[0], songs[1])
	drain(s)
	tt.Frame()
	click(t, s, tt, "download")
	holds("downloaded once more", songs)
	s.svc.Downloads.Add(videos[:1])
	holds("with a video downloaded for itself", songs)
	click(t, s, tt, "play")
	plays("with a video downloaded for itself", songs[0])
}
