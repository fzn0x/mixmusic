// Package library keeps what the user collects in MixMusic itself, across
// services: liked and disliked tracks, playlists that mix tracks of every
// service, the history of what they played, their recent searches, the
// podcasts and the artists they follow, and where they left the episodes.
package library

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/store"
)

const (
	maxHistory  = 1000
	maxSearches = 20
)

// ErrNoPlaylist is returned for playlists that do not exist.
var ErrNoPlaylist = errors.New("library: no such playlist")

// Playlist is a playlist made in MixMusic, which may hold tracks of every
// service. Cover names the file of the cover the user chose for it, in
// the folder of covers (covers.go), or is empty while it shows its
// tracks' covers.
type Playlist struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description,omitempty"`
	Cover       string        `json:"cover,omitempty"`
	Tracks      []media.Track `json:"tracks"`
	Created     time.Time     `json:"created"`
	Updated     time.Time     `json:"updated"`
	// YouTube links the mix to a playlist on YouTube Music that keeps in
	// step with it (links.go), or is nil.
	YouTube *YouTubeLink `json:"youtube,omitempty"`
}

// Play is a track the user played, and when.
type Play struct {
	Track    media.Track `json:"track"`
	PlayedAt time.Time   `json:"playedAt"`
}

// Data is everything the library keeps.
type Data struct {
	Liked []media.Track `json:"liked"`
	// Disliked are the tracks the user dislikes, the last disliked first:
	// a track is liked or disliked, not both.
	Disliked  []media.Track `json:"disliked,omitempty"`
	Playlists []Playlist    `json:"playlists"`
	History   []Play        `json:"history"`
	Searches  []string      `json:"searches"`

	// Artists are the artists the user follows in MixMusic, rather than on
	// their service, the last followed first.
	Artists []FollowedArtist `json:"artists,omitempty"`

	// BlockedArtists are the artists the user blocked, the last blocked
	// first (blocked.go).
	BlockedArtists []media.BlockedArtist `json:"blockedArtists,omitempty"`

	// Podcasts are the podcasts the user follows, without their episodes,
	// the last followed first.
	Podcasts []media.Podcast `json:"podcasts,omitempty"`

	// Stations are the radio stations the user saved, the last saved first
	// (stations.go).
	Stations []media.Station `json:"stations,omitempty"`

	// Pins are what the user pinned to the top of their lists, in the
	// order they put them (order.go).
	Pins []Mark `json:"pins,omitempty"`
	// Hidden are the playlists and albums of the services the user took
	// out of MixMusic's library, the last hidden first: they stay on
	// their service.
	Hidden []Mark `json:"hidden,omitempty"`

	// Folders are the folders of the sidebar's Your mixes (folders.go):
	// by name, until FoldersArranged, once the user moved one, and in
	// their order from then on.
	Folders         []Folder `json:"folders,omitempty"`
	FoldersArranged bool     `json:"foldersArranged,omitempty"`

	// Tags are the user's tags, in their order, each with what it's on,
	// by ID (tags.go).
	Tags []Tag `json:"tags,omitempty"`
}

// Library is the user's library, kept in a file, and the log of every
// play, in a file of its own beside it (playlog.go).
type Library struct {
	file  *store.File[Data]
	plays *playLog
	// memo keeps the stats until the log or the library changes.
	memo statsMemo
	now  func() time.Time
	// watchers are told of its changes (Watch).
	watchMu  sync.Mutex
	watchers []*func()
	// disliked holds the IDs of the disliked tracks, for lists to ask of
	// each of their rows as they draw; indexing orders its changes.
	disliked atomic.Pointer[map[string]bool]
	indexing sync.Mutex
	// blocked is the blocklist of the artists blocked (blocked.go).
	blocked atomic.Pointer[media.Blocklist]
	// marks holds the IDs of what is pinned and hidden, as disliked does
	// of the disliked tracks.
	marks atomic.Pointer[markIndex]
	// linkedEdits is told of the edits of the mixes kept in step with a
	// playlist (links.go).
	linkedEdits atomic.Pointer[func(id string)]
	// folders keeps the folders as they listed last (folders.go), and
	// tags the tags (tags.go).
	folders folderMemo
	tags    tagMemo
	// lengths are the lengths learned of tracks listed without one
	// (length.go).
	lengths lengths
}

