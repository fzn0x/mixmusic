package ape

import (
	"bytes"
	"crypto/md5"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var levels = []int{1000, 2000, 3000, 4000, 5000}

// sound makes n samples of each of the channels, of the kind asked, at the
// bits of a sample.
func sound(kind string, channels, bits, n int) [][]int32 {
	rnd := rand.New(rand.NewPCG(uint64(n), uint64(bits)))
	full := float64(int64(1)<<(bits-1) - 1)
	s := make([][]int32, channels)
	for c := range s {
		s[c] = make([]int32, n)
		for i := range s[c] {
			t := float64(i) / 44100
			switch kind {
			case "music":
				v := 0.3*math.Sin(2*math.Pi*220*t) + 0.2*math.Sin(2*math.Pi*(331+float64(c))*t) + 0.1*math.Sin(2*math.Pi*1760*t*(1+t))
				s[c][i] = int32((v + 0.02*(rnd.Float64()-0.5)) * full)
			case "noise":
				s[c][i] = int32((2*rnd.Float64() - 1) * full)
			case "square":
				s[c][i] = int32(full)
				if i/50%2 == c {
					s[c][i] = -int32(full) - 1
				}
			case "quiet":
				s[c][i] = int32(rnd.IntN(3)) - 1
			case "bursts":
				if i%3000 > 2900 {
					s[c][i] = int32((2*rnd.Float64() - 1) * full)
				}
			case "same":
				s[c][i] = int32(0.5 * full * math.Sin(2*math.Pi*440*t))
			case "left":
				if c == 0 {
					s[c][i] = int32(0.5 * full * math.Sin(2*math.Pi*440*t))
				}
			case "right":
				if c == 1 {
					s[c][i] = int32(0.5 * full * math.Sin(2*math.Pi*440*t))
				}
			case "silence":
			default:
				panic(kind)
			}
		}
	}
	return s
}

// readAll reads the samples of each channel from where r is.
func readAll(t testing.TB, r *Reader) [][]int32 {
	t.Helper()
	all := make([][]int32, r.Info().Channels)
	for {
		s, err := r.Read()
		if err == io.EOF {
			return all
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(s) != len(all) || len(s[0]) == 0 || len(s[0]) > Run || len(s[0]) != len(s[len(s)-1]) {
			t.Fatalf("Read gave %d channels, the first of %d samples", len(s), len(s[0]))
		}
		for c := range s {
			all[c] = append(all[c], s[c]...)
		}
	}
}

func open(t testing.TB, b []byte) *Reader {
	t.Helper()
	r, err := NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// same fails where got isn't want.
func same(t testing.TB, got, want [][]int32) {
	t.Helper()
	for c := range want {
		if len(got[c]) != len(want[c]) {
			t.Fatalf("channel %d: %d samples, want %d", c, len(got[c]), len(want[c]))
		}
		for i := range want[c] {
			if got[c][i] != want[c][i] {
				t.Fatalf("channel %d, sample %d: %d, want %d", c, i, got[c][i], want[c][i])
			}
		}
	}
}

// fixtures are the files of testdata, which the packages that read files
// test with too: encode wrote them, of sound's music, 1.2 seconds each, and
// ffmpeg decodes them to the samples of these MD5s.
//
//	go test -run TestFixtures -write
//
// writes them again.
var fixtures = []struct {
	name     string
	e        encoding
	channels int
	md5      string
}{
	{"stereo-16.ape", encoding{version: 3990, level: 2000, rate: 11025, bits: 16, perFrame: 5000}, 2, "ae3c9f58dcc0141a446ecbdd8bb7cc28"},
	{"insane-24.ape", encoding{version: 3990, level: 5000, rate: 8000, bits: 24, perFrame: 9000}, 1, "5bf60f29b6b1fa7da71ae6d0656bea3f"},
	{"version-398.ape", encoding{version: 3980, level: 4000, rate: 8000, bits: 16, perFrame: 5000}, 2, "47aa7a721f9db655c44595d3f64f2115"},
}

var write = flag.Bool("write", false, "write testdata again")

func TestFixtures(t *testing.T) {
	for _, f := range fixtures {
		path := filepath.Join("testdata", f.name)
		if *write {
			if err := os.WriteFile(path, encode(f.e, sound("music", f.channels, f.e.bits, f.e.rate*6/5)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := readAll(t, open(t, b))
		if got := fmt.Sprintf("%x", md5.Sum(interleave(s, f.e.bits))); got != f.md5 {
			t.Errorf("%s: samples of MD5 %s, want %s", f.name, got, f.md5)
		}
	}
}

// interleave returns the samples of each channel as a WAV file holds them.
func interleave(s [][]int32, bits int) []byte {
	var b []byte
	for i := range s[0] {
		for c := range s {
			b = append(b, byte(s[c][i]), byte(s[c][i]>>8))
			if bits == 24 {
				b = append(b, byte(s[c][i]>>16))
			}
		}
	}
	return b
}

// Every level, coder, size of samples and count of channels gives the
// samples back, of sounds that take each path of a frame.
func TestReadsBack(t *testing.T) {
	for _, level := range levels {
		for _, version := range []int{3980, 3990} {
			for _, bits := range []int{16, 24} {
				for _, channels := range []int{1, 2} {
					t.Run(fmt.Sprintf("%d %d %d bits %d channels", level, version, bits, channels), func(t *testing.T) {
						t.Parallel()
						for _, kind := range []string{"music", "noise", "square", "quiet", "bursts", "same", "left", "right", "silence"} {
							if kind == "right" && channels == 1 {
								continue
							}
							want := sound(kind, channels, bits, 9001)
							b := encode(encoding{version: version, level: level, rate: 44100, bits: bits, perFrame: 5000}, want)
							r := open(t, b)
							i := r.Info()
							if i != (Info{Version: version, Level: level, SampleRate: 44100, Channels: channels, BitsPerSample: bits, Samples: 9001, FrameSamples: 5000}) {
								t.Fatalf("%s: %+v", kind, i)
							}
							got := readAll(t, r)
							if r.damaged {
								t.Fatalf("%s: damaged", kind)
							}
							t.Run(kind, func(t *testing.T) { same(t, got, want) })
						}
					})
				}
			}
		}
	}
}

// A file of any length reads whole, as do the headers it was made with and
// what follows its frames.
func TestReadsLengths(t *testing.T) {
	for _, n := range []int{1, 2, 100, 4999, 5000, 5001, 10000, 10001} {
		want := sound("music", 2, 16, n)
		b := encode(encoding{version: 3990, level: 2000, rate: 48000, bits: 16, perFrame: 5000,
			wavHeader: make([]byte, 45), after: []byte("LIST of a WAV file")}, want)
		same(t, readAll(t, open(t, b)), want)
		tag := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 1, 2}, make([]byte, 130)...)
		same(t, readAll(t, open(t, append(tag, b...))), want)
	}
}

// A seek lands in the run that holds its sample, ahead and back, and what
// is read from there is the file's.
func TestSeeks(t *testing.T) {
	for _, level := range levels {
		want := sound("music", 2, 16, 50000)
		r := open(t, encode(encoding{version: 3990, level: level, rate: 44100, bits: 16, perFrame: 20000}, want))
		for _, s := range []int64{30000, 0, 19999, 20000, 4095, 4096, 4097, 9000, 8000, 49999, 50000, 1 << 40, -1} {
			at, err := r.SeekSample(s)
			if err != nil {
				t.Fatal(err)
			}
			if in := max(0, min(s, 49999)); at > in || at+Run <= in {
				t.Fatalf("level %d: a seek to %d went to %d", level, s, at)
			}
			part := [][]int32{want[0][at:], want[1][at:]}
			if s%2 == 0 {
				same(t, readAll(t, r), part)
				continue
			}
			got, err := r.Read()
			if err != nil {
				t.Fatal(err)
			}
			same(t, got, [][]int32{part[0][:len(got[0])], part[1][:len(got[0])]})
		}
	}
}

// The files of 24 bits that were summed in 64 bits read back, and so do
// those that weren't, where the two differ.
func TestReadsWideSums(t *testing.T) {
	for _, level := range levels {
		want := sound("square", 2, 24, 60000)
		// The start is the same either way: it is found out mid-file.
		copy(want[0], sound("music", 1, 24, 30000)[0])
		copy(want[1], sound("same", 1, 24, 30000)[0])
		var files [2][]byte
		for i, wide := range []bool{false, true} {
			files[i] = encode(encoding{version: 3990, level: level, rate: 44100, bits: 24, perFrame: 25000, wide: wide}, want)
			r := open(t, files[i])
			same(t, readAll(t, r), want)
			if r.told && r.pred[0].wide != wide {
				t.Errorf("level %d: wide is %v, want %v", level, r.pred[0].wide, wide)
			}
			if !r.told {
				t.Errorf("level %d: no sum passed 32 bits", level)
			}
		}
		if bytes.Equal(files[0], files[1]) {
			t.Errorf("level %d: the two are the same file", level)
		}
	}
}

// The rest of a damaged frame is silence, or what its bytes still give,
// within the bits of its samples, and the next frame plays at its time.
func TestPassesOverDamage(t *testing.T) {
	want := sound("music", 2, 16, 30000)
	b := encode(encoding{version: 3990, level: 3000, rate: 44100, bits: 16, perFrame: 10000}, want)
	r := open(t, b)
	start, end := r.src.base+r.starts[1], r.src.base+r.starts[2]
	checksum, last := start+1, end-40
	for _, at := range []int64{checksum, start + 20, (start + end) / 2, last} {
		bad := bytes.Clone(b)
		bad[at] ^= 0x55
		got := readAll(t, open(t, bad))
		if len(got[0]) != 30000 {
			t.Fatalf("%d samples", len(got[0]))
		}
		for c := range got {
			if !slices.Equal(got[c][:10000], want[c][:10000]) || !slices.Equal(got[c][20000:], want[c][20000:]) {
				t.Errorf("byte %d: the frames around the damaged one aren't the file's", at)
			}
			switch damaged := got[c][10000:20000]; at {
			case checksum:
				if !slices.Equal(damaged, want[c][10000:20000]) {
					t.Error("a frame whose checksum alone is damaged isn't the file's")
				}
			case last: // its last samples still come out, wrong or not
			default:
				if slices.ContainsFunc(damaged[9000:], func(v int32) bool { return v != 0 }) {
					t.Errorf("byte %d: the damaged frame doesn't end in silence", at)
				}
			}
		}
	}
}

// A file that was cut reads up to where it ends.
func TestReadsCutFiles(t *testing.T) {
	want := sound("music", 2, 16, 30000)
	b := encode(encoding{version: 3990, level: 2000, rate: 44100, bits: 16, perFrame: 10000}, want)
	r := open(t, b)
	cut := b[:r.src.base+(r.starts[1]+r.starts[2])/2]
	got := readAll(t, open(t, cut))
	if n := len(got[0]); n < 10000 || n >= 20000 {
		t.Fatalf("%d samples", n)
	}
	same(t, got, [][]int32{want[0][:len(got[0])], want[1][:len(got[1])]})
	if at, err := open(t, cut).SeekSample(25000); err != nil || at != 20000 {
		t.Errorf("a seek past the cut: %d, %v", at, err)
	}
}

// What isn't a file this package reads says so, and why.
func TestRefuses(t *testing.T) {
	good := encode(encoding{version: 3990, level: 2000, rate: 44100, bits: 16, perFrame: 5000}, sound("music", 2, 16, 9000))
	with := func(at int, v ...byte) []byte {
		b := bytes.Clone(good)
		copy(b[at:], v)
		return b
	}
	const h = descriptorSize
	for name, c := range map[string]struct {
		b    []byte
		want error
	}{
		"empty":               {nil, ErrFormat},
		"another file":        {[]byte("fLaC and then so much more of it that its headers are whole"), ErrFormat},
		"cut in its headers":  {good[:60], ErrFormat},
		"cut before a frame":  {good[:h+headerSize+8], ErrFormat},
		"cut in its start":    {good[:h+headerSize+8+300], ErrFormat},
		"a start of noise":    {with(h+headerSize+8+16, bytes.Repeat([]byte{0xFF, 0x00, 0xA7}, 500)...), ErrFormat},
		"a frame count alone": {with(h+12, 0xFF, 0xFF, 0xFF, 0x3F), ErrFormat},
		"3.97":                {with(4, 0x82, 0x0F), errors.ErrUnsupported},
		"floats":              {with(3, 'F'), errors.ErrUnsupported},
		"a level of its own":  {with(h, 1, 1), errors.ErrUnsupported},
		"32 bits":             {with(h+16, 32), errors.ErrUnsupported},
		"6 channels":          {with(h+18, 6), errors.ErrUnsupported},
		"no rate":             {with(h+20, 0, 0, 0, 0), ErrFormat},
		"no frames":           {with(h+12, 0, 0, 0, 0), ErrFormat},
		"more frames":         {with(h+12, 9), ErrFormat},
		"a last frame longer": {with(h+8, 0xFF, 0xFF), ErrFormat},
		"frames of 4 billion": {with(h+4, 0xFF, 0xFF, 0xFF, 0xFF), ErrFormat},
		"an empty seek table": {with(h+headerSize, 0, 0, 0, 0, 0, 0, 0, 0), ErrFormat},
		"a table of 4 GB":     {with(16, 0xFF, 0xFF, 0xFF, 0xFF), ErrFormat},
	} {
		if _, err := NewReader(bytes.NewReader(c.b)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// failing fails to read once it gave left bytes, and then reads again.
type failing struct {
	*bytes.Reader
	left int
}

var errFailed = errors.New("the network went")

func (f *failing) Read(b []byte) (int, error) {
	if f.left >= 0 && f.left < len(b) {
		f.left = -1
		return 0, errFailed
	}
	if f.left > 0 {
		f.left -= len(b)
	}
	return f.Reader.Read(b)
}

// An error of the file is returned, not taken for damage, and a seek reads
// on after it.
func TestReturnsReadErrors(t *testing.T) {
	want := sound("noise", 2, 16, 30000)
	b := encode(encoding{version: 3990, level: 1000, rate: 44100, bits: 16, perFrame: 30000}, want)
	r, err := NewReader(&failing{bytes.NewReader(b), 50000})
	if err != nil {
		t.Fatal(err)
	}
	for err == nil {
		_, err = r.Read()
	}
	if !errors.Is(err, errFailed) {
		t.Fatalf("Read: %v", err)
	}
	at, err := r.SeekSample(20000)
	if err != nil {
		t.Fatal(err)
	}
	same(t, readAll(t, r), [][]int32{want[0][at:], want[1][at:]})
}

// An error while the two ways of summing are told apart leaves the
// question open: the file reads back once it can be read again.
func TestReadsWideSumsAfterAnError(t *testing.T) {
	want := sound("square", 2, 24, 40000)
	// It is found out past what NewReader reads.
	copy(want[0], sound("music", 1, 24, 20000)[0])
	copy(want[1], sound("same", 1, 24, 20000)[0])
	b := encode(encoding{version: 3990, level: 2000, rate: 44100, bits: 24, perFrame: 40000, wide: true}, want)
	tried := 0
	for left := 2000; left < 3*len(b); left += 8192 {
		r, err := NewReader(&failing{bytes.NewReader(b), left})
		if err != nil {
			if !errors.Is(err, errFailed) {
				t.Fatal(err)
			}
			continue
		}
		for err == nil {
			_, err = r.Read()
		}
		if err == io.EOF {
			break
		}
		if _, err := r.SeekSample(0); err != nil {
			t.Fatal(err)
		}
		same(t, readAll(t, r), want)
		tried++
	}
	if tried < 5 {
		t.Errorf("only %d of the errors came while it read", tried)
	}
}

// The filters' loop gives what the plain one does, for every length, sign
// and bits of the samples.
func TestDotAdapt(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	fill := func(n int) []int16 {
		s := make([]int16, n)
		for i := range s {
			s[i] = int16(rnd.Uint32())
			if rnd.IntN(8) == 0 {
				s[i] = -1 << 15
			}
		}
		return s
	}
	for _, n := range []int{16, 32, 64, 256, 1280} {
		for s := int32(-1); s <= 1; s++ {
			for off := range 9 {
				m, in, by := fill(n + off)[off:], fill(n + off)[off:], fill(n + off)[off:]
				var sum int32
				want := make([]int16, n)
				for i := range m {
					sum += int32(m[i]) * int32(in[i])
					want[i] = m[i] + int16(s)*by[i]
				}
				plain := slices.Clone(m)
				if got := dotAdaptGo(plain, in, by, s); got != sum || !slices.Equal(plain, want) {
					t.Errorf("dotAdaptGo of %d, %d: %d, want %d", n, s, got, sum)
				}
				if got := dotAdapt(m, in, by, s); got != sum || !slices.Equal(m, want) {
					t.Errorf("dotAdapt of %d, %d: %d, want %d", n, s, got, sum)
				}
			}
		}
	}
}

func BenchmarkRead(b *testing.B) {
	s := sound("music", 2, 16, 44100)
	for _, level := range levels {
		f := encode(encoding{version: 3990, level: level, rate: 44100, bits: 16, perFrame: 44100}, s)
		b.Run(fmt.Sprint(level), func(b *testing.B) {
			for b.Loop() {
				readAll(b, open(b, f))
			}
		})
	}
}
