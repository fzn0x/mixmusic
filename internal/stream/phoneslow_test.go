package stream

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/tools"
)

// phoneSlow is a resolver of a phone whose direct route is the only way,
// with tries shortened for the test.
func phoneSlow(t *testing.T, f *fakeTube) *Resolver {
	t.Helper()
	oldT, oldW := aloneTimeout, aloneRetryWait
	aloneTimeout, aloneRetryWait = 300*time.Millisecond, time.Millisecond
	t.Cleanup(func() { aloneTimeout, aloneRetryWait = oldT, oldW })
	m := tools.New(t.TempDir())
	m.Phone = true
	r := NewResolver(m, "")
	r.Direct = f.direct()
	r.Direct.SetAlone()
	return r
}

// TestPhoneAsksAgainWhenYouTubeIsSlow has a phone ask YouTube's player API
// again when an answer stalls past its time, instead of failing the track
// (#1246): the second try finds the stream.
func TestPhoneAsksAgainWhenYouTubeIsSlow(t *testing.T) {
	f := newFakeTube(t)
	var asked atomic.Int32
	released := make(chan struct{})
	t.Cleanup(func() { close(released) })
	f.answers(func(playerRequest) []byte {
		if asked.Add(1) == 1 {
			<-released
			return nil
		}
		return f.recorded("")
	})
	r := phoneSlow(t, f)
	s, err := r.Resolve(context.Background(), songID)
	if err != nil || s.Route != RoutePlayerAPI {
		t.Fatalf("a stalled first answer: %+v, %v", s, err)
	}
	if n := asked.Load(); n < 2 {
		t.Errorf("YouTube was asked %d times, want a second", n)
	}
}

// TestPhoneSlowNetworkIsNotYTDLP tells a phone's failure of a network that
// never answers as a stall, not as yt-dlp's absence (#1246), and the
// route isn't rested for it.
func TestPhoneSlowNetworkIsNotYTDLP(t *testing.T) {
	f := newFakeTube(t)
	released := make(chan struct{})
	t.Cleanup(func() { close(released) })
	f.answers(func(playerRequest) []byte {
		<-released
		return nil
	})
	r := phoneSlow(t, f)
	_, err := r.Resolve(context.Background(), songID)
	if err == nil || errors.Is(err, tools.ErrPhone) {
		t.Fatalf("a network that never answers: %v", err)
	}
	if got := Reason(err); got != ReasonStalled {
		t.Errorf("Reason = %q, want %q (%v)", got, ReasonStalled, err)
	}
	if r.Direct.rest.until.After(time.Now()) {
		t.Error("the direct route rests after slow tries on a phone")
	}
}
