package loudness

import (
	"math"
	"testing"
)

// tone is a part of a test signal: a 1 kHz sine of a peak level, in dBFS,
// for a time, in seconds.
type tone struct{ dbfs, secs float64 }

// sines is a stereo signal at a rate of tones one after the other, in
// phase in both channels, as EBU Tech 3341's test signals are.
func sines(rate int, tones ...tone) []float32 {
	var pcm []float32
	n := 0
	for _, t := range tones {
		a := math.Pow(10, t.dbfs/20)
		for range int(math.Round(t.secs * float64(rate))) {
			v := float32(a * math.Sin(2*math.Pi*1000*float64(n)/float64(rate)))
			pcm = append(pcm, v, v)
			n++
		}
	}
	return pcm
}

// measure measures pcm of channels at a rate, given in pieces of odd sizes,
// as a decoder gives them.
func measure(t *testing.T, rate, channels int, pcm []float32) *Meter {
	t.Helper()
	m, err := New(rate, channels)
	if err != nil {
		t.Fatal(err)
	}
	for len(pcm) > 0 {
		n := min(len(pcm), 1153*channels)
		m.Write(pcm[:n])
		pcm = pcm[n:]
	}
	return m
}

// TestKWeighting48k makes the K-weighting at 48 kHz, which gives the
// coefficients of BS.1770-4's Tables 1 and 2.
func TestKWeighting48k(t *testing.T) {
	k := newKWeighting(48000)
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"shelf b0", k.shelf.b0, 1.53512485958697}, {"shelf b1", k.shelf.b1, -2.69169618940638},
		{"shelf b2", k.shelf.b2, 1.19839281085285}, {"shelf a1", k.shelf.a1, -1.69065929318241},
		{"shelf a2", k.shelf.a2, 0.73248077421585},
		{"high b0", k.high.b0, 1}, {"high b1", k.high.b1, -2}, {"high b2", k.high.b2, 1},
		{"high a1", k.high.a1, -1.99004745483398}, {"high a2", k.high.a2, 0.99007225036621},
	} {
		if math.Abs(c.got-c.want) > 1e-9 {
			t.Errorf("%s: %.14f, want %.14f", c.name, c.got, c.want)
		}
	}
}

// TestTech3341 measures the test signals of EBU Tech 3341 (2023) whose
// integrated loudness its Table 1 tells, cases 1 to 6, made as it
// describes them, at 48 kHz and at the rates music files have: each
// within its 0.1 LU.
func TestTech3341(t *testing.T) {
	for _, rate := range []int{48000, 44100, 96000, 32000} {
		for _, c := range []struct {
			name string
			pcm  []float32
			want float64
		}{
			{"case 1", sines(rate, tone{-23, 20}), -23},
			{"case 2", sines(rate, tone{-33, 20}), -33},
			{"case 3", sines(rate, tone{-36, 10}, tone{-23, 60}, tone{-36, 10}), -23},
			{"case 4", sines(rate, tone{-72, 10}, tone{-36, 10}, tone{-23, 60}, tone{-36, 10}, tone{-72, 10}), -23},
			{"case 5", sines(rate, tone{-26, 20}, tone{-20, 20.1}, tone{-26, 20}), -23},
		} {
			got, ok := measure(t, rate, 2, c.pcm).Integrated()
			if !ok || math.Abs(got-c.want) > 0.1 {
				t.Errorf("%s at %d Hz: %.3f LUFS, %v; want %.1f ±0.1", c.name, rate, got, ok, c.want)
			}
		}
		// Case 6: 5.0 surround, -28 dBFS in L and R, -24 in C, -30 in Ls
		// and Rs, in the six channels of 5.1 the engine plays, the LFE
		// silent.
		levels := [6]float64{-28, -28, -24, math.Inf(-1), -30, -30}
		var pcm []float32
		for n := range 20 * rate {
			s := math.Sin(2 * math.Pi * 1000 * float64(n) / float64(rate))
			for _, db := range levels {
				pcm = append(pcm, float32(math.Pow(10, db/20)*s))
			}
		}
		got, ok := measure(t, rate, 6, pcm).Integrated()
		if !ok || math.Abs(got+23) > 0.1 {
			t.Errorf("case 6 at %d Hz: %.3f LUFS, %v; want -23.0 ±0.1", rate, got, ok)
		}
	}
}

// TestGates measures what the gates leave out: silence, and blocks more
// than 10 LU below the rest, and a signal too short for a block, or
// silent, has no loudness.
func TestGates(t *testing.T) {
	// 20 s at -23 then 20 s of silence: the silence is below the
	// absolute gate.
	pcm := append(sines(48000, tone{-23, 20}), make([]float32, 2*20*48000)...)
	if got, ok := measure(t, 48000, 2, pcm).Integrated(); !ok || math.Abs(got+23) > 0.05 {
		t.Errorf("with silence: %.3f, %v; want -23", got, ok)
	}
	// 20 s at -23 then 20 s at -40, above the absolute gate but 17 LU
	// below: the relative gate leaves it out.
	if got, ok := measure(t, 48000, 2, sines(48000, tone{-23, 20}, tone{-40, 20})).Integrated(); !ok || math.Abs(got+23) > 0.05 {
		t.Errorf("with a quiet part: %.3f, %v; want -23", got, ok)
	}
	// 20 s at -23 then 20 s at -29, 6 LU below: both count, as the mean
	// of their powers.
	want := loudnessOf((power(-23) + power(-29)) / 2)
	if got, ok := measure(t, 48000, 2, sines(48000, tone{-23, 20}, tone{-29, 20})).Integrated(); !ok || math.Abs(got-want) > 0.05 {
		t.Errorf("with a part 6 LU down: %.3f, %v; want %.3f", got, ok, want)
	}
	for name, pcm := range map[string][]float32{
		"0.3 s": sines(48000, tone{-23, 0.3}), "silence": make([]float32, 2*48000*5), "none": nil,
	} {
		if got, ok := measure(t, 48000, 2, pcm).Integrated(); ok {
			t.Errorf("%s: %.3f LUFS, want none", name, got)
		}
	}
	// 0.4 s is a block.
	if _, ok := measure(t, 48000, 2, sines(48000, tone{-23, 0.4})).Integrated(); !ok {
		t.Error("0.4 s: no loudness")
	}
}

// TestMono measures one channel as BS.1770 sums channels: a mono signal
// is 3 LU below the same in both of two, as the engine plays a mono file.
func TestMono(t *testing.T) {
	stereo := sines(48000, tone{-20, 10})
	mono := make([]float32, len(stereo)/2)
	for i := range mono {
		mono[i] = stereo[2*i]
	}
	s, _ := measure(t, 48000, 2, stereo).Integrated()
	m, _ := measure(t, 48000, 1, mono).Integrated()
	if math.Abs(s-m-10*math.Log10(2)) > 0.01 {
		t.Errorf("stereo %.3f, mono %.3f: not 3.01 LU apart", s, m)
	}
}

// TestNew refuses audio it can't measure.
func TestNew(t *testing.T) {
	for _, c := range [][2]int{{4000, 2}, {48000, 0}, {48000, 9}, {1 << 20, 2}} {
		if _, err := New(c[0], c[1]); err == nil {
			t.Errorf("New(%d, %d) measures", c[0], c[1])
		}
	}
}

// BenchmarkMeter measures a second of stereo audio at 44.1 kHz.
func BenchmarkMeter(b *testing.B) {
	pcm := sines(44100, tone{-20, 1})
	m, _ := New(44100, 2)
	b.SetBytes(int64(len(pcm) * 4))
	for b.Loop() {
		m.Write(pcm)
	}
}
