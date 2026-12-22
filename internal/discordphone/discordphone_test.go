package discordphone

import (
	"errors"
	"testing"
)

// TestUnsupportedOffAndroid has the module answer that it can't on a
// computer, which has no implementation of it, as Android has only in
// builds with Discord's Social SDK (#1151): a phone without it shows no
// Discord rows and tells Discord nothing.
func TestUnsupportedOffAndroid(t *testing.T) {
	p, err := NewPresence()
	if !errors.Is(err, errors.ErrUnsupported) || p != nil {
		t.Fatalf("NewPresence() = %v, %v, want errors.ErrUnsupported", p, err)
	}
}
