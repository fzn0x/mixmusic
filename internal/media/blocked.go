package media

import (
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
)

// Blocked artists (#649): the user keeps an artist's songs and albums out
// of what MixMusic offers. A block is one more reason the settings hide
// things for (hide.go): the lists, radios and autoplay leave the artist
// out through the same Filter as explicit content, and the queue passes
// over their entries as it does over those of a song the user disliked.
// A song of theirs the user picks by hand still plays.

// BlockedArtist is an artist the user blocked, as their tile showed them.
type BlockedArtist struct {
	ID     string `json:"id"`
	Source Source `json:"source"`
	Name   string `json:"name"`
}

// HideBlockedArtists is the name of the reason that hides a blocked
// artist's songs and albums, which the user's own lists mark a track
// with.
const HideBlockedArtists = "blocked artist"

// ArtistKey is the name of an artist as a reader compares it: without
// case, accents and punctuation. It is "" for a name that has no letters
// or digits.
func ArtistKey(name string) string {
	var b strings.Builder
	for _, r := range Fold(name) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// placeholders are the names, as ArtistKey tells them, of what a credit
// says when it names nobody: they stand for many artists, or none.
var placeholders = map[string]bool{
	"variousartists": true, "unknownartist": true, "unknownartists": true,
	"various": true, "unknown": true, "artistunknown": true, "novalue": true,
}

// Blockable reports whether an artist of this name can be blocked: not a
// placeholder such as "Various artists" or "Unknown artist", which stand
// for many artists, or none.
func Blockable(name string) bool {
	k := ArtistKey(name)
	return k != "" && !placeholders[k]
}

// Blocklist is the artists the user blocked, ready to match credits
// against. The nil Blocklist blocks nobody. Make one with NewBlocklist
// and don't change it: a change makes another.
type Blocklist struct {
	entries []BlockedArtist
	byID    map[string]bool
	byName  map[string][]BlockedArtist
	id      uint64
}

// blocklists numbers the lists made, so that a filter made of one is told
// from the filter of another.
var blocklists atomic.Uint64

// NewBlocklist makes the blocklist of artists, which it keeps as they are
// given: the last blocked first.
func NewBlocklist(artists []BlockedArtist) *Blocklist {
	b := &Blocklist{entries: artists, byID: map[string]bool{}, byName: map[string][]BlockedArtist{},
		id: blocklists.Add(1)}
	for _, a := range artists {
		if a.ID != "" {
			b.byID[a.ID] = true
		}
		if k := ArtistKey(a.Name); k != "" {
			b.byName[k] = append(b.byName[k], a)
		}
	}
	return b
}

// Empty reports whether nobody is blocked.
func (b *Blocklist) Empty() bool { return b == nil || len(b.entries) == 0 }

// Artists returns the blocked artists, the last blocked first.
func (b *Blocklist) Artists() []BlockedArtist {
	if b == nil {
		return nil
	}
	return b.entries
}

// SameArtist reports whether a and b are one artist: by ID within a
// source, and by name, with case, accents and punctuation set aside,
// across sources or where either has no ID. Two artists of one service
// with the same name but other IDs are two artists, and a placeholder such
// as "Various artists" is nobody's.
func SameArtist(a, b BlockedArtist) bool {
	if a.ID != "" && a.ID == b.ID {
		return true
	}
	if !Blockable(a.Name) || ArtistKey(a.Name) != ArtistKey(b.Name) {
		return false
	}
	return a.ID == "" || b.ID == "" || a.Source != b.Source
}

// Ref reports whether the credit r, of something of source, names a
// blocked artist (SameArtist).
func (b *Blocklist) Ref(source Source, r Ref) bool {
	if b.Empty() {
		return false
	}
	if r.ID != "" && b.byID[r.ID] {
		return true
	}
	if !Blockable(r.Name) {
		return false
	}
	credit := BlockedArtist{ID: r.ID, Source: source, Name: r.Name}
	for _, e := range b.byName[ArtistKey(r.Name)] {
		if SameArtist(e, credit) {
			return true
		}
	}
	return false
}

// Refs reports whether any of the credits names a blocked artist,
// featured ones too.
func (b *Blocklist) Refs(source Source, refs []Ref) bool {
	if b.Empty() {
		return false
	}
	for _, r := range refs {
		if b.Ref(source, r) {
			return true
		}
	}
	return false
}

// Track reports whether t is a blocked artist's: any credited artist is.
func (b *Blocklist) Track(t Track) bool { return b.Refs(t.Source, t.Artists) }

// Album reports whether a is a blocked artist's.
func (b *Blocklist) Album(a Album) bool { return b.Refs(a.Source, a.Artists) }

// Artist reports whether a is a blocked artist.
func (b *Blocklist) Artist(a Artist) bool {
	return !b.Empty() && b.Ref(a.Source, Ref{ID: a.ID, Name: a.Name})
}

// Reason is the reason to hide what a blocked artist made, for the
// Filter, or the zero Reason, which hides nothing, for an empty list.
func (b *Blocklist) Reason() Reason {
	if b.Empty() {
		return Reason{}
	}
	return Reason{Name: HideBlockedArtists, Key: strconv.FormatUint(b.id, 10), Track: b.Track, Album: b.Album,
		Artist: b.Artist, Ref: b.Ref}
}

// Blocking returns f with the reason to hide what the blocked artists
// made: f itself when nobody is blocked.
func (f Filter) Blocking(b *Blocklist) Filter {
	if b.Empty() {
		return f
	}
	return f.With(b.Reason())
}
