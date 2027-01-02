// Package media defines the catalog that every music source shares:
// tracks, albums, artists and playlists, whichever service they come from.
//
// Every item has an ID made of a source prefix and the service's own ID,
// such as "yt:w3XzgjlKFjc" or "sp:4uLU6hMCjMI75M1A2tKUQC", so items of
// different services can sit side by side in one queue or playlist.
package media

import (
	"errors"
	"strings"
)

// Source is a service that items come from.
type Source string

const (
	// SourceYouTube is YouTube Music.
	SourceYouTube Source = "youtube"
	// SourceSpotify is Spotify.
	SourceSpotify Source = "spotify"
	// SourceLocal is MixMusic itself: playlists made in the app.
	SourceLocal Source = "local"
	// SourceFile is the music kept on the user's computer, which MixMusic
	// plays from its files, and sends to no service.
	SourceFile Source = "file"
	// SourceServer is the user's own music server, which MixMusic reaches
	// through its API: Navidrome or another Subsonic server, Jellyfin, or
	// Plex (#641, #1925). The native part of an ID is the server's own ID of the item.
	SourceServer Source = "server"
)

// prefixes maps sources to the prefix of their IDs.
var prefixes = map[Source]string{
	SourceYouTube: "yt",
	SourceSpotify: "sp",
	SourceLocal:   "mx",
	SourceFile:    "file",
	SourceServer:  "srv",
	SourceRadio:   "radio",
}

// Owned reports whether items of source are the user's own music, kept on
// their computer or on their own server, or a radio station's stream,
// rather than in a service's catalog: MixMusic asks no service of them,
// as for a radio.
func Owned(source Source) bool {
	return source == SourceFile || source == SourceServer || source == SourceRadio
}

// ErrBadID is returned for IDs that name no source.
var ErrBadID = errors.New("media: malformed id")

// ID returns the ID of an item of source whose own ID is native. The
// sources plugins add are their own prefix (PluginSource).
func ID(source Source, native string) string {
	if source.FromPlugin() {
		return string(source) + ":" + native
	}
	return prefixes[source] + ":" + native
}

// ParseID splits an ID into its source and the service's own ID.
func ParseID(id string) (Source, string, error) {
	prefix, native, ok := strings.Cut(id, ":")
	if !ok || native == "" {
		return "", "", ErrBadID
	}
	for source, p := range prefixes {
		if p == prefix {
			return source, native, nil
		}
	}
	if source := Source(prefix); source.FromPlugin() {
		return source, native, nil
	}
	return "", "", ErrBadID
}

// Image is an artwork at one size.
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Ref links to an artist or an album by name, and by ID when it has one.
type Ref struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// Track is a song or a music video.
type Track struct {
	ID         string  `json:"id"`
	Source     Source  `json:"source"`
	Title      string  `json:"title"`
	Artists    []Ref   `json:"artists"`
	Album      *Ref    `json:"album,omitempty"`
	DurationMs int     `json:"durationMs"`
	Artwork    []Image `json:"artwork"`
	Explicit   bool    `json:"explicit,omitempty"`
	// Video is set for what YouTube Music doesn't have as a song: music
	// videos, other uploads and podcast episodes.
	Video bool `json:"video,omitempty"`
	// VideoType is the kind of video YouTube Music says a Video is, as
	// VideoOfficial or VideoUser, or another, as a podcast's episode. It is
	// empty for tracks kept before MixMusic read it.
	VideoType string `json:"videoType,omitempty"`
	// SongID is the ID of the song of an official music video, where the
	// video's row names it in the song credits of its menu.
	SongID string `json:"songId,omitempty"`
	// Plays is how many times the track played, as its service counts
	// them: a song's plays on YouTube Music, a video's views, and a track's
	// plays on Spotify for a sign-in with its website's session, as Spotify
	// gives apps no such count. 0 is unknown.
	Plays int64 `json:"plays,omitempty"`
	// URL opens the track on the service's website.
	URL string `json:"url,omitempty"`
	// ISRC is the recording's International Standard Recording Code,
	// where its service gives one: Spotify does, of a track but on an
	// album's page.
	ISRC string `json:"isrc,omitempty"`
	// EntryID names the track's place in the playlist it was read from,
	// which taking it out of the playlist names; only YouTube Music sets it.
	EntryID string `json:"entryId,omitempty"`
	// Removable is set for a track the user may take out of the YouTube
	// Music playlist it was read from: each of a playlist of theirs, and
	// of one they collaborate on, those they added.
	Removable bool `json:"removable,omitempty"`
	// Episode is set for a podcast's episode: what it has besides a
	// track's.
	Episode *Episode `json:"episode,omitempty"`
	// TrackNumber and DiscNumber are the track's place on its album, from
	// 1, where its source tells it: Spotify does, a YouTube Music album's
	// page by its rows, and a file by its tags. 0 is unknown.
	TrackNumber int `json:"trackNumber,omitempty"`
	DiscNumber  int `json:"discNumber,omitempty"`
	// Year is the year its album came out, as "1997", where its source
	// tells it: Spotify does of a track, an album's page of its tracks,
	// and a file by its tags. The play log keeps it, for the decades of
	// Stats (#544). "" is unknown.
	Year string `json:"year,omitempty"`
	// Added is when the track joined the list it was read from, in Unix
	// milliseconds, where that is known: when the user liked it in
	// MixMusic, when it was asked for as a download, when a music file
	// came to this computer, and what Spotify's Web API tells of a song
	// it keeps. A copy kept elsewhere, as in a mix, carries its source's
	// time: only the lists the time is of read it (libsearch ignores a
	// mix's). 0 is unknown, as for every track kept before MixMusic
	// recorded it, and for what a service gives no time of. Search's Your
	// library sorts by it (#1249).
	Added int64 `json:"added,omitempty"`
}