// Open opens the library kept at path, and the play log beside it.
func Open(path string) (*Library, error) {
	f, err := store.Open(path, Data{})
	if err != nil {
		return nil, err
	}
	plays, found, err := openPlayLog(filepath.Join(filepath.Dir(path), playLogName))
	if err != nil {
		return nil, err
	}
	if !found {
		if err := plays.fill(f.Get().History); err != nil {
			log.Printf("mixmusic: writing the plays of the history to the play log, which the next play tries again: %v", err)
		}
	}
	l := &Library{file: f, plays: plays, now: time.Now}
	f.OnChange(l.Tell)
	plays.told = l.Tell
	l.indexDisliked()
	l.indexBlocked()
	l.indexMarks()
	return l, nil
}

// Version counts the library's changes: what was made of it holds until
// the version changes.
func (l *Library) Version() uint64 { return l.file.Version() + l.plays.rewritten() }

// Watch has fn told, from any goroutine, as the library changes, until
// cancel: once its version moved, and what it keeps of the change is made.
func (l *Library) Watch(fn func()) (cancel func()) {
	f := &fn
	l.watchMu.Lock()
	l.watchers = append(slices.Clone(l.watchers), f)
	l.watchMu.Unlock()
	return func() {
		l.watchMu.Lock()
		l.watchers = slices.DeleteFunc(slices.Clone(l.watchers), func(g *func()) bool { return g == f })
		l.watchMu.Unlock()
	}
}

// Tell tells the watchers that what the library shows changed, as where
// the episodes were left, which it doesn't hold itself.
func (l *Library) Tell() {
	l.watchMu.Lock()
	fns := l.watchers
	l.watchMu.Unlock()
	for _, fn := range fns {
		(*fn)()
	}
}

// Liked returns the liked tracks, the last liked first.
func (l *Library) Liked() []media.Track {
	return orEmpty(l.file.Get().Liked)
}

// IsLiked reports whether a track is liked.
func (l *Library) IsLiked(id string) bool {
	return slices.ContainsFunc(l.file.Get().Liked, func(t media.Track) bool { return t.ID == id })
}

// SetLiked likes or unlikes a track. Liking a disliked track takes the
// dislike back, and records the time of the like (media.Track.Added): the
// time a song was liked is the time of the last like, as its place at the
// head of the list is.
func (l *Library) SetLiked(t media.Track, liked bool) error {
	t.Added = l.now().UnixMilli()
	return l.setLiked(t, liked)
}

// LikeAgain likes a track the user liked before, which an undo takes
// back, with the time it carries (media.Track.Added) when it has one:
// the like keeps the time it was made, not the time of the undo. A song
// liked already, as by a like made since, keeps the later of the two times.
func (l *Library) LikeAgain(t media.Track) error {
	if t.Added <= 0 {
		t.Added = l.now().UnixMilli()
	}
	return l.like(t, true, true)
}

// LikedTime is when the liked song id was liked, in Unix milliseconds, 0
// when it isn't liked or its time isn't known.
func (l *Library) LikedTime(id string) int64 {
	for _, t := range l.file.Get().Liked {
		if t.ID == id {
			return t.Added
		}
	}
	return 0
}

func (l *Library) setLiked(t media.Track, liked bool) error { return l.like(t, liked, false) }

func (l *Library) like(t media.Track, liked, keepLater bool) error {
	t = l.lengths.fill(t)
	err := l.file.Update(func(d *Data) error {
		if keepLater {
			for _, x := range d.Liked {
				if x.ID == t.ID {
					t.Added = max(t.Added, x.Added)
				}
			}
		}
		d.Liked = slices.DeleteFunc(d.Liked, func(x media.Track) bool { return x.ID == t.ID })
		if liked {
			d.Liked = slices.Insert(d.Liked, 0, t)
			d.Disliked = slices.DeleteFunc(d.Disliked, func(x media.Track) bool { return x.ID == t.ID })
		}
		return nil
	})
	l.indexDisliked()
	return err
}

// Disliked returns the disliked tracks, the last disliked first.
func (l *Library) Disliked() []media.Track {
	return orEmpty(l.file.Get().Disliked)
}

// IsDisliked reports whether a track is disliked.
func (l *Library) IsDisliked(id string) bool {
	if ids := l.disliked.Load(); ids != nil {
		return (*ids)[id]
	}
	return false
}

// SetDisliked dislikes a track, or takes the dislike back. Disliking a
// liked track takes the like back, which unliked tells.
func (l *Library) SetDisliked(t media.Track, disliked bool) (unliked bool, err error) {
	err = l.file.Update(func(d *Data) error {
		unliked = false
		d.Disliked = slices.DeleteFunc(d.Disliked, func(x media.Track) bool { return x.ID == t.ID })
		if disliked {
			d.Disliked = slices.Insert(d.Disliked, 0, t)
			n := len(d.Liked)
			d.Liked = slices.DeleteFunc(d.Liked, func(x media.Track) bool { return x.ID == t.ID })
			unliked = len(d.Liked) < n
		}
		return nil
	})
	l.indexDisliked()
	return unliked && err == nil, err
}

