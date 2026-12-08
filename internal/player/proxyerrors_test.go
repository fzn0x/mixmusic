package player

import (
	"errors"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestProxyErrors tells, in the notice of a track that couldn't play for
// an error at the proxy MixMusic connects through, that it failed there,
// for the toast to offer the proxy's settings (#660); not for another
// error.
func TestProxyErrors(t *testing.T) {
	atProxy := errors.New("the proxy at proxy.test:3128 did not answer")
	for _, c := range []struct {
		err   error
		proxy bool
	}{
		{atProxy, true},
		{errors.New("this track is private"), false},
	} {
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.prepare = func(tr media.Track) (Source, error) {
				if tr.ID == "yt:a" {
					return Source{}, c.err
				}
				return streamOf(tr), nil
			}
		})
		h.p.SetProxyErrors(func(err error) bool { return errors.Is(err, atProxy) })
		h.p.PlayTracks(tracks("a", "b"), 0)
		f := h.failedOnce(1)[0]
		n := h.notices()
		if len(n) != 1 || n[0].Failure != f.ID || n[0].Proxy != c.proxy {
			t.Errorf("%v: notices %+v, want one of a failure, at the proxy %v", c.err, n, c.proxy)
		}
	}
}
