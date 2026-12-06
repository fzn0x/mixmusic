package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"os/exec"
	"testing"
	"time"
)

// makeAIFF writes an AIFF file, or an AIFF-C one of compression, of
// samples of bits each, as they are in data, with the chunks of extra
// after the COMM, or before it with first.
func makeAIFF(compression string, channels, rate, bits int, frames uint32, data []byte, first bool, extra ...[]byte) []byte {
	chunk := func(id string, body []byte) []byte {
		b := append([]byte(id), binary.BigEndian.AppendUint32(nil, uint32(len(body)))...)
		b = append(b, body...)
		if len(body)%2 == 1 {
			b = append(b, 0)
		}
		return b
	}
	comm := binary.BigEndian.AppendUint16(nil, uint16(channels))
	comm = binary.BigEndian.AppendUint32(comm, frames)
	comm = binary.BigEndian.AppendUint16(comm, uint16(bits))
	comm = append(comm, extended(float64(rate))...)
	kind := "AIFF"
	if compression != "" {
		kind = "AIFC"
		comm = append(comm, compression...)
		comm = append(comm, 0, 0) // an empty name, padded
	}
	body := []byte(kind)
	ssnd := chunk("SSND", append(make([]byte, 8), data...))
	parts := [][]byte{chunk("COMM", comm)}
	for _, e := range extra {
		parts = append(parts, e)
	}
	if first {
		parts = append([][]byte{ssnd}, parts...)
	} else {
		parts = append(parts, ssnd)
	}
	for _, p := range parts {
		body = append(body, p...)
	}
	return append(append([]byte("FORM"), binary.BigEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

// extended writes v as an 80-bit float of extended precision.
func extended(v float64) []byte {
	exp := math.Ilogb(v)
	mant := uint64(math.Ldexp(v, 63-exp))
	return binary.BigEndian.AppendUint64(binary.BigEndian.AppendUint16(nil, uint16(exp+16383)), mant)
}

// readCodec reads a file's PCM whole, from its start, as a pcmCodec
// gives it.
func readCodec(t *testing.T, c pcmCodec) []float32 {
	t.Helper()
	if _, err := c.seek(0); err != nil {
		t.Fatal(err)
	}
	var out []float32
	for {
		pcm, err := c.read()
		if err != nil {
			return out
		}
		out = append(out, pcm...)
	}
}

// TestAIFFSamples reads the samples of AIFF files of each kind made up
// here, as they are: integers of 8, 12, 16, 24 and 32 bits, big and
// little-endian, signed and offset, and floats.
func TestAIFFSamples(t *testing.T) {
	f32 := binary.BigEndian.AppendUint32(nil, math.Float32bits(0.25))
	f32 = binary.BigEndian.AppendUint32(f32, math.Float32bits(-0.5))
	f64 := binary.BigEndian.AppendUint64(nil, math.Float64bits(0.75))
	f64 = binary.BigEndian.AppendUint64(f64, math.Float64bits(-1))
	for _, c := range []struct {
		name string
		file []byte
		want []float32
	}{
		{"8-bit", makeAIFF("", 1, 8000, 8, 2, []byte{0x40, 0xC0}, false), []float32{0.5, -0.5}},
		// 12 bits in 2 bytes, in their high bits.
		{"12-bit", makeAIFF("", 1, 8000, 12, 2, []byte{0x40, 0x00, 0xFF, 0xF0}, false), []float32{0.5, -1.0 / 2048}},
		{"16-bit", makeAIFF("", 2, 44100, 16, 1, []byte{0x40, 0x00, 0x80, 0x00}, false), []float32{0.5, -1}},
		{"24-bit", makeAIFF("", 1, 96000, 24, 1, []byte{0xC0, 0x00, 0x00}, false), []float32{-0.5}},
		{"32-bit", makeAIFF("", 1, 48000, 32, 1, []byte{0x20, 0, 0, 0}, false), []float32{0.25}},
		{"twos", makeAIFF("twos", 1, 44100, 16, 1, []byte{0x20, 0x00}, false), []float32{0.25}},
		{"sowt", makeAIFF("sowt", 2, 44100, 16, 1, []byte{0x00, 0x20, 0x00, 0xE0}, false), []float32{0.25, -0.25}},
		{"sowt 24-bit", makeAIFF("sowt", 1, 44100, 24, 1, []byte{0x00, 0x00, 0x40}, false), []float32{0.5}},
		{"in24", makeAIFF("in24", 1, 44100, 0, 1, []byte{0x40, 0x00, 0x00}, false), []float32{0.5}},
		{"raw", makeAIFF("raw ", 1, 8000, 8, 2, []byte{0xC0, 0x40}, false), []float32{0.5, -0.5}},
		{"fl32", makeAIFF("fl32", 2, 44100, 32, 1, f32, false), []float32{0.25, -0.5}},
		{"FL64", makeAIFF("FL64", 1, 44100, 64, 2, f64, false), []float32{0.75, -1}},
		// The SSND before the COMM, and chunks of odd sizes beside them.
		{"SSND first", makeAIFF("", 1, 22050, 16, 1, []byte{0x40, 0x00}, true, []byte("NAME\x00\x00\x00\x03abc\x00")), []float32{0.5}},
		// The COMM counts fewer frames than the SSND holds.
		{"fewer frames", makeAIFF("", 1, 22050, 16, 1, []byte{0x40, 0x00, 0x40, 0x00}, false), []float32{0.5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := bytes.NewReader(c.file)
			if kind, err := sniff(r); kind != aiffFile || err != nil {
				t.Fatalf("sniffed as %v, %v", kind, err)
			}
			codec, _, err := readAIFF(r)
			if err != nil {
				t.Fatal(err)
			}
			got := readCodec(t, codec)
			if len(got) != len(c.want) {
				t.Fatalf("%v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("%v, want %v", got, c.want)
				}
			}
		})
	}
}

// TestAIFFRefuses fails AIFF files it can't play with the words of the
// player.
func TestAIFFRefuses(t *testing.T) {
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"μ-law", makeAIFF("ulaw", 1, 8000, 16, 2, []byte{1, 2}, false)},
		{"IMA ADPCM", makeAIFF("ima4", 1, 8000, 16, 2, make([]byte, 34), false)},
		{"no channels", makeAIFF("", 0, 8000, 16, 1, []byte{1, 2}, false)},
		{"9 channels", makeAIFF("", 9, 8000, 16, 1, make([]byte, 18), false)},
		{"48-bit", makeAIFF("", 1, 8000, 48, 1, make([]byte, 6), false)},
		{"a rate of 0", makeAIFF("", 1, 0, 16, 1, []byte{1, 2}, false)},
		{"no SSND", makeAIFF("", 1, 8000, 16, 1, nil, false)[:38]},
		{"no COMM", []byte("FORM\x00\x00\x00\x14AIFFSSND\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00")},
		{"short COMM", []byte("FORM\x00\x00\x00\x0cAIFFCOMM\x00\x00\x00\x04\x00\x01\x00\x00")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Probe(bytes.NewReader(c.file)); !errors.Is(err, ErrCantPlay) {
				t.Errorf("Probe: %v", err)
			}
			_, _, err := openTrack(bytes.NewReader(c.file))
			if !errors.Is(err, errUnsupported) {
				t.Errorf("openTrack: %v", err)
			}
		})
	}
}

