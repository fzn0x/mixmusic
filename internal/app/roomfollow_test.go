package app

import "testing"

// TestFollowAfterHalt follows no more once halted, as leaving a room can
// halt the follower while the guest comes back to it: follow closed the
// closed stop channel then, and MixMusic crashed.
func TestFollowAfterHalt(t *testing.T) {
	f := &follower{stopCh: make(chan struct{})}
	f.halt()
	f.follow(nil)
	if !f.stopped {
		t.Error("a halted follower followed again")
	}
}
