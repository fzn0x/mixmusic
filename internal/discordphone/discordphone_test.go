package discordphone

import (
	"errors"
	"testing"
)

// TestUnsupportedOffAndroid has the module answer that it can't on a
// computer, which has no implementation of it, as Android and iOS have
// only in builds with Discord's Social SDK (#1151): a phone without it
// shows no Discord rows and tells Discord nothing. Nor does a computer
// link a Discord account, which only an iPhone's or an iPad's status needs.
func TestUnsupportedOffAndroid(t *testing.T) {
	p, err := NewPresence()
	if !errors.Is(err, errors.ErrUnsupported) || p != nil {
		t.Fatalf("NewPresence() = %v, %v, want errors.ErrUnsupported", p, err)
	}
	a, err := NewAccount()
	if !errors.Is(err, errors.ErrUnsupported) || a != nil {
		t.Fatalf("NewAccount() = %v, %v, want errors.ErrUnsupported", a, err)
	}
}