// indexDisliked notes the IDs of the disliked tracks, as the file has
// them: after a change, the latest of them, also when another change ends
// meanwhile.
func (l *Library) indexDisliked() {
	l.indexing.Lock()
	defer l.indexing.Unlock()
	ids := map[string]bool{}
	for _, t := range l.file.Get().Disliked {
		ids[t.ID] = true
	}
	l.disliked.Store(&ids)
	l.Tell()
}

// Playlists returns the playlists, without their tracks, in the user's
// own order: a new one first, and each where the user moved it
// (MovePlaylist). SortedPlaylists lists them as the user sorted them.
func (l *Library) Playlists() []media.Playlist {
	ps := l.file.Get().Playlists
	out := make([]media.Playlist, 0, len(ps))
	for _, p := range ps {
		mp := p.media()
		mp.Tracks = []media.Track{}
		out = append(out, mp)
	}
	return out
}

// Mixes returns the playlists with their tracks, as they are held: the
// library search indexes them (#922). Don't change the tracks.
func (l *Library) Mixes() []media.Playlist {
	ps := l.file.Get().Playlists
	out := make([]media.Playlist, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.media())
	}
	return out
}

// media converts a playlist, taking its artwork from its first tracks,
// or from the cover chosen for it.
func (p Playlist) media() media.Playlist {
	mp := media.Playlist{
		ID:          media.ID(media.SourceLocal, p.ID),
		Source:      media.SourceLocal,
		Title:       p.Title,
		Description: p.Description,
		Owner:       "You",
		Artwork:     []media.Image{},
		TrackCount:  len(p.Tracks),
		Tracks:      orEmpty(p.Tracks),
		Editable:    true,
	}
	for _, t := range p.Tracks {
		if len(t.Artwork) > 0 {
			mp.Artwork = t.Artwork
			break
		}
	}
	if p.Cover != "" {
		mp.Artwork = []media.Image{CoverImage(p.Cover)}
	}
	return mp
}

// Playlist returns a playlist with its tracks.
func (l *Library) Playlist(id string) (media.Playlist, error) {
	for _, p := range l.file.Get().Playlists {
		if p.ID == id {
			return p.media(), nil
		}
	}
	return media.Playlist{}, ErrNoPlaylist
}

// CreatePlaylist makes a playlist, holding tracks.
func (l *Library) CreatePlaylist(title, description string, tracks []media.Track) (media.Playlist, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "New playlist"
	}
	now := l.now()
	tracks = l.filled(tracks)
	p := Playlist{ID: newID(), Title: title, Description: strings.TrimSpace(description), Tracks: orEmpty(tracks), Created: now, Updated: now}
	err := l.file.Update(func(d *Data) error {
		d.Playlists = slices.Insert(d.Playlists, 0, p)
		return nil
	})
	return p.media(), err
}

// editPlaylist changes a playlist with fn, which keeps its place: only
// the time it changed, which Recently changed sorts by, is new. A mix kept
// in step with a playlist whose tracks or name fn changed waits to send
// them, and the edit is told (links.go).
func (l *Library) editPlaylist(id string, fn func(p *Playlist)) error {
	edited := false
	err := l.file.Update(func(d *Data) error {
		i := slices.IndexFunc(d.Playlists, func(p Playlist) bool { return p.ID == id })
		if i < 0 {
			return ErrNoPlaylist
		}
		was := d.Playlists[i].mark()
		fn(&d.Playlists[i])
		d.Playlists[i].Updated = l.now()
		edited = d.Playlists[i].leftStep(was)
		return nil
	})
	if edited && err == nil {
		l.toldLinkedEdit(id)
	}
	return err
}

// UpdatePlaylist changes the title and the description of a playlist.
func (l *Library) UpdatePlaylist(id, title, description string) error {
	return l.editPlaylist(id, func(p *Playlist) {
		if t := strings.TrimSpace(title); t != "" {
			p.Title = t
		}
		p.Description = strings.TrimSpace(description)
	})
}

// DeletePlaylist deletes a playlist, its pin, its place in a folder and
// its tags.
func (l *Library) DeletePlaylist(id string) error {
	err := l.file.Update(func(d *Data) error {
		n := len(d.Playlists)
		d.Playlists = slices.DeleteFunc(d.Playlists, func(p Playlist) bool { return p.ID == id })
		if len(d.Playlists) == n {
			return ErrNoPlaylist
		}
		mid := media.ID(media.SourceLocal, id)
		d.Pins = slices.DeleteFunc(d.Pins, func(m Mark) bool { return m.ID == mid })
		d.Folders = unfiled(d.Folders, mid)
		d.Tags = untagged(d.Tags, mid)
		return nil
	})
	l.indexMarks()
	return err
}

