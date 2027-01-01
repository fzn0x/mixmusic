package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/cast"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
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
	return pairShellWith(t, func(a *app.App) player.Services { return testPlayer{a: a} }, found, set...)
}

// pairShellWith is pairShell whose player has the services svc makes of the app.
func pairShellWith(t *testing.T, svc func(a *app.App) player.Services, found map[string]*media.Track, set ...func(o *app.Options)) *shell {
	t.Helper()
	songs, videos := map[string]any{}, map[string]any{}
	for id, other := range found {
		kept := map[string]any{"at": time.Now().Unix(), "rule": app.PairsRule}
		switch {
		case other == nil:
		case other.Video:
			kept["video"] = other
		default:
			kept["song"] = other
		}
		songs[id], videos[id] = kept, kept
	}
	s := newTestShellWith(t, func(o *app.Options) {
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
	}, svc, player.Saved{})
	s.panel.Set("")
	return s
}

// songsPlayer is a testPlayer that plays an official video as the song the app
// knows of it while the settings hide the videos, as the app's player does.
type songsPlayer struct{ testPlayer }

func (p songsPlayer) KnownSong(video media.Track) (*media.Track, bool) {
	song, err := p.a.Services().Player.OtherOf(context.Background(), video)
	if err != nil {
		return nil, true
	}
	return &song, true
}

