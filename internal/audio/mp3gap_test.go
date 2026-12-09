package audio

import (
	"bytes"
	"os"
	"slices"
	"testing"
	"time"
)

// id3Of is an ID3v2.3 tag of size bytes after its header, all zero, as
// padding is.
func id3Of(size int) []byte {
	return slices.Concat([]byte("ID3\x03\x00\x00"), syncsafe(size), make([]byte, size))
}

// TestMP3AfterGap lists and plays MP3 files whose first frame comes after
// a gap past their ID3v2 tag (#1116), as players that look for the first
// frame play them: zero padding outside the tag's size, a second tag, one
// with a cover, a single zero byte, and junk that holds the syncword of a
// frame the next frame's header doesn't follow. None is taken for AAC.
func TestMP3AfterGap(t *testing.T) {
	ms := time.Millisecond
	vbr := silentMP3(mp3Stereo, xingHead("Xing", 40, true, 576, 1152), sameRate(32, 40)...)
	tone, err := os.ReadFile(mp3Tone)
	if err != nil {
		t.Fatal(err)
	}
	// The header of a frame of 128 kbit/s at 44.1 kHz, 417 bytes long,
	// whose next frame doesn't come.
	falseSync := slices.Concat([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 600))
	for _, c := range []struct {
		name       string
		file       []byte
		want, deck time.Duration
	}{
		{"zero padding outside the tag", slices.Concat(id3Of(100), make([]byte, 1000), vbr), 924 * ms, 924 * ms},
		{"a second tag", slices.Concat(id3Of(100), id3Of(200), vbr), 924 * ms, 924 * ms},
		{"a second tag with a cover", slices.Concat(id3Of(100), id3Of(2<<20), vbr), 924 * ms, 924 * ms},
		{"one zero byte", slices.Concat(id3Of(100), []byte{0}, vbr), 924 * ms, 924 * ms},
		{"junk with a false syncword", slices.Concat(id3Of(100), falseSync, vbr), 924 * ms, 924 * ms},
		// tone.mp3, of LAME, starts with its own tag: two tags then.
		{"LAME's file after a tag", slices.Concat(id3Of(100), tone), 500 * ms, 500 * ms},
	} {
		t.Run(c.name, func(t *testing.T) {
			if kind, err := sniff(bytes.NewReader(c.file)); kind != mp3File || err != nil {
				t.Fatalf("sniff = %v, %v; want MP3", kind, err)
			}
			if got, err := Probe(bytes.NewReader(c.file)); err != nil || got != c.want {
				t.Errorf("Probe = %v, %v; want %v", got, err, c.want)
			}
			if f, err := Inspect(bytes.NewReader(c.file)); err != nil || f.Container != "MP3" || f.SampleRate == 0 {
				t.Errorf("Inspect = %+v, %v", f, err)
			}
			tr, tm, err := openTrack(bytes.NewReader(c.file))
			if err != nil {
				t.Fatal(err)
			}
			if got := tm.total - tm.delay; got != c.deck {
				t.Errorf("a deck plays %v, want %v", got, c.deck)
			}
			if err := tr.seek(0); err != nil {
				t.Fatal(err)
			}
			if err := firstAudio(tr); err != nil {
				t.Errorf("a deck decodes no audio: %v", err)
			}
		})
	}
}

// TestAACAfterTag keeps a .aac file after an ID3 tag the AAC it is, with
// a gap after the tag too, which the search for an MP3 frame passes by:
// it lists as long as the file alone, and plays.
func TestAACAfterTag(t *testing.T) {
	b, err := os.ReadFile(adtsClicks)
	if err != nil {
		t.Fatal(err)
	}
	want, err := Probe(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string][]byte{
		"after a tag":                slices.Concat(id3Of(100), b),
		"after zero padding":         slices.Concat(id3Of(100), make([]byte, 1000), b),
		"after a second tag":         slices.Concat(id3Of(100), id3Of(200), b),
		"after junk with a syncword": slices.Concat(id3Of(100), []byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 600), b),
		"after one zero byte":        slices.Concat(id3Of(100), []byte{0}, b),
	} {
		if kind, err := sniff(bytes.NewReader(file)); kind != packedAudio || err != nil {
			t.Errorf("%s: sniff = %v, %v; want AAC", name, kind, err)
			continue
		}
		if got, err := Probe(bytes.NewReader(file)); err != nil || got != want {
			t.Errorf("%s: Probe = %v, %v; want %v", name, got, err, want)
		}
	}
}