// AddToPlaylist appends tracks to a playlist, leaving out those it has.
func (l *Library) AddToPlaylist(id string, tracks []media.Track) error {
	tracks = l.filled(tracks)
	return l.editPlaylist(id, func(p *Playlist) {
		for _, t := range tracks {
			if !slices.ContainsFunc(p.Tracks, func(x media.Track) bool { return x.ID == t.ID }) {
				p.Tracks = append(p.Tracks, t)
			}
		}
	})
}

// RemoveFromPlaylist removes the track at index from a playlist.
func (l *Library) RemoveFromPlaylist(id string, index int) error {
	return l.editPlaylist(id, func(p *Playlist) {
		if index >= 0 && index < len(p.Tracks) {
			p.Tracks = slices.Delete(p.Tracks, index, index+1)
		}
	})
}

// MoveInPlaylist moves the track at from to the position to.
func (l *Library) MoveInPlaylist(id string, from, to int) error {
	return l.editPlaylist(id, func(p *Playlist) {
		if from < 0 || from >= len(p.Tracks) || to < 0 || to >= len(p.Tracks) || from == to {
			return
		}
		t := p.Tracks[from]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, from, from+1), to, t)
	})
}

// RecordPlay adds a track to the history, which keeps the last plays, and
// to the play log, which keeps them all, not knowing how long it sounded:
// the stats count its listed length.
func (l *Library) RecordPlay(t media.Track) error { return l.RecordPlayHeard(t, 0) }

// RecordPlayHeard is RecordPlay of a play whose audio sounded for heard so
// far, which Heard tells more of as it ends (#544).
func (l *Library) RecordPlayHeard(t media.Track, heard time.Duration) error {
	at := l.now()
	err := l.file.Update(func(d *Data) error {
		d.History = slices.Insert(d.History, 0, Play{Track: t, PlayedAt: at})
		if len(d.History) > maxHistory {
			d.History = d.History[:maxHistory]
		}
		return nil
	})
	ms := 0
	if heard > 0 {
		// A play known to have sounded never counts as one of unknown
		// length, the listed length.
		ms = max(1, int(heard/time.Millisecond))
	}
	return errors.Join(err, l.plays.add(at, t, ms))
}

// Heard tells that the play of the track of id that counted last sounded
// for heard in all, as it ended, was skipped or replaced, or MixMusic
// quit: the stats count that time from then on (#544).
func (l *Library) Heard(id string, heard time.Duration) error {
	if heard <= 0 {
		return nil
	}
	return l.plays.heard(id, max(1, int(heard/time.Millisecond)))
}

// RemoveFromStats takes every play of the track of id out of the play log,
// which the stats, Your year and the Plays sort count, and returns how
// many it took out. The history keeps them.
func (l *Library) RemoveFromStats(id string) (int, error) { return l.plays.remove(id) }

// History returns the last plays, the latest first, at most limit.
func (l *Library) History(limit int) []Play {
	h := l.file.Get().History
	if limit > 0 && len(h) > limit {
		h = h[:limit]
	}
	return orEmpty(h)
}

// RecentTracks returns the tracks played last, each once, at most limit.
func (l *Library) RecentTracks(limit int) []media.Track {
	out := []media.Track{}
	seen := map[string]bool{}
	for _, p := range l.file.Get().History {
		if !seen[p.Track.ID] {
			seen[p.Track.ID] = true
			out = append(out, p.Track)
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

// ClearHistory forgets what the user played: the history, and the play
// log, which the stats count.
func (l *Library) ClearHistory() error {
	err := l.file.Update(func(d *Data) error { d.History = nil; return nil })
	return errors.Join(err, l.plays.clear())
}

// AddSearch records a search, moving it first if it was there.
func (l *Library) AddSearch(query string) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	return l.file.Update(func(d *Data) error {
		d.Searches = slices.DeleteFunc(d.Searches, func(s string) bool { return strings.EqualFold(s, query) })
		d.Searches = slices.Insert(d.Searches, 0, query)
		if len(d.Searches) > maxSearches {
			d.Searches = d.Searches[:maxSearches]
		}
		return nil
	})
}

// Searches returns the recent searches, the latest first.
func (l *Library) Searches() []string { return orEmpty(l.file.Get().Searches) }

// ClearSearches forgets the recent searches.
func (l *Library) ClearSearches() error {
	return l.file.Update(func(d *Data) error { d.Searches = nil; return nil })
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
