package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// officialCrush is instantCrushVideo as YouTube Music's official music
// video of instantCrushSong.
var officialCrush = func() media.Track {
	t := instantCrushVideo
	t.VideoType = media.VideoOfficial
	return t
}()

// songVideoApp is the app of a timed video, with the switch of songs'
// music videos as on says, finding officialCrush for instantCrushSong;
// asked counts the lookups.
func songVideoApp(t *testing.T, cache string, on bool) (*timedVideo, *Player, *atomic.Int32) {
	t.Helper()
	tv := newTimedVideo(t, 12500*time.Millisecond, cache)
	tv.c.a.settings = testSettings(t, func(s *settings.Settings) { s.SongVideos = on })
	asked := new(atomic.Int32)
	tv.c.a.songVideos.find = func(_ context.Context, song media.Track) (media.Track, error) {
		asked.Add(1)
		if song.ID == instantCrushSong.ID {
			return officialCrush, nil
		}
		return media.Track{}, youtube.ErrNotFound
	}
	return tv, &Player{tv.c.a}, asked
}

// TestSongVideo finds a song's video, measures where the song starts in
// it, tells the windows by the song's ID, and then gives the video with
// the shift: the song's time t is the video's shift + t.
func TestSongVideo(t *testing.T) {
	tv, p, asked := songVideoApp(t, t.TempDir(), true)
	if _, err := p.SongVideo(t.Context(), instantCrushSong); !errors.Is(err, ErrNoSongVideo) {
		t.Fatalf("while timing: %v", err)
	}
	tv.waitTold(t, instantCrushSong.ID)
	v, err := p.SongVideo(t.Context(), instantCrushSong)
	if err != nil || v.Video.ID != officialCrush.ID || v.Hidden {
		t.Fatalf("video = %+v, %v", v, err)
	}
	if d := v.Shift - 12500*time.Millisecond; d < -50*time.Millisecond || d > 50*time.Millisecond {
		t.Errorf("shift = %v", v.Shift)
	}
	if at := v.At(10 * time.Second); at < 22*time.Second || at > 23*time.Second {
		t.Errorf("at 10 s = %v", at)
	}
	if asked.Load() != 1 {
		t.Errorf("looked up %d times", asked.Load())
	}
}

// TestSongVideoOff looks nothing up, and reads no audio, while the switch
// is off.
func TestSongVideoOff(t *testing.T) {
	tv, p, asked := songVideoApp(t, t.TempDir(), false)
	if _, err := p.SongVideo(t.Context(), instantCrushSong); !errors.Is(err, ErrNoSongVideo) {
		t.Fatalf("err = %v", err)
	}
	if asked.Load() != 0 || len(tv.opened) != 0 {
		t.Errorf("asked %d times, opened %v", asked.Load(), tv.opened)
	}
}

// TestSongVideoOnlyOfSongs shows no video for a music video, which has its
// own picture, nor for a song of another service.
func TestSongVideoOnlyOfSongs(t *testing.T) {
	_, p, asked := songVideoApp(t, t.TempDir(), true)
	spotify := instantCrushSong
	spotify.ID, spotify.Source = "spotify:abc", media.SourceSpotify
	for _, tr := range []media.Track{officialCrush, instantCrushVideo, spotify} {
		if _, err := p.SongVideo(t.Context(), tr); !errors.Is(err, ErrNoSongVideo) {
			t.Errorf("%s: %v", tr.ID, err)
		}
	}
	if asked.Load() != 0 {
		t.Errorf("looked up %d times", asked.Load())
	}
}

