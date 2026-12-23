package library

import (
	"slices"

	"github.com/fzn0x/mixmusic/internal/media"
)

// The artists the user blocked (#649), kept in the library file, the last
// blocked first. The services are not told: a block is MixMusic's own.

// BlockedArtists returns the artists the user blocked, the last blocked
// first.
func (l *Library) BlockedArtists() []media.BlockedArtist {
	return slices.Clone(l.file.Get().BlockedArtists)
}

// Blocklist returns the blocklist of the artists blocked, as the file has
// them: the same one until a block or an unblock makes another, for lists
// to ask of each of their rows as they draw. It is never nil.
func (l *Library) Blocklist() *media.Blocklist {
	if b := l.blocked.Load(); b != nil {
		return b
	}
	return media.NewBlocklist(nil)
}

// IsBlocked reports whether the artist a is blocked.
func (l *Library) IsBlocked(a media.Artist) bool { return l.Blocklist().Artist(a) }

// SetArtistBlocked blocks the artist a, or takes the block back: of every
// blocked artist the same one (media.SameArtist). An artist blocked again
// moves first. It follows no one and unfollows no one: the caller does.
func (l *Library) SetArtistBlocked(a media.BlockedArtist, on bool) error {
	err := l.file.Update(func(d *Data) error {
		d.BlockedArtists = slices.DeleteFunc(d.BlockedArtists, func(x media.BlockedArtist) bool { return media.SameArtist(a, x) })
		if on {
			d.BlockedArtists = slices.Insert(d.BlockedArtists, 0, a)
		}
		return nil
	})
	l.indexBlocked()
	return err
}

// indexBlocked makes the blocklist of the artists blocked, as the file has
// them, after a change.
func (l *Library) indexBlocked() {
	l.indexing.Lock()
	defer l.indexing.Unlock()
	l.blocked.Store(media.NewBlocklist(slices.Clone(l.file.Get().BlockedArtists)))
	l.tell()
}
