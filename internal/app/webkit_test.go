package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestHasLibrary finds a library by its file: in a folder of the loader's, or
// where the loader's list has it, and not where the list names a file that is
// gone (#1927).
func TestHasLibrary(t *testing.T) {
	const name = "libwebkitgtk-6.0.so.4"
	with, without := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(with, name), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	list := func(paths ...string) []byte {
		return []byte("glibc-ld.so.cache1.1\x02\x00\x00\x00" + filepath.ToSlash(strings.Join(paths, "\x00")) + "\x00")
	}
	for _, c := range []struct {
		what    string
		cache   []byte
		folders []string
		want    bool
	}{
		{"nothing", nil, nil, false},
		{"its folder", nil, []string{"", without, with}, true},
		{"another folder", nil, []string{"", without}, false},
		{"the list", list(filepath.Join(without, "libsoup-3.0.so.0"), filepath.Join(with, name)), nil, true},
		{"the list, the first of two gone", list(filepath.Join(without, name), filepath.Join(with, name)), nil, true},
		{"the list, its file gone", list(filepath.Join(without, name)), nil, false},
		{"the list with longer names alone", list(filepath.Join(with, name)+".1", filepath.Join(with, "my"+name)), nil, false},
	} {
		if got := hasLibrary(name, c.cache, c.folders); got != c.want {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}

// TestHasLibraryOfThisSystem reads Linux's own list of libraries, which has
// the C library (#1927).
func TestHasLibraryOfThisSystem(t *testing.T) {
	cache, err := os.ReadFile("/etc/ld.so.cache")
	if runtime.GOOS != "linux" || err != nil {
		t.Skip("no list of the system's libraries here")
	}
	if !hasLibrary("libc.so.6", cache, nil) {
		t.Error("the list has no libc.so.6")
	}
	if hasLibrary("libnosuchlibrary.so.6", cache, []string{"/usr/lib", "/lib"}) {
		t.Error("found a library that isn't there")
	}
}

// TestWebViewMissing asks for the web view, which loads WebKitGTK on Linux,
// only where WebKitGTK's files aren't found (#1927).
func TestWebViewMissing(t *testing.T) {
	wasInstalled, wasAvailable := webKitInstalled, webViewAvailable
	t.Cleanup(func() { webKitInstalled, webViewAvailable = wasInstalled, wasAvailable })
	asked := 0
	webViewAvailable = func() bool { asked++; return false }
	s := &System{}

	webKitInstalled = func() bool { return true }
	if got := s.WebViewMissing(); got != "" || asked != 0 {
		t.Errorf("with its files there: %q, asked %d times", got, asked)
	}
	webKitInstalled = func() bool { return false }
	if got := s.WebViewMissing(); got == "" || got != s.WebViewProblem() {
		t.Errorf("without its files: %q, not %q", got, s.WebViewProblem())
	}
}
