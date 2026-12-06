package app

// Bringing back to a mix the edits made to its playlist on YouTube Music
// (#642), as its page opens or is refreshed: songs added there, in YouTube
// Music's apps or by collaborators, join the mix, and songs it sent that
// are gone from the playlist leave it (planBack).

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
)

// stepBackEvery is how long after a bring-back of a mix another does
// nothing: the page that changed reads the mix again, which brings back
// once more.
var stepBackEvery = 15 * time.Second

// BringBackMix takes into the mix id, kept in step with a playlist on
// YouTube Music, the edits made there since it last agreed with it, and
// reports whether the mix changed. A song added to the mix that isn't
// sent yet stays, and is sent; an empty or failed answer takes nothing
// out. Signed out, while a send of the mix waits or runs, within
// stepSettle of a send's write, which the playlist may not show yet, or
// stepBackEvery of the last bring-back, it does nothing.
func (c *Collection) BringBackMix(ctx context.Context, id string) (bool, error) {
	a := c.a
	native, err := localID(id)
	if err != nil {
		return false, err
	}
	if _, linked := a.library.Link(native); !linked {
		return false, nil
	}
	r := a.stepRemote()
	if !r.signedIn() {
		return false, nil
	}
	lock := a.steps.lockOf(native)
	if !lock.TryLock() {
		return false, nil
	}
	defer lock.Unlock()
	if !a.steps.mayBringBack(native) {
		return false, nil
	}
	mix, err := a.library.Mix(native)
	if err != nil || mix.Link.Playlist == "" {
		return false, nil
	}
	a.steps.noteBrought(native)
	if err := sameStepAccount(ctx, r, mix.Link); err != nil {
		return false, err
	}
	_, videos, err := a.trackVideos(ctx, mix.Tracks, SaveOptions{Sure: true})
	if err != nil {
		return false, err
	}
	p, err := a.readStep(ctx, r, native, mix)
	if err != nil {
		return false, err
	}
	have := make([]string, len(p.Tracks))
	for i, t := range p.Tracks {
		_, have[i], _ = media.ParseID(t.ID)
	}
	if len(have) == 0 {
		return false, nil
	}
	items, changed := planBack(videos, mix.Link.Sent, have)
	if !changed && slices.Equal(have, mix.Link.Sent) {
		return false, nil
	}
	tracks := make([]media.Track, len(items))
	for i, it := range items {
		if it.mix >= 0 {
			tracks[i] = mix.Tracks[it.mix]
			continue
		}
		t := p.Tracks[it.have]
		t.EntryID, t.Removable = "", false
		tracks[i] = t
	}
	err = a.library.TakeBack(native, mix, tracks, have)
	if errors.Is(err, library.ErrMixChanged) || errors.Is(err, library.ErrNotLinked) {
		return false, nil
	}
	return changed && err == nil, err
}

// mayBringBack reports whether a bring-back of the mix id may read its
// playlist now: no send of it waits, none wrote to it within stepSettle,
// and no bring-back read it within stepBackEvery.
func (s *mixSteps) mayBringBack(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	now := time.Now()
	return s.waits[id] == nil && now.Sub(s.wrote[id]) >= stepSettle && now.Sub(s.brought[id]) >= stepBackEvery
}

// noteBrought notes that a bring-back read the playlist of the mix id now.
func (s *mixSteps) noteBrought(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.init()
	s.brought[id] = time.Now()
}
