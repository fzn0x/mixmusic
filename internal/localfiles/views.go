package localfiles

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/fzn0x/mixmusic/internal/media"
)

// UnknownArtist is the artist of a track whose file names none.
const UnknownArtist = "Unknown artist"

// NoArtist reports whether t is a track on this computer whose file names
// no artist, as a voice memo: its title is its file's name, which may be
// anything, and no service hears of it.
func NoArtist(t media.Track) bool {
	return t.Source == media.SourceFile && len(t.Artists) == 1 && t.Artists[0].ID == "" && t.Artists[0].Name == UnknownArtist
}

// VariousArtists is the artist of an album of several artists that names
// no album artist.
const VariousArtists = "Various artists"

// views are the tracks, albums and artists of the index, as of a version
// of it, which the windows read many times between changes.
type views struct {
	version uint64
	tracks  []media.Track
	albums  []media.Album
	artists []media.Artist
	// byAlbum and byArtist index albums and artists by their IDs, and the
	// tracks of each; text is each track's text that a search searches.
	byAlbum  map[string]int
	byArtist map[string]int
	text     []string
	// short counts the tracks left out as too short (leaveout.go), and
	// added ranks the tracks by when their files came (added.go).
	short int
	added map[string]int
	// addedMs is the time each track's file came, in Unix milliseconds,
	// as the tracks are ordered, which Search gives them (#1249).
	addedMs []int64
	// folders are the folders of the tracks (folders.go), made of shown,
	// the entries the views show, up to roots, the music folders, when
	// first asked for; names are the names of the shares' folders, by
	// their paths.
	shown       []Entry
	roots       []string
	names       map[string]string
	foldersOnce sync.Once
	folders     *folderTree
}

// view returns the views of the index as it is.
func (x *Index) view() *views {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.views != nil && x.views.version == x.version {
		return x.views
	}
	v := &views{version: x.version, byAlbum: map[string]int{}, byArtist: map[string]int{}}
	var entries []Entry
	for _, e := range x.entries {
		if e.Skipped != "" {
			continue
		}
		// A file with a cue sheet shows as the sheet's tracks (sheets.go).
		for _, e := range e.parts() {
			// What the settings leave out shows nowhere (leaveout.go).
			if out, short := x.leave.why(e); out {
				if short {
					v.short++
				}
				continue
			}
			entries = append(entries, e)
		}
	}
	v.shown = entries
	for _, f := range x.folders {
		v.roots = append(v.roots, f.Path)
	}
	v.names = x.shareNamesLocked()
	shown := make(map[string]bool, len(entries))
	for _, e := range entries {
		shown[e.Path] = true
	}
	var leads []Entry
	// Tracks in the order of their albums, then of their numbers and
	// titles, as a shelf of records.
	type place struct {
		path string
		part int
	}
	asIs := func(n int) int { return n }
	keys := make(map[place][2]string, len(entries))
	for _, e := range entries {
		keys[place{e.Path, e.Part}] = [2]string{fold(e.Album), fold(title(e))}
	}
	aheadOfSheets(entries, func(e Entry) string { return strconv.Itoa(e.Disc) + " " + e.albumKey() })
	slices.SortFunc(entries, func(a, b Entry) int {
		ka, kb := keys[place{a.Path, a.Part}], keys[place{b.Path, b.Part}]
		return cmp.Or(strings.Compare(ka[0], kb[0]), cmp.Compare(a.Disc, b.Disc), sheetOrder(a, b, asIs), cmp.Compare(a.Track, b.Track),
			strings.Compare(ka[1], kb[1]), cmp.Compare(a.Path, b.Path))
	})
	albumOf := map[string]*media.Album{}
	albumArtistsOf := map[string][]string{}
	var albumOrder []string
	artistOf := map[string]*media.Artist{}
	var artistOrder []string
	for _, e := range entries {
		t := e.track()
		// A song with copies shows once, as its best copy, which its
		// other copies' albums find too; an album shows its own files.
		song, lead := x.copies.state.ofPath[e.Path], true
		track, text := t, t.Title+" "+t.ArtistNames()+" "+e.Album+" "+strings.Join(e.AlbumArtists, " ")
		if song != nil {
			// Its first copy the library shows: one left out leaves the
			// song to the next.
			lead, track.ID = leadIn(song, shown) == e.Path, song.id
			for _, p := range song.copies[1:] {
				text += " " + x.entries[p].Album
			}
		}
		if lead {
			v.tracks = append(v.tracks, track)
			v.text = append(v.text, fold(text))
			leads = append(leads, e)
		}
		if t.Album != nil {
			a, ok := albumOf[t.Album.ID]
			if !ok {
				a = &media.Album{ID: t.Album.ID, Source: media.SourceFile, Title: e.Album, Artwork: t.Artwork}
				albumOf[t.Album.ID] = a
				albumOrder = append(albumOrder, t.Album.ID)
			}
			a.Tracks = append(a.Tracks, t)
			if len(e.AlbumArtists) > 0 && albumArtistsOf[t.Album.ID] == nil {
				albumArtistsOf[t.Album.ID] = e.AlbumArtists
			}
			if e.Year > 0 {
				if y, _ := strconv.Atoi(a.Year); e.Year > y {
					a.Year = strconv.Itoa(e.Year)
				}
			}
			if len(a.Artwork) == 0 {
				a.Artwork = t.Artwork
			}
		}
		names := append(slices.Clone(e.Artists), e.AlbumArtists...)
		for _, name := range names {
			id := artistID(name)
			r, ok := artistOf[id]
			if !ok {
				r = &media.Artist{ID: id, Source: media.SourceFile, Name: name}
				artistOf[id] = r
				artistOrder = append(artistOrder, id)
			}
			if lead && slices.ContainsFunc(e.Artists, func(n string) bool { return fold(n) == fold(name) }) &&
				!slices.ContainsFunc(r.TopTracks, func(t2 media.Track) bool { return t2.ID == track.ID }) {
				r.TopTracks = append(r.TopTracks, track)
			}
			if len(r.Artwork) == 0 {
				r.Artwork = t.Artwork
			}
		}
	}
	for _, id := range albumOrder {
		a := albumOf[id]
		a.Artists = albumArtists(albumArtistsOf[id], a.Tracks)
		a.TrackCount = len(a.Tracks)
		v.byAlbum[id] = len(v.albums)
		v.albums = append(v.albums, *a)
		for _, r := range a.Artists {
			if artist, ok := artistOf[r.ID]; ok {
				artist.Albums = append(artist.Albums, *a)
			}
		}
	}
	for _, id := range artistOrder {
		r := artistOf[id]
		// An artist's albums are also those of their tracks.
		for _, t := range r.TopTracks {
			if t.Album != nil && !slices.ContainsFunc(r.Albums, func(a media.Album) bool { return a.ID == t.Album.ID }) {
				r.Albums = append(r.Albums, v.albums[v.byAlbum[t.Album.ID]])
			}
		}
		for i := range r.Albums {
			r.Albums[i].Tracks = nil
		}
		v.byArtist[id] = len(v.artists)
		v.artists = append(v.artists, *r)
	}
	ids := make([]string, len(v.tracks))
	for i, t := range v.tracks {
		ids[i] = t.ID
	}
	v.added = addedRanks(ids, leads)
	v.addedMs = make([]int64, len(leads))
	for i, e := range leads {
		v.addedMs[i] = e.addedAt() / 1e6
	}
	x.views = v
	return v
}

