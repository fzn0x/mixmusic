package player

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
)

// TestAccountErrors tells, in the notice of a track that couldn't play for
// an error of a track the user's account may play once, as one YouTube
// asks to sign in to play while Play audio as your account is off (#644),
// that it may; not for another error. The failure keeps the track's entry,
// which PlayEntry plays again, as the notice's Play as your account does
// once the app was told: it plays then, after the moment the player gave
// it before the next.
func TestAccountErrors(t *testing.T) {
	asks := errors.New("YouTube plays this track only to signed-in viewers")
	for _, c := range []struct {
		err       error
		asAccount bool
	}{
		{asks, true},
		{errors.New("this track is private"), false},
	} {
		var plays atomic.Bool
		h := newHarness(t, Saved{}, func(f *fakeServices) {
			f.prepare = func(tr media.Track) (Source, error) {
				if tr.ID == "yt:a" && !plays.Load() {
					return Source{}, c.err
				}
				return streamOf(tr), nil
			}
		})
		h.p.SetAccountErrors(func(err error) bool { return errors.Is(err, asks) })
		h.p.PlayTracks(tracks("a", "b"), 0)
		f := h.failedOnce(1)[0]
		n := h.notices()
		if len(n) != 1 || n[0].Failure != f.ID || n[0].AsAccount != c.asAccount {
			t.Errorf("%v: notices %+v, want one of a failure, the account may play it %v", c.err, n, c.asAccount)
		}
		if !c.asAccount {
			continue
		}
		cur := h.p.State().Queue[0]
		if f.UID == "" || f.UID != cur.UID || f.Track.ID != "yt:a" {
			t.Errorf("the failure keeps the entry %q of %s, want %q", f.UID, f.Track.ID, cur.UID)
		}
		h.wait("b playing", playing("b"))
		plays.Store(true)
		h.p.PlayEntry(f.UID)
		h.wait("a playing again", playing("a"))
	}
}
