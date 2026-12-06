package alac

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/mp4"
)

// fixtures are the files of testdata, a fraction of a second of sine
// waves each, as ffmpeg 7.0's encoder encodes them in M4A files, with
// what their config tells and the MD5 of ffmpeg's decode of them, of the
// samples interleaved in its order of the channels, little-endian, in
// as many bytes as their bits take:
//
//   - stereo-16, at 44.1 kHz, with a little noise
//   - mono-24, of 24 bits at 96 kHz
//   - surround, six channels of 5.1 at 8 kHz
//   - wide, eight channels of 7.1(wide) at 8 kHz
//
// They were made with
//
//	ffmpeg -fflags +bitexact -f lavfi -i "aevalsrc=0.4*sin(2*PI*440*t)+0.05*sin(2*PI*5000*t)+0.0005*(random(0)-0.5)|0.4*sin(2*PI*660*t)+0.0005*(random(1)-0.5):s=44100:d=0.2" -c:a alac -sample_fmt s16p -flags:a +bitexact stereo-16.m4a
//	ffmpeg -fflags +bitexact -f lavfi -i "aevalsrc=0.5*sin(2*PI*1000*t)+0.00002*(random(0)-0.5):s=96000:d=0.1" -c:a alac -sample_fmt s32p -flags:a +bitexact mono-24.m4a
//	ffmpeg -fflags +bitexact -f lavfi -i "aevalsrc=0.25*sin(2*PI*440*t)|0.25*sin(2*PI*550*t)|0.25*sin(2*PI*660*t)|0.25*sin(2*PI*60*t)|0.25*sin(2*PI*770*t)|0.25*sin(2*PI*880*t):s=8000:d=0.2:c=5.1" -c:a alac -sample_fmt s16p -flags:a +bitexact surround.m4a
//	ffmpeg -fflags +bitexact -f lavfi -i "aevalsrc=0.2*sin(2*PI*440*t)|0.2*sin(2*PI*550*t)|0.2*sin(2*PI*660*t)|0.2*sin(2*PI*60*t)|0.2*sin(2*PI*770*t)|0.2*sin(2*PI*880*t)|0.2*sin(2*PI*330*t)|0.2*sin(2*PI*990*t):s=8000:d=0.1:c=7.1(wide)" -c:a alac -sample_fmt s16p -flags:a +bitexact wide.m4a
//
// and their MD5 with ffmpeg -i NAME -c:a pcm_s16le -f md5 -, or
// pcm_s24le.
var fixtures = []struct {
	name                string
	rate, channels, bps int
	samples             int
	md5                 string
}{
	{"stereo-16.m4a", 44100, 2, 16, 8820, "6c1cd8920b49a40cf130722bd3353b92"},
	{"mono-24.m4a", 96000, 1, 24, 9600, "204ea4d86d72d6c98ae82459ff83480a"},
	{"surround.m4a", 8000, 6, 16, 1600, "9689835de413532c98f7d1b3f4abfb63"},
	{"wide.m4a", 8000, 8, 16, 800, "f813650a9c6649b34144d0d0d6bd48a7"},
}

// packets reads the config and the packets of the ALAC track of an M4A
// file.
func packets(t testing.TB, data []byte) (Config, [][]byte) {
	t.Helper()
	r, err := mp4.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if c := r.Track().Codec; c != "alac" {
		t.Fatalf("a track of %s", c)
	}
	cfg, err := ParseConfig(r.Track().Config)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for {
		p, err := r.ReadPacket()
		if err == io.EOF {
			return cfg, out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p.Data)
	}
}

// decodeAll decodes the packets, and returns their samples, interleaved.
func decodeAll(t testing.TB, cfg Config, ps [][]byte) []int32 {
	t.Helper()
	d, err := NewDecoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var out []int32
	for i, p := range ps {
		s, err := d.Decode(p)
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		if len(s) != cfg.Channels {
			t.Fatalf("packet %d: %d channels", i, len(s))
		}
		for k := range s[0] {
			for c := range s {
				out = append(out, s[c][k])
			}
		}
	}
	return out
}

