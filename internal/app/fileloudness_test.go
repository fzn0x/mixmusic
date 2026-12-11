package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
)

// sineWAV writes a WAV file of 16-bit samples, of channels at 44.1 kHz:
// secs of a 1 kHz sine of a peak level, in dBFS, in each channel.
func sineWAV(t *testing.T, path string, channels int, dbfs, secs float64) {
	t.Helper()
	const rate = 44100
	a := math.Pow(10, dbfs/20) * 32767
	var data []byte
	for n := range int(secs * rate) {
		v := int16(math.Round(a * math.Sin(2*math.Pi*1000*float64(n)/rate)))
		for range channels {
			data = binary.LittleEndian.AppendUint16(data, uint16(v))
		}
	}
	f := binary.LittleEndian.AppendUint16(nil, 1)
	f = binary.LittleEndian.AppendUint16(f, uint16(channels))
	f = binary.LittleEndian.AppendUint32(f, rate)
	f = binary.LittleEndian.AppendUint32(f, uint32(rate*2*channels))
	f = binary.LittleEndian.AppendUint16(f, uint16(2*channels))
	f = binary.LittleEndian.AppendUint16(f, 16)
	var b []byte
	for _, c := range []struct {
		id   string
		body []byte
	}{{"fmt ", f}, {"data", data}} {
		b = append(append(b, c.id...), binary.LittleEndian.AppendUint32(nil, uint32(len(c.body)))...)
		b = append(b, c.body...)
	}
	b = append(append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(4+len(b)))...), "WAVE"...), b...)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestMeasureAudio measures a file as the engine plays it: a mono file in
// both of two channels, as the engine plays it on two speakers.
func TestMeasureAudio(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		channels int
		want     float64
	}{{2, -20}, {1, -20}} {
		path := filepath.Join(dir, "tone.wav")
		sineWAV(t, path, c.channels, -20, 5)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := measureAudio(context.Background(), bytes.NewReader(b), nil)
		if err != nil || m.Silent || math.Abs(m.LUFS-c.want) > 0.1 || math.Abs(20*math.Log10(m.Peak)+20) > 0.1 || m.Blocks == "" {
			t.Errorf("%d channels: %+v, %v; want %.1f LUFS, a peak of -20 dBTP", c.channels, m, err, c.want)
		}
	}
	if m, err := measureAudio(context.Background(), bytes.NewReader([]byte("not audio")), nil); !m.Silent || err == nil {
		t.Errorf("not audio: %+v, %v", m, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(dir, "tone.wav")
	b, _ := os.ReadFile(path)
	if _, err := measureAudio(ctx, bytes.NewReader(b), &measurePace{}); err != errCalledOff {
		t.Errorf("called off: %v", err)
	}
}

// waitLoudness waits for the index to know how loud the file at path is.
func waitLoudness(t *testing.T, a *App, path string) localfiles.Loudness {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if l, ok := a.localFiles.Loudness(path); ok {
			return l
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s wasn't measured", filepath.Base(path))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestFileLoudness measures the files of the index whose tags tell no
// loudness in the background, opens a file for the engine with its
// loudness, which Track info tells; and measures nothing while the
// settings say not to.
func TestFileLoudness(t *testing.T) {
	a, music := localApp(t)
	tone := filepath.Join(music, "Shore", "03 Tone.wav")
	sineWAV(t, tone, 2, -24, 3)
	a.apply(a.settings.Get())
	scanned(t, a)
	a.startMeasures()
	l := waitLoudness(t, a, tone)
	if l.From != localfiles.FromMeasure || math.Abs(l.Track+24) > 0.1 {
		t.Errorf("measured: %+v", l)
	}

	src, err := a.openNative(context.Background(), fileEngineURL(tone), func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if m, ok := src.(audio.Measured); !ok {
		t.Error("the engine opens the file without its loudness")
	} else if lkfs, ok := m.Loudness(); !ok || lkfs != l.Track {
		t.Errorf("the engine opens it at %v, %v", lkfs, ok)
	}

	p := &Player{a}
	track, _ := a.localFiles.Track(tone)
	info, err := p.TrackInfo(context.Background(), track, nil)
	if err != nil || !info.Measured || info.LoudnessFrom != localfiles.FromMeasure || info.LKFS != l.Track || info.Trim != 6 {
		t.Errorf("Track info: %+v, %v", info, err)
	}

	// Off, nothing more is measured.
	st := a.settings.Get()
	st.MeasureLoudness = false
	if err := a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	a.apply(st)
	quiet := filepath.Join(music, "Shore", "04 Quiet.wav")
	sineWAV(t, quiet, 2, -30, 1)
	scanned(t, a)
	time.Sleep(300 * time.Millisecond)
	if _, ok := a.localFiles.Loudness(quiet); ok {
		t.Error("a file was measured with measures off")
	}
	if _, _, measuring := a.fileLoudnessOf(quiet); measuring {
		t.Error("Track info tells of a measure with measures off")
	}
}
