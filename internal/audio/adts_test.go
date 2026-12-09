package audio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/aac"
)

// localOpener opens the files whose URL is their path, as files on this
// computer: a .aac file has a length then, and seeks.
func localOpener(ctx context.Context, url string, interrupted func() bool) (Source, error) {
	s, err := fileOpener(ctx, url, interrupted)
	if err != nil {
		return nil, err
	}
	return localSource{s, true}, nil
}

// aacFileOf writes b to a file of t's, and returns its path.
func aacFileOf(t *testing.T, b []byte) string {
	t.Helper()
	path := t.TempDir() + "/song.aac"
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// aacLength is how long n frames of AAC play at rate.
func aacLength(n, rate int) time.Duration {
	return time.Duration(n*aac.FrameLength) * time.Second / time.Duration(rate)
}

// TestDeckPlaysAACFiles plays .aac files, the aac package's fixtures, as
// files on this computer, not as live streams: with the length of their
// frames, which play as the decoder and the converter make them, and
// starting at moments in them. The noise PNS substitutes differs after a
// seek, as the decoder's generator starts anew: only the file without it
// plays from a moment as it does whole.
func TestDeckPlaysAACFiles(t *testing.T) {
	for _, path := range []string{adtsClicks, adtsMono22, adtsMS48, "../../aac/testdata/stereo-44k-tns.aac"} {
		t.Run(path[strings.LastIndex(path, "/")+1:], func(t *testing.T) {
			fs := adtsFrames(t, path)
			rate := cfgOf(t, fs[0]).SampleRate
			want := packedReference(t, path)
			d := newDeck(path, 0, localOpener, func() {})
			got := drain(t, d)
			d.close()
			if err := d.failure(); err != nil {
				t.Fatal(err)
			}
			if total, ok := d.info(); total != aacLength(len(fs), rate) || !ok || d.live.Load() {
				t.Errorf("a duration of %v, read %v, live %v; want %v", total, ok, d.live.Load(), aacLength(len(fs), rate))
			}
			if len(got) != len(want) {
				t.Fatalf("%d frames, want %d", len(got)/2, len(want)/2)
			}
			if s := snr(got, want); s < 120 {
				t.Errorf("%.1f dB from the decode", s)
			}
			if path == adtsMS48 {
				checkSeeks(t, path, localOpener)
			}
		})
	}
}

// TestAACFilesOfEveryLayout plays .aac files with an ID3 tag at their
// start, bytes that are no frame between their frames, frames of another
// config, a last frame cut short and an ID3v1 tag at their end: the
// frames of the first config count, and play.
func TestAACFilesOfEveryLayout(t *testing.T) {
	clicks := adtsFrames(t, adtsClicks)
	mono := adtsFrames(t, adtsMono22)
	tag := []byte("ID3\x03\x00\x00\x00\x00\x00\x0aTIT2\x00\x00\x00\x00\x00\x00")
	v1 := append([]byte("TAG"), make([]byte, 125)...)
	junk := []byte("\x00\x00\xff\xf1junk\x00\x00\x00")
	var b []byte
	b = append(b, tag...)
	for i, f := range clicks {
		b = append(b, f...)
		switch i {
		case 3:
			b = append(b, junk...)
		case 5:
			b = append(b, mono[0]...)
		}
	}
	// A frame larger than what's left of the file after it.
	long := slices.MaxFunc(clicks, func(a, b []byte) int { return len(a) - len(b) })
	b = append(b, long[:20]...)
	b = append(b, v1...)
	if len(long) <= 20+len(v1) {
		t.Fatalf("the largest frame is of %d bytes", len(long))
	}
	path := aacFileOf(t, b)
	want := aacLength(len(clicks), 44100)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if d, err := Probe(f); err != nil || d != want {
		t.Errorf("Probe: %v, %v; want %v", d, err, want)
	}
	if got, err := Inspect(f); err != nil || got != (Format{Container: "ADTS", Codec: "AAC", SampleRate: 44100, Channels: 2, Duration: want}) {
		t.Errorf("Inspect: %+v, %v", got, err)
	}
	got := playWith(t, path, localOpener)
	ref := packedReference(t, adtsClicks)
	if len(got) != len(ref) || snr(got, ref) < 120 {
		t.Errorf("%d frames, %.1f dB from the decode of %d", len(got)/2, snr(got, ref), len(ref)/2)
	}
}

// adtsOf writes frames of a mono raw data block at 44.1 kHz: a silent
// single channel element, then a fill element of the extension type
// ext, as HE-AAC's SBR data is of 13.
func adtsOf(frames, ext int) []byte {
	var w bitWriter
	w.put(0, 3).put(0, 4).put(100, 8)            // an SCE, its tag and global gain
	w.put(0, 1).put(0, 2).put(0, 1)              // ics_info: a long window
	w.put(0, 6).put(0, 1).put(0, 3)              // no bands, no pulse, TNS or gain control
	w.put(6, 3).put(2, 4).put(ext, 4).put(0, 12) // a fill element of 2 bytes
	w.put(7, 3)                                  // END
	block := w.b
	frame := append(header(4, 1, 7+len(block)), block...)
	var out []byte
	for range frames {
		out = append(out, frame...)
	}
	return out
}

// bitWriter writes bits most significant first.
type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v, n int) *bitWriter {
	for i := n - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>i&1 != 0 {
			w.b[len(w.b)-1] |= 0x80 >> (w.n % 8)
		}
		w.n++
	}
	return w
}

