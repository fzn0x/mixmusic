package tags

import (
	"math"
	"strconv"
	"strings"
)

// How loud a file's audio is, as its tags tell it (#923): ReplayGain's
// REPLAYGAIN_TRACK_GAIN, REPLAYGAIN_ALBUM_GAIN and their peaks, which
// taggers write as Vorbis comments, ID3v2 TXXX frames, APEv2 items and
// the freeform items of an MP4 file, and Ogg Opus's R128_TRACK_GAIN and
// R128_ALBUM_GAIN (RFC 7845, section 5.2.1). A gain is what brings the
// audio to a reference level, so the audio's loudness is that level less
// the gain: -18 LUFS for ReplayGain 2.0, whose reference the gains of the
// first ReplayGain were made to match, and -23 LUFS, EBU R128's, for the
// R128 tags.

// GainKind is the kind of tags a file's loudness comes from.
type GainKind string

const (
	// ReplayGain is of the REPLAYGAIN_* tags.
	ReplayGain GainKind = "replaygain"
	// R128 is of Ogg Opus's R128_* tags.
	R128 GainKind = "r128"
)

const (
	// ReplayGainReference is the level, in LUFS, that ReplayGain 2.0's
	// gains bring audio to.
	ReplayGainReference = -18.0
	// R128Reference is the level, in LUFS, that the R128 tags' gains
	// bring audio to: EBU R128's.
	R128Reference = -23.0
)

// Gain is the loudness a file's tags tell of its audio, of the track and
// of its album, in LUFS, as their gains tell from their reference level.
type Gain struct {
	// Kind is the kind of tags it comes from: R128 where an Opus file
	// holds those, else ReplayGain.
	Kind GainKind
	// Track is the integrated loudness of the track, and Album that of
	// its album, played whole; HasTrack and HasAlbum tell whether the
	// tags gave them.
	Track, Album       float64
	HasTrack, HasAlbum bool
	// TrackPeak and AlbumPeak are their peaks, where 1 is full scale: 0
	// when the tags tell none. R128 tags tell none.
	TrackPeak, AlbumPeak float64
}

// gainKeys are the names of the tags of loudness, in upper case.
var gainKeys = map[string]bool{
	"REPLAYGAIN_TRACK_GAIN": true, "REPLAYGAIN_TRACK_PEAK": true,
	"REPLAYGAIN_ALBUM_GAIN": true, "REPLAYGAIN_ALBUM_PEAK": true,
	"REPLAYGAIN_REFERENCE_LOUDNESS": true,
	"R128_TRACK_GAIN":               true, "R128_ALBUM_GAIN": true,
}

// setGain keeps the first of values of the tag of loudness key, of any
// case, as the first place in the file that gives it: a key that names no
// such tag changes nothing.
func (t *Tags) setGain(key string, values ...string) {
	key = strings.ToUpper(text(key))
	if !gainKeys[key] {
		return
	}
	if _, ok := t.gains[key]; ok {
		return
	}
	for _, v := range values {
		if v = text(v); v != "" {
			if t.gains == nil {
				t.gains = map[string]string{}
			}
			t.gains[key] = v
			return
		}
	}
}

// resolveGain sets t.Gain from the tags of loudness the file held, once
// all were read: the R128 tags of an Ogg Opus file, where it holds them,
// else the REPLAYGAIN_* tags. A gain that can't be read, or tells of a
// loudness no audio has, is passed over.
func (t *Tags) resolveGain(opus bool) {
	g := t.gains
	t.gains = nil
	if len(g) == 0 {
		return
	}
	var gain Gain
	if opus {
		track, okTrack := r128Gain(g["R128_TRACK_GAIN"])
		album, okAlbum := r128Gain(g["R128_ALBUM_GAIN"])
		if okTrack || okAlbum {
			gain = Gain{Kind: R128, Track: R128Reference - track, HasTrack: okTrack, Album: R128Reference - album, HasAlbum: okAlbum}
			t.Gain = gain.checked()
			return
		}
	}
	ref := referenceLoudness(g["REPLAYGAIN_REFERENCE_LOUDNESS"])
	track, okTrack := replayGain(g["REPLAYGAIN_TRACK_GAIN"])
	album, okAlbum := replayGain(g["REPLAYGAIN_ALBUM_GAIN"])
	gain = Gain{Kind: ReplayGain, Track: ref - track, HasTrack: okTrack, Album: ref - album, HasAlbum: okAlbum}
	if okTrack {
		gain.TrackPeak = peak(g["REPLAYGAIN_TRACK_PEAK"])
	}
	if okAlbum {
		gain.AlbumPeak = peak(g["REPLAYGAIN_ALBUM_PEAK"])
	}
	t.Gain = gain.checked()
}

