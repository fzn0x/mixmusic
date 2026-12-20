package smb

import (
	"errors"
	"testing"
)

// TestParse reads the addresses of a folder on an SMB server as the user
// writes them, and refuses those of a sign-in in them, or of parts of a
// path that would leave the share.
func TestParse(t *testing.T) {
	for in, want := range map[string]Address{
		"smb://nas/music":                   {Host: "nas", Port: 445, Share: "music"},
		"smb://NAS.local:4450/music/":       {Host: "nas.local", Port: 4450, Share: "music"},
		"SMB://192.168.1.10/Music/Albums/A": {Host: "192.168.1.10", Port: 445, Share: "Music", Path: "Albums/A"},
		`\\nas\music\Albums`:                {Host: "nas", Port: 445, Share: "music", Path: "Albums"},
		"//nas/music":                       {Host: "nas", Port: 445, Share: "music"},
		"smb://nas/My%20Music/Live%20Sets":  {Host: "nas", Port: 445, Share: "My Music", Path: "Live Sets"},
		"smb://[fe80::1]/music":             {Host: "fe80::1", Port: 445, Share: "music"},
		"  smb://nas/music$  ":              {Host: "nas", Port: 445, Share: "music$"},
	} {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "nas/music", "https://nas/music", "smb://nas", "smb://nas/", "smb://alice@nas/music",
		"smb://alice:sesame@nas/music", "smb://nas/music/../other", "smb://nas/./music", "smb://nas//music",
		"smb://nas/music?x=1", "smb://nas/music#a", "smb://nas:0/music", "smb://nas:99999/music",
		`\\nas`, `\\nas\music\a:stream`, "smb:nas/music",
	} {
		if got, err := Parse(in); !errors.Is(err, ErrAddress) {
			t.Errorf("Parse(%q) = %+v, %v", in, got, err)
		}
	}
}

// TestAddressString keeps an address as the settings do, and reads it back
// the same.
func TestAddressString(t *testing.T) {
	for _, a := range []Address{
		{Host: "nas", Port: 445, Share: "music"},
		{Host: "nas.local", Port: 4450, Share: "My Music", Path: "Live Sets/2026"},
		{Host: "fe80::1", Port: 445, Share: "music"},
		{Host: "fe80::1", Port: 4450, Share: "music"},
	} {
		got, err := Parse(a.String())
		if err != nil || got != a {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", a.String(), got, err, a)
		}
	}
	if s := (Address{Host: "nas", Port: 445, Share: "music", Path: "Albums"}).String(); s != "smb://nas/music/Albums" {
		t.Errorf("String = %q", s)
	}
}

func TestSplitUser(t *testing.T) {
	for in, want := range map[string][2]string{
		"alice":             {"", "alice"},
		`HOME\alice`:        {"HOME", "alice"},
		"alice@example.com": {"", "alice@example.com"},
		"  alice ":          {"", "alice"},
	} {
		if d, n := SplitUser(in); d != want[0] || n != want[1] {
			t.Errorf("SplitUser(%q) = %q, %q", in, d, n)
		}
	}
}
