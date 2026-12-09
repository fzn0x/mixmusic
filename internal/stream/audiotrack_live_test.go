package stream

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"
)

// TestLiveTracksOfEachRoute checks that each route lists every audio track
// of a video dubbed in 23 languages, and of YouTube's explainer of its
// automatic dubbing, whose dubs YouTube made: YouTube's player API, and
// yt-dlp's quick and full runs, which find a Spanish track when asked for
// one, and tell YouTube's own dubs from the HLS manifest the full run
// reads. It runs with MIXMUSIC_LIVE=1, yt-dlp's with a yt-dlp on the PATH:
//
//	MIXMUSIC_LIVE=1 go test ./internal/stream -run LiveTracksOfEachRoute -v
func TestLiveTracksOfEachRoute(t *testing.T) {
	if os.Getenv("MIXMUSIC_LIVE") == "" {
		t.Skip("set MIXMUSIC_LIVE=1 to test against YouTube")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	ids := func(tracks []AudioTrack) []string {
		var out []string
		for _, t := range tracks {
			out = append(out, t.ID)
		}
		slices.Sort(out)
		return out
	}
	for videoID, auto := range map[string]bool{"0e3GPea1Tyg": false, "90HF5s0qlm0": true} {
		direct, err := NewDirect().Stream(ctx, AudioKey(videoID, "es"), QualityBest)
		if err != nil {
			t.Fatalf("%s, the player API: %v", videoID, err)
		}
		t.Logf("%s, the player API: %d tracks, Spanish %q: %+v", videoID, len(direct.Tracks), direct.Track, direct.Tracks)
		if len(direct.Tracks) < 15 || direct.Track == "" || direct.Tracks[0].Kind != TrackOriginal {
			t.Errorf("%s, the player API: track %q of %+v", videoID, direct.Track, direct.Tracks)
		}
		for _, tr := range direct.Tracks[1:] {
			if want := map[bool]TrackKind{false: TrackDubbed, true: TrackAutoDubbed}[auto]; tr.Kind != want {
				t.Errorf("%s, the player API: %+v, want %s", videoID, tr, want)
			}
		}
		path, err := exec.LookPath("yt-dlp")
		if err != nil {
			continue
		}
		r := NewResolver(nil, "")
		r.Run = func(ctx context.Context, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, path, args...).Output()
		}
		for name, find := range map[string]func(context.Context, string, Quality) (Stream, error){"quick": r.quickYTDLP, "full": r.ytdlp} {
			s, err := find(ctx, AudioKey(videoID, "es"), QualityBest)
			if err != nil {
				t.Errorf("%s, yt-dlp's %s run: %v", videoID, name, err)
				continue
			}
			t.Logf("%s, yt-dlp's %s run: %d tracks, Spanish %q", videoID, name, len(s.Tracks), s.Track)
			if !slices.Equal(ids(s.Tracks), ids(direct.Tracks)) || s.Track != direct.Track {
				t.Errorf("%s, yt-dlp's %s run: track %q of %v, want %q of %v", videoID, name, s.Track, ids(s.Tracks), direct.Track, ids(direct.Tracks))
			}
			// The full run reads YouTube's HLS manifest, which tells its own
			// dubs; the quick run skips it.
			want := TrackDubbed
			if auto && name == "full" {
				want = TrackAutoDubbed
			}
			for _, tr := range s.Tracks[1:] {
				if tr.Kind != want {
					t.Errorf("%s, yt-dlp's %s run: %+v, want %s", videoID, name, tr, want)
				}
			}
		}
	}
}