// The kinds of video of YouTube Music that MusicVideo takes, as VideoType
// holds them.
const (
	// VideoOfficial is an artist's official music video.
	VideoOfficial = "MUSIC_VIDEO_TYPE_OMV"
	// VideoUser is a video someone uploaded, as a live take or a cover.
	VideoUser = "MUSIC_VIDEO_TYPE_UGC"
)

// MusicVideo reports whether the track is a music video whose picture is
// worth showing: an official one, or one someone uploaded. A song is none,
// whose video is a still of its cover, nor is a podcast's episode. A video
// kept before MixMusic read their kinds counts as one: songs were never
// videos.
func (t Track) MusicVideo() bool {
	switch t.VideoType {
	case VideoOfficial, VideoUser:
		return true
	case "":
		return t.Video
	}
	return false
}

// OfficialVideo reports whether the track is an artist's official music video
// on YouTube Music, which may have a song: the recording it is the video of.
func (t Track) OfficialVideo() bool {
	return t.Source == SourceYouTube && t.VideoType == VideoOfficial
}

// ArtistNames returns the names of the track's artists, joined by commas.
func (t Track) ArtistNames() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// AlbumKind tells albums apart from singles and EPs.
type AlbumKind string

const (
	AlbumKindAlbum  AlbumKind = "album"
	AlbumKindSingle AlbumKind = "single"
	AlbumKindEP     AlbumKind = "ep"
)

// Album is a release of an artist. Lists of albums leave Tracks empty.
type Album struct {
	ID         string    `json:"id"`
	Source     Source    `json:"source"`
	Title      string    `json:"title"`
	Artists    []Ref     `json:"artists"`
	Kind       AlbumKind `json:"kind,omitempty"`
	Year       string    `json:"year,omitempty"`
	Artwork    []Image   `json:"artwork"`
	TrackCount int       `json:"trackCount,omitempty"`
	Tracks     []Track   `json:"tracks"`
	URL        string    `json:"url,omitempty"`
	// Explicit is set for an album its service marks explicit: YouTube
	// Music's lists of albums badge it, and an album's page tells it by
	// its tracks. Spotify's lists of albums don't tell.
	Explicit bool `json:"explicit,omitempty"`
	// PlaylistID is the playlist of an album's tracks on YouTube Music,
	// which saving the album saves.
	PlaylistID string `json:"playlistId,omitempty"`
	// Saved is set when the album is in the user's library of its
	// service; only an album page says so.
	Saved bool `json:"saved,omitempty"`
	// Videos are the music videos that an album's page of YouTube Music has
	// in the place of songs, by the ID of the song in Tracks.
	Videos map[string]Track `json:"-"`
}

// Artist is a performer. Lists of artists leave the sections empty.
type Artist struct {
	ID          string  `json:"id"`
	Source      Source  `json:"source"`
	Name        string  `json:"name"`
	Artwork     []Image `json:"artwork"`
	Subtitle    string  `json:"subtitle,omitempty"`
	Description string  `json:"description,omitempty"`
	TopTracks   []Track `json:"topTracks"`
	Albums      []Album `json:"albums"`
	Singles     []Album `json:"singles"`
	Related     []Ref   `json:"related"`
	URL         string  `json:"url,omitempty"`
	// SongsID is the ID of the playlist of all the artist's songs, where
	// their service has one, as YouTube Music links from the title of an
	// artist's Top songs; only an artist page says so.
	SongsID string `json:"songsId,omitempty"`
	// Following is set when the user follows the artist on its service;
	// only an artist page says so.
	Following bool `json:"following,omitempty"`
}

