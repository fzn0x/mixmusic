package radio

import (
	"bytes"
	"io"
	"testing"
)

func TestParseMeta(t *testing.T) {
	for _, c := range []struct {
		name, in, title, url string
	}{
		{"plain", "StreamTitle='Daft Punk - Around the World';", "Daft Punk - Around the World", ""},
		{"with url", "StreamTitle='A - B';StreamUrl='http://x.example/';", "A - B", "http://x.example/"},
		{"quote inside", "StreamTitle='Guns N' Roses - Don't Cry';StreamUrl='';", "Guns N' Roses - Don't Cry", ""},
		{"semicolon inside", "StreamTitle='A - B; live';", "A - B; live", ""},
		{"no semicolon", "StreamTitle='Only a title'", "Only a title", ""},
		{"padded", "StreamTitle='A - B';\x00\x00\x00\x00", "A - B", ""},
		{"empty", "StreamTitle='';", "", ""},
		{"none", "StreamUrl='x';", "", "x"},
		{"latin1", "StreamTitle='Caf\xe9 del Mar - \x93Sol\x94';", "Caf\u00e9 del Mar - \u201cSol\u201d", ""},
		{"utf8", "StreamTitle='Beyonc\u00e9 - Halo';", "Beyonc\u00e9 - Halo", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := ParseMeta([]byte(c.in))
			if m.Title != c.title || m.URL != c.url {
				t.Fatalf("ParseMeta(%q) = %+v, want title %q url %q", c.in, m, c.title, c.url)
			}
		})
	}
}

func TestSplitTitle(t *testing.T) {
	for _, c := range []struct {
		in, artist, title string
		ok                bool
	}{
		{"Daft Punk - Around the World", "Daft Punk", "Around the World", true},
		{"  A  -  B  ", "A", "B", true},
		{"A - B - C", "A", "B - C", true},
		{"Station jingle", "", "", false},
		{"A-B", "", "", false},
		{" - B", "", "", false},
		{"A - ", "", "", false},
		{"", "", "", false},
	} {
		a, ti, ok := SplitTitle(c.in)
		if a != c.artist || ti != c.title || ok != c.ok {
			t.Errorf("SplitTitle(%q) = %q, %q, %v; want %q, %q, %v", c.in, a, ti, ok, c.artist, c.title, c.ok)
		}
	}
}

// icyBody makes a response body of audio chunks of interval bytes, a block
// of metadata after each, as blocks give them (nil for an empty one).
func icyBody(interval int, audio []byte, blocks []string) []byte {
	var out bytes.Buffer
	for i := 0; len(audio) > 0; i++ {
		n := min(interval, len(audio))
		out.Write(audio[:n])
		audio = audio[n:]
		if n < interval {
			break
		}
		var b string
		if i < len(blocks) {
			b = blocks[i]
		}
		pad := (16 - len(b)%16) % 16
		out.WriteByte(byte((len(b) + pad) / 16))
		out.WriteString(b)
		out.Write(make([]byte, pad))
	}
	return out.Bytes()
}

func TestICYReaderSplitsAudioAndMetadata(t *testing.T) {
	audio := make([]byte, 100)
	for i := range audio {
		audio[i] = byte(i)
	}
	body := icyBody(16, audio, []string{"StreamTitle='One - First';", "", "StreamTitle='Two - Second';StreamUrl='http://x/';"})
	var got []Meta
	r := newICYReader(bytes.NewReader(body), 16, func(m Meta) { got = append(got, m) })
	// Read in odd sizes, across the blocks.
	var out []byte
	buf := make([]byte, 7)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(out, audio) {
		t.Fatalf("audio differs: got %d bytes, want %d", len(out), len(audio))
	}
	if len(got) != 2 || got[0].Title != "One - First" || got[1].Title != "Two - Second" || got[1].URL != "http://x/" {
		t.Fatalf("metadata = %+v", got)
	}
}

func TestICYReaderWithoutIntervalIsAllAudio(t *testing.T) {
	r := newICYReader(bytes.NewReader([]byte("abc")), 0, func(Meta) { t.Fatal("metadata") })
	b, _ := io.ReadAll(r)
	if string(b) != "abc" {
		t.Fatalf("got %q", b)
	}
}

func TestICYReaderCutBlockIsNotTheEnd(t *testing.T) {
	// The length byte says 2 blocks, the body ends after 5 bytes.
	body := append(make([]byte, 4), 2, 'S', 't', 'r', 'e', 'a')
	r := newICYReader(bytes.NewReader(body), 4, nil)
	_, err := io.ReadAll(r)
	if err != io.ErrUnexpectedEOF {
		t.Fatalf("err = %v, want unexpected EOF", err)
	}
}
