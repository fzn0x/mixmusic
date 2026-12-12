package tags

import (
	"math"
	"testing"
)

// gainNear reports whether got holds want, its loudness within a
// thousandth of a dB.
func gainNear(got *Gain, want Gain) bool {
	if got == nil {
		return false
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
	return got.Kind == want.Kind && got.HasTrack == want.HasTrack && got.HasAlbum == want.HasAlbum &&
		near(got.Track, want.Track) && near(got.Album, want.Album) &&
		near(got.TrackPeak, want.TrackPeak) && near(got.AlbumPeak, want.AlbumPeak)
}

// apeItem is an item of an APEv2 tag, of text.
func apeItem(key, value string) []byte {
	return cat(le32(len(value)), le32(0), []byte(key), []byte{0}, []byte(value))
}

// apeTag is an APEv2 tag of items, with its footer but no header.
func apeTag(items ...[]byte) []byte {
	body := cat(items...)
	return cat(body, []byte("APETAGEX"), le32(2000), le32(len(body)+32), le32(len(items)), le32(0), make([]byte, 8))
}

// TestGain reads the loudness of ReplayGain's tags and R128's, in each
// place taggers write them, from their reference levels: a gain of
// -6.54 dB is audio at -11.46 LUFS, as ReplayGain 2.0's reference is -18
// LUFS; an R128 gain of -2048/256 dB, -8 dB, is audio at -15 LUFS, as
// R128's is -23.
func TestGain(t *testing.T) {
	rg := Gain{Kind: ReplayGain, Track: -11.46, HasTrack: true, TrackPeak: 0.988553, Album: -10.79, HasAlbum: true, AlbumPeak: 1.012}
	txxx3 := func(key, value string) []byte {
		return frame3("TXXX", 0, cat([]byte{0}, []byte(key), []byte{0}, []byte(value)))
	}
	txxx4 := func(key, value string) []byte {
		return frame4("TXXX", 0, cat([]byte{1}, utf16le(key), []byte{0, 0}, utf16le(value)))
	}
	freeform := func(name, value string) []byte {
		return mbox("----", mbox("mean", make([]byte, 4), []byte("com.apple.iTunes")), mbox("name", make([]byte, 4), []byte(name)),
			mbox("data", be32(1), make([]byte, 4), []byte(value)))
	}
	mp4 := func(items ...[]byte) []byte {
		meta := mbox("meta", make([]byte, 4), mbox("hdlr", make([]byte, 25)), mbox("ilst", items...))
		return cat(mbox("ftyp", []byte("M4A "), be32(0)), mbox("moov", mbox("udta", meta)), mbox("mdat", make([]byte, 100)))
	}
	opusHead := oggPage(2, 0, cat([]byte("OpusHead"), []byte{1, 2, 0x38, 1, 0x80, 0xBB, 0, 0, 0, 0, 0}))
	for _, c := range []struct {
		name string
		file []byte
		want Gain
	}{
		{"FLAC", flacFile([]byte{4}, vcomments("TITLE=x", "REPLAYGAIN_TRACK_GAIN=-6.54 dB", "REPLAYGAIN_TRACK_PEAK=0.988553",
			"replaygain_album_gain=-7.21 dB", "Replaygain_Album_Peak=1.012000")), rg},
		{"Ogg Vorbis", cat(oggPage(2, 0, cat([]byte("\x01vorbis"), make([]byte, 23))),
			oggPage(0, 1, cat([]byte("\x03vorbis"), vcomments("REPLAYGAIN_TRACK_GAIN=-6.54 dB", "REPLAYGAIN_TRACK_PEAK=0.988553",
				"REPLAYGAIN_ALBUM_GAIN=-7.21 dB", "REPLAYGAIN_ALBUM_PEAK=1.012"), []byte{1}))), rg},
		{"MP3 of ID3v2.3", cat(id3(3, 0, cat(txxx3("replaygain_track_gain", "-6.54 dB"), txxx3("replaygain_track_peak", "0.988553"),
			txxx3("REPLAYGAIN_ALBUM_GAIN", "-7.21 dB"), txxx3("REPLAYGAIN_ALBUM_PEAK", "1.012"))), mp3), rg},
		{"MP3 of ID3v2.4 in UTF-16", cat(id3(4, 0, cat(txxx4("REPLAYGAIN_TRACK_GAIN", "-6.54 dB"), txxx4("REPLAYGAIN_TRACK_PEAK", "0.988553"),
			txxx4("REPLAYGAIN_ALBUM_GAIN", "-7.21 dB"), txxx4("REPLAYGAIN_ALBUM_PEAK", "1.012"))), mp3), rg},
		{"MP3 of APEv2", cat(mp3, apeTag(apeItem("REPLAYGAIN_TRACK_GAIN", "-6.54 dB"), apeItem("Replaygain_Track_Peak", "0.988553"),
			apeItem("REPLAYGAIN_ALBUM_GAIN", "-7.21 dB"), apeItem("REPLAYGAIN_ALBUM_PEAK", "1.012000"), apeItem("MP3GAIN_MINMAX", "103,212"))), rg},
		{"MP3 of APEv2 before ID3v1", cat(mp3, apeTag(apeItem("REPLAYGAIN_TRACK_GAIN", "-6.54 dB"), apeItem("REPLAYGAIN_TRACK_PEAK", "0.988553"),
			apeItem("REPLAYGAIN_ALBUM_GAIN", "-7.21 dB"), apeItem("REPLAYGAIN_ALBUM_PEAK", "1.012")), id3v1("t", "a", "b", "2001", 1)), rg},
		{"M4A", mp4(freeform("replaygain_track_gain", "-6.54 dB"), freeform("replaygain_track_peak", "0.988553"),
			freeform("replaygain_album_gain", "-7.21 dB"), freeform("replaygain_album_peak", "1.012")), rg},
		{"Opus", cat(opusHead, oggPage(0, 1, cat([]byte("OpusTags"), vcomments("R128_TRACK_GAIN=-2048", "R128_ALBUM_GAIN=+512",
			// RFC 7845 asks Opus files not to hold these: R128's come first.
			"REPLAYGAIN_TRACK_GAIN=-1.00 dB")))),
			Gain{Kind: R128, Track: -15, HasTrack: true, Album: -25, HasAlbum: true}},
		{"Opus of ReplayGain only", cat(opusHead, oggPage(0, 1, cat([]byte("OpusTags"), vcomments("REPLAYGAIN_TRACK_GAIN=-1.00 dB")))),
			Gain{Kind: ReplayGain, Track: -17, HasTrack: true}},
		{"an album's gain only", flacFile([]byte{4}, vcomments("REPLAYGAIN_ALBUM_GAIN=+2.50 dB")),
			Gain{Kind: ReplayGain, Album: -20.5, HasAlbum: true}},
		{"a reference of its own", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=-6.54 dB", "REPLAYGAIN_REFERENCE_LOUDNESS=-14.00 LUFS")),
			Gain{Kind: ReplayGain, Track: -7.46, HasTrack: true}},
		{"the first ReplayGain's reference", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=-6.54 dB", "REPLAYGAIN_REFERENCE_LOUDNESS=89.0 dB")),
			Gain{Kind: ReplayGain, Track: -11.46, HasTrack: true}},
		{"written loosely", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN= +3,20dB ", "REPLAYGAIN_TRACK_PEAK=0,5")),
			Gain{Kind: ReplayGain, Track: -21.2, HasTrack: true, TrackPeak: 0.5}},
		{"given twice", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=-6.54 dB", "REPLAYGAIN_TRACK_GAIN=-1 dB")),
			Gain{Kind: ReplayGain, Track: -11.46, HasTrack: true}},
	} {
		got := read(t, c.file)
		if !gainNear(got.Gain, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got.Gain, c.want)
		}
		if got.gains != nil {
			t.Errorf("%s: the tags' values were kept", c.name)
		}
	}
}

