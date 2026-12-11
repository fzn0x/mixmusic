package tagwrite

import (
	"math"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/tags"
)

// TestWriteLoudness writes the tags of loudness of a file of each kind, as
// ReplayGain 2.0 writes them, but R128's in an Opus file, which read back:
// over those it held, which go, its other tags staying; and takes them
// away.
func TestWriteLoudness(t *testing.T) {
	old := [][2]string{{"TITLE", "Glass Rivers"}, {"replaygain_track_gain", "+9.99 dB"}, {"R128_TRACK_GAIN", "999"}}
	oldTXXX := func(key, value string) []byte {
		return frame4("TXXX", append(append([]byte{3}, key+"\x00"...), value...))
	}
	for _, c := range []struct {
		name string
		data []byte
		kind tags.GainKind
	}{
		{"song.flac", flacFile(t, old, 0), tags.ReplayGain},
		{"song.mp3", mp3File(id3Tag4(textFrame4("TIT2", "Glass Rivers"), oldTXXX("REPLAYGAIN_TRACK_GAIN", "+9.99 dB"),
			oldTXXX("ITUNESADVISORY", "1")), 40, false), tags.ReplayGain},
		{"song3.mp3", mp3File(id3Of(3, frame3("TIT2", append([]byte{0}, "Glass Rivers"...)),
			frame3("TXXX", append(utf16Text("replaygain_album_gain"), append([]byte{0, 0}, utf16Text("+9.99 dB")[1:]...)...))), 40, true), tags.ReplayGain},
		{"song.m4a", fixture(t, "../../mp4/testdata/faststart.m4a"), tags.ReplayGain},
		{"song.ogg", fixture(t, "../../ogg/testdata/tone.ogg"), tags.ReplayGain},
		{"song.opus", fixture(t, "../../ogg/testdata/tone.opus"), tags.R128},
	} {
		path := save(t, c.name, c.data)
		if g := readTags(t, path).Gain; (c.name == "song.flac" || c.name == "song.mp3" || c.name == "song3.mp3") && g == nil {
			t.Fatalf("%s: the old tags of loudness don't read", c.name)
		}
		l := &Gain{Track: -9.87, TrackPeak: 0.987654, Album: -11.2, AlbumPeak: 1.0123, HasAlbum: true}
		write(t, path, Tags{Loudness: l}, Loudness)
		got := readTags(t, path)
		g := got.Gain
		if g == nil || g.Kind != c.kind || math.Abs(g.Track+9.87) > 0.01 || math.Abs(g.Album+11.2) > 0.01 {
			t.Errorf("%s: read back %+v", c.name, g)
			continue
		}
		if c.kind == tags.ReplayGain && (g.TrackPeak != 0.987654 || g.AlbumPeak != 1.0123) {
			t.Errorf("%s: peaks %v, %v", c.name, g.TrackPeak, g.AlbumPeak)
		}
		if c.name == "song.mp3" && !got.Explicit {
			t.Errorf("%s: the other TXXX frames went", c.name)
		}
		if (c.name == "song.flac" || c.name == "song.mp3") && got.Title != "Glass Rivers" {
			t.Errorf("%s: its title went: %q", c.name, got.Title)
		}
		// Of a track alone, no album's.
		write(t, path, Tags{Loudness: &Gain{Track: -20}}, Loudness)
		if g := readTags(t, path).Gain; g == nil || math.Abs(g.Track+20) > 0.01 || g.HasAlbum {
			t.Errorf("%s: of a track alone, read back %+v", c.name, g)
		}
		write(t, path, Tags{}, Loudness)
		if g := readTags(t, path).Gain; g != nil {
			t.Errorf("%s: taken away, read back %+v", c.name, g)
		}
	}
}

// TestLoudnessValues writes gains and peaks as ReplayGain 2.0 and RFC 7845
// write them.
func TestLoudnessValues(t *testing.T) {
	l := Gain{Track: -11.456, TrackPeak: 0.98855349, Album: -18.001, AlbumPeak: 1.5, HasAlbum: true}
	want := [][2]string{{"REPLAYGAIN_TRACK_GAIN", "-6.54 dB"}, {"REPLAYGAIN_TRACK_PEAK", "0.988553"},
		{"REPLAYGAIN_ALBUM_GAIN", "0.00 dB"}, {"REPLAYGAIN_ALBUM_PEAK", "1.500000"}}
	if got := l.replayGain(); !slices.Equal(got, want) {
		t.Errorf("ReplayGain's: %q, want %q", got, want)
	}
	if got := (Gain{Track: -15, Album: -25, HasAlbum: true}).r128(); !slices.Equal(got, [][2]string{{"R128_TRACK_GAIN", "-2048"}, {"R128_ALBUM_GAIN", "512"}}) {
		t.Errorf("R128's: %q", got)
	}
	if got := (Gain{Track: -200}).r128(); got[0][1] != "32767" {
		t.Errorf("R128's out of range: %q", got)
	}
}
