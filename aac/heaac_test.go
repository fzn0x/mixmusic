package aac

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/mp4"
)

// heFile is a file of HE-AAC of testdata. None of ffmpeg's encoders, nor
// any other free encoder at hand, makes HE-AAC: these come from FFmpeg's
// FATE suite, of the conformance streams of ISO/IEC 14496-4, whose
// fixtures.json entry tells where each comes from and what it is, and
// holds the sketches of ffmpeg's decode, as for the other fixtures.
type heFile struct {
	name, source, about string
	// rate is the sampling frequency SBR outputs, and ps whether the
	// stream holds parametric stereo.
	rate int
	ps   bool
}

var heFiles = []heFile{
	{"al_sbr_cm_48_2.mp4", "https://fate-suite.ffmpeg.org/aac/al_sbr_cm_48_2.mp4",
		"HE-AAC v1 in MP4, in stereo at 48 kHz on a core at 24 kHz, signalled in a sync extension; its SBR header comes in its 378th frame, the frames before playing their core alone, and its channels' SBR is coupled",
		48000, false},
	{"al_sbr_ps_04_new.mp4", "https://fate-suite.ffmpeg.org/aac/al_sbr_ps_04_new.mp4",
		"HE-AAC v2 in MP4, at 32 kHz on a mono core at 16 kHz of a program config element, signalled in a sync extension; its SBR header and its parametric stereo, of IID, IPD and OPD, come in its 54th frame",
		32000, true},
	{"sbr_i-ps_i.mp4", "https://fate-suite.ffmpeg.org/aac/CT_DecoderCheck/sbr_i-ps_i.mp4",
		"HE-AAC v2 in MP4, at 44.1 kHz on a mono core at 22.05 kHz, its SBR and its parametric stereo of ICC signalled only by their data in its frames",
		44100, true},
	{"sbr_i-ps_i.aac", "https://fate-suite.ffmpeg.org/aac/CT_DecoderCheck/sbr_i-ps_i.aac",
		"the stream of sbr_i-ps_i.mp4 in ADTS, after an ID3 tag",
		44100, true},
}

// heSNR is the SNR, in dB, the decoder's decode of an HE-AAC file has
// against ffmpeg's at least. Two float decoders of the standard differ by
// their rounding: ffmpeg's in float32, this decoder's in float64 but for
// the core's float32, add up through the QMF banks and SBR's gains to
// some 130 dB, which the files reach. ffmpeg interpolates the phases of
// the two hybrid bands of negative frequencies of IPD and OPD otherwise
// than the standard does (ps.go), which al_sbr_ps_04_new, the one file of
// IPD and OPD, decodes to 96 dB of. A wrong band, gain, table entry or
// phase costs far more: 20 to 30 dB.
const heSNR = 90

// heFrames returns the config of a file of testdata, MP4 or ADTS, and the
// raw data blocks of its frames.
func heFrames(t testing.TB, name string) (Config, [][]byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(name) == ".aac" {
		// Past the ID3 tag, to the first frame another follows.
		for i := 0; i+ADTSHeaderSize < len(data); i++ {
			if h, err := ParseADTS(data[i:]); err == nil && i+h.Length+2 <= len(data) && data[i+h.Length] == 0xFF {
				data = data[i:]
				break
			}
		}
		cfg, frames, err := readADTS(data)
		if err != nil {
			t.Fatal(err)
		}
		return cfg, frames
	}
	r, err := mp4.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(r.Track().Config)
	if err != nil {
		t.Fatal(err)
	}
	var frames [][]byte
	for {
		p, err := r.ReadPacket()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, p.Data)
	}
	return cfg, frames
}

// heDecode decodes a file of HE-AAC whole into interleaved stereo, with a
// decoder of the config ProbeConfig gives, which it returns.
func heDecode(t testing.TB, f heFile) ([]float32, *Decoder) {
	t.Helper()
	cfg, frames := heFrames(t, f.name)
	d, err := NewDecoder(ProbeConfig(cfg, frames[0]))
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]float32, 2*MaxFrameLength)
	var out []float32
	for i, fr := range frames {
		n, err := d.Decode(fr, pcm)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		out = append(out, pcm[:2*n]...)
	}
	return out, d
}