// TestGainNone reads no loudness of a file whose tags tell none, or tell
// it wrong.
func TestGainNone(t *testing.T) {
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"no tags of loudness", flacFile([]byte{4}, vcomments("TITLE=x"))},
		{"a gain that isn't a number", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=loud"))},
		{"a loudness, not a gain", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=-14 LUFS"))},
		{"a gain no audio needs", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_GAIN=-40 dB"))},
		{"a peak alone", flacFile([]byte{4}, vcomments("REPLAYGAIN_TRACK_PEAK=0.9"))},
		{"R128 out of range", cat(oggPage(2, 0, cat([]byte("OpusHead"), []byte{1, 2, 0x38, 1, 0x80, 0xBB, 0, 0, 0, 0, 0})),
			oggPage(0, 1, cat([]byte("OpusTags"), vcomments("R128_TRACK_GAIN=40000", "R128_ALBUM_GAIN=1.5"))))},
		{"R128 outside Opus", flacFile([]byte{4}, vcomments("R128_TRACK_GAIN=-2048"))},
		{"a broken APEv2 tag", cat(mp3, []byte("APETAGEX"), le32(2000), le32(1<<30), le32(3), le32(0), make([]byte, 8))},
	} {
		if g := read(t, c.file).Gain; g != nil {
			t.Errorf("%s: %+v, want none", c.name, g)
		}
	}
}

// TestGainValues reads the values of the tags of loudness as their
// specifications write them, and as taggers write them loosely.
func TestGainValues(t *testing.T) {
	for s, want := range map[string]float64{
		"-6.54 dB": -6.54, "+2.30 dB": 2.3, "0.00 dB": 0, "-6.54": -6.54, "-6.54dB": -6.54, "-6.54 db": -6.54,
		"−1.5 dB": -1.5, "-6,54 dB": -6.54, "-6.54 dB.": -6.54,
	} {
		if got, ok := replayGain(s); !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("replayGain(%q) = %v, %v; want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "dB", "-14 LUFS", "-14 LU", "1e400 dB", "NaN dB"} {
		if got, ok := replayGain(s); ok {
			t.Errorf("replayGain(%q) = %v, want none", s, got)
		}
	}
	for s, want := range map[string]float64{"-2048": -8, "+512": 2, "0": 0, "-32768": -128, "32767": 32767.0 / 256, "000256": 1} {
		if got, ok := r128Gain(s); !ok || got != want {
			t.Errorf("r128Gain(%q) = %v, %v; want %v", s, got, ok, want)
		}
	}
	for _, s := range []string{"", "-", "1.5", "32768", "-32769", "+-1", "0000256", "1 dB", "12a"} {
		if got, ok := r128Gain(s); ok {
			t.Errorf("r128Gain(%q) = %v, want none", s, got)
		}
	}
	for s, want := range map[string]float64{"": -18, "89.0 dB": -18, "-18.00 LUFS": -18, "-14.00 LUFS": -14, "-23 lkfs": -23, "-80 LUFS": -18, "5 LUFS": -18} {
		if got := referenceLoudness(s); got != want {
			t.Errorf("referenceLoudness(%q) = %v, want %v", s, got, want)
		}
	}
}
