package affinity

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"

	"github.com/fzn0x/mixmusic/internal/store"
)

// Merge writes to out the profile of the files here and theirs together,
// as a backup merges into the library here: each song and each artist the
// one of the two scored last, the plays counted the larger of the two, and
// the songs hidden in either hidden. Either file may be missing. The
// result keeps to the caps.
func Merge(here, theirs, out string) error {
	a, err := readFile(here)
	if err != nil {
		return err
	}
	b, err := readFile(theirs)
	if err != nil {
		return err
	}
	p := newProfile(out)
	p.load(a)
	p.mu.Lock()
	p.seeded = a.Seeded || b.Seeded
	p.plays = max(a.Plays, b.Plays)
	for _, s := range b.Songs {
		s := s
		if have := p.songs[s.Key]; have == nil || s.At > have.At {
			p.songs[s.Key] = &s.song
		}
	}
	for _, x := range b.Artists {
		x := x
		if have := p.artists[x.Key]; have == nil || x.At > have.At {
			p.artists[x.Key] = &x.artist
		}
	}
	for _, h := range b.Hidden {
		if !slices.Contains(p.hidden, h) {
			p.hidden = append(p.hidden, h)
		}
	}
	p.trim()
	f := p.fileLocked()
	p.mu.Unlock()
	slices.SortFunc(f.Songs, func(x, y keyed) int { return cmp.Compare(x.Key, y.Key) })
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return store.WriteFile(out, data)
}

// readFile reads the profile file at path: an empty one for a file that
// isn't there.
func readFile(path string) (file, error) {
	var f file
	data, err := store.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, nil
	case err != nil:
		return f, err
	}
	return f, json.Unmarshal(data, &f)
}
