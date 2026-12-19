package app

import (
	"errors"
	"strings"
	"testing"
)

// TestOpenExternalHidesTheSystemsWords returns ErrNoWebApp where the system
// can't open an address, without the address or the system's words, which
// the log keeps (#1291).
func TestOpenExternalHidesTheSystemsWords(t *testing.T) {
	defer func(was func(string) error) { openShell = was }(openShell)
	openShell = func(address string) error { return errors.New("mygo: no app opens " + address) }
	err := (&System{}).OpenExternal("https://example.com/secret?token=1")
	if !errors.Is(err, ErrNoWebApp) || strings.Contains(err.Error(), "example") || strings.Contains(err.Error(), "mygo") {
		t.Errorf("OpenExternal returned %v", err)
	}
	if err := (&System{}).OpenExternal("ftp://example.com"); !errors.Is(err, ErrNotWebPage) {
		t.Errorf("a file address returned %v", err)
	}
}
