//go:build windows || darwin

package soloist

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestVerify refuses a program nobody signed, and one the system's maker did:
// only Spotify's is run. MIXMUSIC_SOLOIST is a real one to check by hand, which
// no test downloads.
func TestVerify(t *testing.T) {
	system := "/bin/ls"
	if runtime.GOOS == "windows" {
		system = filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	}
	for _, path := range []string{os.Args[0], system} {
		if err := verify(t.Context(), path); !errors.Is(err, ErrNotSpotifys) {
			t.Errorf("%s: %v", path, err)
		} else {
			t.Log(err)
		}
	}
	own := os.Getenv("MIXMUSIC_SOLOIST")
	if own == "" {
		return
	}
	if err := verify(t.Context(), own); err != nil {
		t.Errorf("Spotify's: %v", err)
	}
	b, err := os.ReadFile(own)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 1
	changed := filepath.Join(t.TempDir(), filepath.Base(own))
	if err := os.WriteFile(changed, b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := verify(t.Context(), changed); !errors.Is(err, ErrNotSpotifys) {
		t.Errorf("Spotify's, changed: %v", err)
	} else {
		t.Log(err)
	}
}
