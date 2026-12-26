package stream

import (
	"context"
	"errors"
)

// errOtherTrack is why a song that plays in one audio track of its video doesn't
// go on in a stream found of another.
var errOtherTrack = errors.New("YouTube has it in another audio track only")

// Another reports whether s, a stream found of the audio of key, is another file
// than the one playing from path, which a song goes on in once the user chose
// another quality (#1619): it returns once YouTube served the first byte of s, so
// that it plays at once, and fails where YouTube refuses it (ErrRefused), which
// the next search of key goes by. The cache's copy of key, which would play in place of s, is no other
// file, unless s beats it. It fails for a stream of another audio track of the
// video, as its original where the way that found s has no such dub.
func (p *Proxy) Another(ctx context.Context, path, key string, s Stream) (bool, error) {
	if s.Live {
		return false, nil
	}
	if video, _ := SplitKey(key); AudioKey(video, s.Track) != key {
		return false, errOtherTrack
	}
	if p.Cache != nil && p.Cache.Has(key) && !p.Beats(key, s) {
		return false, nil
	}
	p.mu.Lock()
	src := p.sources[path]
	p.mu.Unlock()
	if src != nil {
		src.mu.Lock()
		same := src.goesOn(s)
		src.mu.Unlock()
		if same {
			return false, nil
		}
	}
	if err := p.served(ctx, key, s); err != nil {
		return false, err
	}
	first, err := p.fetch(ctx, s, 0, 0)
	if errors.Is(err, errExpired) {
		p.refused(key, s, err)
		p.Resolver.Forget(key)
	}
	if err != nil {
		return false, err
	}
	first.Close()
	return true, nil
}
