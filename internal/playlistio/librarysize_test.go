package playlistio

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestLibraryXMLSize reads an XML export of Apple's Music app or iTunes up
// to MaxLibraryXML on a computer, a whole library's being bigger than
// MaxText, while a phone or a tablet keeps every file to MaxText, and each
// past its limit says its own size (#926).
func TestLibraryXMLSize(t *testing.T) {
	defer func(was bool) { phoneOS = was }(phoneOS)
	sized := func(name string, size int64) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, c := range []struct {
		phone bool
		name  string
		size  int64
		want  error
	}{
		{false, "Library.xml", MaxLibraryXML + 1, ErrLibraryTooBig},
		{false, "Library.plist", MaxLibraryXML + 1, ErrLibraryTooBig},
		{false, "list.csv", MaxText + 1, ErrTooBig},
		{true, "Library.xml", MaxText + 1, ErrTooBig},
	} {
		phoneOS = c.phone
		if _, err := ReadFile(sized(c.name, c.size)); !errors.Is(err, c.want) {
			t.Errorf("phone %v, %s of %d bytes: %v, want %v", c.phone, c.name, c.size, err, c.want)
		}
	}
	phoneOS = false
	if got := MaxFor("Library.XML"); got != MaxLibraryXML {
		t.Errorf("a computer reads %d bytes of a library's XML, want %d", got, MaxLibraryXML)
	}
	if got := MaxFor("list.m3u8"); got != MaxText {
		t.Errorf("a computer reads %d bytes of an M3U8, want %d", got, MaxText)
	}
	// A library's XML past MaxText but within MaxLibraryXML is read, as
	// far as its size goes: what it holds decides the rest.
	if _, err := ReadFile(sized("Library.xml", MaxText+1)); errors.Is(err, ErrTooBig) || errors.Is(err, ErrLibraryTooBig) {
		t.Errorf("a computer refused a library's XML of %d bytes: %v", MaxText+1, err)
	}
	phoneOS = true
	if got := MaxFor("Library.xml"); got != MaxText {
		t.Errorf("a phone reads %d bytes of a library's XML, want %d", got, MaxText)
	}
}
