package media

import "strings"

// What the settings leave out of the lists the services make (#650): one
// filter, which every reason to hide plugs into. Explicit content (#427),
// music videos and YouTube Music's playlists of Shorts are reasons; each
// tells what it hides of tracks, albums and playlists. The lists are what a
// search found and what the search box suggests, the shelves of Home,
// Explore, the moods and genres and the now playing page, an artist's page,
// the playlists and mixes that aren't the user's own, and the songs
// suggested for a playlist; radios too. The artists the user blocked
// (#649) are one more reason (blocked.go). The user's own lists keep what a
// reason hides, dimmed and marked with its name.
//
// A reason may depend on what the app knows, as the songs YouTube labels
// as made with AI (HideMadeWithAI): the app makes it, the settings can't.

// Reason is a reason the settings hide things for: Track, Album and
// Playlist tell what it hides of each kind, nil for a kind it leaves
// alone; Artist tells which artists' tiles it hides from shelves, and Ref
// which credits of an artist's related artists, of their source. Name
// names it, as the user's own lists mark a track it hides. Key tells apart
// the reasons of one name that hide different things, as the blocked
// artists of the time.
type Reason struct {
	Name     string
	Key      string
	Track    func(Track) bool
	Album    func(Album) bool
	Playlist func(Playlist) bool
	Artist   func(Artist) bool
	Ref      func(Source, Ref) bool
}

// The reasons of the settings of Playback.
var (
	// HideExplicit hides the songs, videos and albums their service marks
	// explicit.
	HideExplicit = Reason{Name: "explicit", Track: Track.ExplicitSong, Album: Album.ExplicitAlbum}
	// HideMusicVideos hides YouTube Music's music videos.
	HideMusicVideos = Reason{Name: "music video", Track: Track.HiddenVideo}
	// HideShortsPlaylists hides YouTube Music's playlists of Shorts.
	HideShortsPlaylists = Reason{Name: "Shorts", Playlist: Playlist.Shorts}
)

// MadeWithAIName names the reason HideMadeWithAI makes.
const MadeWithAIName = "made with AI"

// HideMadeWithAI is the reason that hides the tracks labeled tells YouTube
// labels as made with AI (#648). Which tracks that is the app knows, from
// the labels it kept: it asks YouTube nothing for a list.
func HideMadeWithAI(labeled func(Track) bool) Reason {
	return Reason{Name: MadeWithAIName, Track: labeled}
}

// HiddenVideo reports whether t is a music video of YouTube Music, as
// MusicVideo tells it, official or uploaded: a song is none, nor a
// podcast's episode, a Spotify track or a file.
func (t Track) HiddenVideo() bool {
	return t.Source == SourceYouTube && t.Episode == nil && t.MusicVideo()
}

// Shorts reports whether p is one of YouTube Music's playlists of Shorts,
// which their ID tells, starting with "SS": YouTube doesn't document it.
func (p Playlist) Shorts() bool {
	return p.Source == SourceYouTube && strings.HasPrefix(p.ID, ID(SourceYouTube, "SS"))
}

// Filter leaves out of lists what any of its reasons hides. The zero
// Filter hides nothing.
type Filter struct{ reasons []Reason }

// Hiding returns the filter of reasons.
func Hiding(reasons ...Reason) Filter { return Filter{}.With(reasons...) }

// With returns f with reasons too.
func (f Filter) With(reasons ...Reason) Filter {
	if len(reasons) == 0 {
		return f
	}
	return Filter{reasons: append(append([]Reason(nil), f.reasons...), reasons...)}
}

// Same reports whether f and g hide for the same reasons, by their names
// and keys.
func (f Filter) Same(g Filter) bool {
	if len(f.reasons) != len(g.reasons) {
		return false
	}
	for i := range f.reasons {
		if f.reasons[i].Name != g.reasons[i].Name || f.reasons[i].Key != g.reasons[i].Key {
			return false
		}
	}
	return true
}

