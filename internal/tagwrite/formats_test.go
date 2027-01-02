package tagwrite

import (
	"bytes"
	"errors"
	"testing"
)

// adtsEnd is where the ID3v2 tag at the start of b ends: 0 without one.
func adtsEnd(t *testing.T, b []byte) int64 {
	t.Helper()
	f, _ := newFile(bytes.NewReader(b))
	end, ok := f.id3End()
	if !ok {
		t.Fatal("a broken ID3 tag")
	}
	return end
}

// TestKindsOfMoreFormats tells .aac files, of ADTS frames, from MP3
// files, before an ID3 tag or not; writes the tags of ALAC as an M4A
// file's; and leaves AIFF and Matroska files as they are.
func TestKindsOfMoreFormats(t *testing.T) {
	adts := fixture(t, "../../aac/testdata/stereo-44k-clicks.aac")
	for _, c := range []struct {
		name string
		data []byte
		want Kind
		err  error
	}{
		{"aac", adts, AAC, nil},
		{"aac after ID3", append(id3Tag4(textFrame4("TIT2", "x")), adts...), AAC, nil},
		{"alac", fixture(t, "../../alac/testdata/stereo-16.m4a"), MP4, nil},
		{"aiff", []byte("FORM\x00\x00\x00\x04AIFF"), "", ErrUnsupported},
		{"aifc", []byte("FORM\x00\x00\x00\x04AIFC"), "", ErrUnsupported},
		{"ape", fixture(t, "../../ape/testdata/stereo-16.ape"), "", ErrUnsupported},
		{"ape after ID3", append(id3Tag4(textFrame4("TIT2", "x")), fixture(t, "../../ape/testdata/stereo-16.ape")...), "", ErrUnsupported},
		{"mka", fixture(t, "../../webm/testdata/stereo-cues-front.webm"), "", ErrUnsupported},
	} {
		got, err := KindOf(bytes.NewReader(c.data))
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: %q, %v; want %q, %v", c.name, got, err, c.want, c.err)
		}
	}
}

// TestWriteAACFile writes the tags of a .aac file as an ID3v2 tag before
// its frames, which stay as they were, and again over the tag it wrote.
func TestWriteAACFile(t *testing.T) {
	adts := fixture(t, "../../aac/testdata/stereo-44k-clicks.aac")
	path := save(t, "song.aac", adts)
	tg := song(t)
	for range 2 {
		b := write(t, path, tg, All)
		matches(t, path, tg)
		if !bytes.HasPrefix(b, []byte("ID3")) || !bytes.Equal(b[adtsEnd(t, b):], adts) {
			t.Fatal("the frames changed")
		}
		if k, err := KindOf(bytes.NewReader(b)); k != AAC || err != nil {
			t.Errorf("a kind of %q, %v", k, err)
		}
		tg.Title = "Another title"
	}
}

// TestWriteALACFile writes the tags of an M4A file of Apple Lossless, as
// of AAC: its samples stay as they were.
func TestWriteALACFile(t *testing.T) {
	m4a := fixture(t, "../../alac/testdata/stereo-16.m4a")
	path := save(t, "lossless.m4a", m4a)
	tg := song(t)
	b := write(t, path, tg, All)
	matches(t, path, tg)
	sameSamples(t, m4a, b)
}

// TestAIFFAndMatroskaStay refuses to write the tags of AIFF and Matroska
// files, which stay as they were.
func TestAIFFAndMatroskaStay(t *testing.T) {
	for name, data := range map[string][]byte{
		"memo.aiff": []byte("FORM\x00\x00\x00\x2eAIFFCOMM\x00\x00\x00\x12\x00\x01\x00\x00\x00\x00\x00\x10\x40\x0e\xac\x44\x00\x00\x00\x00\x00\x00SSND\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00"),
		"live.mka":  fixture(t, "../../webm/testdata/stereo-cues-front.webm"),
	} {
		path := save(t, name, data)
		if err := Writable(path); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: Writable: %v", name, err)
		}
		if err := Write(path, Tags{Title: "Memo"}, Title, Options{}); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: Write: %v", name, err)
		}
		unchanged(t, path, data)
	}
}
