// Package libsearch is the search of the user's library: an index in
// memory of what the user keeps, as lists the app has read, so that a
// search never waits for a service or the disk (#922).
//
// The index holds parts. A part is one list of the library, as the liked
// songs, a mix, or a playlist of a service whose tracks were read: its key
// names it, and setting a part again replaces what it held. A track held
// by several parts is indexed once and knows which hold it, which a result
// tells as where it's kept. Only what the app has read is in the index:
// the lists of a service that wasn't opened are searched by their names,
// and counted as not read.
//
// The music files of this computer aren't copied in: their own index
// searches them already, and holds them in memory.
package libsearch

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Kind is what a part is.
type Kind uint8

// The kinds of parts. A kind says where a track is kept.
const (
	KindLiked      Kind = iota // the songs liked in MixMusic
	KindMix                    // a mix of MixMusic's own
	KindDownloaded             // what plays without the network
	KindPlaylist               // a playlist of a service, or of a server
	KindAlbum                  // an album saved on a service
	KindSaved                  // the songs saved or liked on a service
)

// Part names a list of the library.
type Part struct {
	// Key is the part's identity: setting a part with a key held already
	// replaces it.
	Key  string
	Kind Kind
	// Name is the list's name, which a track kept in a playlist or an
	// album tells as where it's kept.
	Name string
}

type member struct {
	part uint32
	pos  uint32
	// added is when the track joined the part, in Unix seconds, 0 when
	// it isn't known (media.Track.Added, #1249). A mix keeps none: the
	// time a song was put in a mix isn't recorded.
	added uint32
}

// addedSeconds is a track's time of adding in the seconds a member keeps.
func addedSeconds(ms int64) uint32 {
	if ms <= 0 {
		return 0
	}
	return uint32(min(ms/1000, math.MaxUint32))
}

// entry is a track the index holds, with what it matches by.
type entry struct {
	track media.Track
	// text is the title, the artists and the album of the track, folded.
	text string
	// title is the title alone, folded, for a title that starts with what
	// was typed to come first.
	title string
	in    []member
	live  bool
}

type partData struct {
	Part
	// ids are the tracks the part holds, in its order.
	ids []string
	// size is how many tracks it held.
	size int
}

// Item is a list the library holds that isn't a track: an album, an
// artist, a playlist or a show.
type Item struct {
	Album    *media.Album
	Artist   *media.Artist
	Playlist *media.Playlist
	Podcast  *media.Podcast
	// Part is what keeps the item.
	Part Part
	// Unread is set for a playlist or an album whose tracks weren't read.
	Unread bool
	text   string
}

// Index is the library as the search holds it. Its methods are safe to
// use at once from several goroutines.
type Index struct {
	mu      sync.RWMutex
	entries []entry
	free    []int32
	byID    map[string]int32
	parts   []partData
	partOf  map[string]uint32
	items   map[string][]Item
}

// New returns an empty index.
func New() *Index {
	return &Index{byID: map[string]int32{}, partOf: map[string]uint32{}, items: map[string][]Item{}}
}

// words splits a query as the library's boxes do: every word of it, folded.
func words(q string) []string { return strings.Fields(media.Fold(q)) }

// textOf is what a track is found by.
func textOf(t media.Track) (text, title string) {
	title = media.Fold(t.Title)
	var b strings.Builder
	b.WriteString(title)
	for _, a := range t.Artists {
		b.WriteByte(' ')
		b.WriteString(media.Fold(a.Name))
	}
	if t.Album != nil {
		b.WriteByte(' ')
		b.WriteString(media.Fold(t.Album.Name))
	}
	return b.String(), title
}

// slim is a track as the index keeps it, with the first of its artwork
// only, which is all a row shows. Its strings are the lists' own, which the
// index shares.
func slim(t media.Track) media.Track {
	if len(t.Artwork) > 1 {
		t.Artwork = t.Artwork[:1:1]
	}
	return t
}

// SetTracks sets the part to hold tracks, in their order. A track the
// part held and no longer holds leaves the index unless another part holds
// it. A podcast's episode isn't held: the search finds shows, as the
// Podcasts pivot does.
func (x *Index) SetTracks(p Part, tracks []media.Track) {
	x.mu.Lock()
	defer x.mu.Unlock()
	id := x.part(p)
	x.drop(id)
	d := &x.parts[id]
	d.Part = p
	d.ids = make([]string, 0, len(tracks))
	seen := make(map[string]bool, len(tracks))
	for _, t := range tracks {
		if t.ID == "" || seen[t.ID] || t.IsEpisode() {
			continue
		}
		seen[t.ID] = true
		i, ok := x.byID[t.ID]
		if !ok {
			text, title := textOf(t)
			e := entry{track: slim(t), text: text, title: title, live: true}
			if n := len(x.free); n > 0 {
				i, x.free = x.free[n-1], x.free[:n-1]
				x.entries[i] = e
			} else {
				i = int32(len(x.entries))
				x.entries = append(x.entries, e)
			}
			x.byID[t.ID] = i
		}
		m := member{part: id, pos: uint32(len(d.ids))}
		if p.Kind != KindMix {
			m.added = addedSeconds(t.Added)
		}
		x.entries[i].in = append(x.entries[i].in, m)
		d.ids = append(d.ids, t.ID)
	}
	d.size = len(d.ids)
}