// Playlist is a list of tracks curated by someone. Lists of playlists
// leave Tracks empty.
type Playlist struct {
	ID          string `json:"id"`
	Source      Source `json:"source"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Owner       string `json:"owner,omitempty"`
	// Views is how many times the playlist was viewed, as YouTube Music
	// says in a search result. 0 is unknown.
	Views      int64   `json:"views,omitempty"`
	Artwork    []Image `json:"artwork"`
	TrackCount int     `json:"trackCount,omitempty"`
	Tracks     []Track `json:"tracks"`
	// Editable is set for playlists the user may change.
	Editable bool   `json:"editable,omitempty"`
	URL      string `json:"url,omitempty"`
	// Saved is set when the user saved or follows the playlist on its
	// service: a playlist page says so, and a list of YouTube Music read
	// with the playlists' menus.
	Saved bool `json:"saved,omitempty"`
	// Deletable is set for playlists the user may delete on their
	// service: those YouTube Music offers to delete, the user's own.
	Deletable bool `json:"deletable,omitempty"`
	// Mine is set for a playlist the signed-in user made on its
	// service, as against one they saved, follow or collaborate on.
	Mine bool `json:"mine,omitempty"`
	// Collaborative is set for a playlist that others than its owner
	// add to: on Spotify, one its owner made collaborative; on YouTube
	// Music, one whose page shows its collaborators.
	Collaborative bool `json:"collaborative,omitempty"`
	// Privacy is who may open the playlist on its service, or "" where
	// the service doesn't tell.
	Privacy Privacy `json:"privacy,omitempty"`
	// Suggest names the songs the service suggests adding to a playlist
	// of the user's: its token there, which the suggestions are read by,
	// or "" for a playlist that has none.
	Suggest string `json:"-"`
	// More names the next page of the playlist's tracks, past those it
	// holds, while its service has more: its token there, which ReadOn
	// reads on from.
	More string `json:"-"`
	// Cut is set for a playlist of more tracks than MixMusic reads,
	// MaxTracks: it holds the first of them.
	Cut bool `json:"-"`
	// Unplayable counts the items of the playlist its service lists that
	// are left out of Tracks, by kind, as far as they were read: the page
	// says why its count is above its rows.
	Unplayable Unplayable `json:"-"`
}

// Unplayable counts the items of a playlist that can't play in MixMusic,
// by kind. Any service fills what it has.
type Unplayable struct {
	// Local counts local files, which only the app that has them plays.
	Local int
	// Episodes counts podcast episodes.
	Episodes int
	// Gone counts items with no track: removed, or unavailable.
	Gone int
}

// Total is how many items there are.
func (u Unplayable) Total() int { return u.Local + u.Episodes + u.Gone }

// Add returns the sum of u and v.
func (u Unplayable) Add(v Unplayable) Unplayable {
	return Unplayable{u.Local + v.Local, u.Episodes + v.Episodes, u.Gone + v.Gone}
}

// ItemKind is the kind of an Item.
type ItemKind string

const (
	ItemTrack    ItemKind = "track"
	ItemAlbum    ItemKind = "album"
	ItemArtist   ItemKind = "artist"
	ItemPlaylist ItemKind = "playlist"
)

// Item is one entry of a shelf: a track, an album, an artist, a playlist
// or a podcast, as Kind says.
type Item struct {
	Kind     ItemKind  `json:"kind"`
	Track    *Track    `json:"track,omitempty"`
	Album    *Album    `json:"album,omitempty"`
	Artist   *Artist   `json:"artist,omitempty"`
	Playlist *Playlist `json:"playlist,omitempty"`
	// Podcast is the show of an item of ItemPodcast.
	Podcast *Podcast `json:"podcast,omitempty"`
	// Note is a line the item's tile shows under its artists, as why a
	// song is on the shelf Picked for you; "" for none.
	Note string `json:"note,omitempty"`
}

// Shelf is a titled row of items, as the home feed shows them.
type Shelf struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Source   Source `json:"source"`
	Items    []Item `json:"items"`
	// Key names the shelf among its service's, in words that stay the
	// same in every language and from day to day, as its title doesn't:
	// on YouTube Music, the page its title or its More button opens, and
	// the kind of shelf on Spotify and in MixMusic. It is "" where the
	// service names it by its title alone.
	Key string `json:"key,omitempty"`
	// MoreID is the page the More button of the shelf's header opens, which
	// lists all of it: on YouTube Music, the browse ID of that button. It
	// is "" for a shelf without one, and for one whose button plays the
	// shelf, as Quick picks' "Play all". MoreParams are the parameters that
	// pick the page's part, and MorePageType the kind of page it opens, as
	// MUSIC_PAGE_TYPE_ARTIST, MUSIC_PAGE_TYPE_PLAYLIST or
	// MUSIC_PAGE_TYPE_USER_CHANNEL.
	MoreID       string `json:"moreId,omitempty"`
	MoreParams   string `json:"moreParams,omitempty"`
	MorePageType string `json:"morePageType,omitempty"`
}

// SearchResults holds what a search found, by kind. Videos are the videos
// of YouTube that aren't songs of YouTube Music's catalog, as DJ sets,
// live recordings and uploads of fans; only YouTube Music finds them.
type SearchResults struct {
	Tracks    []Track    `json:"tracks"`
	Videos    []Track    `json:"videos"`
	Albums    []Album    `json:"albums"`
	Artists   []Artist   `json:"artists"`
	Playlists []Playlist `json:"playlists"`
}
