package app

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/online"
)

// TestPointInSongAndVideo tells where a song's official music video is at the
// same point of the music as the song, and back, by the measurement kept, and
// the song's start in the video's opening scene (#1866).
func TestPointInSongAndVideo(t *testing.T) {
	cache := t.TempDir()
	keepTimings(t, cache, map[string]keptTiming{"a5uQMwRMHcs khnokW3Mw24": {At: time.Now().Unix(), Matched: true, ShiftMs: 12500, Speed: 1.0026}})
	tv := newTimedVideo(t, time.Second, cache)
	svc := playerServices{tv.c.a}
	video := instantCrushVideo
	video.VideoType = media.VideoOfficial
	song := instantCrushSong
	if at, ok := svc.PointIn(song, video, 40*time.Second, true); !ok || at != 12500*time.Millisecond+time.Duration(40*1.0026*float64(time.Second)) {
		t.Errorf("the song at 0:40 is the video at %v, %v", at, ok)
	}
	if at, ok := svc.PointIn(video, song, 12500*time.Millisecond+time.Duration(40*1.0026*float64(time.Second)), true); !ok || (at-40*time.Second).Abs() > time.Millisecond {
		t.Errorf("back, the song is at %v, %v", at, ok)
	}
	if at, ok := svc.PointIn(video, song, 5*time.Second, true); !ok || at != 0 {
		t.Errorf("in the video's opening scene, the song is at %v, %v", at, ok)
	}
	if _, ok := svc.PointIn(song, instantCrushSong, 5*time.Second, true); ok {
		t.Error("two songs have a point")
	}
	if len(tv.opened) != 0 {
		t.Errorf("a kept measurement opened the audio %v", tv.opened)
	}
}

// TestPointInMeasures goes on at the same second where the difference isn't
// known, at once, and starts its measurement for the next time: none offline.
func TestPointInMeasures(t *testing.T) {
	tv := newTimedVideo(t, 12500*time.Millisecond, t.TempDir())
	svc := playerServices{tv.c.a}
	video := instantCrushVideo
	video.VideoType = media.VideoOfficial
	song := instantCrushSong

	tv.c.a.online = online.New(func(context.Context) error { return context.DeadlineExceeded })
	tv.c.a.online.Check(t.Context())
	if _, ok := svc.PointIn(song, video, 40*time.Second, true); ok {
		t.Error("offline, a difference never measured is known")
	}
	if len(tv.opened) != 0 {
		t.Errorf("offline, the audio opened %v", tv.opened)
	}
	tv.c.a.online = nil

	// Without measure, as for a held queue, it starts none.
	_, ok := svc.PointIn(song, video, 40*time.Second, false)
	tv.c.a.lyricsTiming.mu.Lock()
	running := tv.c.a.lyricsTiming.running != nil
	tv.c.a.lyricsTiming.mu.Unlock()
	if ok || running {
		t.Errorf("without measure, a measurement runs: %v", running)
	}
	start := time.Now()
	if _, ok := svc.PointIn(song, video, 40*time.Second, true); ok || time.Since(start) > time.Second {
		t.Errorf("the switch waited %v for a measurement, or knew one", time.Since(start))
	}
	// The measurement is the video's, whose lyrics it times.
	tv.waitTold(t, video.ID)
	if at, ok := svc.PointIn(song, video, 40*time.Second, true); !ok || (at-52500*time.Millisecond).Abs() > 50*time.Millisecond {
		t.Errorf("once measured, the song at 0:40 is the video at %v, %v", at, ok)
	}
	if tv.opens("a5uQMwRMHcs") != 1 || tv.opens("khnokW3Mw24") != 1 {
		t.Errorf("opened the audio %v", tv.opened)
	}
}

// TestPointInTimesTheVideosLyrics has a switch from Video to Song measure for
// the video, whose lyrics, looked up while it runs, are timed once it ends,
// and not kept as they were meanwhile.
func TestPointInTimesTheVideosLyrics(t *testing.T) {
	tv := newTimedVideo(t, 12500*time.Millisecond, t.TempDir())
	held := make(chan struct{})
	open := tv.open
	tv.c.a.lyricsTiming.open = func(ctx context.Context, videoID string) (io.ReadSeekCloser, error) {
		if videoID == "khnokW3Mw24" {
			select {
			case <-held:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return open(ctx, videoID)
	}
	svc := playerServices{tv.c.a}
	video := instantCrushVideo
	video.VideoType = media.VideoOfficial
	if _, ok := svc.PointIn(video, instantCrushSong, 40*time.Second, true); ok {
		t.Fatal("a difference never measured is known")
	}
	if _, err := tv.c.Lyrics(t.Context(), instantCrushVideo); err != nil {
		t.Fatal(err)
	}
	close(held)
	tv.waitTold(t, instantCrushVideo.ID)
	l, err := tv.c.Lyrics(t.Context(), instantCrushVideo)
	if err != nil || l.Note != "Timed to this video (+12.5 s)" || !near(l, 12500*time.Millisecond) {
		t.Errorf("once measured, the video's lyrics: %q, %v", l.Note, err)
	}
}