// checkHE checks what the decoder of f outputs: at twice the core's rate,
// in stereo, of two channels that differ for parametric stereo.
func checkHE(t *testing.T, f heFile, pcm []float32, d *Decoder) {
	t.Helper()
	cfg := d.Config()
	if !cfg.SBR || d.SampleRate() != f.rate || f.rate != 2*cfg.SampleRate || d.FrameLength() != MaxFrameLength {
		t.Errorf("%+v: %d Hz, frames of %d", cfg, d.SampleRate(), d.FrameLength())
	}
	if d.PS() != f.ps || f.ps && cfg.Channels != 1 || !f.ps && cfg.Channels != 2 {
		t.Errorf("%+v: parametric stereo %v", cfg, d.PS())
	}
	var diff float64
	for i := 0; i < len(pcm); i += 2 {
		diff += math.Abs(float64(pcm[i] - pcm[i+1]))
	}
	if diff == 0 {
		t.Error("the channels are the same")
	}
}

// TestHEFixtures decodes the files of HE-AAC and measures the SNR of their
// decodes against ffmpeg's, without ffmpeg, by their sketches, as
// TestFixtures does; go test -run TestHEFixtures -update writes them again
// with ffmpeg.
func TestHEFixtures(t *testing.T) {
	if *update {
		haveFFmpeg(t)
	}
	want := readFixtures(t)
	for _, f := range heFiles {
		t.Run(f.name, func(t *testing.T) {
			ours, d := heDecode(t, f)
			checkHE(t, f, ours, d)
			if *update {
				ref := ffmpegDecode(t, filepath.Join("testdata", f.name))
				var energy float64
				for _, v := range ref {
					energy += float64(v) * float64(v)
				}
				snr, _, _ := compare(ref, 2, ours, nil)
				want[f.name] = &fixture{Source: f.source, About: f.about, Frames: len(ours) / 2 / MaxFrameLength,
					Rate: d.SampleRate(), Channels: 2, Energy: energy, Sketches: sketch(ref, 2, false), SNR: math.Round(snr*10) / 10}
			}
			w := want[f.name]
			if w == nil {
				t.Fatalf("%s isn't in fixtures.json", f.name)
			}
			if frames := len(ours) / 2 / MaxFrameLength; frames != w.Frames || d.SampleRate() != w.Rate {
				t.Errorf("%d frames at %d Hz, want %d at %d Hz", frames, d.SampleRate(), w.Frames, w.Rate)
			}
			snr := sketchSNR(w, ours, 2)
			t.Logf("SNR about %.1f dB (%.1f dB when made)", snr, w.SNR)
			if snr < heSNR {
				t.Errorf("SNR about %.1f dB", snr)
			}
		})
	}
	if *update {
		writeFixtures(t, want)
	}
}

// TestHEFFmpeg decodes the files of HE-AAC with ffmpeg, when it is on the
// PATH, and checks that the decoder decodes them to as many samples, at
// the rate and of the channels ffmpeg tells, within heSNR of its decode.
func TestHEFFmpeg(t *testing.T) {
	haveFFmpeg(t)
	for _, f := range heFiles {
		t.Run(f.name, func(t *testing.T) {
			path := filepath.Join("testdata", f.name)
			ref := ffmpegDecode(t, path)
			ours, d := heDecode(t, f)
			checkHE(t, f, ours, d)
			if info, ok := ffprobe(t, path); ok && info != fmt.Sprintf("%d|2", f.rate) {
				t.Errorf("ffprobe tells %q of the rate and the channels, want %d Hz in stereo", info, f.rate)
			}
			if len(ref) != len(ours) {
				t.Errorf("ffmpeg decodes %d samples, the decoder %d", len(ref)/2, len(ours)/2)
			}
			snr, worst, worstSNR := compare(ref, 2, ours, nil)
			t.Logf("SNR %.1f dB, worst frame %d at %.1f dB", snr, worst, worstSNR)
			if snr < heSNR {
				t.Errorf("SNR %.1f dB", snr)
			}
		})
	}
}

// ffprobe returns what ffprobe tells of the audio of the file at path,
// its rate and its channels, as "rate|channels", when it is on the PATH.
func ffprobe(t testing.TB, path string) (string, bool) {
	t.Helper()
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return "", false
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=sample_rate,channels", "-of", "compact=p=0:nk=1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	return strings.TrimSpace(string(out)), true
}