// part returns the number of the part p names, making one for a new key.
func (x *Index) part(p Part) uint32 {
	if id, ok := x.partOf[p.Key]; ok {
		return id
	}
	id := uint32(len(x.parts))
	x.parts = append(x.parts, partData{Part: p})
	x.partOf[p.Key] = id
	return id
}

// drop takes the tracks of a part out of the index.
func (x *Index) drop(part uint32) {
	d := &x.parts[part]
	for _, id := range d.ids {
		i, ok := x.byID[id]
		if !ok {
			continue
		}
		e := &x.entries[i]
		e.in = slices.DeleteFunc(e.in, func(m member) bool { return m.part == part })
		if len(e.in) == 0 {
			delete(x.byID, id)
			x.entries[i] = entry{}
			x.free = append(x.free, i)
		}
	}
	d.ids, d.size = nil, 0
}

// RemoveTracks empties the part key names, as a list that was left.
func (x *Index) RemoveTracks(key string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if id, ok := x.partOf[key]; ok {
		x.drop(id)
	}
}

// The kinds of items.
const (
	Albums    = "albums"
	Artists   = "artists"
	Playlists = "playlists"
	Podcasts  = "podcasts"
)

// SetItems sets the items of kind that the part p keeps, replacing those
// it kept before.
func (x *Index) SetItems(kind string, p Part, items []Item) {
	x.mu.Lock()
	defer x.mu.Unlock()
	list := slices.DeleteFunc(x.items[kind], func(it Item) bool { return it.Part.Key == p.Key })
	for _, it := range items {
		it.Part = p
		switch {
		case it.Album != nil:
			a := *it.Album
			a.Tracks, a.Artwork = nil, firstImage(a.Artwork)
			it.Album = &a
			it.text = media.Fold(a.Title + " " + refNames(a.Artists))
		case it.Artist != nil:
			a := *it.Artist
			a.TopTracks, a.Albums, a.Singles, a.Related, a.Artwork = nil, nil, nil, nil, firstImage(a.Artwork)
			it.Artist = &a
			it.text = media.Fold(a.Name)
		case it.Playlist != nil:
			pl := *it.Playlist
			pl.Tracks, pl.Artwork = nil, firstImage(pl.Artwork)
			it.Playlist = &pl
			it.text = media.Fold(pl.Title)
		case it.Podcast != nil:
			pc := *it.Podcast
			pc.Episodes, pc.Artwork = nil, firstImage(pc.Artwork)
			it.Podcast = &pc
			it.text = media.Fold(pc.Title + " " + refNames(pc.Authors))
		default:
			continue
		}
		list = append(list, it)
	}
	x.items[kind] = list
}

func firstImage(im []media.Image) []media.Image {
	if len(im) > 1 {
		return im[:1:1]
	}
	return im
}

func refNames(rs []media.Ref) string {
	names := make([]string, len(rs))
	for i, r := range rs {
		names[i] = r.Name
	}
	return strings.Join(names, " ")
}

// Order is how results come.
type Order uint8

// The orders of results.
const (
	// BestMatch puts a title that starts with the query first, then one
	// that holds it, then the rest, each in the order of the lists.
	BestMatch Order = iota
	// Recent puts the songs by the time they were added, the last first,
	// where it is known (media.Track.Added): a song liked, downloaded or
	// kept on Spotify since the times were recorded. Those without a time
	// come after, the newest of each list first, the lists alternating.
	Recent
	// MostPlayed puts the songs played most first, by the plays asked.
	MostPlayed
)

// Query is a search of the index.
type Query struct {
	Text  string
	Order Order
	// Plays count each track's plays by its ID, for MostPlayed.
	Plays map[string]int
	// Limit stops a search of tracks at that many, 0 for all.
	Limit int
	// Videos tells which tracks are searched: all, the songs, or the
	// videos alone.
	Videos Videos
}

// Videos is which of the tracks a search covers.
type Videos uint8

