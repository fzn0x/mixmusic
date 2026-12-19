package main

import (
	"testing"
	"unicode/utf8"
)

// TestUpperFirst puts a message's first letter up whatever its script,
// whole: the first byte of an Arabic or Greek letter alone broke it, and
// the alerts of Settings › Accounts showed two broken glyphs (#1420).
func TestUpperFirst(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"spotify refused it", "Spotify refused it"},
		{"το Spotify απέρριψε", "Το Spotify απέρριψε"},
		{"رفض Spotify", "رفض Spotify"},
		{"ébloui", "Ébloui"},
		{"", ""},
	} {
		got := upperFirst(c.in)
		if got != c.want || !utf8.ValidString(got) {
			t.Errorf("upperFirst(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := sentence("το Spotify"); got != "Το Spotify." {
		t.Errorf("sentence = %q", got)
	}
}
