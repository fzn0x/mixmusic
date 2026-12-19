package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// station is the stream of a radio station as the engine reads it: the
// bytes of each connection one after the other, as the stream keeps them,
// and no read across the start of the next, which restarts tells.
type station struct {
	mu       sync.Mutex
	data     []byte
	restarts []int64
	pos      int64
	// told are the titles the decoders announced.
	told []string
}

// connections joins what each connection of a station gave.
func connections(parts ...[]byte) *station {
	s := &station{}
	for i, p := range parts {
		if i > 0 {
			s.restarts = append(s.restarts, int64(len(s.data)))
		}
		s.data = append(s.data, p...)
	}
	return s
}

func (s *station) Read(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pos >= int64(len(s.data)) {
		return 0, io.EOF
	}
	end := int64(len(s.data))
	for _, r := range s.restarts {
		if r > s.pos {
			end = r
			break
		}
	}
	n := copy(b, s.data[s.pos:end])
	s.pos += int64(n)
	return n, nil
}

func (s *station) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch whence {
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		return 1 << 60, nil
	}
	if offset < 0 || offset > int64(len(s.data)) {
		return 0, errors.New("out of the window")
	}
	s.pos = offset
	return offset, nil
}

func (s *station) Announce(title string) {
	s.mu.Lock()
	s.told = append(s.told, title)
	s.mu.Unlock()
}
func (s *station) Wake()             {}
func (s *station) Close() error      { return nil }
func (s *station) Live() bool        { return true }
func (s *station) Pos() int64        { s.mu.Lock(); defer s.mu.Unlock(); return s.pos }
func (s *station) Restarts() []int64 { return s.restarts }