// checked is g without a loudness no audio has, as of a gain written
// wrong: nil when neither is left.
func (g Gain) checked() *Gain {
	if g.HasTrack && !plausible(g.Track) {
		g.Track, g.HasTrack, g.TrackPeak = 0, false, 0
	}
	if g.HasAlbum && !plausible(g.Album) {
		g.Album, g.HasAlbum, g.AlbumPeak = 0, false, 0
	}
	if !g.HasTrack {
		g.Track = 0
	}
	if !g.HasAlbum {
		g.Album = 0
	}
	if !g.HasTrack && !g.HasAlbum {
		return nil
	}
	return &g
}

// plausible reports whether lufs is a loudness that audio can have:
// from the silence BS.1770's gate lets through to a square wave at full
// scale, which measures +3 LUFS.
func plausible(lufs float64) bool { return lufs >= -70 && lufs <= 3.5 }

// replayGain reads a ReplayGain gain, "[-]a.bb dB" as the specification
// writes it, in dB: without "dB" or with it misspelt, or with a comma for
// the point, as some taggers write it, too, which the specification asks
// players to take.
func replayGain(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if i := strings.LastIndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' }); i >= 0 {
		// A unit of loudness, not of gain, is no gain.
		unit := strings.ToUpper(strings.TrimSpace(s[i+1:]))
		if strings.HasPrefix(unit, "LU") || strings.HasPrefix(unit, "LK") {
			return 0, false
		}
		s = s[:i+1]
	}
	return decimal(s)
}

// decimal reads a decimal number, with a point or a comma, and a "+",
// "-" or "−" before it.
func decimal(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "−") {
		s = "-" + strings.TrimPrefix(s, "−")
	}
	if !strings.Contains(s, ".") {
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// peak reads a ReplayGain peak, where 1 is full scale: 0 for none, or one
// that can't be read.
func peak(s string) float64 {
	v, ok := decimal(s)
	if !ok || v <= 0 || v > 100 {
		return 0
	}
	return v
}

// referenceLoudness is the level, in LUFS, a file's ReplayGain gains
// bring its audio to: REPLAYGAIN_REFERENCE_LOUDNESS, which some taggers
// write as "-18.00 LUFS", or ReplayGain's own. The first ReplayGain's
// "89.0 dB", a level of sound pressure, is ReplayGain's own reference.
func referenceLoudness(s string) float64 {
	s = strings.TrimSpace(s)
	for _, unit := range []string{"LUFS", "LKFS"} {
		if len(s) > len(unit) && strings.EqualFold(s[len(s)-len(unit):], unit) {
			if v, ok := decimal(s[:len(s)-len(unit)]); ok && v >= -40 && v <= 0 {
				return v
			}
		}
	}
	return ReplayGainReference
}

// r128Gain reads an R128 gain, in dB: a signed number of up to 6
// characters, of 1/256 dB, from -32768 to 32767 (RFC 7845, section
// 5.2.1).
func r128Gain(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 6 {
		return 0, false
	}
	digits := strings.TrimLeft(s, "+-")
	if len(s)-len(digits) > 1 || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < -32768 || n > 32767 {
		return 0, false
	}
	return float64(n) / 256, true
}
