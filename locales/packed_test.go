package locales

import (
	"bytes"
	"io/fs"
	"os"
	"slices"
	"testing"
)

// TestPackedCatalogs packs more/ as a release build does, and reads back
// each catalog whole, by the same name, at the archive's root.
func TestPackedCatalogs(t *testing.T) {
	dir := os.DirFS("more")
	var a, b bytes.Buffer
	if err := Pack(&a, dir); err != nil {
		t.Fatal(err)
	}
	if err := Pack(&b, dir); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the same catalogs packed to different bytes")
	}
	packed, err := unpack(a.String())
	if err != nil {
		t.Fatal(err)
	}
	want, _ := fs.Glob(dir, "*.json")
	got, _ := fs.Glob(packed, "*.json")
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("packed %q of %q", got, want)
	}
	size := 0
	for _, name := range want {
		w, _ := fs.ReadFile(dir, name)
		g, err := fs.ReadFile(packed, name)
		if err != nil || !bytes.Equal(g, w) {
			t.Errorf("%s reads back %d bytes of %d: %v", name, len(g), len(w), err)
		}
		size += len(w)
	}
	if a.Len()*3 > size {
		t.Errorf("%d bytes of catalogs packed into %d", size, a.Len())
	}
	if _, err := unpack("not an archive"); err == nil {
		t.Error("unpacked what isn't an archive")
	}
}