// TestAIFFAgainstFFmpeg reads the AIFF and AIFF-C files of each kind
// ffmpeg writes as ffmpeg decodes them, sample for sample, and plays
// them: whole, from moments in them, as long as they are, and what they
// hold.
func TestAIFFAgainstFFmpeg(t *testing.T) {
	files := ffmpegFiles(t, map[string][]string{
		"16.aiff":    {"-c:a", "pcm_s16be"},
		"24.aif":     {"-c:a", "pcm_s24be", "-ar", "96000"},
		"32.aiff":    {"-c:a", "pcm_s32be", "-ac", "1"},
		"8.aiff":     {"-c:a", "pcm_s8", "-ar", "8000"},
		"sowt.aifc":  {"-c:a", "pcm_s16le", "-f", "aiff"},
		"float.aifc": {"-c:a", "pcm_f32be", "-f", "aiff"},
		"f64.aifc":   {"-c:a", "pcm_f64be", "-f", "aiff", "-ac", "1"},
	})
	want := map[string]Format{
		"16.aiff":    {Container: "AIFF", Codec: "PCM", SampleRate: 44100, BitDepth: 16, Channels: 2},
		"24.aif":     {Container: "AIFF", Codec: "PCM", SampleRate: 96000, BitDepth: 24, Channels: 2},
		"32.aiff":    {Container: "AIFF", Codec: "PCM", SampleRate: 44100, BitDepth: 32, Channels: 1},
		"8.aiff":     {Container: "AIFF", Codec: "PCM", SampleRate: 8000, BitDepth: 8, Channels: 2},
		"sowt.aifc":  {Container: "AIFF", Codec: "PCM", SampleRate: 44100, BitDepth: 16, Channels: 2},
		"float.aifc": {Container: "AIFF", Codec: "PCM", SampleRate: 44100, BitDepth: 32, Float: true, Channels: 2},
		"f64.aifc":   {Container: "AIFF", Codec: "PCM", SampleRate: 44100, BitDepth: 64, Float: true, Channels: 1},
	}
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			codec, _, err := readAIFF(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			got := readCodec(t, codec)
			out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-f", "f32le", "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			ref := make([]float32, len(out)/4)
			binary.Read(bytes.NewReader(out), binary.LittleEndian, ref)
			if len(got) != len(ref) {
				t.Fatalf("%d samples, ffmpeg's %d", len(got), len(ref))
			}
			for i := range ref {
				if got[i] != ref[i] {
					t.Fatalf("sample %d is %v, ffmpeg's %v", i, got[i], ref[i])
				}
			}
			f, err := Inspect(bytes.NewReader(b))
			if err != nil || f.Duration != time.Second {
				t.Errorf("Inspect: %+v, %v", f, err)
			}
			f.Duration = 0
			if f != want[name] {
				t.Errorf("Inspect: %+v, want %+v", f, want[name])
			}
			if d, err := Probe(bytes.NewReader(b)); err != nil || d != time.Second {
				t.Errorf("Probe: %v, %v", d, err)
			}
			whole := playAll(t, path)
			if n := len(whole) / 2; n < Rate-48 || n > Rate+48 {
				t.Errorf("%d frames", n)
			}
			checkSeeks(t, path, fileOpener)
		})
	}
}
