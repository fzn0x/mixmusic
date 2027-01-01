package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/room/roomtest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// pairsApp is an app that finds instantCrushSong for officialCrush and the other
// way round, and nothing else, unless fail is set; asked counts the lookups.
func pairsApp(t *testing.T, cache string) (a *App, asked *atomic.Int32, fail *atomic.Bool) {
	t.Helper()
	a, _ = newAgainApp(t, func(*settings.Settings) {})
	a.opts.CacheDir = cache
	asked, fail = new(atomic.Int32), new(atomic.Bool)
	find := func(of, other media.Track) func(context.Context, media.Track) (media.Track, error) {
		return func(_ context.Context, t media.Track) (media.Track, error) {
			asked.Add(1)
			switch {
			case fail.Load():
				return media.Track{}, errors.New("no answer")
			case t.ID == of.ID:
				return other, nil
			}
			return media.Track{}, youtube.ErrNotFound
		}
	}
	a.videoSongs.find, a.songVideos.find = find(officialCrush, instantCrushSong), find(instantCrushSong, officialCrush)
	return a, asked, fail
}

// officialOf is an official music video of the ID id.
func officialOf(id string) media.Track {
	t := ytTrack(id)
	t.Video, t.VideoType = true, media.VideoOfficial
	return t
}

// TestSongOfVideoKept looks the song of a video up once, and keeps it, and that
// a video has none, for the next run.
func TestSongOfVideoKept(t *testing.T) {
	cache := t.TempDir()
	a, asked, _ := pairsApp(t, cache)
	s := playerServices{a}
	if song, known := s.KnownSong(officialCrush); known || song != nil {
		t.Errorf("before the lookup, it knows %+v, %v", song, known)
	}
	for range 2 {
		if song := s.SongOf(t.Context(), officialCrush); song == nil || song.ID != instantCrushSong.ID {
			t.Fatalf("the song is %+v", song)
		}
		if song := s.SongOf(t.Context(), officialOf("noSongOfIt1")); song != nil {
			t.Errorf("a video without a song has %+v", song)
		}
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("%d lookups", n)
	}
	if _, err := os.Stat(filepath.Join(cache, "video-songs.json")); err != nil {
		t.Error(err)
	}

	b, asked, _ := pairsApp(t, cache)
	if song, known := (playerServices{b}).KnownSong(officialCrush); !known || song == nil || song.ID != instantCrushSong.ID {
		t.Errorf("the next run knows %+v, %v", song, known)
	}
	if song, known := (playerServices{b}).KnownSong(officialOf("noSongOfIt1")); !known || song != nil {
		t.Errorf("of the video without a song, the next run knows %+v, %v", song, known)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the next run looked %d times", n)
	}
}

// TestVideoPlaysItself plays a video as it is where it is downloaded, for a
// guest of a room, and without the network when its song doesn't play so.
func TestVideoPlaysItself(t *testing.T) {
	a, asked, _ := pairsApp(t, t.TempDir())
	s := playerServices{a}
	kept := officialOf(againSong) // downloaded
	if song, known := s.KnownSong(kept); !known || song != nil {
		t.Errorf("a video downloaded has %+v, %v", song, known)
	}

	if s.SongOf(t.Context(), officialCrush) == nil {
		t.Fatal("no song")
	}
	a.room.following.Store(true)
	if song, known := s.KnownSong(officialCrush); !known || song != nil {
		t.Errorf("a guest hears %+v, %v", song, known)
	}
	if (&Player{a}).HasOther(officialCrush) || (&Player{a}).HasOther(instantCrushSong) {
		t.Error("a guest has the switch")
	}
	a.room.following.Store(false)
	if !(&Player{a}).HasOther(officialCrush) || !(&Player{a}).HasOther(instantCrushSong) || (&Player{a}).HasOther(instantCrushVideo) {
		t.Error("a song and an official video have the switch, and an upload none")
	}

	asked.Store(0)
	a.online = online.New(func(context.Context) error { return context.DeadlineExceeded })
	a.online.Check(t.Context())
	if song, known := s.KnownSong(officialCrush); !known || song != nil {
		t.Errorf("without the network, it plays %+v, %v", song, known)
	}
	if song := s.SongOf(t.Context(), officialOf("notKnownYet")); song != nil || asked.Load() != 0 {
		t.Errorf("without the network, it looked %d times for %+v", asked.Load(), song)
	}
	if _, err := (&Player{a}).OtherOf(t.Context(), officialCrush); !errors.Is(err, player.ErrOffline) {
		t.Errorf("without the network, the switch gets %v", err)
	}
}