// TestSongWithNoVideo keeps that a song has none, and a lookup that fails
// as nothing at all, which isn't asked again at once.
func TestSongWithNoVideo(t *testing.T) {
	cache := t.TempDir()
	_, p, asked := songVideoApp(t, cache, true)
	other := instantCrushSong
	other.ID = "yt:bbbbbbbbbbb"
	for range 2 {
		if _, err := p.SongVideo(t.Context(), other); !errors.Is(err, ErrNoSongVideo) {
			t.Fatalf("err = %v", err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("looked up %d times", asked.Load())
	}
	data, err := os.ReadFile(filepath.Join(cache, "song-videos.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kept map[string]keptPair
	if err := json.Unmarshal(data, &kept); err != nil || len(kept) != 1 || kept[other.ID].Video != nil {
		t.Errorf("kept %v, %v", kept, err)
	}

	failing := instantCrushSong
	failing.ID = "yt:ccccccccccc"
	p.a.songVideos.find = func(context.Context, media.Track) (media.Track, error) {
		asked.Add(1)
		return media.Track{}, errors.New("YouTube Music changed")
	}
	before := asked.Load()
	for range 2 {
		if _, err := p.SongVideo(t.Context(), failing); !errors.Is(err, ErrNoSongVideo) {
			t.Fatalf("err = %v", err)
		}
	}
	if asked.Load() != before+1 {
		t.Errorf("a lookup that failed was asked again at once")
	}
}

// TestSongVideoChoice keeps the choice of the cover for a song, in the
// file.
func TestSongVideoChoice(t *testing.T) {
	cache := t.TempDir()
	tv, p, _ := songVideoApp(t, cache, true)
	p.SongVideo(t.Context(), instantCrushSong)
	tv.waitTold(t, instantCrushSong.ID)
	p.SetSongVideoHidden(instantCrushSong.ID, true)
	v, err := p.SongVideo(t.Context(), instantCrushSong)
	if err != nil || !v.Hidden {
		t.Fatalf("video = %+v, %v", v, err)
	}
	data, _ := os.ReadFile(filepath.Join(cache, "song-videos.json"))
	var kept map[string]keptPair
	if err := json.Unmarshal(data, &kept); err != nil || !kept[instantCrushSong.ID].Hidden {
		t.Errorf("kept %s, %v", data, err)
	}
}

// TestChooseSongCover keeps the cover for a song that takes the place of its
// video: one never looked up, one whose lookup is under way, with its video
// known or not, one found to have no video, and one whose video was found so
// long ago that it is looked up again.
func TestChooseSongCover(t *testing.T) {
	hidden := func(t *testing.T, p *Player) {
		t.Helper()
		k, err := p.a.pairOf(t.Context(), instantCrushSong)
		if err != nil || !k.Hidden || k.Video == nil || k.Video.ID != officialCrush.ID {
			t.Errorf("kept %+v, %v", k, err)
		}
	}
	t.Run("never looked up", func(t *testing.T) {
		_, p, asked := songVideoApp(t, t.TempDir(), true)
		p.ChooseSongCover(instantCrushSong.ID, &officialCrush)
		hidden(t, p)
		if asked.Load() != 0 {
			t.Errorf("looked up %d times", asked.Load())
		}
	})
	for name, video := range map[string]*media.Track{"looked up now": &officialCrush, "looked up now for the first time": nil} {
		t.Run(name, func(t *testing.T) {
			_, p, _ := songVideoApp(t, t.TempDir(), true)
			find := p.a.songVideos.find
			p.a.songVideos.find = func(ctx context.Context, song media.Track) (media.Track, error) {
				p.ChooseSongCover(song.ID, video)
				return find(ctx, song)
			}
			hidden(t, p)
		})
	}
	t.Run("found to have no video", func(t *testing.T) {
		_, p, _ := songVideoApp(t, t.TempDir(), true)
		p.a.songVideos.find = func(context.Context, media.Track) (media.Track, error) {
			return media.Track{}, youtube.ErrNotFound
		}
		if k, err := p.a.pairOf(t.Context(), instantCrushSong); err != nil || k.Video != nil {
			t.Fatalf("kept %+v, %v", k, err)
		}
		p.ChooseSongCover(instantCrushSong.ID, &officialCrush)
		hidden(t, p)
	})
	for name, video := range map[string]*media.Track{"found long ago": &officialCrush, "found long ago, and looked up now": nil} {
		t.Run(name, func(t *testing.T) {
			_, p, asked := songVideoApp(t, t.TempDir(), true)
			// What the file keeps, as the app started with it.
			p.a.songVideos.mu.Lock()
			p.a.songVideos.load(p.a.pairsFile(songVideosFile))
			p.a.songVideos.kept[instantCrushSong.ID] = keptPair{At: time.Now().Add(-pairedFor - time.Hour).Unix(), Video: &officialCrush}
			p.a.songVideos.mu.Unlock()
			p.ChooseSongCover(instantCrushSong.ID, video)
			hidden(t, p)
			if again := asked.Load() != 0; again != (video == nil) {
				t.Errorf("looked up %d times", asked.Load())
			}
		})
	}
}

// TestPairsKept keeps the latest pairsKept songs, and forgets old ones.
func TestPairsKept(t *testing.T) {
	var sv pairs
	sv.kept = map[string]keptPair{}
	now := time.Now()
	for i := range pairsKept + 50 {
		sv.kept[string(rune('a'+i%26))+string(rune('A'+i/26))] = keptPair{At: now.Add(-time.Duration(i) * time.Minute).Unix(), Rule: pairsRule}
	}
	sv.kept["old"] = keptPair{At: now.Add(-unpairedFor - time.Hour).Unix(), Rule: pairsRule}
	got := sv.latest(now)
	if len(got) != pairsKept {
		t.Errorf("%d kept", len(got))
	}
	if _, ok := got["old"]; ok {
		t.Error("a stale pair kept")
	}
	// That a song has no video, as the rule of #1855 found, is looked up again
	// (#1875): what was found stays.
	if (keptPair{At: now.Unix(), Rule: 1}).fresh(now) || !(keptPair{At: now.Unix(), Rule: pairsRule}).fresh(now) {
		t.Error("a song's video isn't looked up again after the rule changed")
	}
	// A video found is kept, but as an older rule found it (#1892), as the
	// live clip of "Unspecial" was.
	video := media.Track{ID: "yt:v"}
	if !(keptPair{At: now.Unix(), Video: &video, Rule: pairsRule}).fresh(now) || (keptPair{At: now.Unix(), Video: &video, Rule: 2}).fresh(now) {
		t.Error("a video found is looked up again, or one an older rule found isn't")
	}
}

// TestPairOfOlderRuleKeepsCover keeps a video found by an older rule, with the
// user's choice of the cover, in the file while other songs are looked up, and
// looks its song up again once it plays, keeping the choice (#1892).
func TestPairOfOlderRuleKeepsCover(t *testing.T) {
	var sv pairs
	path := filepath.Join(t.TempDir(), "song-videos.json")
	sv.mu.Lock()
	sv.load(path)
	old := media.Track{ID: "yt:old", Video: true, VideoType: media.VideoOfficial}
	sv.kept["yt:a"] = keptPair{At: time.Now().Unix(), Video: &old, Hidden: true}
	sv.mu.Unlock()
	var asked []string
	newer := media.Track{ID: "yt:new", Video: true, VideoType: media.VideoOfficial}
	find := func(_ context.Context, t media.Track) (media.Track, error) {
		asked = append(asked, t.ID)
		if t.ID == "yt:a" {
			return newer, nil
		}
		return media.Track{}, youtube.ErrNotFound
	}
	set := func(k *keptPair, v *media.Track) { k.Video = v }
	if _, err := sv.of(t.Context(), path, media.Track{ID: "yt:b"}, find, set); err != nil {
		t.Fatal(err)
	}
	k, err := sv.of(t.Context(), path, media.Track{ID: "yt:a"}, find, set)
	if err != nil || k.Video == nil || k.Video.ID != "yt:new" || !k.Hidden || k.Rule != pairsRule {
		t.Errorf("the song's pair is %+v, %v", k, err)
	}
	if !slices.Equal(asked, []string{"yt:b", "yt:a"}) {
		t.Errorf("looked up %q", asked)
	}
	// A video's song, of any rule, stays.
	song := media.Track{ID: "yt:song"}
	if !(keptPair{At: time.Now().Unix(), Song: &song}).fresh(time.Now()) {
		t.Error("a video's song is looked up again")
	}
}