// Hides reports whether f hides anything.
func (f Filter) Hides() bool { return len(f.reasons) > 0 }

// HidesFor reports whether f hides things for the reason named name.
func (f Filter) HidesFor(name string) bool {
	for _, r := range f.reasons {
		if r.Name == name {
			return true
		}
	}
	return false
}

// Why returns the name of the first reason f hides t for, or "" when it
// doesn't.
func (f Filter) Why(t Track) string {
	for _, r := range f.reasons {
		if r.Track != nil && r.Track(t) {
			return r.Name
		}
	}
	return ""
}

// Track reports whether f hides t.
func (f Filter) Track(t Track) bool { return f.Why(t) != "" }

// Album reports whether f hides a.
func (f Filter) Album(a Album) bool {
	for _, r := range f.reasons {
		if r.Album != nil && r.Album(a) {
			return true
		}
	}
	return false
}

// Playlist reports whether f hides p.
func (f Filter) Playlist(p Playlist) bool {
	for _, r := range f.reasons {
		if r.Playlist != nil && r.Playlist(p) {
			return true
		}
	}
	return false
}

// ArtistTile reports whether f hides the tile of the artist a from the
// shelves: an artist the user blocked has none. Search keeps it.
func (f Filter) ArtistTile(a Artist) bool {
	for _, r := range f.reasons {
		if r.Artist != nil && r.Artist(a) {
			return true
		}
	}
	return false
}

// Item reports whether f hides the item it of a shelf, or of suggestions.
func (f Filter) Item(it Item) bool {
	return it.Track != nil && f.Track(*it.Track) || it.Album != nil && f.Album(*it.Album) ||
		it.Artist != nil && f.ArtistTile(*it.Artist) || it.Playlist != nil && f.Playlist(*it.Playlist)
}

// Tracks returns tracks without those f hides: tracks itself when it
// hides none.
func (f Filter) Tracks(tracks []Track) []Track {
	if !f.Hides() {
		return tracks
	}
	return without(tracks, f.Track)
}

// Albums returns albums without those f hides.
func (f Filter) Albums(albums []Album) []Album {
	if !f.Hides() {
		return albums
	}
	return without(albums, f.Album)
}

// Playlists returns playlists without those f hides.
func (f Filter) Playlists(playlists []Playlist) []Playlist {
	if !f.Hides() {
		return playlists
	}
	return without(playlists, f.Playlist)
}

// Items returns the items of a shelf, or of suggestions, without those f
// hides.
func (f Filter) Items(items []Item) []Item {
	if !f.Hides() {
		return items
	}
	return without(items, f.Item)
}

// Results returns what a search found without what f hides.
func (f Filter) Results(r SearchResults) SearchResults {
	r.Tracks = f.Tracks(r.Tracks)
	r.Videos = f.Tracks(r.Videos)
	r.Albums = f.Albums(r.Albums)
	r.Playlists = f.Playlists(r.Playlists)
	return r
}

// Artist returns an artist's page without what f hides of its songs,
// albums and singles, and of the artists it lists as related.
func (f Filter) Artist(a Artist) Artist {
	a.TopTracks = f.Tracks(a.TopTracks)
	a.Albums = f.Albums(a.Albums)
	a.Singles = f.Albums(a.Singles)
	if f.Hides() {
		a.Related = without(a.Related, func(r Ref) bool { return f.related(a.Source, r) })
	}
	return a
}

// related reports whether f hides the credit r of an artist's related
// artists, of their source.
func (f Filter) related(source Source, r Ref) bool {
	for _, x := range f.reasons {
		if x.Ref != nil && x.Ref(source, r) {
			return true
		}
	}
	return false
}

// Of returns the tracks of p, a playlist read, without those f hides,
// unless p is the user's own: a mix of theirs, or a playlist they
// may change, keeps them.
func (f Filter) Of(p Playlist, tracks []Track) []Track {
	if p.Source == SourceLocal || p.Editable {
		return tracks
	}
	return f.Tracks(tracks)
}
