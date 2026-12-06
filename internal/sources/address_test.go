package sources

import (
	"errors"
	"testing"
)

// TestParseAddress reads an address as the user writes it, or copies it
// from their browser on the server's pages.
func TestParseAddress(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		plain    bool
	}{
		{"music.example.com", "https://music.example.com", false},
		{" https://Music.Example.com/ ", "https://music.example.com", false},
		{"http://192.168.1.10:4533", "http://192.168.1.10:4533", true},
		{"https://example.com/navidrome/rest", "https://example.com/navidrome", false},
		{"https://example.com/navidrome/rest/ping.view?u=a", "https://example.com/navidrome", false},
		{"http://jellyfin.lan:8096/web/#/home.html", "http://jellyfin.lan:8096", true},
		{"https://example.com/jellyfin/web/index.html", "https://example.com/jellyfin", false},
	} {
		got, plain, err := ParseAddress(tc.in)
		if err != nil || got != tc.want || plain != tc.plain {
			t.Errorf("ParseAddress(%q) = %q, %v, %v; want %q, %v", tc.in, got, plain, err, tc.want, tc.plain)
		}
	}
	for _, bad := range []string{"", "ftp://example.com", "https://user:pw@example.com", "https://"} {
		if _, _, err := ParseAddress(bad); !errors.Is(err, ErrNotAddress) {
			t.Errorf("ParseAddress(%q) = %v, want ErrNotAddress", bad, err)
		}
	}
}
