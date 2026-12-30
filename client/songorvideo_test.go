package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// songAndVideo are a song of YouTube Music and its official music video.
func songAndVideo() (song, video media.Track) {
	video = musicVideo()
	song = testTrack("yt:sOng0000001", video.Title, "Laila Ayu", "Pantura", media.SourceYouTube)
	return song, video
}

// pairShell is a shell whose app found, a moment ago, the song of each video
// and the video of each song of found, by ID: nil for none. Each of set sets
// the app's options.
func pairShell(t *testing.T, found map[string]*media.Track, set ...func(o *app.Options)) *shell {
	t.Helper()
	songs, videos := map[string]any{}, map[string]any{}
	for id, other := range found {
		kept := map[string]any{"at": time.Now().Unix(), "rule": 1}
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
		for _, f := range set {
			f(o)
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

// coverPlaces are where the switch between a song and its video is.
const (
	onPage       = "the page"
	inFullPlayer = "the full-screen player"
	inSheet      = "a phone's sheet"
)

// coverShell plays song at place, w wide in a phone's sheet, where the picture
// of its video can show: over the song too, with Show the music video of songs
// as songs is.
func coverShell(t *testing.T, place string, w float32, songs bool, found map[string]*media.Track, set ...func(o *app.Options)) (*shell, *ui.Tester) {
	t.Helper()
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = place == inSheet
	song, video := songAndVideo()
	s := pairShell(t, found, set...)
	prefs := s.svc.Preferences.Get()
	prefs.SongVideos = songs
	if _, err := s.svc.Preferences.Set(prefs); err != nil {
		t.Fatal(err)
	}
	s.refresh()
	s.video.view = (*mygo.WebView)(nil)
	s.video.families = []string{"vp9"}
	if songs {
		s.loads[songVideoKey(song.ID)] = &loaded[app.SongVideo]{done: true, value: app.SongVideo{Video: video, Speed: 1}}
	}
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	h := 1000
	if onPhone {
		h = 844
	}
	tt := testerOf(t, s, int(w), h)
	drain(s)
	// Found before the place shows, which asks for it at once: without a
	// network, a refusal would keep the picture from showing.
	pw, ph := s.videoPixels(video, videoAsk{full: place == inFullPlayer})
	s.loads[videoKey(video.ID, 0, pw, ph)] = &loaded[app.VideoSource]{done: true,
		value: app.VideoSource{Src: "stream://localhost/video/x?itag=243", MimeType: `video/webm; codecs="vp9"`, Width: 640, Height: 360}}
	switch place {
	case onPage:
		show(s, tt, "/now-playing")
	case inFullPlayer:
		s.openFullPlayer()
	default:
		show(s, tt, "/")
		s.openNowSheet()
	}
	drain(s)
	settle(tt)
	return s, tt
}

// showsPicture checks that the picture of the video shows, or that it doesn't.
func showsPicture(t *testing.T, s *shell, tt *ui.Tester, when string, picture bool) {
	t.Helper()
	drain(s)
	tt.Frame()
	_, video := songAndVideo()
	if _, ok := tt.Find("Music video: " + video.Title); ok != picture {
		t.Errorf("%s: the picture shows: %v", when, ok)
	}
}

// keepsCover waits for the file in the cache folder dir to keep the user's
// choice of the cover of the song id, for the next time it plays.
func keepsCover(t *testing.T, s *shell, tt *ui.Tester, dir, id string) {
	t.Helper()
	until(t, s, tt, "the choice of the cover to be kept", func() bool {
		data, err := os.ReadFile(filepath.Join(dir, "song-videos.json"))
		var kept map[string]struct{ Hidden bool }
		return err == nil && json.Unmarshal(data, &kept) == nil && kept[id].Hidden
	})
}

// TestSongOrVideoCover shows the video's picture while the switch is on Video,
// and the song's cover once it is on Song again (#1856), wherever the switch
// is: with Show the music video of songs on too, whose picture the song may
// have shown before. The picture's own button gives that back.
func TestSongOrVideoCover(t *testing.T) {
	song, video := songAndVideo()
	for _, place := range []string{onPage, inFullPlayer, inSheet} {
		for _, songs := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, songs' videos %v", place, songs), func(t *testing.T) {
				w, dir := float32(1600), ""
				if place == inSheet {
					w = 390
				}
				s, tt := coverShell(t, place, w, songs, map[string]*media.Track{song.ID: &video}, func(o *app.Options) { dir = o.CacheDir })
				showsPicture(t, s, tt, "at first", songs)
				click(t, s, tt, "video")
				playsTrack(t, s, video.ID)
				switchOn(t, s, tt, "video")
				showsPicture(t, s, tt, "on Video", true)
				click(t, s, tt, "song")
				playsTrack(t, s, song.ID)
				switchOn(t, s, tt, "song")
				showsPicture(t, s, tt, "on Song again", false)
				if songs {
					keepsCover(t, s, tt, dir, song.ID)
					click(t, s, tt, "Show the video")
					showsPicture(t, s, tt, "asked for the picture", true)
				}
			})
		}
	}
}

