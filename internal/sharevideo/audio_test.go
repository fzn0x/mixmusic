package sharevideo

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// flat is a song of ch channels at rate, of samples of 1, length long.
type flat struct {
	ch, rate int
	length   time.Duration
	asked    []Stretch
}

func (f *flat) Channels() int { return f.ch }

func (f *flat) ReadChannels(from, to time.Duration, fn func(pcm []float32, ch int)) error {
	f.asked = append(f.asked, Stretch{from, to})
	n := framesOf(min(to, f.length)-from, f.rate)
	pcm := make([]float32, 1000*f.ch)
	for i := range pcm {
		pcm[i] = 1
	}
	for n > 0 {
		k := min(n, 1000)
		fn(pcm[:k*int64(f.ch)], f.ch)
		n -= k
	}
	return nil
}

func TestWriteAudio(t *testing.T) {
	const rate = 48000
	song := &flat{ch: 2, rate: rate, length: 20 * time.Second}
	stretches := []Stretch{{2 * time.Second, 3 * time.Second}, {19 * time.Second, 21 * time.Second}}
	path := filepath.Join(t.TempDir(), "a.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteAudio(f, song, rate, stretches); err != nil {
		t.Fatal(err)
	}
	f.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if string(data[:4]) != "RIFF" || string(data[8:16]) != "WAVEfmt " || le.Uint16(data[20:]) != 3 ||
		le.Uint16(data[22:]) != 2 || le.Uint32(data[24:]) != rate || string(data[50:54]) != "data" {
		t.Fatalf("header % x", data[:wavHeader])
	}
	frames := 3 * rate // 1 s, then 2 s of which the song has 1
	if got := le.Uint32(data[54:]); got != uint32(frames*2*4) {
		t.Fatalf("data of %d bytes, want %d", got, frames*2*4)
	}
	if got := le.Uint32(data[4:]); int(got) != len(data)-8 {
		t.Fatalf("RIFF of %d bytes, the file has %d", got, len(data)-8)
	}
	if got := le.Uint32(data[46:]); got != uint32(frames) {
		t.Fatalf("fact says %d frames", got)
	}
	sample := func(frame, k int) float32 {
		return math.Float32frombits(le.Uint32(data[wavHeader+4*(2*frame+k):]))
	}
	ramp := int(fade.Seconds() * rate)
	for _, c := range []struct {
		frame int
		want  float32
	}{
		{0, 0}, {ramp / 2, 0.5}, {ramp, 1}, {rate / 2, 1}, // fades in
		{rate - 1, 0}, {rate - 1 - ramp/2, 0.5}, // out at the join
		{rate, 0}, {rate + ramp, 1}, {rate + rate/2, 1}, // the next fades in
		{2*rate - 1, 1}, {2 * rate, 0}, {2*rate + rate/2, 0}, {3*rate - 1, 0}, // the song ended: silence
	} {
		for k := range 2 {
			if got := sample(c.frame, k); math.Abs(float64(got-c.want)) > 0.01 {
				t.Errorf("frame %d, channel %d = %v, want %v", c.frame, k, got, c.want)
			}
		}
	}
	if len(song.asked) != 2 || song.asked[0] != stretches[0] || song.asked[1] != stretches[1] {
		t.Errorf("asked %v", song.asked)
	}
}
