package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// TestFileLoudnessLine tells in Track info how loud a song on this
// computer is, and where that comes from: its ReplayGain tags, its R128
// tags, MixMusic's measure, its album's within it; that MixMusic measures
// it; or that it has no measure (#923).
func TestFileLoudnessLine(t *testing.T) {
	file := media.Track{ID: "file:x", Source: media.SourceFile, Title: "Tide"}
	base := app.TrackInfo{Plays: app.PlaysEngine, EvenLoudness: true, Measured: true, LoudnessLevel: -14}
	for _, c := range []struct {
		name string
		edit func(*app.TrackInfo)
		want string
	}{
		{"ReplayGain's", func(i *app.TrackInfo) { i.LoudnessFrom, i.LKFS, i.Trim = localfiles.FromReplayGain, -9.5, -4.5 },
			"Its ReplayGain tags put it at −9.5 LKFS. Even loudness turns it down by 4.5 dB."},
		{"R128's", func(i *app.TrackInfo) { i.LoudnessFrom, i.LKFS, i.Trim = localfiles.FromR128, -17, 3 },
			"Its R128 tags put it at −17.0 LKFS. Even loudness turns it up by 3.0 dB."},
		{"a measure", func(i *app.TrackInfo) { i.LoudnessFrom, i.LKFS = localfiles.FromMeasure, -14 },
			"MixMusic measured it at −14.0 LKFS. Even loudness leaves it as it is: it's at −14.0 LKFS already."},
		{"within its album", func(i *app.TrackInfo) {
			i.LoudnessFrom, i.LKFS, i.AlbumLevel, i.AlbumLKFS, i.Trim = localfiles.FromMeasure, -20, true, -12, -2
		}, "MixMusic measured it at −20.0 LKFS. Played with its album, it takes the album's −12.0 LKFS, which keeps the album's dynamics. Even loudness turns it down by 2.0 dB."},
		{"Even loudness off", func(i *app.TrackInfo) {
			i.LoudnessFrom, i.LKFS, i.EvenLoudness = localfiles.FromReplayGain, -9.5, false
		},
			"Its ReplayGain tags put it at −9.5 LKFS. Even loudness is off: it plays at its own level."},
		{"measuring", func(i *app.TrackInfo) { i.Measured, i.Measuring = false, true }, locales.TrackInfoMeasuring()},
		{"no measure", func(i *app.TrackInfo) { i.Measured = false }, locales.TrackInfoNoMeasure()},
	} {
		info := base
		c.edit(&info)
		if got := loudnessLine(file, info); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// A track of YouTube Music tells YouTube's measure, as before.
	yt := media.Track{ID: "yt:x", Source: media.SourceYouTube}
	info := base
	info.LKFS, info.Trim = -9.5, -4.5
	if got := loudnessLine(yt, info); got != "YouTube measured it at −9.5 LKFS. Even loudness turns it down by 4.5 dB." {
		t.Errorf("of YouTube: %q", got)
	}
}

// TestFileLoudnessRows shows Keep albums' dynamics and Measure files'
// loudness under Even loudness, while it's on.
func TestFileLoudnessRows(t *testing.T) {
	s := newTestShell(t)
	tt := testerOf(t, s, 1280, 4000)
	show(s, tt, "/settings/playback")
	if !tt.HasText(locales.LoudnessAlbums()) || !tt.HasText(locales.LoudnessMeasure()) {
		t.Fatalf("no Keep albums' dynamics or Measure files' loudness: %q", tt.Texts())
	}
	if !s.set.LoudnessAlbums || !s.set.MeasureLoudness {
		t.Errorf("off at first: %v, %v", s.set.LoudnessAlbums, s.set.MeasureLoudness)
	}
	s.setPref(func(st *settings.Settings) { st.Loudness = false })
	s.save()
	tt.Frame()
	if tt.HasText(locales.LoudnessAlbums()) || tt.HasText(locales.LoudnessMeasure()) {
		t.Error("they show while Even loudness is off")
	}
}