// The tracks a search covers.
const (
	AnyTrack Videos = iota
	SongsOnly
	VideosOnly
)

// Where tells in what a track is kept.
type Where struct {
	Liked      bool
	Downloaded bool
	// Mixes is how many mixes hold the track.
	Mixes int
	// Lists are the names of the playlists, albums and lists of songs
	// that hold it, each once, in the order of the parts.
	Lists []string
}

// Hit is a track found, and where it's kept.
type Hit struct {
	Track media.Track
	Where Where
	// Added is when the track came, in Unix milliseconds, as Recent
	// orders by it: the earliest time a list says, 0 when none does.
	Added int64
}

// Tracks searches the tracks: every word of the query in a track's title,
// artists or album, regardless of case and accents. It returns the hits
// asked for, and how many matched.
func (x *Index) Tracks(q Query) (hits []Hit, total int) {
	w := words(q.Text)
	if len(w) == 0 {
		return nil, 0
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	type found struct {
		i     int32
		tier  int
		rank  float32
		added uint32
	}
	var got []found
	whole := strings.Join(w, " ")
	for i := range x.entries {
		e := &x.entries[i]
		if !e.live || !allIn(w, e.text) || q.Videos == SongsOnly && e.track.Video || q.Videos == VideosOnly && !e.track.Video {
			continue
		}
		f := found{i: int32(i), tier: 2}
		switch {
		case strings.HasPrefix(e.title, whole):
			f.tier = 0
		case allIn(w, e.title):
			f.tier = 1
		}
		got = append(got, f)
	}
	total = len(got)
	switch q.Order {
	case Recent:
		for n := range got {
			e := &x.entries[got[n].i]
			got[n].rank, got[n].added = x.rank(e), addedOf(e)
		}
		slices.SortStableFunc(got, func(a, b found) int {
			return cmp.Or(cmp.Compare(b.added, a.added), cmp.Compare(a.rank, b.rank), cmp.Compare(a.i, b.i))
		})
	case MostPlayed:
		slices.SortStableFunc(got, func(a, b found) int {
			return cmp.Compare(q.Plays[x.entries[b.i].track.ID], q.Plays[x.entries[a.i].track.ID])
		})
	default:
		slices.SortStableFunc(got, func(a, b found) int { return cmp.Compare(a.tier, b.tier) })
	}
	if q.Limit > 0 && len(got) > q.Limit {
		got = got[:q.Limit]
	}
	hits = make([]Hit, len(got))
	for n, f := range got {
		e := &x.entries[f.i]
		hits[n] = Hit{Track: e.track, Where: x.where(e), Added: int64(addedOf(e)) * 1000}
	}
	return hits, total
}

// addedOf is the earliest time any list that holds a track says it was
// added to it: a song liked in March and downloaded in June came in March.
// 0 is unknown.
func addedOf(e *entry) uint32 {
	var at uint32
	for _, m := range e.in {
		if m.added != 0 && (at == 0 || m.added < at) {
			at = m.added
		}
	}
	return at
}

// rank is how near the top of its lists a track is: 0 for the first of a
// list, up to just under 1 for the last, the least of its lists.
func (x *Index) rank(e *entry) float32 {
	best := float32(2)
	for _, m := range e.in {
		if n := x.parts[m.part].size; n > 0 {
			best = min(best, float32(m.pos)/float32(n))
		}
	}
	return best
}

func (x *Index) where(e *entry) Where {
	var w Where
	for _, m := range e.in {
		p := x.parts[m.part].Part
		switch p.Kind {
		case KindLiked:
			w.Liked = true
		case KindMix:
			w.Mixes++
		case KindDownloaded:
			w.Downloaded = true
		default:
			if p.Name != "" && !slices.Contains(w.Lists, p.Name) {
				w.Lists = append(w.Lists, p.Name)
			}
		}
	}
	return w
}

// Items searches the albums, artists, playlists or podcasts of kind by
// their names (an album's and a show's by their artists too). They come in
// the order the lists were set, a name that starts with the query first.
func (x *Index) Items(kind, query string) []Item {
	w := words(query)
	if len(w) == 0 {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	var out []Item
	for _, it := range x.items[kind] {
		if allIn(w, it.text) {
			out = append(out, it)
		}
	}
	slices.SortStableFunc(out, func(a, b Item) int {
		return cmp.Compare(boolInt(!strings.HasPrefix(a.text, w[0])), boolInt(!strings.HasPrefix(b.text, w[0])))
	})
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Len is how many tracks the index holds.
func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.byID)
}

func allIn(w []string, text string) bool {
	for _, s := range w {
		if !strings.Contains(text, s) {
			return false
		}
	}
	return true
}
