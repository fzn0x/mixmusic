package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// TestFileSourceNamesTheDevice has a phone or a tablet say a song of its
// own storage comes from this device, in its row, in Track info and in the
// details of a failure, where a computer says this computer (#1267).
func TestFileSourceNamesTheDevice(t *testing.T) {
	track := media.Track{ID: "file:x", Source: media.SourceFile, Title: "Slow Tide", Artists: []media.Ref{{Name: "The Shore"}}, DurationMs: 211000}
	for _, tc := range []struct {
		name            string
		phone           bool
		source, failure string
	}{
		{"computer", false, locales.FormatThisComputer(), locales.FailureFromFile()},
		{"phone", true, locales.FormatThisDevice(), locales.FailureFromFileDevice()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			if got := sourceName(media.SourceFile); got != tc.source {
				t.Errorf("a row says %q, want %q", got, tc.source)
			}
			if got := failureFromSaid(track, privacy{}); got != tc.failure {
				t.Errorf("a failure says %q, want %q", got, tc.failure)
			}

			s := newTestShell(t)
			path := filepath.Join(t.TempDir(), "Shore", "01 Slow Tide.flac")
			file := &app.TrackFile{Kind: app.FileMusic, Path: path, Size: 23_000_000,
				Format: audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 16, Channels: 2, Duration: 211 * time.Second}}
			withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, File: file})
			tt := tester(t, s)
			s.showTrackInfo(track)
			until(t, s, tt, "the dialog", func() bool { return tt.HasText("FLAC") })
			want, other := locales.TrackInfoFileSource(), locales.TrackInfoFileSourceDevice()
			if tc.phone {
				want, other = other, want
			}
			if !tt.HasText(want) || tt.HasText(other) {
				t.Errorf("Track info wants %q, not %q: %q", want, other, tt.Texts())
			}
		})
	}
}

// TestMeasureLoudnessSaysTheDevice has a phone or a tablet describe Measure
// files' loudness as of the songs on this device, where a computer says
// this computer (#1267, #923).
func TestMeasureLoudnessSaysTheDevice(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phone bool
		want  string
		other string
	}{
		{"computer", false, locales.LoudnessMeasureDesc(), locales.LoudnessMeasureDescDevice()},
		{"phone", true, locales.LoudnessMeasureDescDevice(), locales.LoudnessMeasureDesc()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = tc.phone
			s := newTestShell(t)
			tt := testerOf(t, s, 1280, 4000)
			show(s, tt, "/settings/playback")
			if !tt.HasText(tc.want) || tt.HasText(tc.other) {
				t.Errorf("the row wants %q, not %q: %q", tc.want, tc.other, tt.Texts())
			}
		})
	}
}

// TestExportOnlyDownloadedSaysTheDevice has a phone, a tablet or a TV
// tell that only tracks downloaded or on this device export, where a
// computer says this computer (#1400).
func TestExportOnlyDownloadedSaysTheDevice(t *testing.T) {
	other := testTrack("yt:expcccccccc", "Tin Roof Rain", "Tam Reed", "Rooftops", media.SourceYouTube)
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s, tt, _, _ := exportShell(t)
		s.exportTracks([]media.Track{other})
		tt.Frame()
		want, not := locales.ExportOnlyDownloaded(), locales.ExportOnlyDownloadedDevice()
		if phone {
			want, not = not, want
		}
		if !tt.HasText(want) || tt.HasText(not) {
			t.Errorf("phone %v: want %q, not %q: %q", phone, want, not, tt.Texts())
		}
	}
}