// BenchmarkHEDecode decodes the frames of al_sbr_cm_48_2.mp4 that SBR
// makes, some 16 seconds of stereo at 48 kHz.
func BenchmarkHEDecode(b *testing.B) {
	cfg, frames := heFrames(b, heFiles[0].name)
	pcm := make([]float32, 2*MaxFrameLength)
	for b.Loop() {
		d, err := NewDecoder(cfg)
		if err != nil {
			b.Fatal(err)
		}
		for _, f := range frames[377:] {
			d.Decode(f, pcm)
		}
	}
}

// TestProbeConfig tells SBR and parametric stereo signalled only in the
// frames, and leaves a config of AAC-LC as it is.
func TestProbeConfig(t *testing.T) {
	lc, frames := fixtureFrames(t, "stereo-44k-clicks")
	if got := ProbeConfig(lc, frames[0]); got != lc {
		t.Errorf("AAC-LC: %+v", got)
	}
	cfg, frames := heFrames(t, "sbr_i-ps_i.mp4")
	want := Config{ObjectType: ObjectTypeLC, SampleRate: 22050, Channels: 1}
	if cfg != want {
		t.Errorf("sbr_i-ps_i.mp4's config: %+v", cfg)
	}
	want.SBR, want.SBRRate, want.PS = true, 44100, true
	if got := ProbeConfig(cfg, frames[0]); got != want {
		t.Errorf("ProbeConfig = %+v, want %+v", got, want)
	}
	// Explicit SBR, whose parametric stereo comes later.
	cfg, frames = heFrames(t, "al_sbr_ps_04_new.mp4")
	want = Config{ObjectType: ObjectTypeLC, SampleRate: 16000, Channels: 1, SBR: true, SBRRate: 32000}
	if got := ProbeConfig(cfg, frames[0]); cfg != want || got != want {
		t.Errorf("al_sbr_ps_04_new.mp4: %+v, ProbeConfig %+v; want %+v", cfg, got, want)
	}
}

// TestSBRCodebooks checks that each codebook of SBR and of parametric
// stereo is a complete prefix code, and that the decoder reads each
// codeword back as its value, whatever bits follow it.
func TestSBRCodebooks(t *testing.T) {
	initHE()
	rng := rand.New(rand.NewPCG(1, 2))
	for name, c := range map[string]struct {
		table [][2]uint32
		book  *sbrBook
	}{
		"t_huffman_env_1_5dB": {sbrTEnv15[:], &tEnvBooks[0]}, "f_huffman_env_1_5dB": {sbrFEnv15[:], &fEnvBooks[0]},
		"t_huffman_env_bal_1_5dB": {sbrTEnvBal15[:], &tBalBooks[0]}, "f_huffman_env_bal_1_5dB": {sbrFEnvBal15[:], &fBalBooks[0]},
		"t_huffman_env_3_0dB": {sbrTEnv30[:], &tEnvBooks[1]}, "f_huffman_env_3_0dB": {sbrFEnv30[:], &fEnvBooks[1]},
		"t_huffman_env_bal_3_0dB": {sbrTEnvBal30[:], &tBalBooks[1]}, "f_huffman_env_bal_3_0dB": {sbrFEnvBal30[:], &fBalBooks[1]},
		"t_huffman_noise_3_0dB": {sbrTNoise30[:], &tNoiseBook}, "t_huffman_noise_bal_3_0dB": {sbrTNoiseBal30[:], &tNoiseBalBook},
		"iid_df": {psIIDDF[:], &psIIDBooks[0][0]}, "iid_dt": {psIIDDT[:], &psIIDBooks[0][1]},
		"iid_fine_df": {psIIDFineDF[:], &psIIDBooks[1][0]}, "iid_fine_dt": {psIIDFineDT[:], &psIIDBooks[1][1]},
		"icc_df": {psICCDF[:], &psICCBooks[0]}, "icc_dt": {psICCDT[:], &psICCBooks[1]},
		"ipd_df": {psIPDDF[:], &psIPDBooks[0]}, "ipd_dt": {psIPDDT[:], &psIPDBooks[1]},
		"opd_df": {psOPDDF[:], &psOPDBooks[0]}, "opd_dt": {psOPDDT[:], &psOPDBooks[1]},
	} {
		kraft := new(big.Rat)
		for _, e := range c.table {
			kraft.Add(kraft, big.NewRat(1, 1<<e[0]))
		}
		if kraft.Cmp(big.NewRat(1, 1)) != 0 {
			t.Errorf("%s: Kraft sum %v", name, kraft)
		}
		for i, e := range c.table {
			var w bitWriter
			w.write(e[1], int(e[0]))
			w.write(rng.Uint32()>>8, 24)
			var r bitReader
			r.init(w.data)
			if v := r.decodeSBR(c.book); v != i-c.book.lav || r.pos != int(e[0]) {
				t.Errorf("%s: codeword %d reads as %d, of %d bits", name, i, v, r.pos)
			}
		}
	}
}

