// Package affinity is the taste profile of Autoplay (#593): what the user
// plays, finishes, skips and likes on this computer, as a score for each
// song and each artist, which re-ranks YouTube Music's radios as autoplay
// adds them and picks the songs of the Picked for you shelf. It lives in
// one file of the data folder, taste.json, and is sent to no service.
//
// The package takes no clock of its own but through Profile.now, and no
// random number but through Profile.pick, so that a test sets both. All its
// work is in memory and quick, so that it never holds up the player: the
// file is written on a timer, beside whoever asked.
package affinity

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
)

// The weights of what the user does, and what bounds a score.
const (
	// PlayScore is what a play that counted adds to a song, FullScore what
	// a full listen adds to it, and SkipScore what an early skip adds.
	PlayScore = 1.0
	FullScore = 2.5
	SkipScore = -2.5
	// LikeSong and LikeArtist are what a like adds to the song and to its
	// artist; FollowScore is what an artist the user follows has added
	// when songs are ranked.
	LikeSong    = 5.0
	LikeArtist  = 4.0
	FollowScore = 4.0
	// MaxScore bounds a score from either side.
	MaxScore = 8.0
	// HalfLife is how long it takes a score to halve.
	HalfLife = 30 * 24 * time.Hour

	// FullShare is the share of a song heard that makes it a full
	// listen.
	FullShare = 0.8
	// EarlySkip and EarlySkipShare bound an early skip: before this long,
	// and before this share of the song.
	EarlySkip      = 20 * time.Second
	EarlySkipShare = 0.2
	// Repeat is how soon a second play, full listen or skip of a song adds
	// nothing.
	Repeat = 10 * time.Minute
	// SkipRest is how long two early skips rest a song.
	SkipRest = 20 * time.Minute
	// TrackRest is how long a song rests after it counted.
	TrackRest = 30 * time.Minute
	// ArtistCooldown is how long an artist cools down after a play.
	ArtistCooldown = 6 * time.Hour

	// MinPlays is how many plays the profile needs, counted, before it
	// ranks anything: below it, the radio stays as YouTube Music makes it.
	MinPlays = 20
	// MaxSongs, MaxArtists and MaxHidden cap what the file holds.
	MaxSongs   = 5000
	MaxArtists = 2000
	MaxHidden  = 2000
)

// saveAfter is how long the file waits to be written after a change, so
// that a night of plays writes it every few minutes at most: tests shorten
// it.
var saveAfter = 20 * time.Second

// song is what the profile keeps of a song: as media.SongKey names it,
// across its uploads and copies.
type song struct {
	// Track is the song as it last played, without its artwork, to seed a
	// radio from and to play again.
	Track media.Track `json:"t"`
	// Score is its score as of At, in Unix seconds, before the half-life
	// since.
	Score float64 `json:"s"`
	At    int64   `json:"a"`
	// Played is when its play last counted; Full, Skipped and Counted are
	// when each last added to its score.
	Played  int64 `json:"p,omitempty"`
	Counted int64 `json:"c,omitempty"`
	Full    int64 `json:"f,omitempty"`
	Skipped int64 `json:"k,omitempty"`
	// Rest is until when two early skips rest it.
	Rest int64 `json:"r,omitempty"`
}

// artist is what the profile keeps of an artist, by the letters of its
// name.
type artist struct {
	Name   string  `json:"n"`
	Score  float64 `json:"s"`
	At     int64   `json:"a"`
	Played int64   `json:"p,omitempty"`
}

// finish is a song the user finished or skipped, which moves the share of
// new artists (Share).
type finish struct {
	at          int64
	fresh, good bool
}

// Profile is the taste profile. Its methods are safe for concurrent use.
type Profile struct {
	path string
	now  func() time.Time
	// pick returns a number from 0 to n-1: tests set it.
	pick func(n int) int

	mu      sync.Mutex
	songs   map[string]*song
	artists map[string]*artist
	hidden  []string
	plays   int
	seeded  bool
	// finished holds what finished or skipped lately.
	finished []finish
	// fresh tells which songs counted as a new artist's, until they end.
	fresh   map[string]bool
	dirty   bool
	timer   *time.Timer
	writing sync.Mutex
	// version counts the changes, for what is made of the profile to hold
	// until they change.
	version uint64
}

