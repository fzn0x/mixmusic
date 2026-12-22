package discordphone

import (
	"errors"
	"runtime"
	"testing"
)

// TestUnsupportedOffAndroid has the module answer that it can't on a
// computer, which has no implementation of it, as Android and iOS have
// only in builds with Discord's Social SDK (#1151): a phone without it
// shows no Discord rows and tells Discord nothing. Nor does a computer
// link a Discord account, which only an iPhone's or an iPad's status needs.
// Under go test and go run on Linux, MyGo counts the module's Swift as one
// it may build and load there (native.supportedOn), so the constructors say
// it isn't built instead: no Presence nor Account either.
func TestUnsupportedOffAndroid(t *testing.T) {
	p, err := NewPresence()
	a, aerr := NewAccount()
	if runtime.GOOS == "linux" {
		if err == nil || p != nil || aerr == nil || a != nil {
			t.Fatalf("NewPresence() = %v, %v and NewAccount() = %v, %v, want errors", p, err, a, aerr)
		}
		return
	}
	if !errors.Is(err, errors.ErrUnsupported) || p != nil {
		t.Fatalf("NewPresence() = %v, %v, want errors.ErrUnsupported", p, err)
	}
	if !errors.Is(aerr, errors.ErrUnsupported) || a != nil {
		t.Fatalf("NewAccount() = %v, %v, want errors.ErrUnsupported", a, aerr)
	}
}