// TestSongOrVideoCoverCommand gives the song its cover too when the command
// hides the video of music videos (#1856).
func TestSongOrVideoCoverCommand(t *testing.T) {
	song, video := songAndVideo()
	dir := ""
	s, tt := coverShell(t, onPage, 1600, true, map[string]*media.Track{song.ID: &video}, func(o *app.Options) { dir = o.CacheDir })
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
	switchOn(t, s, tt, "video")
	runCommand(t, s, tt, "view.video")
	playsTrack(t, s, song.ID)
	switchOn(t, s, tt, "song")
	showsPicture(t, s, tt, "after the command", false)
	keepsCover(t, s, tt, dir, song.ID)
}

// TestSongOrVideoCoverAtOnce shows the song's cover when Song is chosen while
// Video still looks for the video (#1856).
func TestSongOrVideoCoverAtOnce(t *testing.T) {
	s, tt := coverShell(t, onPage, 1600, true, nil)
	showsPicture(t, s, tt, "at first", true)
	click(t, s, tt, "video")
	click(t, s, tt, "song")
	switchOn(t, s, tt, "song")
	showsPicture(t, s, tt, "on Song again", false)
}

// TestSheetButtonsFit keeps every button of a phone's now playing sheet on its
// screen, however narrow, with all that can stand in their row: the picture's
// own, a device to cast to, Spotify's devices and a sleep timer.
func TestSheetButtonsFit(t *testing.T) {
	song, video := songAndVideo()
	for _, w := range []float32{320, 360, 390, 412} {
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			s, tt := coverShell(t, inSheet, w, true, map[string]*media.Track{song.ID: &video}, func(o *app.Options) {
				o.CastBrowse = func(context.Context) ([]cast.Device, error) {
					return []cast.Device{{ID: "tv", Name: "Living Room TV", Model: "Chromecast", Host: "192.0.2.1", Port: 8009}}, nil
				}
			})
			s.set.SpotifyPlayback = settings.SpotifyPlaybackConnect
			s.save()
			s.svc.Player.FindCastDevices()
			until(t, s, tt, "the cast device", func() bool { return len(s.svc.Player.CastDevices()) > 0 })
			s.p.StartSleep(player.SleepTimer{Mode: player.SleepMinutes, N: 50})
			s.settle(t, func(st player.State) bool { return st.Sleep != nil })
			drain(s)
			settle(tt)
			for _, label := range []string{locales.CastToDevice(), locales.PlayerDevices(), locales.VideoShowCover(), locales.VideoLyricsOnVideo(), locales.LyricsFullScreen()} {
				if b, ok := tt.AccessNamed(label); !ok {
					t.Errorf("no %q", label)
				} else if b.UnclippedBounds.X < 0 || b.UnclippedBounds.X+b.UnclippedBounds.W > w {
					t.Errorf("%q is at %v", label, b.UnclippedBounds)
				}
			}
		})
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