// radioOpener opens s as the stream of a station.
func radioOpener(s *station) Opener {
	return func(context.Context, string, func() bool) (Source, error) { return s, nil }
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// playRadio plays the stream of s on a deck, as a station's, to its end,
// and returns what it played.
func playRadio(t *testing.T, s *station) (*deck, []float32) {
	t.Helper()
	d := newDeck("radio", 0, radioOpener(s), func() {})
	got := drain(t, d)
	d.close()
	if err := d.failure(); err != nil {
		t.Fatalf("the deck failed: %v", err)
	}
	if !d.live.Load() {
		t.Error("a station's stream is not live")
	}
	if total, _ := d.info(); total != 0 {
		t.Errorf("a live stream has a length of %v", total)
	}
	return d, got
}

// seconds is how long frames, of stereo at Rate, play.
func seconds(pcm []float32) float64 { return float64(len(pcm)/2) / Rate }

func peak(pcm []float32) float64 {
	var p float64
	for _, v := range pcm {
		p = math.Max(p, math.Abs(float64(v)))
	}
	return p
}

// fileSeconds is how long a deck plays the file at path as a file on this
// computer: the length a live stream of its bytes should be near.
func fileSeconds(t *testing.T, path string) float64 {
	t.Helper()
	d := newDeck(path, 0, localOpener, func() {})
	defer d.close()
	got := drain(t, d)
	if err := d.failure(); err != nil {
		t.Fatal(err)
	}
	return seconds(got)
}

func closeTo(t *testing.T, what string, got, want, within float64) {
	t.Helper()
	if math.Abs(got-want) > within {
		t.Errorf("%s: %.3f s, want %.3f s within %.3f", what, got, want, within)
	}
}

func TestRadioPlaysMP3(t *testing.T) {
	tone := readFile(t, mp3Tone)
	want := fileSeconds(t, mp3Tone)
	t.Run("whole", func(t *testing.T) {
		_, got := playRadio(t, connections(tone))
		if s := seconds(got); s < want || s > want+0.2 {
			t.Errorf("length %.3f s, want %.3f to %.3f: the tag frame and the padding play too", s, want, want+0.2)
		}
		if peak(got) < 0.1 {
			t.Errorf("silent: peak %v", peak(got))
		}
	})
	t.Run("from the middle of a frame", func(t *testing.T) {
		// A station sends from where it is: some bytes of a frame, then the frames.
		junk := tone[len(tone)/2 : len(tone)/2+300]
		_, got := playRadio(t, connections(append(append([]byte{}, junk...), tone...)))
		if s := seconds(got); s < want || s > want+0.25 {
			t.Errorf("length %.3f s, want %.3f to %.3f", s, want, want+0.25)
		}
	})
	t.Run("after a drop", func(t *testing.T) {
		// The first connection broke inside a frame; the second starts again, with its tag.
		first := tone[:len(tone)*2/3+5]
		_, got := playRadio(t, connections(first, tone))
		if s := seconds(got); s < want*1.5 || s > want*2.5 {
			t.Errorf("length %.3f s, want between %.3f and %.3f: the second connection plays after the first", s, want*1.5, want*2.5)
		}
		if peak(got) < 0.1 {
			t.Errorf("silent: peak %v", peak(got))
		}
	})
}

func TestRadioPlaysOgg(t *testing.T) {
	for _, path := range []string{oggOpus, oggVorbis} {
		t.Run(path, func(t *testing.T) {
			b := readFile(t, path)
			want := fileSeconds(t, path)
			t.Run("whole", func(t *testing.T) {
				_, got := playRadio(t, connections(b))
				closeTo(t, "length", seconds(got), want, 0.1)
				if peak(got) < 0.1 {
					t.Errorf("silent: peak %v", peak(got))
				}
			})
			t.Run("after a drop", func(t *testing.T) {
				// The first connection broke inside a page; the second starts again, with its headers.
				first := b[:len(b)*9/10]
				_, got := playRadio(t, connections(first, b))
				s := seconds(got)
				if s < want*1.4 || s > want*1.9 {
					t.Errorf("length %.3f s, want between %.3f and %.3f", s, want*1.4, want*1.9)
				}
				if peak(got) < 0.1 {
					t.Errorf("silent: peak %v", peak(got))
				}
			})
		})
	}
}

func TestRadioPlaysAAC(t *testing.T) {
	for _, path := range []string{adtsClicks, adtsMono22, "../../aac/testdata/sbr_i-ps_i.aac"} {
		t.Run(path[len("../../aac/testdata/"):], func(t *testing.T) {
			b := readFile(t, path)
			want := fileSeconds(t, path)
			t.Run("whole", func(t *testing.T) {
				_, got := playRadio(t, connections(b))
				closeTo(t, "length", seconds(got), want, want*0.05+0.05)
				if peak(got) < 0.05 {
					t.Errorf("silent: peak %v", peak(got))
				}
			})
			t.Run("from the middle of a frame, after a drop", func(t *testing.T) {
				first := append([]byte{0x12, 0x34, 0x56}, b[:len(b)/2+7]...)
				_, got := playRadio(t, connections(first, b[100:]))
				if s := seconds(got); s < want*1.3 || s > want*1.6 {
					t.Errorf("length %.3f s, want between %.3f and %.3f", s, want*1.3, want*1.6)
				}
			})
		})
	}
}

func TestRadioRefusesWhatItCannotPlay(t *testing.T) {
	for name, b := range map[string][]byte{
		"text":  bytes.Repeat([]byte("<html>not audio</html>"), 3000),
		"empty": nil,
		"wav":   append([]byte("RIFF\x00\x00\x00\x00WAVEfmt "), make([]byte, 100)...),
	} {
		t.Run(name, func(t *testing.T) {
			d := newDeck("radio", 0, radioOpener(connections(b)), func() {})
			defer d.close()
			deadline := time.Now().Add(10 * time.Second)
			for d.failure() == nil && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if err := d.failure(); err == nil {
				t.Fatal("the deck played what is no stream of MixMusic's")
			}
		})
	}
}

// oggCRC is the checksum of an Ogg page, of its bytes with the checksum
// field zero.
func oggCRC(b []byte) uint32 {
	var crc uint32
	for _, c := range b {
		crc ^= uint32(c) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04c11db7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// oggPages splits an Ogg file into its pages.
func oggPages(t *testing.T, b []byte) [][]byte {
	t.Helper()
	var pages [][]byte
	for off := 0; off < len(b); {
		if off+27 > len(b) || string(b[off:off+4]) != "OggS" {
			t.Fatalf("no page at %d", off)
		}
		n := int(b[off+26])
		size := 27 + n
		for _, l := range b[off+27 : off+27+n] {
			size += int(l)
		}
		pages = append(pages, b[off:off+size])
		off += size
	}
	return pages
}

// reserial is b with every page's serial s, as a new chained stream has.
func reserial(t *testing.T, b []byte, s uint32) []byte {
	t.Helper()
	var out []byte
	for _, p := range oggPages(t, b) {
		p = append([]byte(nil), p...)
		binary.LittleEndian.PutUint32(p[14:], s)
		binary.LittleEndian.PutUint32(p[22:], 0)
		binary.LittleEndian.PutUint32(p[22:], oggCRC(p))
		out = append(out, p...)
	}
	return out
}

// comments makes the packet body of a Vorbis comment header after its
// signature: a vendor and the comments.
func comments(kv ...string) []byte {
	var b []byte
	le := func(n int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(n)) }
	b = append(b, le(4)...)
	b = append(b, "test"...)
	b = append(b, le(len(kv))...)
	for _, c := range kv {
		b = append(b, le(len(c))...)
		b = append(b, c...)
	}
	return b
}

// retagOpus is an Opus file in Ogg with the comments of its OpusTags.
func retagOpus(t *testing.T, b []byte, kv ...string) []byte {
	t.Helper()
	pages := oggPages(t, b)
	body := append([]byte("OpusTags"), comments(kv...)...)
	page := append([]byte(nil), pages[1][:26]...)
	var lacing []byte
	for n := len(body); ; n -= 255 {
		if n >= 255 {
			lacing = append(lacing, 255)
			continue
		}
		lacing = append(lacing, byte(n))
		break
	}
	page = append(page, byte(len(lacing)))
	page = append(page, lacing...)
	page = append(page, body...)
	binary.LittleEndian.PutUint32(page[22:], 0)
	binary.LittleEndian.PutUint32(page[22:], oggCRC(page))
	out := append([]byte(nil), pages[0]...)
	out = append(out, page...)
	for _, p := range pages[2:] {
		out = append(out, p...)
	}
	return out
}

func TestCommentTitle(t *testing.T) {
	for _, c := range []struct {
		in   []byte
		want string
	}{
		{comments("ARTIST=Miles Davis", "TITLE=So What"), "Miles Davis - So What"},
		{comments("title=Only a title"), "Only a title"},
		{comments("ARTIST=Only an artist"), ""},
		{comments("ENCODER=x"), ""},
		{nil, ""},
		{[]byte{255, 255, 255, 255}, ""},
		{comments("TITLE=" + strings.Repeat("é", 1000)), strings.Repeat("é", maxComment)},
		{comments("TITLE=A")[:20], ""},
	} {
		if got := commentTitle(c.in); got != c.want {
			t.Errorf("commentTitle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestRadioPlaysChainedOggAndTellsEachTitle has a station of Ogg streams,
// which chains one stream for each song in the connection it already has,
// play past the first song's end, each song's title told from its comments.
func TestRadioPlaysChainedOggAndTellsEachTitle(t *testing.T) {
	for _, path := range []string{oggOpus, oggVorbis} {
		t.Run(path, func(t *testing.T) {
			b := readFile(t, path)
			want := fileSeconds(t, path)
			if path == oggOpus {
				b = retagOpus(t, b, "ARTIST=First Artist", "TITLE=First")
			}
			second := reserial(t, b, 0x5eed1234)
			if path == oggOpus {
				second = reserial(t, retagOpus(t, readFile(t, path), "ARTIST=Second Artist", "TITLE=Second"), 0x5eed1234)
			}
			s := connections(append(append([]byte{}, b...), second...))
			_, got := playRadio(t, s)
			if sec := seconds(got); sec < want*1.8 || sec > want*2.2 {
				t.Errorf("two chained songs played %.3f s, one plays %.3f s", sec, want)
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if path == oggOpus && (len(s.told) != 2 || s.told[0] != "First Artist - First" || s.told[1] != "Second Artist - Second") {
				t.Errorf("titles told: %q, want the comments of each song", s.told)
			}
		})
	}
}

// TestRadioGoesOnWhenAConnectionDropsInTheNextHeaders has a station whose
// connection ends inside the headers of the stream chained after the song
// playing, and goes on in the connection made next, as a drop there does.
func TestRadioGoesOnWhenAConnectionDropsInTheNextHeaders(t *testing.T) {
	for _, path := range []string{oggOpus, oggVorbis} {
		t.Run(path, func(t *testing.T) {
			b := readFile(t, path)
			want := fileSeconds(t, path)
			next := reserial(t, b, 0x5eed1234)
			for _, cut := range []int{5, 30, 60, 120} {
				_, got := playRadio(t, connections(append(append([]byte{}, b...), next[:cut]...), b))
				if sec := seconds(got); sec < want*1.8 {
					t.Errorf("a drop %d bytes into the next headers: %.3f s played, want about %.3f", cut, sec, 2*want)
				}
			}
		})
	}
}