// file is the profile as taste.json holds it.
type file struct {
	Version int      `json:"version"`
	Plays   int      `json:"plays"`
	Seeded  bool     `json:"seeded"`
	Songs   []keyed  `json:"songs"`
	Artists []named  `json:"artists"`
	Hidden  []string `json:"hidden"`
}

type keyed struct {
	Key string `json:"k"`
	song
}

type named struct {
	Key string `json:"k"`
	artist
}

// Name is the file of the profile, in the data folder.
const Name = "taste.json"

// Open opens the profile kept at path, an empty one while there is none. A
// file that doesn't read is kept aside as path + ".broken", and the
// profile starts empty.
func Open(path string) (*Profile, error) {
	p := newProfile(path)
	data, err := store.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return p, nil
	case err != nil:
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		if err := os.Rename(path, path+".broken"); err != nil {
			return nil, fmt.Errorf("affinity: %s is corrupt and cannot be moved aside: %w", path, err)
		}
		return p, nil
	}
	p.load(f)
	return p, nil
}

// Empty is a profile with nothing learned, which writes to path: the one a
// file that can't be read leaves.
func Empty(path string) *Profile { return newProfile(path) }

func newProfile(path string) *Profile {
	return &Profile{path: path, now: time.Now, pick: rand.IntN,
		songs: map[string]*song{}, artists: map[string]*artist{}, fresh: map[string]bool{}}
}

func (p *Profile) load(f file) {
	p.plays, p.seeded = f.Plays, f.Seeded
	for _, s := range f.Songs {
		s := s
		p.songs[s.Key] = &s.song
	}
	for _, a := range f.Artists {
		a := a
		p.artists[a.Key] = &a.artist
	}
	p.hidden = slices.Clone(f.Hidden)
	p.trim()
}

// decay returns score as of at, as of the time now: halved for each
// half-life between.
func decay(score float64, at, now int64) float64 {
	if now <= at || score == 0 {
		return score
	}
	return score * math.Pow(0.5, float64(now-at)/HalfLife.Seconds())
}

func clamp(v float64) float64 { return min(max(v, -MaxScore), MaxScore) }

// songKey and artistKey name what the profile keeps a score of.
func songKey(t media.Track) string { return media.SongKey(t) }

// ArtistKey names an artist: the letters and digits of its name, in lower
// case, so that one artist on each service is one.
func ArtistKey(a media.Ref) string { return media.Letters(a.Name) }

// artistOf returns the key and the name of the first artist of t, the one
// a song is by; "" for a track that names none.
func artistOf(t media.Track) (key string, ref media.Ref) {
	if len(t.Artists) == 0 {
		return "", media.Ref{}
	}
	return ArtistKey(t.Artists[0]), t.Artists[0]
}

// slim is t as the profile keeps it: what plays and shows it, with one
// cover, not all.
func slim(t media.Track) media.Track {
	t.Artwork = slices.Clone(t.Artwork[:min(len(t.Artwork), 1)])
	t.EntryID, t.Removable = "", false
	return t
}

// logf tells of what the profile couldn't keep.
func logf(format string, args ...any) { log.Printf("mixmusic: "+format, args...) }

// bump adds delta to the song's score, and to its artist's by byArtist of
// it, at time at.
func (p *Profile) bump(t media.Track, delta, byArtist float64, at time.Time) (*song, *artist) {
	now := at.Unix()
	key := songKey(t)
	s := p.songs[key]
	if s == nil {
		s = &song{At: now}
		p.songs[key] = s
	}
	s.Track = slim(t)
	s.Score = clamp(decay(s.Score, s.At, now) + delta)
	s.At = now
	var a *artist
	if ak, ref := artistOf(t); ak != "" {
		if a = p.artists[ak]; a == nil {
			a = &artist{Name: ref.Name, At: now}
			p.artists[ak] = a
		}
		a.Score = clamp(decay(a.Score, a.At, now) + byArtist)
		a.At = now
	}
	return s, a
}