// TestOtherOf finds the video of a song and the song of a video as the user asks
// for them, and tells apart that there is none and that YouTube Music didn't
// answer, which it asks again at the next press.
func TestOtherOf(t *testing.T) {
	a, asked, fail := pairsApp(t, t.TempDir())
	p := &Player{a}
	fail.Store(true)
	for range 2 {
		if _, err := p.OtherOf(t.Context(), officialCrush); err == nil || errors.Is(err, ErrNoOther) {
			t.Errorf("no answer: %v", err)
		}
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("%d lookups in two presses", n)
	}
	// Playing by itself, it leaves YouTube Music alone a while.
	if song, known := (playerServices{a}).KnownSong(officialCrush); !known || song != nil {
		t.Errorf("after a failure, it knows %+v, %v", song, known)
	}

	fail.Store(false)
	if got, err := p.OtherOf(t.Context(), officialCrush); err != nil || got.ID != instantCrushSong.ID {
		t.Errorf("the song is %+v, %v", got, err)
	}
	if got, err := p.OtherOf(t.Context(), instantCrushSong); err != nil || got.ID != officialCrush.ID {
		t.Errorf("the video is %+v, %v", got, err)
	}
	// A video found for a song plays as that song, once the user goes back.
	a.videoSongs.kept = map[string]keptPair{}
	if _, err := p.OtherOf(t.Context(), instantCrushSong); err != nil {
		t.Fatal(err)
	}
	if song, known := (playerServices{a}).KnownSong(officialCrush); !known || song == nil || song.ID != instantCrushSong.ID {
		t.Errorf("the video found plays as %+v, %v", song, known)
	}
	for _, none := range []media.Track{officialOf("noSongOfIt1"), ytTrack("noVideoOf01"), instantCrushVideo} {
		if _, err := p.OtherOf(t.Context(), none); !errors.Is(err, ErrNoOther) {
			t.Errorf("%s has another: %v", none.ID, err)
		}
	}
}

