package discordphone

import (
	"errors"
	"testing"
)

// TestNoImplementationYet has the module answer that it can't, on every
// platform, until Android's implementation lands (#1151): phones then show
// no Discord rows and tell Discord nothing, as before.
func TestNoImplementationYet(t *testing.T) {
	p, err := NewPresence()
	if !errors.Is(err, errors.ErrUnsupported) || p != nil {
		t.Fatalf("NewPresence() = %v, %v, want errors.ErrUnsupported", p, err)
	}
}