// leadIn is the path of the first copy of a song among shown, the files
// the library shows, "" for none.
func leadIn(s *linkedSong, shown map[string]bool) string {
	for _, p := range s.copies {
		if shown[p] {
			return p
		}
	}
	return ""
}

// albumArtists are the artists of an album: its album artists, else the
// one artist of its tracks, else various artists.
func albumArtists(tagged []string, tracks []media.Track) []media.Ref {
	if len(tagged) > 0 {
		return refs(tagged)
	}
	first := ""
	for _, t := range tracks {
		names := t.ArtistNames()
		switch {
		case first == "":
			first = names
		case fold(names) != fold(first):
			return []media.Ref{{Name: VariousArtists}}
		}
	}
	if len(tracks) > 0 {
		return tracks[0].Artists
	}
	return nil
}

// refs are links to the artists of names.
func refs(names []string) []media.Ref {
	out := make([]media.Ref, len(names))
	for i, n := range names {
		out[i] = media.Ref{ID: artistID(n), Name: n}
	}
	return out
}

// title is an entry's title: its tag's, else its file's name.
func title(e Entry) string {
	if e.Title != "" {
		return e.Title
	}
	return stem(e.Path)
}

// albumKey is what an entry's album is grouped by: its title, and its
// album artist, else the folder the file is in, as an album's files
// mostly are, and a compilation's artists differ.
func (e Entry) albumKey() string {
	by := "dir:" + filepath.Dir(e.Path)
	if len(e.AlbumArtists) > 0 {
		by = "artist:" + fold(e.AlbumArtists[0])
	}
	return fold(e.Album) + "\x00" + by
}

