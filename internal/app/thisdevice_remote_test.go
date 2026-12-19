package app

import (
	"context"
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// TestRemoteNotPairedSaysTheDevice has a computer that removed this one be
// told as having removed this device on a phone, a tablet or a TV, and this
// computer on a computer (#1401).
func TestRemoteNotPairedSaysTheDevice(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, tc := range []struct {
		phone bool
		want  string
	}{
		{false, locales.RemoteProblemNotPaired("Desk")},
		{true, locales.RemoteProblemNotPairedDevice("Desk")},
	} {
		onPhone = tc.phone
		if got := remoteProblem("Desk", remote.ErrNotPaired); got != tc.want {
			t.Errorf("phone %v: %q, want %q", tc.phone, got, tc.want)
		}
		a, err := New(Options{DataDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		_, err = a.Remote().signInFrom(context.Background(), "unpaired", remote.ServiceYouTube)
		wantSignIn := locales.RemoteProblemNotPaired(locales.RemoteThatComputer())
		if tc.phone {
			wantSignIn = locales.RemoteProblemNotPairedDevice(locales.RemoteThatComputer())
		}
		if got := ErrorWords(err); got != wantSignIn || !errors.Is(err, remote.ErrNotPaired) {
			t.Errorf("phone %v, signInFrom: %q (err=%v), want %q", tc.phone, got, err, wantSignIn)
		}
	}
}
