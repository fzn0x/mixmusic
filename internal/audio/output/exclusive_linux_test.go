//go:build linux && !android && (amd64 || arm64)

package output

import (
	"errors"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

// TestALSAFormats checks the snd_pcm_format_t of each format a stream asks
// a card's raw device for, as alsa-lib's pcm.h numbers them.
func TestALSAFormats(t *testing.T) {
	for f, want := range map[sampleFormat]int32{
		int16Samples:    2,
		low24Samples:    6,
		int32Samples:    10,
		float32Samples:  14,
		packed24Samples: 32,
		int24Samples:    -1,
	} {
		if got := alsaFormatOf(f); got != want {
			t.Errorf("%+v: %d, want %d", f, got, want)
		}
	}
	for _, bits := range []int{0, 16, 24, 32} {
		for _, f := range rawFormats(bits) {
			if alsaFormatOf(f) < 0 {
				t.Errorf("%d bits: %+v has no ALSA format", bits, f)
			}
		}
	}
}

// audioTest skips a test that opens the audio device, but with
// MIXMUSIC_AUDIO=1.
func audioTest(t *testing.T) {
	t.Helper()
	if os.Getenv("MIXMUSIC_AUDIO") != "1" {
		t.Skip("MIXMUSIC_AUDIO=1 runs the tests that open the audio device")
	}
}

// TestSinkProperties reads the sound server's sinks, their properties
// included, which checks pa_sink_info's layout up to them: a sink's
// device.description is its description.
func TestSinkProperties(t *testing.T) {
	audioTest(t)
	sinks, ok := pulseSinks()
	if !ok {
		t.Skip("no sound server")
	}
	server := pulseServer()
	t.Logf("server %q", server)
	if server == "" {
		t.Error("the server tells no name")
	}
	for _, s := range sinks {
		t.Logf("%q: %q, card %d, device %d", s.name, s.description, s.card, s.device)
	}
	descOnce.Do(func() {
		descCallback = purego.NewCallback(func(c uintptr, info *paSinkInfo, eol int32, user uintptr) {
			if eol == 0 && info != nil && info.proplist != 0 {
				descHeard = append(descHeard, [2]string{cString(info.description),
					cString(paProplistGets(info.proplist, cstr("device.description")))})
			}
		})
	})
	sinkMu.Lock()
	descHeard = nil
	ok = pulseAsk(func(c uintptr) uintptr { return paContextGetSinkInfoList(c, descCallback, 0) })
	heard := descHeard
	sinkMu.Unlock()
	if !ok || len(heard) != len(sinks) {
		t.Fatalf("heard %d sinks' properties of %d", len(heard), len(sinks))
	}
	for _, h := range heard {
		if h[0] != h[1] {
			t.Errorf("description %q, device.description %q", h[0], h[1])
		}
	}
}

var (
	descOnce     sync.Once
	descCallback uintptr
	descHeard    [][2]string
)

// TestExclusiveSink plays half a second of silence on the sound server's
// default sink, asked for to itself: it plays shared, at the rate asked,
// and Mode says the server shares it.
func TestExclusiveSink(t *testing.T) {
	audioTest(t)
	def, ok := sinkNamed(defaultSink)
	if !ok {
		t.Skip("no sound server")
	}
	var mu sync.Mutex
	var told []Mode
	var frames atomic.Int64
	s, err := Open(Options{Channels: 2, Render: func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) },
		Device: def.name, Exclusive: true, Bits: 16, Rate: 44100, Mode: func(m Mode) { mu.Lock(); told = append(told, m); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	s.Stop()
	mu.Lock()
	defer mu.Unlock()
	t.Logf("modes %+v, %d frames", told, frames.Load())
	if len(told) == 0 {
		t.Fatal("Mode told nothing")
	}
	m := told[0]
	var server *SoundServer
	if m.Exclusive || m.Rate != 44100 || !errors.As(m.Shared, &server) || !errors.Is(m.Shared, ErrExclusiveShared) || server.Name == "" {
		t.Errorf("mode %+v", m)
	}
}

// TestRawStream plays half a second of silence on each card's raw device
// to itself: Mode tells, before render plays, that it has it, at the rate
// asked where the card takes it, render is called for about as many
// frames as play, and the card's mixer gets back its levels. Where the
// sound server holds the card, it plays through the server on the same
// card and says so. It runs only with MIXMUSIC_AUDIO=1, where the system
// has a card.
func TestRawStream(t *testing.T) {
	audioTest(t)
	raws := systemRawDevices()
	if len(raws) == 0 {
		t.Skip("no card's raw device")
	}
	for _, d := range raws {
		t.Run(d.Name, func(t *testing.T) {
			card, _, _ := rawCard(d.ID[len(alsaPrefix):])
			index := -1
			if loadRaw() == nil {
				index = cardIndex(card)
			}
			_, before, _ := openMixer(index)
			var mu sync.Mutex
			var told []Mode
			var frames atomic.Int64
			s, err := Open(Options{Channels: 2, Render: func(out []float32, ch int) { clear(out); frames.Add(int64(len(out) / ch)) },
				Device: d.ID, Exclusive: true, Bits: 16, Rate: 44100, Volume: 1,
				Mode: func(m Mode) {
					if frames.Load() != 0 {
						t.Errorf("Mode told %+v after render played", m)
					}
					mu.Lock()
					told = append(told, m)
					mu.Unlock()
				}})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			time.Sleep(500 * time.Millisecond)
			s.Stop()
			elapsed := time.Since(start)
			_, after, _ := openMixer(index)
			mu.Lock()
			defer mu.Unlock()
			m := told[0]
			t.Logf("mode %+v; mixer before %v, after %v", m, before, after)
			if !slices.Equal(before, after) {
				t.Errorf("the mixer had %v, and has %v after the stream", before, after)
			}
			if !m.Exclusive {
				if m.Shared == nil {
					t.Errorf("plays shared, and Mode says not why: %+v", m)
				}
				t.Skipf("the card plays shared: %v", m.Shared)
			}
			want := elapsed.Seconds() * float64(m.Rate)
			if got := float64(frames.Load()); got < want*0.7 || got > want*1.3+float64(m.Rate)/5 {
				t.Errorf("rendered %.0f frames in %v, want about %.0f", got, elapsed, want)
			}
		})
	}
}

// TestOpenRawNull opens ALSA's null device as a raw one, which takes every
// format at every rate: the stream asks for the narrowest format that
// holds the track's samples, at the track's rate, reads back what it got,
// and writes a moment of silence. It runs with MIXMUSIC_AUDIO=1 where
// ALSA's library is installed, with no card needed.
func TestOpenRawNull(t *testing.T) {
	audioTest(t)
	if err := loadRaw(); err != nil {
		t.Skip(err)
	}
	var d dither
	for _, c := range []struct {
		bits, rate int
		want       sampleFormat
	}{
		{16, 44100, int16Samples},
		{24, 96000, low24Samples},
		{0, 48000, float32Samples},
		{32, 192000, int32Samples},
	} {
		dev, err := openRaw("null", "null", 0, c.bits, c.rate, &d)
		if err != nil {
			t.Fatalf("%d bits at %d Hz: %v", c.bits, c.rate, err)
		}
		if dev.format != c.want || dev.rate() != c.rate || dev.channels() != 2 {
			t.Errorf("%d bits at %d Hz: %+v at %d Hz", c.bits, c.rate, dev.format, dev.rate())
		}
		if err := dev.write(make([]float32, 2*periodOf(c.rate))); err != nil {
			t.Errorf("%d bits at %d Hz: writing: %v", c.bits, c.rate, err)
		}
		dev.close()
	}
}
