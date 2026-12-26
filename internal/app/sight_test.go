package app

import (
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fzn0x/mixmusic/internal/online"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestLooksWaitInTheBackground has a phone's MixMusic look for devices on
// the network only while it can be seen: in the background, where it looked
// on all night, it waits, and looks at once as it comes back (#1776). A
// computer's sleep holds nothing back.
func TestLooksWaitInTheBackground(t *testing.T) {
	for _, c := range []struct {
		name  string
		phone bool
		want  []time.Duration
	}{
		{"a phone", true, []time.Duration{3 * time.Second, 48 * time.Second, 8 * time.Hour, 8*time.Hour + 45*time.Second}},
		{"a computer", false, []time.Duration{3 * time.Second, 48 * time.Second, 93 * time.Second, 138 * time.Second}},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = c.phone
			synctest.Test(t, func(t *testing.T) {
				a := &App{online: online.New(nil), proxy: stream.NewProxy(stream.NewResolver(nil, ""))}
				start := time.Now()
				var at []time.Duration
				done := make(chan struct{})
				go func() {
					defer close(done)
					a.lookEvery(func() {
						if at = append(at, time.Since(start)); len(at) == len(c.want) {
							runtime.Goexit()
						}
					})
				}()
				time.Sleep(time.Minute)
				a.suspended()
				a.suspended() // told twice, it is away once
				time.Sleep(8*time.Hour - time.Minute)
				a.resumed()
				<-done
				for i, want := range c.want {
					if at[i] != want {
						t.Errorf("look %d came %v after start, want %v", i+1, at[i], want)
					}
				}
			})
		})
	}
}

// TestSightLosesNoReturn takes a return told before any going, and one that
// comes and goes while nothing waits.
func TestSightLosesNoReturn(t *testing.T) {
	var s sight
	s.found()
	s.wait()
	s.lost()
	s.found()
	s.wait()
}