func (p songsPlayer) SongOf(_ context.Context, video media.Track) *media.Track {
	song, _ := p.KnownSong(video)
	return song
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
	// Known to have none, Video is greyed: it says why, and a click does
	// nothing (#1861).
	until(t, s, tt, "Video greyed", func() bool { return videoRadio(t, tt).Disabled })
	if a := videoRadio(t, tt); a.Description != "No official video of this song was found" {
		t.Fatalf("Video says %q, not why", a.Description)
	}
	if err := tt.Click("video"); err != nil {
		t.Fatal(err)
	}
	s.settle(t, nil)
	tt.Frame()
	switchOn(t, s, tt, "song")
	if s.svc.Preferences.Get().MusicVideos || tt.HasText("No official video of this song was found") {
		t.Error("a song without a video turned the setting on, or was looked for")
	}
	if a, ok := tt.AccessByRole(ui.RoleRadio, "song"); !ok || a.Disabled {
		t.Errorf("Song is greyed: %+v", a)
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

// heldLooks holds what the switch and the pages ask from now on, until answer
// lets it through and waits for it. The next drain hands it to the window.
func heldLooks(t *testing.T) (answer func()) {
	var held []func()
	was := startLoad
	startLoad = func(ask func()) { held = append(held, ask) }
	t.Cleanup(func() { startLoad = was })
	return func() {
		startLoad = was
		var asks sync.WaitGroup
		for _, ask := range held {
			asks.Go(ask)
		}
		asks.Wait()
	}
}

// switchPlays checks that the track id still plays, with the switch on choice.
func switchPlays(t *testing.T, s *shell, tt *ui.Tester, id, choice string) {
	t.Helper()
	s.settle(t, nil)
	switchOn(t, s, tt, choice)
	if cur, _ := s.p.State().Current(); cur.Track.ID != id {
		t.Errorf("%s plays, not %s", cur.Track.ID, id)
	}
}

// TestSongOrVideoLooks keeps the switch where it was put while YouTube Music is
// asked, though the page is made again meanwhile, and until the answer alone.
func TestSongOrVideoLooks(t *testing.T) {
	song, video := songAndVideo()
	s, tt := swapShell(t, song, map[string]*media.Track{song.ID: &video})
	answer := heldLooks(t)
	click(t, s, tt, "video")
	redraw(s)
	switchPlays(t, s, tt, song.ID, "video")
	answer()
	playsTrack(t, s, video.ID)
	switchOn(t, s, tt, "video")

	s, tt = swapShell(t, song, nil)
	answer = heldLooks(t)
	click(t, s, tt, "video")
	redraw(s)
	switchPlays(t, s, tt, song.ID, "video")
	answer()
	switchPlays(t, s, tt, song.ID, "song")
	if !tt.HasText("YouTube Music didn't answer. Check your connection, and try again.") {
		t.Errorf("no notice: %q", tt.Texts())
	}
}

// TestSongOrVideoLooksSkipped has the switch of each entry on its own while it
// looks for the video of one, whose answer counts for nothing once another
// plays.
func TestSongOrVideoLooksSkipped(t *testing.T) {
	song, video := songAndVideo()
	next := testTrack("yt:sOng0000002", "Kopi dangdut", "Laila Ayu", "Pantura", media.SourceYouTube)
	s, tt := swapShell(t, song, map[string]*media.Track{song.ID: &video})
	s.p.Enqueue([]media.Track{next})
	answer := heldLooks(t)
	click(t, s, tt, "video")
	s.p.Next()
	playsTrack(t, s, next.ID)
	switchOn(t, s, tt, "song")
	s.p.Previous()
	playsTrack(t, s, song.ID)
	switchOn(t, s, tt, "video")
	s.p.Next()
	playsTrack(t, s, next.ID)
	answer()
	drain(s)
	s.p.Previous()
	playsTrack(t, s, song.ID)
	switchPlays(t, s, tt, song.ID, "song")
}

// TestSongOrVideoLooksRefused puts the switch back on Song where the player
// refuses the video it found, as one the settings hide, and leaves the setting.
func TestSongOrVideoLooksRefused(t *testing.T) {
	song, video := songAndVideo()
	video.Explicit = true
	for _, videos := range []bool{false, true} {
		s, tt := swapShell(t, song, map[string]*media.Track{song.ID: &video})
		s.setPref(func(st *settings.Settings) { st.HideExplicit, st.MusicVideos = true, videos })
		s.p.SettingsChanged(s.set)
		drain(s)
		answer := heldLooks(t)
		click(t, s, tt, "video")
		redraw(s)
		answer()
		switchPlays(t, s, tt, song.ID, "song")
		if s.set.MusicVideos != videos {
			t.Errorf("the setting was %v, and is %v", videos, s.set.MusicVideos)
		}
	}
}

// TestSongOrVideoLooksOff calls off what the switch looks for by its other side,
// by the command that shows or hides the videos, and by the setting: what plays
// does so on, and the setting stays as the user left it.
func TestSongOrVideoLooksOff(t *testing.T) {
	song, video := songAndVideo()
	press := func(choice string) func(*shell, *ui.Tester) {
		return func(s *shell, tt *ui.Tester) { click(t, s, tt, choice) }
	}
	command := func(s *shell, tt *ui.Tester) { runCommand(t, s, tt, "view.video") }
	setting := func(on bool) func(*shell, *ui.Tester) {
		return func(s *shell, tt *ui.Tester) {
			s.setPref(func(st *settings.Settings) { st.MusicVideos = on })
			drain(s)
			tt.Frame()
		}
	}
	type steps []func(*shell, *ui.Tester)
	for _, c := range []struct {
		name          string
		plays         media.Track
		videos, songs bool // the settings at first
		look, off     func(*shell, *ui.Tester)
		more          steps
		left          bool // the setting in the end
	}{
		{"Video, then Song", song, false, true, press("video"), press("song"), nil, false},
		{"Video, then the command", song, false, false, press("video"), command, nil, false},
		{"Video, then the setting on and off", song, false, false, press("video"), setting(true), steps{setting(false)}, false},
		{"Video, then the setting off", song, true, false, press("video"), setting(false), nil, false},
		{"Song, then Video", video, true, true, press("song"), press("video"), nil, true},
		{"Song, then the command", video, true, false, press("song"), command, nil, true},
		{"Song, then the setting off and on", video, true, false, press("song"), setting(false), steps{setting(true)}, true},
		{"the command, then Video", video, true, true, command, press("video"), nil, true},
		{"the command twice", video, true, true, command, command, nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			at := map[bool]string{false: "song", true: "video"}
			s, tt := swapShell(t, c.plays, map[string]*media.Track{song.ID: &video, video.ID: &song})
			s.setPref(func(st *settings.Settings) { st.MusicVideos, st.SongVideos = c.videos, c.songs })
			drain(s)
			switchOn(t, s, tt, at[c.plays.Video])
			answer := heldLooks(t)
			c.look(s, tt)
			switchPlays(t, s, tt, c.plays.ID, at[!c.plays.Video])
			c.off(s, tt)
			for _, step := range c.more {
				step(s, tt)
			}
			switchPlays(t, s, tt, c.plays.ID, at[c.plays.Video])
			answer()
			switchPlays(t, s, tt, c.plays.ID, at[c.plays.Video])
			if s.set.MusicVideos != c.left {
				t.Errorf("the setting shows the videos: %v", s.set.MusicVideos)
			}
		})
	}
}

// TestSongOrVideoLooksOver has the switch of the page under a tablet's now
// playing sheet follow the sheet's, and call off what that looks for.
func TestSongOrVideoLooksOver(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	song, video := songAndVideo()
	s := pairShell(t, map[string]*media.Track{song.ID: &video})
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	tt := testerOf(t, s, 800, 1280)
	show(s, tt, "/now-playing")
	switchOn(t, s, tt, "song")
	s.openNowSheet()
	drain(s)
	settle(tt)
	answer := heldLooks(t)
	var last ui.AccessInfo
	for _, a := range tt.AccessAll() {
		// The sheet's comes after the page's, which it lies over.
		if a.Role == ui.RoleRadio && a.Name == "video" {
			last = a
		}
	}
	tt.ClickAt(pt(last.Bounds.X+last.Bounds.W/2, last.Bounds.Y+last.Bounds.H/2))
	drain(s)
	s.phone.sheetSig().Set(false)
	drain(s)
	settle(tt)
	switchPlays(t, s, tt, song.ID, "video")
	click(t, s, tt, "song")
	answer()
	switchPlays(t, s, tt, song.ID, "song")
}

// TestVideosCommandInARoom has the command hide the video at once for a guest,
// whose switch would look for a song that only the host can play.
func TestVideosCommandInARoom(t *testing.T) {
	_, video := songAndVideo()
	n := roomtest.New()
	desk, lap := newSongRoomShell(t, n, "Desk"), newSongRoomShell(t, n, "Lap")
	dt, lt := testerOf(t, desk, 1280, 1000), tester(t, lap)
	lap.p.PlayTracks([]media.Track{video}, 0)
	playsTrack(t, lap, video.ID)
	if err := desk.a.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinByLink(t, desk, dt, lap, lt)
	untilBoth(t, desk, dt, lap, lt, "the room's guest", func() bool { return !lap.svc.Player.HasOther(video) })
	if cur, ok := lap.st.Current(); !ok || cur.Track.ID != video.ID {
		t.Fatalf("the guest plays %+v", cur.Track)
	}
	lap.setPref(func(st *settings.Settings) { st.MusicVideos, st.SongVideos = true, true })
	heldLooks(t)
	runCommand(t, lap, lt, "view.video")
	if lap.set.MusicVideos {
		t.Error("the guest's video waits for an answer")
	}
}

// TestSongOrVideoLooksSeek leaves the page's seek bar in the user's hand as the
// answer comes, which makes nothing of the page again.
func TestSongOrVideoLooksSeek(t *testing.T) {
	song, _ := songAndVideo()
	s, tt := swapShell(t, song, nil)
	s.p.Time(250*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	drain(s)
	answer := heldLooks(t)
	click(t, s, tt, "video")
	var bar ui.Rect
	for _, a := range tt.AccessAll() {
		// The player bar's is below it.
		if a.Name == locales.PlayerSeek() && (bar.W == 0 || a.Bounds.Y < bar.Y) {
			bar = a.Bounds
		}
	}
	y := bar.Y + bar.H/2
	tt.Press(pt(bar.X+bar.W/2, y), 0)
	tt.MoveTo(pt(bar.X+bar.W*0.6, y))
	tt.Frame()
	answer()
	drain(s)
	tt.Frame()
	if !tt.HasText("YouTube Music didn't answer. Check your connection, and try again.") {
		t.Errorf("no notice: %q", tt.Texts())
	}
	tt.MoveTo(pt(bar.X+bar.W*0.75, y))
	tt.Release(pt(bar.X+bar.W*0.75, y))
	s.settle(t, nil)
	at, whole := s.p.State().Position, time.Duration(song.DurationMs)*time.Millisecond
	if share := float64(at) / float64(whole); share < 0.7 || share > 0.8 {
		t.Errorf("let go at three quarters, the song is at %v of %v", at, whole)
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
// as songs is. Its player follows the settings, as the app's does.
func coverShell(t *testing.T, place string, w float32, songs bool, found map[string]*media.Track, set ...func(o *app.Options)) (*shell, *ui.Tester) {
	t.Helper()
	was := onPhone
	t.Cleanup(func() { onPhone = was })
	onPhone = place == inSheet
	song, video := songAndVideo()
	s := pairShellWith(t, func(a *app.App) player.Services { return songsPlayer{testPlayer{a: a}} }, found, set...)
	t.Cleanup(s.a.Watch(func() { s.p.SettingsChanged(s.svc.Preferences.Get()) }))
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

// TestSongOrVideoCoverCommand runs the command that shows or hides the video of
// music videos twice: the video hides, as its song with its cover, also where the
// song would show the same picture (#1856), and is back with its picture (#1868),
// whichever of the two the list held. The song keeps its cover for the next time
// it plays, as it does after Song on the switch.
func TestSongOrVideoCoverCommand(t *testing.T) {
	song, video := songAndVideo()
	for _, place := range []string{onPage, inFullPlayer} {
		for _, listed := range []media.Track{song, video} {
			for _, songs := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, the list's video %v, songs' videos %v", place, listed.Video, songs), func(t *testing.T) {
					dir := ""
					s, tt := coverShell(t, place, 1600, songs, map[string]*media.Track{song.ID: &video, video.ID: &song}, func(o *app.Options) { dir = o.CacheDir })
					s.p.PlayTracks([]media.Track{listed}, 0)
					playsTrack(t, s, song.ID)
					switchOn(t, s, tt, "song")
					click(t, s, tt, "video")
					playsTrack(t, s, video.ID)
					switchOn(t, s, tt, "video")
					for range 2 {
						runCommand(t, s, tt, "view.video")
						playsTrack(t, s, song.ID)
						switchOn(t, s, tt, "song")
						showsPicture(t, s, tt, "once hidden", false)
						if songs {
							keepsCover(t, s, tt, dir, song.ID)
						}
						runCommand(t, s, tt, "view.video")
						playsTrack(t, s, video.ID)
						switchOn(t, s, tt, "video")
						showsPicture(t, s, tt, "once back", true)
						if !s.set.MusicVideos {
							t.Error("the setting hides the videos once back")
						}
					}
				})
			}
		}
	}
}

// TestVideosCommandLater runs the command some time after it hid a video, or
// didn't: it brings back the video of the entry it hid it for, and turns only the
// setting over once the user chose otherwise meanwhile, or another plays.
func TestVideosCommandLater(t *testing.T) {
	song, video := songAndVideo()
	next, nextVideo := song, video
	next.ID, next.Title, nextVideo.ID, nextVideo.Title = "yt:sOng0000002", "Another song", "yt:vIdeo000002", "Another song"
	type step = func(*testing.T, *shell, *ui.Tester)
	command := func(t *testing.T, s *shell, tt *ui.Tester) { runCommand(t, s, tt, "view.video") }
	press := func(label, plays string) step {
		return func(t *testing.T, s *shell, tt *ui.Tester) {
			click(t, s, tt, label)
			playsTrack(t, s, plays)
			drain(s)
			tt.Frame()
		}
	}
	setting := func(on bool) step {
		return func(t *testing.T, s *shell, tt *ui.Tester) {
			s.set.MusicVideos = on
			s.save()
			drain(s)
			tt.Frame()
		}
	}
	hide := []step{press("video", video.ID), command, func(t *testing.T, s *shell, _ *ui.Tester) { playsTrack(t, s, song.ID) }}
	forth := func(t *testing.T, s *shell, _ *ui.Tester) { s.p.Next(); playsTrack(t, s, next.ID) }
	back := func(t *testing.T, s *shell, _ *ui.Tester) { s.p.Previous(); playsTrack(t, s, song.ID) }
	for _, c := range []struct {
		name    string
		songs   bool // Show the music video of songs
		steps   []step
		plays   string // after the command
		picture bool
		on      bool // Show the video of music videos
	}{
		{"nothing before", false, nil, song.ID, false, true},
		{"nothing before, with its picture", true, nil, song.ID, true, true},
		{"the next and back", false, append(hide, forth, back), video.ID, true, true},
		{"the next", false, append(hide, forth), next.ID, false, true},
		{"the setting on", false, append(hide, setting(true)), song.ID, false, false},
		{"the setting on and off", false, append(hide, setting(true), setting(false)), song.ID, false, true},
		{"the switch there and back", true, append(hide, press("video", video.ID), press("song", song.ID)), song.ID, false, true},
		{"the switch alone", true, []step{press("video", video.ID), press("song", song.ID)}, song.ID, false, true},
		{"the picture's own button", true, append(hide, press("Show the video", song.ID)), song.ID, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, tt := coverShell(t, onPage, 1600, c.songs, map[string]*media.Track{song.ID: &video, next.ID: &nextVideo})
			s.p.PlayTracks([]media.Track{song, next}, 0)
			playsTrack(t, s, song.ID)
			switchOn(t, s, tt, "song")
			for _, step := range c.steps {
				step(t, s, tt)
			}
			command(t, s, tt)
			playsTrack(t, s, c.plays)
			showsPicture(t, s, tt, "after the command", c.picture)
			if s.set.MusicVideos != c.on {
				t.Errorf("the setting shows the videos: %v", s.set.MusicVideos)
			}
		})
	}
}

// TestVideosCommandLooksForNothing has the command, on a page without the song's
// picture, not look for the song's video, which YouTube Music would be asked for.
func TestVideosCommandLooksForNothing(t *testing.T) {
	song, video := songAndVideo()
	s := pairShell(t, map[string]*media.Track{song.ID: &video})
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	s.setPref(func(st *settings.Settings) { st.SongVideos = true })
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/library")
	on := !s.set.MusicVideos
	runCommand(t, s, tt, "view.video")
	if s.set.MusicVideos != on {
		t.Errorf("the setting shows the videos: %v", s.set.MusicVideos)
	}
	if l, ok := s.loads[songVideoKey(song.ID)]; ok {
		t.Errorf("the command looked for the song's video: %+v", l)
	}
}

// TestSongOrVideoCoverAtOnce shows the song's cover when Song is chosen while
// Video still looks for the video (#1856).
func TestSongOrVideoCoverAtOnce(t *testing.T) {
	s, tt := coverShell(t, onPage, 1600, true, nil)
	showsPicture(t, s, tt, "at first", true)
	// Without a network the answer comes at once, and would put the switch
	// back on Song itself.
	holdLoads(t)
	click(t, s, tt, "video")
	// What a play counted or a like does meanwhile.
	redraw(s)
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

// videoRadio is the Video of the switch, as screen readers read it.
func videoRadio(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	a, ok := tt.AccessByRole(ui.RoleRadio, "video")
	if !ok {
		t.Fatalf("no Video in the switch: %q", tt.Texts())
	}
	return a
}

// TestSongOrVideoGreyed greys Video for a song known to have no official
// video, on the now playing page and in the full-screen player, with why, for
// the pointer, the keys and screen readers alike; on a phone's sheet, with no
// hover, a tap says why (#1861).
func TestSongOrVideoGreyed(t *testing.T) {
	song, _ := songAndVideo()
	for _, place := range []string{onPage, inFullPlayer, inSheet} {
		t.Run(place, func(t *testing.T) {
			w := float32(1280)
			if place == inSheet {
				w = 390
			}
			s, tt := coverShell(t, place, w, false, map[string]*media.Track{song.ID: nil})
			until(t, s, tt, "why", func() bool { return videoRadio(t, tt).Description != "" })
			a := videoRadio(t, tt)
			if a.Description != locales.NowNoVideo() {
				t.Errorf("Video says %q, not why", a.Description)
			}
			if place == inSheet {
				if a.Disabled {
					t.Error("a phone's Video takes no tap")
				}
				click(t, s, tt, "video")
				until(t, s, tt, "the notice", func() bool { return tt.HasText(locales.NowNoVideo()) })
				return
			}
			if !a.Disabled {
				t.Fatal("Video isn't greyed")
			}
			// The keys go by it as the pointer does.
			if err := tt.Focus("song"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyRight)
			tt.Key(0, ui.KeyEnter)
			s.settle(t, nil)
			tt.Frame()
			switchOn(t, s, tt, "song")
			if tt.HasText(locales.NowNoVideo()) || s.svc.Preferences.Get().MusicVideos {
				t.Error("the keys chose Video")
			}
		})
	}
}

// videoFinder holds the lookups of songs' videos until released: each answers
// as answers says, none for a song it lacks. asked counts them.
type videoFinder struct {
	mu      sync.Mutex
	asked   int
	release chan struct{}
	answers map[string]error
	videos  map[string]media.Track
}

func (f *videoFinder) find(ctx context.Context, song media.Track) (media.Track, error) {
	f.mu.Lock()
	f.asked++
	f.mu.Unlock()
	select {
	case <-f.release:
	case <-ctx.Done():
		return media.Track{}, ctx.Err()
	}
	if v, ok := f.videos[song.ID]; ok {
		return v, nil
	}
	if err := f.answers[song.ID]; err != nil {
		return media.Track{}, err
	}
	return media.Track{}, youtube.ErrNotFound
}

func (f *videoFinder) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked
}

// finderShell is a pairShell whose app asks f for the videos of songs, which
// it knows none of.
func finderShell(t *testing.T, f *videoFinder) *shell {
	t.Helper()
	f.release = make(chan struct{})
	return pairShell(t, nil, func(o *app.Options) { o.FindVideo = f.find })
}

// TestSongOrVideoGreysOnceKnown looks the song up as the now playing page
// shows its switch, and not before: Video stays as ever while it is looked
// for, and is greyed once YouTube Music answers that there is none; an answer
// that failed greys nothing.
func TestSongOrVideoGreysOnceKnown(t *testing.T) {
	song, _ := songAndVideo()
	other := testTrack("yt:sOng0000002", "Unanswered", "Laila Ayu", "Pantura", media.SourceYouTube)
	f := &videoFinder{answers: map[string]error{other.ID: errors.New("no connection")}}
	s := finderShell(t, f)
	s.p.PlayTracks([]media.Track{song, other}, 0)
	playsTrack(t, s, song.ID)
	looked := lookups(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/")
	if s.videoAsked != "" {
		t.Fatalf("looked up %s with no switch shown", s.videoAsked)
	}
	show(s, tt, "/now-playing")
	until(t, s, tt, "the lookup", func() bool { return f.count() == 1 })
	if videoRadio(t, tt).Disabled {
		t.Fatal("greyed while it is looked for")
	}
	close(f.release)
	until(t, s, tt, "Video greyed", func() bool { return videoRadio(t, tt).Disabled })

	s.p.Next()
	playsTrack(t, s, other.ID)
	until(t, s, tt, "the next song's answer", func() bool { return looked() == 2 })
	tt.Frame()
	if videoRadio(t, tt).Disabled {
		t.Error("greyed after a lookup that failed")
	}
}

// TestSongOrVideoGreysItsOwn: a lookup that answers once the next song plays
// greys nothing of it, and the song before, played again, is greyed at once.
func TestSongOrVideoGreysItsOwn(t *testing.T) {
	song, video := songAndVideo()
	next := testTrack("yt:sOng0000003", "With a video", "Laila Ayu", "Pantura", media.SourceYouTube)
	f := &videoFinder{videos: map[string]media.Track{next.ID: video}}
	s := finderShell(t, f)
	s.p.PlayTracks([]media.Track{song, next}, 0)
	playsTrack(t, s, song.ID)
	looked := lookups(t)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	until(t, s, tt, "the lookup", func() bool { return f.count() == 1 })
	s.p.Next()
	playsTrack(t, s, next.ID)
	close(f.release) // the first song's answer, none, comes now
	until(t, s, tt, "both answers", func() bool { return looked() == 2 })
	tt.Frame()
	if videoRadio(t, tt).Disabled {
		t.Fatal("the first song's answer greyed the next one's Video")
	}
	s.p.Previous()
	playsTrack(t, s, song.ID)
	drain(s)
	tt.Frame()
	if !videoRadio(t, tt).Disabled {
		t.Error("the song known to have none isn't greyed as it plays again")
	}
}

// lookups counts the answers of the switch's lookups (videoLooked).
func lookups(t *testing.T) func() int {
	t.Helper()
	var mu sync.Mutex
	n := 0
	was := videoLooked
	t.Cleanup(func() { videoLooked = was })
	videoLooked = func() {
		mu.Lock()
		n++
		mu.Unlock()
	}
	return func() int {
		mu.Lock()
		defer mu.Unlock()
		return n
	}
}

// TestSongOrVideoHiddenPage: the now playing page the router keeps while
// another shows looks up nothing for the songs that play meanwhile, and does
// as it shows again.
func TestSongOrVideoHiddenPage(t *testing.T) {
	song, _ := songAndVideo()
	next := testTrack("yt:sOng0000004", "Later", "Laila Ayu", "Pantura", media.SourceYouTube)
	f := &videoFinder{}
	s := finderShell(t, f)
	close(f.release)
	looked := lookups(t)
	s.p.PlayTracks([]media.Track{song, next}, 0)
	playsTrack(t, s, song.ID)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	until(t, s, tt, "the first answer", func() bool { return looked() == 1 })
	show(s, tt, "/")
	s.p.Next()
	playsTrack(t, s, next.ID)
	drain(s)
	tt.Frame()
	if cur, _ := s.st.Current(); s.videoAsked == cur.UID || f.count() != 1 {
		t.Fatalf("looked up %d times, the hidden page for %s", f.count(), s.videoAsked)
	}
	show(s, tt, "/now-playing")
	until(t, s, tt, "the next song's lookup", func() bool { return f.count() == 2 })
}

// TestSongOrVideoVideoAsSong: an official video that plays as its song, whose
// song is known to have no video, keeps Video, which plays it.
func TestSongOrVideoVideoAsSong(t *testing.T) {
	song, video := songAndVideo()
	s := pairShellWith(t, func(a *app.App) player.Services { return songsPlayer{testPlayer{a: a}} },
		map[string]*media.Track{video.ID: &song, song.ID: nil})
	// What the app keeps is read, as a lookup of another song's does: the song
	// is known to have none.
	if err := s.svc.Player.LookUpOther(t.Context(), song); err != nil || !s.svc.Player.NoOther(song) {
		t.Fatalf("the song isn't known to have none: %v", err)
	}
	s.p.PlayTracks([]media.Track{video}, 0)
	playsTrack(t, s, song.ID)
	if cur, _ := s.p.State().Current(); cur.Other == nil {
		t.Fatal("the video doesn't play as its song")
	}
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	settle(tt)
	if videoRadio(t, tt).Disabled {
		t.Fatal("Video is greyed for a video that plays as its song")
	}
	click(t, s, tt, "video")
	playsTrack(t, s, video.ID)
}

// TestSongOrVideoGreyedUnderFocus: Video greyed as the keys stand on it, or
// as its press waits for the switch's own lookup, gives the focus, and the
// choice, back to Song.
func TestSongOrVideoGreyedUnderFocus(t *testing.T) {
	for _, pressed := range []bool{false, true} {
		t.Run(map[bool]string{false: "the keys' choice", true: "pressed"}[pressed], func(t *testing.T) {
			song, _ := songAndVideo()
			f := &videoFinder{}
			s := finderShell(t, f)
			looked := lookups(t)
			s.p.PlayTracks([]media.Track{song}, 0)
			playsTrack(t, s, song.ID)
			tt := testerOf(t, s, 1600, 1000)
			show(s, tt, "/now-playing")
			until(t, s, tt, "the lookup", func() bool { return f.count() == 1 })
			if err := tt.Focus("song"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			if pressed {
				tt.Key(0, ui.KeyEnter)
				drain(s)
				tt.Frame()
			}
			close(f.release)
			until(t, s, tt, "the answers", func() bool { return looked() == 1 && s.otherLook.Peek().uid == "" })
			tt.Frame()
			if a := videoRadio(t, tt); !a.Disabled || a.Checked || !tt.Focused("song") {
				t.Errorf("greyed: disabled %v, checked %v, the focus on Song %v", a.Disabled, a.Checked, tt.Focused("song"))
			}
		})
	}
}

// TestSongOrVideoLooksSeekNone: the answer that the song has no video, which
// greys Video, comes while the page's seek bar is in the user's hand, and
// leaves it there.
func TestSongOrVideoLooksSeekNone(t *testing.T) {
	song, _ := songAndVideo()
	f := &videoFinder{}
	s := finderShell(t, f)
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	s.p.Time(250*time.Millisecond, 0)
	s.settle(t, func(st player.State) bool { return st.Playing && !st.Loading })
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	until(t, s, tt, "the lookup", func() bool { return f.count() == 1 })
	click(t, s, tt, "video") // asked while the switch's lookup goes on
	var bar ui.Rect
	for _, a := range tt.AccessAll() {
		if a.Name == locales.PlayerSeek() && (bar.W == 0 || a.Bounds.Y < bar.Y) {
			bar = a.Bounds
		}
	}
	y := bar.Y + bar.H/2
	looked := lookups(t)
	tt.Press(pt(bar.X+bar.W/2, y), 0)
	tt.MoveTo(pt(bar.X+bar.W*0.6, y))
	tt.Frame()
	close(f.release)
	// Both answers land, the switch's and the press's, with no frame drawn
	// meanwhile: a press held over frames is a long one.
	for deadline := time.Now().Add(10 * time.Second); looked() == 0 || s.otherLook.Peek().uid != ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the answers never came")
		}
		drain(s)
	}
	tt.Frame()
	if !tt.HasText(locales.NowNoVideo()) || !videoRadio(t, tt).Disabled {
		t.Errorf("once known: the notice %v, Video greyed %v", tt.HasText(locales.NowNoVideo()), videoRadio(t, tt).Disabled)
	}
	tt.MoveTo(pt(bar.X+bar.W*0.75, y))
	tt.Release(pt(bar.X+bar.W*0.75, y))
	s.settle(t, nil)
	at, whole := s.p.State().Position, time.Duration(song.DurationMs)*time.Millisecond
	if share := float64(at) / float64(whole); share < 0.7 || share > 0.8 {
		t.Errorf("let go at three quarters, the song is at %v of %v", at, whole)
	}
}

// TestSongOrVideoAfterNetworkDrop: a lookup that failed as the network went
// is asked again as it comes back, and greys Video then.
func TestSongOrVideoAfterNetworkDrop(t *testing.T) {
	song, _ := songAndVideo()
	f := &videoFinder{answers: map[string]error{song.ID: errors.New("dial tcp: no route to host")}}
	s := finderShell(t, f)
	close(f.release)
	looked := lookups(t)
	s.p.PlayTracks([]media.Track{song}, 0)
	playsTrack(t, s, song.ID)
	tt := testerOf(t, s, 1600, 1000)
	show(s, tt, "/now-playing")
	until(t, s, tt, "the failed lookup", func() bool { return looked() == 1 })
	if videoRadio(t, tt).Disabled {
		t.Fatal("greyed after a failure")
	}
	f.mu.Lock()
	delete(f.answers, song.ID)
	f.mu.Unlock()
	s.followNetwork(true)
	until(t, s, tt, "Video greyed", func() bool { return videoRadio(t, tt).Disabled })
}
