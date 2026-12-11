package tagwrite

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/fzn0x/mixmusic/internal/tags"
)

// The tags of loudness (#923): how loud a file's audio is, for other
// players and devices to level it as MixMusic does. A file holds them as
// ReplayGain 2.0 writes them, gains relative to -18 LUFS, "[-]a.bb dB",
// and peaks, "c.dddddd", where 1 is full scale: as Vorbis comments in FLAC
// and Ogg Vorbis files, TXXX frames in an ID3v2 tag, and freeform items
// of iTunes in an MP4 file. An Ogg Opus file holds R128_TRACK_GAIN and
// R128_ALBUM_GAIN instead, as RFC 7845 asks, gains of 1/256 dB relative
// to -23 LUFS, on top of its header's output gain, which the decoder
// applies and the measure heard.
//
// They are no part of All. A write that names Loudness replaces every tag
// of loudness a file holds, of either kind, and with Tags.Loudness nil,
// takes them away.

// Gain is how loud a file's audio is, as its tags of loudness tell it.
type Gain struct {
	// Track is the integrated loudness of the track, in LUFS, and
	// TrackPeak its true peak, where 1 is full scale.
	Track, TrackPeak float64
	// Album and AlbumPeak are its album's, played whole, when HasAlbum.
	Album, AlbumPeak float64
	HasAlbum         bool
}

// gainKeys are the names of the tags of loudness, in upper case: those a
// write of Loudness replaces.
var gainKeys = []string{
	"REPLAYGAIN_TRACK_GAIN", "REPLAYGAIN_TRACK_PEAK", "REPLAYGAIN_ALBUM_GAIN", "REPLAYGAIN_ALBUM_PEAK",
	"REPLAYGAIN_REFERENCE_LOUDNESS", "R128_TRACK_GAIN", "R128_ALBUM_GAIN",
}

// isGainKey reports whether name, of any case, is that of a tag of
// loudness.
func isGainKey(name string) bool {
	name = strings.ToUpper(strings.TrimSpace(name))
	for _, k := range gainKeys {
		if k == name {
			return true
		}
	}
	return false
}

// replayGain are the tags of l as ReplayGain 2.0 writes them: each name
// and value.
func (l Gain) replayGain() [][2]string {
	gain := func(lufs float64) string {
		g := tags.ReplayGainReference - lufs
		if math.Abs(g) < 0.005 {
			g = 0 // not "-0.00"
		}
		return strconv.FormatFloat(g, 'f', 2, 64) + " dB"
	}
	peak := func(p float64) string { return strconv.FormatFloat(max(p, 0), 'f', 6, 64) }
	out := [][2]string{{"REPLAYGAIN_TRACK_GAIN", gain(l.Track)}, {"REPLAYGAIN_TRACK_PEAK", peak(l.TrackPeak)}}
	if l.HasAlbum {
		out = append(out, [2]string{"REPLAYGAIN_ALBUM_GAIN", gain(l.Album)}, [2]string{"REPLAYGAIN_ALBUM_PEAK", peak(l.AlbumPeak)})
	}
	return out
}

// r128 are the tags of l as an Ogg Opus file holds them: each name and
// value, of 1/256 dB.
func (l Gain) r128() [][2]string {
	gain := func(lufs float64) string {
		q := math.Round((tags.R128Reference - lufs) * 256)
		return strconv.Itoa(int(min(max(q, -32768), 32767)))
	}
	out := [][2]string{{"R128_TRACK_GAIN", gain(l.Track)}}
	if l.HasAlbum {
		out = append(out, [2]string{"R128_ALBUM_GAIN", gain(l.Album)})
	}
	return out
}

// gainFrames are the TXXX frames of ReplayGain's tags of t, in ISO-8859-1,
// as ReplayGain's specification writes them: of a write that names
// Loudness, with Tags.Loudness set.
func gainFrames(t Tags, fields Fields) []id3Frame {
	if fields&Loudness == 0 || t.Loudness == nil {
		return nil
	}
	var out []id3Frame
	for _, kv := range t.Loudness.replayGain() {
		out = append(out, id3Frame{id: "TXXX", data: append(append([]byte{0}, kv[0]+"\x00"...), kv[1]...)})
	}
	return out
}

// isGainFrame reports whether a frame is a TXXX frame of a tag of
// loudness, whatever its encoding.
func isGainFrame(fr id3Frame) bool {
	if fr.id != "TXXX" || len(fr.data) < 2 {
		return false
	}
	enc := fr.data[0]
	b := fr.data[1:]
	end := bytes.IndexByte(b, 0)
	if enc == 1 || enc == 2 {
		end = -1
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				end = i
				break
			}
		}
	}
	if end < 0 {
		end = len(b)
	}
	return isGainKey(decodeID3(enc, b[:end]))
}

// gainItems are the freeform items of ReplayGain's tags of t, as an MP4
// file's ilst holds them, under iTunes' own mean.
func gainItems(t Tags, fields Fields) []byte {
	if fields&Loudness == 0 || t.Loudness == nil {
		return nil
	}
	var out []byte
	for _, kv := range t.Loudness.replayGain() {
		mean := boxBytes("mean", []byte{0, 0, 0, 0}, []byte("com.apple.iTunes"))
		name := boxBytes("name", []byte{0, 0, 0, 0}, []byte(strings.ToLower(kv[0])))
		value := boxBytes("data", []byte{0, 0, 0, 1, 0, 0, 0, 0}, []byte(kv[1]))
		out = append(out, boxBytes("----", mean, name, value)...)
	}
	return out
}

// gainComments are the Vorbis comments of the tags of loudness of t: R128's
// of an Opus file, else ReplayGain's.
func gainComments(t Tags, opus bool) [][2]string {
	if t.Loudness == nil {
		return nil
	}
	if opus {
		return t.Loudness.r128()
	}
	return t.Loudness.replayGain()
}

// wroteLoudness reports whether got, read back, tells the loudness of l,
// within what its tags round it to: none when l is nil.
func wroteLoudness(got *tags.Gain, l *Gain) bool {
	if l == nil {
		return got == nil
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	return got != nil && got.HasTrack && near(got.Track, l.Track) && got.HasAlbum == l.HasAlbum && (!l.HasAlbum || near(got.Album, l.Album))
}
