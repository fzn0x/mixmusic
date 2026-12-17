package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// The PowerShell example is offered on Windows only.
func TestControlExampleKindsPerSystem(t *testing.T) {
	for goos, want := range map[string][]string{
		"windows": {"curl", "powershell"},
		"darwin":  {"curl"},
		"linux":   {"curl"},
	} {
		if got := controlExampleKinds(goos); !slices.Equal(got, want) {
			t.Errorf("%s: kinds = %v, want %v", goos, got, want)
		}
	}
}

// Windows' curl is curl.exe with double quotes, the others' single-quoted.
func TestControlExampleQuotingPerSystem(t *testing.T) {
	const base = "http://127.0.0.1:1"
	win := controlExample("windows", "curl", "tok", base)
	if !strings.HasPrefix(win, "curl.exe ") || strings.Contains(win, "'") || !strings.Contains(win, `"Authorization: Bearer tok"`) {
		t.Errorf("windows curl = %q", win)
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := controlExample(goos, "curl", "tok", base); got != "curl -X POST -H 'Authorization: Bearer tok' "+base+"/control/next" {
			t.Errorf("%s curl = %q", goos, got)
		}
	}
	if got := controlExample("windows", "powershell", "tok", base); !strings.HasPrefix(got, "Invoke-RestMethod ") {
		t.Errorf("powershell = %q", got)
	}
}

// Where MixMusic can't play Spotify, "in MixMusic" shows as the YouTube
// Music choice it falls back to.
func TestEffectiveSpotifyPlaybackPerSystem(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux"} {
		here := playsSpotifyOn(goos)
		want := settings.SpotifyPlaybackHere
		if !here {
			want = settings.SpotifyPlaybackMatch
		}
		if got := effectiveSpotifyPlayback(here, settings.SpotifyPlaybackHere); got != want {
			t.Errorf("%s: here = %q, want %q", goos, got, want)
		}
		for _, m := range []settings.SpotifyPlayback{settings.SpotifyPlaybackConnect, settings.SpotifyPlaybackMatch} {
			if got := effectiveSpotifyPlayback(here, m); got != m {
				t.Errorf("%s: %q became %q", goos, m, got)
			}
		}
	}
}