// changed notes a change to the profile: the file is written once it rested
// saveAfter. The caller holds mu.
func (p *Profile) changed() {
	p.version++
	p.dirty = true
	if p.timer == nil {
		p.timer = time.AfterFunc(saveAfter, func() {
			if err := p.Flush(); err != nil {
				logf("keeping the taste profile: %v", err)
			}
		})
	}
}

// Version counts the changes to the profile.
func (p *Profile) Version() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.version
}

// Flush writes the profile at once, if it changed since it was written.
func (p *Profile) Flush() error {
	p.writing.Lock()
	defer p.writing.Unlock()
	p.mu.Lock()
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if !p.dirty {
		p.mu.Unlock()
		return nil
	}
	p.dirty = false
	f := p.fileLocked()
	p.mu.Unlock()
	data, err := json.Marshal(f)
	if err == nil {
		err = store.WriteFile(p.path, data)
	}
	if err != nil {
		p.mu.Lock()
		p.dirty = true
		p.mu.Unlock()
	}
	return err
}

func (p *Profile) fileLocked() file {
	f := file{Version: 1, Plays: p.plays, Seeded: p.seeded, Hidden: slices.Clone(p.hidden),
		Songs: make([]keyed, 0, len(p.songs)), Artists: make([]named, 0, len(p.artists))}
	for k, s := range p.songs {
		f.Songs = append(f.Songs, keyed{Key: k, song: *s})
	}
	for k, a := range p.artists {
		f.Artists = append(f.Artists, named{Key: k, artist: *a})
	}
	// A file that reads the same from one write to the next.
	slices.SortFunc(f.Songs, func(a, b keyed) int { return cmp.Compare(a.Key, b.Key) })
	slices.SortFunc(f.Artists, func(a, b named) int { return cmp.Compare(a.Key, b.Key) })
	return f
}

// trim keeps the profile within its caps, dropping the songs and the
// artists whose scores, faded, say least, and the oldest of those. It drops
// to 95% of a cap, so that the sort is not repeated for each play past it.
func (p *Profile) trim() {
	now := p.now().Unix()
	if len(p.songs) > MaxSongs {
		keys := weakest(p.songs, func(s *song) (float64, int64) { return decay(s.Score, s.At, now), s.At })
		for _, k := range keys[:len(p.songs)-MaxSongs*95/100] {
			delete(p.songs, k)
		}
	}
	if len(p.artists) > MaxArtists {
		keys := weakest(p.artists, func(a *artist) (float64, int64) { return decay(a.Score, a.At, now), a.At })
		for _, k := range keys[:len(p.artists)-MaxArtists*95/100] {
			delete(p.artists, k)
		}
	}
	if over := len(p.hidden) - MaxHidden; over > 0 {
		p.hidden = slices.Clone(p.hidden[over:])
	}
}

// weakest lists the keys of m, the least telling first: the smallest score
// by its size, then the oldest.
func weakest[V any](m map[string]*V, of func(v *V) (score float64, at int64)) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		sa, ta := of(m[a])
		sb, tb := of(m[b])
		if c := cmp.Compare(math.Abs(sa), math.Abs(sb)); c != 0 {
			return c
		}
		if c := cmp.Compare(ta, tb); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	return keys
}

// Sizes tells how many songs, artists and hidden songs the profile holds.
func (p *Profile) Sizes() (songs, artists, hidden int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.songs), len(p.artists), len(p.hidden)
}

// Plays is how many plays the profile counted, the seeded ones too.
func (p *Profile) Plays() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.plays
}

// Ready reports whether the profile counted enough plays to rank with
// (MinPlays).
func (p *Profile) Ready() bool { return p.Plays() >= MinPlays }

// Seeded reports whether the profile was seeded from the play log, which
// it is once.
func (p *Profile) Seeded() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seeded
}

// Clear forgets what the profile learned, as Clear history does. The songs
// the user hid stay hidden: they chose that, and BringBack undoes it.
func (p *Profile) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.songs, p.artists, p.fresh = map[string]*song{}, map[string]*artist{}, map[string]bool{}
	p.plays, p.finished, p.seeded = 0, nil, true
	p.changed()
}