// TestAACFilesOfHEAAC plays a .aac file of HE-AAC, whose frames hold SBR
// data, at twice the rate of its core, as long as its frames play, and one
// whose fill elements hold something else as AAC-LC.
func TestAACFilesOfHEAAC(t *testing.T) {
	for _, c := range []struct {
		ext   int
		codec string
		rate  int
	}{{13, "HE-AAC", 88200}, {0, "AAC", 44100}} {
		b := adtsOf(50, c.ext)
		if d, err := Probe(bytes.NewReader(b)); err != nil || d != aacLength(50, 44100) {
			t.Errorf("Probe of %s: %v, %v", c.codec, d, err)
		}
		want := Format{Container: "ADTS", Codec: c.codec, SampleRate: c.rate, Channels: 1, Duration: aacLength(50, 44100)}
		if f, err := Inspect(bytes.NewReader(b)); err != nil || f != want {
			t.Errorf("Inspect of %s: %+v, %v; want %+v", c.codec, f, err, want)
		}
	}
}

// TestAACFilesRefused fails .aac files that hold no frame a deck plays.
func TestAACFilesRefused(t *testing.T) {
	clicks := adtsFrames(t, adtsClicks)
	main := slices.Clone(clicks[0])
	main[2] &^= 0xC0 // the profile of AAC Main
	for name, b := range map[string][]byte{
		"an ID3 tag alone":   []byte("ID3\x03\x00\x00\x00\x00\x00\x02xx"),
		"a frame cut short":  clicks[0][:30],
		"AAC Main":           slices.Concat(main, main),
		"junk after the tag": append([]byte("ID3\x03\x00\x00\x00\x00\x00\x02xx"), bytes.Repeat([]byte("junk"), 100)...),
	} {
		if _, err := Probe(bytes.NewReader(b)); !errors.Is(err, ErrCantPlay) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAACFilesAgainstFFmpeg plays the .aac files ffmpeg makes, without
// PNS, as ffmpeg decodes them, as long as their frames, and from moments
// in them, with an ID3 tag at their start or not.
func TestAACFilesAgainstFFmpeg(t *testing.T) {
	files := ffmpegFiles(t, map[string][]string{
		"stereo.aac": {"-c:a", "aac", "-b:a", "128k", "-aac_pns", "0", "-f", "adts"},
		"tagged.aac": {"-c:a", "aac", "-b:a", "96k", "-aac_pns", "0", "-ar", "48000", "-f", "adts", "-write_id3v2", "1", "-metadata", "title=A made-up title"},
	})
	for name, path := range files {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if name == "tagged.aac" && !bytes.HasPrefix(b, []byte("ID3")) {
				t.Fatal("ffmpeg wrote no ID3 tag")
			}
			got := playWith(t, path, localOpener)
			want := ffmpegDecodeWith(t, path, "", false)
			if d := len(got)/2 - len(want)/2; d < -160 || d > 160 {
				t.Errorf("%d frames, ffmpeg's %d", len(got)/2, len(want)/2)
			}
			n := min(len(got), len(want))
			edge := 2 * 2048
			s := snr(got[edge:n-edge], want[edge:n-edge])
			t.Logf("%.1f dB from ffmpeg's decode", s)
			if s < 90 {
				t.Errorf("%.1f dB from ffmpeg's decode", s)
			}
			if d, err := Probe(bytes.NewReader(b)); err != nil || d < time.Second || d > 1100*time.Millisecond {
				t.Errorf("Probe: %v, %v", d, err)
			}
			checkSeeks(t, path, localOpener)
		})
	}
}