// TestSBRBands checks the tables the headers of the files derive, which
// decode as ffmpeg decodes them: linear bands of 2 from a crossover as low
// as band 8, in 6 patches, and logarithmic ones, 10 an octave.
func TestSBRBands(t *testing.T) {
	for _, c := range []struct {
		rate                int
		h                   sbrHeader
		master              []int
		kx, m, nQ           int
		patchBands, patchAt []int
	}{
		{44100, sbrHeader{ampRes: 1, stopFreq: 8, alterScale: 1, noiseBands: 2, limiterBands: 2, limiterGains: 2, interpolFreq: 1, smoothing: 1},
			[]int{8, 9, 11, 13, 15, 17, 19, 21, 23, 25, 27, 29, 31, 33, 35, 37, 39, 41, 43}, 8, 35, 5,
			[]int{5, 6, 6, 6, 6, 6}, []int{2, 1, 1, 1, 1, 1}},
		{48000, sbrHeader{ampRes: 1, startFreq: 12, stopFreq: 9, freqScale: 2, alterScale: 1, noiseBands: 3, limiterBands: 2, limiterGains: 2, interpolFreq: 1, smoothing: 1},
			nil, 22, 23, 3, []int{20, 3}, []int{2, 18}},
	} {
		b, err := newSBRBands(c.rate, &c.h)
		if err != nil {
			t.Fatal(err)
		}
		if c.master != nil && !slices.Equal(b.master[:b.nMaster+1], c.master) {
			t.Errorf("%+v: master %v", c.h, b.master[:b.nMaster+1])
		}
		if b.kx != c.kx || b.m != c.m || b.nQ != c.nQ ||
			!slices.Equal(b.patchBands[:b.patches], c.patchBands) || !slices.Equal(b.patchStarts[:b.patches], c.patchAt) {
			t.Errorf("%+v: kx %d, M %d, %d noise bands, patches %v from %v", c.h, b.kx, b.m, b.nQ, b.patchBands[:b.patches], b.patchStarts[:b.patches])
		}
		if b.lim[0] != b.kx || b.lim[b.nLim] != b.kx+b.m {
			t.Errorf("%+v: limiter bands %v", c.h, b.lim[:b.nLim+1])
		}
	}
	for _, c := range []struct {
		rate int
		h    sbrHeader
	}{
		{44100, sbrHeader{startFreq: 15}},                         // stops below its start
		{44100, sbrHeader{startFreq: 9, xover: 7}},                // crosses over past its 4 bands
		{48000, sbrHeader{stopFreq: 13, freqScale: 2}},            // 57 bands wide, past 32
		{96000, sbrHeader{startFreq: 15, stopFreq: 15, xover: 0}}, // to band 72
	} {
		if _, err := newSBRBands(c.rate, &c.h); !errors.Is(err, errSBR) {
			t.Errorf("%d Hz, %+v: %v", c.rate, c.h, err)
		}
	}
}

// TestHEReset decodes from frames in the middle of a file after Reset, as
// after a seek, which decode, and settle to the decode of the whole once
// the stream codes its envelopes anew: in its frames that carry a header,
// here.
func TestHEReset(t *testing.T) {
	f := heFiles[2]
	whole, _ := heDecode(t, f)
	cfg, frames := heFrames(t, f.name)
	d, err := NewDecoder(ProbeConfig(cfg, frames[0]))
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]float32, 2*MaxFrameLength)
	for _, start := range []int{1, 21, 64} {
		d.Reset()
		var sig, noise float64
		for k := start; k < start+30; k++ {
			n, err := d.Decode(frames[k], pcm)
			if err != nil {
				t.Fatal(err)
			}
			if k < start+26 {
				continue
			}
			for j := range 2 * n {
				r, o := float64(whole[k*2*MaxFrameLength+j]), float64(pcm[j])
				sig += r * r
				noise += (r - o) * (r - o)
			}
		}
		if s := 10 * math.Log10(sig/noise); s < 60 {
			t.Errorf("from frame %d: %.1f dB from the whole decode", start, s)
		}
	}
}
