package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestStageQualityWords words the quality as the full-screen lyrics show it:
// a lossless one with its codec, and the others as everywhere.
func TestStageQualityWords(t *testing.T) {
	for _, test := range []struct {
		q    app.AudioQuality
		want string
	}{
		{app.AudioQuality{}, ""},
		{app.AudioQuality{From: app.FromStream, Codec: "Opus", Bitrate: 131, SampleRate: 48000, Channels: 2, YouTube: true}, "Opus 130 kbit/s"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2}, "Lossless · FLAC"},
		{app.AudioQuality{Codec: "FLAC", Container: "FLAC", SampleRate: 96000, BitDepth: 24, Channels: 2}, "Lossless 24/96 · FLAC"},
		{app.AudioQuality{Codec: "ALAC", Container: "MP4", SampleRate: 44100, BitDepth: 16, Channels: 2}, "Lossless · ALAC"},
		{app.AudioQuality{Codec: "PCM", Container: "WAV", SampleRate: 44100, BitDepth: 16, Channels: 2}, "Lossless · WAV"},
		{app.AudioQuality{Codec: "FLAC", SampleRate: 48000, BitDepth: 24, Channels: 6}, "5.1 FLAC"},
		{app.AudioQuality{Codec: "E-AC-3", Bitrate: 384, Channels: 6}, "5.1 E-AC-3"},
		{app.AudioQuality{From: app.FromSpotify, Tier: app.TierLossless}, "Lossless"},
		{app.AudioQuality{From: app.FromSpotify}, "Spotify"},
		{app.AudioQuality{Codec: "FLAC", Device: "Kitchen"}, "On Kitchen"},
	} {
		if got := stageQualityWords(test.q); got != test.want {
			t.Errorf("%+v shows as %q, not %q", test.q, got, test.want)
		}
	}
}

// spotifyPlays is testPlayer whose Spotify tracks play on Spotify: their
// quality is known at once, and that of the others isn't, as no engine opens
// their audio.
type spotifyPlays struct{ testPlayer }

func (p spotifyPlays) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := p.testPlayer.Prepare(ctx, t)
	if t.Source == media.SourceSpotify {
		src.Mode, src.URL = player.ModeConnect, ""
	}
	return src, err
}

// TestStageQualityFollowsTheTrack shows the quality under the artist, and
// takes the line away, and the room it had, as a track plays whose quality
// isn't known.
func TestStageQualityFollowsTheTrack(t *testing.T) {
	s := newTestShellWith(t, nil, func(a *app.App) player.Services { return spotifyPlays{testPlayer{a: a}} }, player.Saved{})
	s.a.FollowQuality(s.p)
	tracks := slices.Clone(testTracks[1:3])
	for _, tr := range tracks {
		s.loads["lyrics:"+tr.ID] = &loaded[lyrics.Lyrics]{done: true, value: lyrics.Lyrics{Synced: true, Source: "Unison", Language: "en", Lines: stageSong}}
	}
	s.panel.Set("")
	s.p.PlayTracks(tracks, 0)
	s.settle(t, func(st player.State) bool { return st.Index == 0 && !st.Loading })
	tt := testerOf(t, s, 1280, 820)
	s.toggleStage()
	all := app.AudioQuality{From: app.FromSpotify}.Long()
	shows := func(want bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			drain(s)
			tt.Frame()
			if _, ok := tt.Find(all); ok == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the quality shows %v, not %v: %q", !want, want, tt.Texts())
			}
		}
	}
	shows(true)
	s.p.PlayAt(1)
	s.settle(t, func(st player.State) bool { return st.Index == 1 && !st.Loading })
	shows(false)
	s.p.PlayAt(0)
	s.settle(t, func(st player.State) bool { return st.Index == 0 && !st.Loading })
	shows(true)
}
