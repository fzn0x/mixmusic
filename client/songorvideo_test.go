package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// songAndVideo are a song of YouTube Music and its official music video.
func songAndVideo() (song, video media.Track) {
	video = musicVideo()
	song = testTrack("yt:sOng0000001", video.Title, "Laila Ayu", "Pantura", media.SourceYouTube)
	return song, video
}

// pairShell is a shell whose app found, a moment ago, the song of each video
// and the video of each song of found, by ID: nil for none.
func pairShell(t *testing.T, found map[string]*media.Track) *shell {
	t.Helper()
	songs, videos := map[string]any{}, map[string]any{}
	for id, other := range found {
		kept := map[string]any{"at": time.Now().Unix()}
		switch {
		case other == nil:
		case other.Video:
			kept["video"] = other
		default:
			kept["song"] = other
		}
		songs[id], videos[id] = kept, kept
	}
	s := newTestShellOf(t, func(o *app.Options) {
		for name, pairs := range map[string]any{"video-songs.json": videos, "song-videos.json": songs} {
			data, err := json.Marshal(pairs)
			if err == nil {
				err = os.WriteFile(filepath.Join(o.CacheDir, name), data, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	})
	s.panel.Set("")
	return s
}

// playsTrack waits for the track id to play.
func playsTrack(t *testing.T, s *shell, id string) {
	t.Helper()
	s.settle(t, func(st player.State) bool {
		cur, ok := st.Current()
		return ok && cur.Track.ID == id && st.Playing && st.Source != nil
	})
}

// swapShell plays track on the now playing page of a pairShell.
func swapShell(t *testing.T, track media.Track, found map[string]*media.Track) (*shell, *ui.Tester) {
	t.Helper()
	s := pairShell(t, found)
	s.p.PlayTracks([]media.Track{track}, 0)
	playsTrack(t, s, track.ID)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	return s, tt
}

// switchOn waits for the switch to show choice, "song" or "video".
func switchOn(t *testing.T, s *shell, tt *ui.Tester, choice string) {
	t.Helper()
	until(t, s, tt, "the switch on "+choice, func() bool { return tt.Checked(choice) })
}

// TestSongOrVideo swaps a song for its official music video and back by the
// switch of the now playing page, and leaves the setting as the switch is.
func TestSongOrVideo(t *testing.T) {
	song, video := songAndVideo()
	s, tt := swapShell(t, song, map[string]*media.Track{song.ID: &video})
	if a, ok := tt.AccessByRole(ui.RoleRadioGroup, "Song or music video"); !ok {
		t.Fatalf("no switch on the page: %q", tt.Texts())
	} else if a.Name != "Song or music video" {
		t.Errorf("the switch reads %q", a.Name)
	}
	switchOn(t, s, tt, "song")

	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	switchOn(t, s, tt, "video")
	if !s.svc.Preferences.Get().MusicVideos {
		t.Error("the settings don't show the pictures of music videos")
	}
	if cur, _ := s.p.State().Current(); cur.Other == nil || cur.Other.ID != song.ID {
		t.Errorf("the entry keeps %+v", cur.Other)
	}

	click(t, s, tt, "song")
	playsTrack(t, s, song.ID)
	switchOn(t, s, tt, "song")
	if s.svc.Preferences.Get().MusicVideos {
		t.Error("the settings still show the pictures of music videos")
	}
}

// TestSongOrVideoNone plays on where YouTube Music has no other recording, and
// says so: the song as it is, the video with its cover.
func TestSongOrVideoNone(t *testing.T) {
	song, video := songAndVideo()
	s, tt := swapShell(t, song, map[string]*media.Track{song.ID: nil})
	click(t, s, tt, "video")
	until(t, s, tt, "the notice", func() bool { return tt.HasText("YouTube Music has no official video of this song") })
	switchOn(t, s, tt, "song")
	if s.svc.Preferences.Get().MusicVideos {
		t.Error("a song without a video turned the setting on")
	}

	s, tt = swapShell(t, video, map[string]*media.Track{video.ID: nil})
	s.toggleVideos()
	drain(s)
	switchOn(t, s, tt, "video")
	click(t, s, tt, "song")
	until(t, s, tt, "the notice", func() bool { return tt.HasText("YouTube Music has no song of this video") })
	switchOn(t, s, tt, "song")
	if cur, _ := s.p.State().Current(); cur.Track.ID != video.ID || s.svc.Preferences.Get().MusicVideos {
		t.Errorf("%s plays, with the pictures %v", cur.Track.ID, s.svc.Preferences.Get().MusicVideos)
	}
}

// TestSongOrVideoNotFound keeps what plays and the switch when YouTube Music
// doesn't answer, and says so.
func TestSongOrVideoNotFound(t *testing.T) {
	song, _ := songAndVideo()
	s, tt := swapShell(t, song, nil)
	click(t, s, tt, "video")
	until(t, s, tt, "the notice", func() bool {
		return tt.HasText("YouTube Music didn't answer. Check your connection, and try again.")
	})
	switchOn(t, s, tt, "song")
	if cur, _ := s.p.State().Current(); cur.Track.ID != song.ID || s.svc.Preferences.Get().MusicVideos {
		t.Errorf("%s plays, with the pictures %v", cur.Track.ID, s.svc.Preferences.Get().MusicVideos)
	}
}

// TestSongOrVideoShown shows the switch for a song and an official video of
// YouTube Music alone: an upload keeps the picture's own button, and what
// Spotify or this computer plays has neither.
func TestSongOrVideoShown(t *testing.T) {
	song, video := songAndVideo()
	upload := video
	upload.ID, upload.VideoType = "yt:uPload00001", "MUSIC_VIDEO_TYPE_UGC"
	spotify := song
	spotify.ID, spotify.Source = "spotify:4uLU6hMCjMI75M1A2tKUQC", media.SourceSpotify
	for _, tr := range []struct {
		track          media.Track
		switches, icon bool
	}{{song, true, false}, {video, true, false}, {upload, false, true}, {spotify, false, false}} {
		s, tt, _, _ := videoShell(t, tr.track)
		drain(s)
		tt.Frame()
		if _, ok := tt.Find("Song or music video"); ok != tr.switches {
			t.Errorf("%s has the switch: %v", tr.track.ID, ok)
		}
		if _, ok := tt.Find("Show the cover"); ok != tr.icon {
			t.Errorf("%s has the picture's button: %v", tr.track.ID, ok)
		}
	}
}

// TestSongOrVideoPlayers has the switch in the full-screen player and in a
// phone's now playing sheet too.
func TestSongOrVideoPlayers(t *testing.T) {
	song, video := songAndVideo()
	s, tt := swapShell(t, song, map[string]*media.Track{song.ID: &video})
	s.openFullPlayer()
	drain(s)
	settle(tt)
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	switchOn(t, s, tt, "video")

	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s = pairShell(t, map[string]*media.Track{song.ID: &video})
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	tt = testerOf(t, s, 390, 844)
	show(s, tt, "/")
	s.openNowSheet()
	drain(s)
	settle(tt)
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	switchOn(t, s, tt, "video")
}

// TestSongOrVideoCover shows the video's picture while the switch is on Video,
// and the song's cover once it is on Song again (#1856), wherever the switch
// is: with Show the music video of songs on too, whose picture the song may
// have shown before. The picture's own button gives that back.
func TestSongOrVideoCover(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	song, video := songAndVideo()
	for _, tr := range []struct {
		place string
		songs bool
	}{{"the page", false}, {"the page", true}, {"the full-screen player", false}, {"the full-screen player", true}, {"a phone's sheet", false}, {"a phone's sheet", true}} {
		onPhone = tr.place == "a phone's sheet"
		s := pairShell(t, map[string]*media.Track{song.ID: &video})
		set := s.svc.Preferences.Get()
		set.SongVideos = tr.songs
		if _, err := s.svc.Preferences.Set(set); err != nil {
			t.Fatal(err)
		}
		s.refresh()
		s.video.view = (*mygo.WebView)(nil)
		s.video.families = []string{"vp9"}
		if tr.songs {
			s.loads[songVideoKey(song.ID)] = &loaded[app.SongVideo]{done: true, value: app.SongVideo{Video: video, Speed: 1}}
		}
		s.p.PlayTracks([]media.Track{song}, 0)
		playsTrack(t, s, song.ID)
		w, h := 1600, 1000
		if onPhone {
			w, h = 390, 844
		}
		tt := testerOf(t, s, w, h)
		drain(s)
		switch tr.place {
		case "the page":
			show(s, tt, "/now-playing")
		case "the full-screen player":
			s.openFullPlayer()
		default:
			show(s, tt, "/")
			s.openNowSheet()
		}
		pw, ph := s.videoPixels(video, videoAsk{full: s.full.open})
		s.loads[videoKey(video.ID, 0, pw, ph)] = &loaded[app.VideoSource]{done: true,
			value: app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360}}
		drain(s)
		settle(tt)
		shows := func(when string, picture bool) {
			t.Helper()
			drain(s)
			tt.Frame()
			if _, ok := tt.Find("Music video: " + song.Title); ok != picture {
				t.Errorf("%s, songs' videos %v, %s: the picture shows: %v", tr.place, tr.songs, when, ok)
			}
		}
		shows("at first", tr.songs)
		click(t, s, tt, "video")
		playsTrack(t, s, video.ID)
		switchOn(t, s, tt, "video")
		shows("on Video", true)
		click(t, s, tt, "song")
		playsTrack(t, s, song.ID)
		switchOn(t, s, tt, "song")
		shows("on Song again", false)
		if tr.songs && tr.place == "the page" {
			click(t, s, tt, "Show the video")
			shows("asked for the picture", true)
		}
	}
}

// TestSongOrVideoRows marks the row of a video as the one that plays while its
// song does, and plays and pauses it.
func TestSongOrVideoRows(t *testing.T) {
	song, video := songAndVideo()
	s := pairShell(t, map[string]*media.Track{song.ID: &video})
	s.p.PlayTracks([]media.Track{video}, 0)
	playsTrack(t, s, video.ID)
	cur, _ := s.p.State().Current()
	s.p.PlayAs(cur.UID, song)
	playsTrack(t, s, song.ID)
	tt := partTester(t, s, func() {
		s.trackList("list", []media.Track{video, testTracks[1]}, trackListOptions{})
	}, 900, 300)
	drain(s)
	settle(tt)
	for title, plays := range map[string]bool{video.Title: true, testTracks[1].Title: false} {
		focusRow(t, s, tt, title)
		if row := focusSays(t, tt); strings.Contains(row, "Playing") != plays {
			t.Errorf("the row of %s reads %q", title, row)
		}
	}
	// Enter on it pauses the song, rather than play the video.
	focusRow(t, s, tt, video.Title)
	tt.Key(0, ui.KeyEnter)
	s.settle(t, func(st player.State) bool { return !st.Playing })
	if cur, _ := s.p.State().Current(); cur.Track.ID != song.ID {
		t.Errorf("%s is current", cur.Track.ID)
	}
}