// track is the entry as a track: of a file with a cue sheet, the whole
// file's.
func (e Entry) track() media.Track {
	id := TrackID(e.Path)
	if e.Part > 0 {
		id = PartID(e.Path, e.Part)
	}
	t := media.Track{ID: id, Source: media.SourceFile, Title: title(e), DurationMs: e.DurationMs, Explicit: e.Explicit,
		TrackNumber: e.Track, DiscNumber: e.Disc}
	t.Artists = refs(e.Artists)
	if len(t.Artists) == 0 {
		t.Artists = []media.Ref{{Name: UnknownArtist}}
	}
	if e.Album != "" {
		t.Album = &media.Ref{ID: albumID(e.albumKey()), Name: e.Album}
	}
	if e.Year > 0 {
		t.Year = strconv.Itoa(e.Year)
	}
	if e.Art != "" {
		t.Artwork = []media.Image{{URL: artScheme + e.Art}}
	}
	return t
}

// Tracks returns the tracks of the index, in the order of their albums.
func (x *Index) Tracks() []media.Track { return x.view().tracks }

// Albums returns the albums of the index, in the order of their titles,
// without their tracks.
func (x *Index) Albums() []media.Album {
	v := x.view()
	out := make([]media.Album, len(v.albums))
	for i, a := range v.albums {
		a.Tracks = nil
		out[i] = a
	}
	return out
}

// Artists returns the artists of the index, in the order of their names,
// without their tracks and albums.
func (x *Index) Artists() []media.Artist {
	v := x.view()
	out := make([]media.Artist, len(v.artists))
	for i, a := range v.artists {
		a.TopTracks, a.Albums = nil, nil
		out[i] = a
	}
	slices.SortStableFunc(out, func(a, b media.Artist) int { return compareFold(a.Name, b.Name) })
	return out
}

// Album returns an album of the index, with its tracks.
func (x *Index) Album(id string) (media.Album, bool) {
	v := x.view()
	i, ok := v.byAlbum[id]
	if !ok {
		return media.Album{}, false
	}
	return v.albums[i], true
}

// Artist returns an artist of the index, with their tracks and albums.
func (x *Index) Artist(id string) (media.Artist, bool) {
	v := x.view()
	i, ok := v.byArtist[id]
	if !ok {
		return media.Artist{}, false
	}
	return v.artists[i], true
}

// Track returns the track of the file at path, as the index has it.
func (x *Index) Track(path string) (media.Track, bool) {
	e, ok := x.Entry(path)
	if !ok || e.Skipped != "" {
		return media.Track{}, false
	}
	return e.track(), true
}

// TrackOf returns the entry as a track, as the index would have it.
func TrackOf(e Entry) media.Track { return e.track() }

// Search returns what the index holds of q: the tracks whose titles,
// artists or albums hold each of its words, regardless of case and
// accents, up to limit, and the albums and artists whose names do.
func (x *Index) Search(q string, limit int) media.SearchResults {
	return x.search(q, limit, false, false)
}

// SearchFiles returns the tracks Search finds that are a file each, as what
// stands in for another song has to be: not the tracks of a cue sheet,
// which are parts of one.
func (x *Index) SearchFiles(q string, limit int) []media.Track {
	return x.search(q, limit, false, true).Tracks
}

// SearchNewest is Search with the tracks whose files came last, the newest
// first, rather than the first in the order of the albums (#1249).
func (x *Index) SearchNewest(q string, limit int) media.SearchResults {
	return x.search(q, limit, true, false)
}

func (x *Index) search(q string, limit int, newest, files bool) media.SearchResults {
	words := strings.Fields(fold(q))
	var res media.SearchResults
	if len(words) == 0 {
		return res
	}
	v := x.view()
	var found []int
	for i := range v.tracks {
		if (newest || len(found) < limit) && allIn(words, v.text[i]) && !(files && IsPart(v.tracks[i].ID)) {
			found = append(found, i)
		}
	}
	if newest {
		slices.SortStableFunc(found, func(a, b int) int { return cmp.Compare(v.addedMs[b], v.addedMs[a]) })
		found = found[:min(len(found), limit)]
	}
	for _, i := range found {
		// A found track says when its file came, for a search that
		// sorts by it (#1249).
		t := v.tracks[i]
		if i < len(v.addedMs) {
			t.Added = v.addedMs[i]
		}
		res.Tracks = append(res.Tracks, t)
	}
	for _, a := range v.albums {
		if len(res.Albums) < limit && allIn(words, fold(a.Title+" "+names(a.Artists))) {
			a.Tracks = nil
			res.Albums = append(res.Albums, a)
		}
	}
	for _, a := range v.artists {
		if len(res.Artists) < limit && allIn(words, fold(a.Name)) {
			a.TopTracks, a.Albums = nil, nil
			res.Artists = append(res.Artists, a)
		}
	}
	return res
}

func names(rs []media.Ref) string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Name
	}
	return strings.Join(out, " ")
}

func allIn(words []string, text string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// fold makes text compare as a reader reads it: lowercase, and without
// its accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func compareFold(a, b string) int { return strings.Compare(fold(a), fold(b)) }