// TestPairsOfAnOlderRule looks a song up again that a version before found no
// video of, which it kept for days, and a video without a song (#1855): the
// kept pairs stay, and so does what this version finds missing.
func TestPairsOfAnOlderRule(t *testing.T) {
	cache := t.TempDir()
	at := time.Now().Add(-time.Hour).Unix()
	for name, id := range map[string]string{songVideosFile: instantCrushSong.ID, videoSongsFile: officialCrush.ID} {
		data, err := json.Marshal(map[string]any{id: map[string]any{"at": at}})
		if err == nil {
			err = os.WriteFile(filepath.Join(cache, name), data, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	a, asked, _ := pairsApp(t, cache)
	for range 2 {
		if k, err := a.pairOf(t.Context(), instantCrushSong); err != nil || k.Video == nil {
			t.Errorf("the song's video: %+v, %v", k, err)
		}
		if k, err := a.songOfVideo(t.Context(), officialCrush); err != nil || k.Song == nil {
			t.Errorf("the video's song: %+v, %v", k, err)
		}
		if k, err := a.pairOf(t.Context(), ytTrack("noVideoOf01")); err != nil || k.Video != nil {
			t.Errorf("a song without one: %+v, %v", k, err)
		}
	}
	if n := asked.Load(); n != 3 {
		t.Errorf("%d lookups of three, twice", n)
	}
}

// TestSettingSwapsSongAndVideo has the app's own player go from the song of a
// video to the video and back with the setting, also while the song is looked
// for.
func TestSettingSwapsSongAndVideo(t *testing.T) {
	a := newRoomApp(t, roomtest.New(), "Desk")
	video, song := officialOf("officialVid"), ytTrack("songOfVideo")
	video.DurationMs, song.DurationMs = 300000, 300000
	hold := make(chan struct{})
	a.videoSongs.find = func(ctx context.Context, _ media.Track) (media.Track, error) {
		select {
		case <-hold:
			return song, nil
		case <-ctx.Done():
			return media.Track{}, ctx.Err()
		}
	}
	show := func(on bool) {
		t.Helper()
		if _, err := (&Preferences{a.App}).Update(func(s *settings.Settings) { s.MusicVideos = on }); err != nil {
			t.Fatal(err)
		}
	}
	plays := func(id string) {
		t.Helper()
		waitPlayer(t, a.GoPlayer(), id+" playing", func(s player.State) bool {
			cur, ok := s.Current()
			return ok && cur.Track.ID == "yt:"+id && s.Playing && !s.Loading
		})
	}
	a.GoPlayer().PlayTracks([]media.Track{video}, 0)
	waitPlayer(t, a.GoPlayer(), "the video loading", func(s player.State) bool { return s.Loading })
	show(true)
	close(hold)
	plays("officialVid")
	show(false)
	plays("songOfVideo")
	show(true)
	plays("officialVid")
}

// TestRoomOtherRecording has a guest go on in the other recording of the entry
// that plays as the host does, also where the host chose it paused.
func TestRoomOtherRecording(t *testing.T) {
	n := roomtest.New()
	desk, lap := newRoomApp(t, n, "Desk"), newRoomApp(t, n, "Lap")
	dp, lp := desk.GoPlayer(), lap.GoPlayer()
	dp.PlayTracks(tracksOf("a", "b"), 0)
	waitPlayer(t, dp, "a playing", func(s player.State) bool { return s.Playing })
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	on := func(id string, playing bool) func(player.State) bool {
		return func(s player.State) bool {
			cur, ok := s.Current()
			return ok && cur.Track.ID == vid(id) && s.Playing == playing && s.Source != nil && !s.Loading
		}
	}
	waitPlayer(t, lp, "a on the guest", on("a", true))
	video := tracksOf("v")[0]
	video.Video, video.VideoType = true, media.VideoOfficial
	cur, _ := dp.State().Current()
	dp.Pause()
	waitPlayer(t, lp, "the guest paused", on("a", false))
	dp.PlayAs(cur.UID, video)
	waitPlayer(t, dp, "the video held by the host", on("v", false))
	dp.Play()
	waitPlayer(t, lp, "the video on the guest", on("v", true))
	untilInStep(t, "the video in step", desk, lap)
}

// TestRoomShortCrossfade keeps a guest on the track a crossfade shorter than the
// lead of a track change brings, rather than load the one before again.
func TestRoomShortCrossfade(t *testing.T) {
	was := fastRoom
	fastRoom.Lead = 350 * time.Millisecond // as the app's own
	defer func() { fastRoom = was }()
	n := roomtest.New()
	desk, lap := newRoomApp(t, n, "Desk"), newRoomApp(t, n, "Lap")
	setRules(t, desk.App, func(s *settings.Settings) { s.SetCrossfade(0.5) })
	dp, lp := desk.GoPlayer(), lap.GoPlayer()
	dp.PlayTracks(tracksOf("a", "b", "c"), 0)
	waitPlayer(t, dp, "a playing", func(s player.State) bool { return s.Playing })
	if err := desk.Rooms().Start(); err != nil {
		t.Fatal(err)
	}
	joinRoom(t, lap, desk)
	plays := func(id string) func(player.State) bool {
		return func(s player.State) bool {
			cur, ok := s.Current()
			return ok && cur.Track.ID == vid(id) && s.Playing
		}
	}
	waitPlayer(t, lp, "a on the guest", plays("a"))
	lap.engine.mu.Lock()
	before := lap.engine.loads
	lap.engine.mu.Unlock()
	dp.Seek(299600 * time.Millisecond)
	waitPlayer(t, lp, "b on the guest", plays("b"))
	untilInStep(t, "b in step", desk, lap)
	lap.engine.mu.Lock()
	defer lap.engine.mu.Unlock()
	if n := lap.engine.loads - before; n != 1 {
		t.Errorf("the guest loaded %d times for one track change", n)
	}
}

// TestNoOther knows a song has no official video once YouTube Music said so,
// and not before, nor after a lookup that failed, which LookUpOther doesn't ask
// again at once; a song with its video, and a video, never (#1861).
func TestNoOther(t *testing.T) {
	a, asked, fail := pairsApp(t, t.TempDir())
	p := &Player{a}
	failing, none := ytTrack("noVideoOf01"), ytTrack("noVideoOf02")
	if p.NoOther(none) {
		t.Error("known before any lookup")
	}
	fail.Store(true)
	if err := p.LookUpOther(t.Context(), failing); err == nil {
		t.Error("a failed lookup told no error")
	}
	if err := p.LookUpOther(t.Context(), failing); err == nil || p.NoOther(failing) {
		t.Errorf("after a failure: %v, known %v", err, p.NoOther(failing))
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("%d lookups of a failed song, want 1 while it waits", n)
	}
	fail.Store(false)
	for range 2 {
		if err := p.LookUpOther(t.Context(), none); err != nil {
			t.Fatal(err)
		}
	}
	if !p.NoOther(none) || asked.Load() != 2 {
		t.Errorf("none found: known %v, %d lookups", p.NoOther(none), asked.Load())
	}
	if err := p.LookUpOther(t.Context(), instantCrushSong); err != nil || p.NoOther(instantCrushSong) || p.NoOther(officialCrush) {
		t.Errorf("a song with its video: %v, known none %v, the video %v", err, p.NoOther(instantCrushSong), p.NoOther(officialCrush))
	}
}

// TestOneLookupAtOnce: two asking for the video of one song at once, as the
// switch and a press do, share one lookup, and its answer: of a song without
// a video, and of one with.
func TestOneLookupAtOnce(t *testing.T) {
	a, asked, _ := pairsApp(t, t.TempDir())
	find := a.songVideos.find
	started, release := make(chan struct{}, 2), make(chan struct{}, 2)
	a.songVideos.find = func(ctx context.Context, song media.Track) (media.Track, error) {
		started <- struct{}{}
		<-release
		return find(ctx, song)
	}
	waits := make(chan struct{}, 2)
	was := pairWaits
	t.Cleanup(func() { pairWaits = was })
	pairWaits = func() { waits <- struct{}{} }
	p := &Player{a}
	for i, song := range []media.Track{ytTrack("noVideoOf03"), instantCrushSong} {
		var first sync.WaitGroup
		first.Go(func() {
			if err := p.LookUpOther(t.Context(), song); err != nil {
				t.Error(err)
			}
		})
		<-started // the switch's lookup goes on: the press comes meanwhile
		second := make(chan error, 1)
		var video media.Track
		go func() {
			v, err := p.OtherOf(t.Context(), song)
			video = v
			second <- err
		}()
		<-waits // the second one waits for the first's lookup
		release <- struct{}{}
		first.Wait()
		err := <-second
		if n := asked.Load(); n != int32(i+1) {
			t.Errorf("%s: %d lookups for two at once", song.ID, n-int32(i))
		}
		switch {
		case song.ID == instantCrushSong.ID && (err != nil || video.ID != officialCrush.ID):
			t.Errorf("the one waiting got %+v, %v, not the video", video, err)
		case song.ID != instantCrushSong.ID && (!errors.Is(err, ErrNoOther) || !p.NoOther(song)):
			t.Errorf("the one waiting got %v, known none %v", err, p.NoOther(song))
		}
	}
}