// sum is the MD5 of samples, little-endian, in as many bytes as bps
// take.
func sum(samples []int32, bps int) string {
	h := md5.New()
	b := make([]byte, 0, 4)
	for _, s := range samples {
		b = b[:0]
		for k := range (bps + 7) / 8 {
			b = append(b, byte(s>>(8*k)))
		}
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestFixtures decodes the files of testdata as ffmpeg does, sample for
// sample.
func TestFixtures(t *testing.T) {
	for _, c := range fixtures {
		t.Run(c.name, func(t *testing.T) {
			cfg, ps := packets(t, readFixture(t, c.name))
			if cfg.SampleRate != c.rate || cfg.Channels != c.channels || cfg.BitDepth != c.bps || cfg.FrameLength != 4096 {
				t.Fatalf("config %+v", cfg)
			}
			got := decodeAll(t, cfg, ps)
			if len(got) != c.samples*c.channels {
				t.Fatalf("%d samples, want %d", len(got)/c.channels, c.samples)
			}
			if s := sum(got, c.bps); s != c.md5 {
				t.Errorf("MD5 %s, ffmpeg's %s", s, c.md5)
			}
		})
	}
}

// TestDecodeAnyPacket decodes the packets of a file in any order, as after
// a seek: each decodes on its own.
func TestDecodeAnyPacket(t *testing.T) {
	cfg, ps := packets(t, readFixture(t, "stereo-16.m4a"))
	whole := decodeAll(t, cfg, ps)
	d, err := NewDecoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	at := []int{0, cfg.FrameLength, 2 * cfg.FrameLength}
	for _, i := range []int{2, 0, 1, 1} {
		s, err := d.Decode(ps[i])
		if err != nil {
			t.Fatal(err)
		}
		for k := range s[0] {
			for c := range s {
				if w := whole[2*(at[i]+k)+c]; s[c][k] != w {
					t.Fatalf("packet %d, sample %d of channel %d: %d, want %d", i, k, c, s[c][k], w)
				}
			}
		}
	}
}

func TestParseConfig(t *testing.T) {
	good := []byte{0, 0, 0x10, 0, 0, 16, 40, 10, 14, 2, 0, 255, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xAC, 0x44}
	want := Config{FrameLength: 4096, BitDepth: 16, Channels: 2, SampleRate: 44100, historyMult: 40, initialHistory: 10, riceLimit: 14, maxRun: 255}
	atom := func(typ string, data []byte) []byte {
		return append([]byte{0, 0, 0, byte(8 + len(data))}, append([]byte(typ), data...)...)
	}
	for name, b := range map[string][]byte{
		"config":            good,
		"with a layout":     append(append([]byte{}, good...), atom("chan", make([]byte, 16))...),
		"after frma, alac":  append(atom("frma", []byte("alac")), atom("alac", append([]byte{0, 0, 0, 0}, good...))...),
		"after its version": append(atom("alac", []byte{0, 0, 0, 0}), good...),
	} {
		if c, err := ParseConfig(b); err != nil || c != want {
			t.Errorf("%s: %+v, %v", name, c, err)
		}
	}
	edit := func(i int, v byte) []byte {
		b := append([]byte{}, good...)
		b[i] = v
		return b
	}
	for name, c := range map[string]struct {
		b    []byte
		want error
	}{
		"short":             {good[:23], ErrFormat},
		"version 1":         {edit(4, 1), errors.ErrUnsupported},
		"8 bits":            {edit(5, 8), errors.ErrUnsupported},
		"no channels":       {edit(9, 0), errors.ErrUnsupported},
		"9 channels":        {edit(9, 9), errors.ErrUnsupported},
		"frames of nothing": {edit(2, 0), ErrFormat},
		"huge frames":       {edit(1, 2), ErrFormat},
		"no Rice limit":     {edit(8, 0), ErrFormat},
		"no rate":           {append(append([]byte{}, good[:20]...), 0, 0, 0, 0), ErrFormat},
	} {
		if _, err := ParseConfig(c.b); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
