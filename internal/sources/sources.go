// Package sources holds what MixMusic asks of a music source it reaches
// through an API, with a sign-in of its own, beside YouTube Music, Spotify
// and the music on the computer: the user's own music server, Navidrome or
// another Subsonic server, Jellyfin, or Plex (#641, #1925), and the
// sources to come, as
// SoundCloud (#316).
//
// A source's items carry their source in their IDs (media.ID), so that the
// app routes each to the source it came from: a page of an album, an
// artist or a playlist, a search, the user's library there, a like, and
// the audio of a track, which the app plays in its own engine through a
// Reader. Each method takes and gives the source's own IDs, the native part
// of a media ID.
package sources

import (
	"context"
	"net/http"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Source is a music source the user signed in to.
type Source interface {
	// Search finds the source's songs, albums and artists.
	Search(ctx context.Context, query string) (media.SearchResults, error)
	// Album returns an album with its tracks.
	Album(ctx context.Context, id string) (media.Album, error)
	// Artist returns an artist with their albums.
	Artist(ctx context.Context, id string) (media.Artist, error)
	// Playlist returns a playlist with all its tracks, up to
	// media.MaxTracks.
	Playlist(ctx context.Context, id string) (media.Playlist, error)
	// Playlists, Albums and Artists are the user's library there: every
	// playlist they may play, and every album and artist the source
	// holds.
	Playlists(ctx context.Context) ([]media.Playlist, error)
	Albums(ctx context.Context) ([]media.Album, error)
	Artists(ctx context.Context) ([]media.Artist, error)
	// Liked returns the songs the user liked there, as a like in
	// MixMusic does through SetLiked.
	Liked(ctx context.Context) ([]media.Track, error)
	SetLiked(ctx context.Context, id string, liked bool) error
	// Stream finds the audio of a track, at quality q.
	Stream(ctx context.Context, id string, q Quality) (Stream, error)
}

// Transcoder is a Source that makes a track's audio anew as MP3, for what
// plays no file of its kind, as a cast device.
type Transcoder interface {
	// MP3 is a transcode of the track of id to MP3, at q, the best it makes
	// for Original. It asks the source nothing: a track it doesn't have
	// fails as its audio is asked for.
	MP3(id string, q Quality) Stream
}

// Shelves is a Source with shelves of its own, which its pivot of the
// library shows after the user's lists: the albums added last, played
// last and most, as a music server tells them. A shelf comes with its Key,
// of those below, which the app titles in the language it shows.
type Shelves interface {
	Shelves(ctx context.Context) ([]media.Shelf, error)
}

// The keys of the shelves of a source.
const (
	ShelfNewest   = "newest"
	ShelfRecent   = "recent"
	ShelfFrequent = "frequent"
	ShelfRandom   = "random"
)

// Shuffler is a Source that picks songs at random from all it holds, for
// Shuffle all.
type Shuffler interface {
	Shuffle(ctx context.Context, n int) ([]media.Track, error)
}

// Plays is a Source that hears what the user plays: what starts, as now
// playing, and the plays that count, at the time they started, as the
// scrobbling services hear them (internal/scrobble).
type Plays interface {
	NowPlaying(ctx context.Context, id string) error
	Played(ctx context.Context, plays []Play) error
}

// Play is a play of a track that counted: the track's ID, and when it
// started.
type Play struct {
	ID    string
	Start time.Time
}

// Authorizer is a Source whose artwork asks for the sign-in: Authorize
// adds it to a request of one of the source's addresses, and reports
// whether the address is the source's. The addresses of its artwork carry
// no secret, so that they can be kept with the tracks.
type Authorizer interface {
	Authorize(req *http.Request) bool
}

// Quality is how the audio of a track comes: the file as the source keeps
// it, or a transcode of at most a number of kbit/s.
type Quality int

// The qualities the user chooses among.
const (
	Original Quality = 0
	High     Quality = 320
	Medium   Quality = 192
	Low      Quality = 128
)

// Stream is where the audio of a track is, and what it is.
type Stream struct {
	// URL is the address of the audio, without the sign-in, which
	// Authorize adds to each request of it: in its query, as Subsonic's,
	// or in a header, as Jellyfin's. Nil asks for none.
	URL       string
	Authorize func(req *http.Request)
	// Original is set when the audio is the track's file as the source
	// keeps it, which answers byte ranges; a transcode comes as it is
	// made.
	Original bool
	// Format names the file's kind, as its extension, "flac" or "mp3";
	// Bitrate is in kbit/s, SampleRate in Hz and BitDepth in bits, as the
	// source tells them: 0 when it doesn't, or, of BitDepth, when the kind
	// has none. Of a transcode, Bitrate is the most it asked for.
	Format     string
	Bitrate    int
	SampleRate int
	BitDepth   int
	// NoCache forbids keeping the track's audio in the offline cache, for
	// services whose terms disallow offline copies.
	NoCache bool
}

// Playable reports whether MixMusic's engine plays a file of the kind of
// suffix, an extension without its dot, as the music on the computer:
// MP3, FLAC, WAV, AAC in MP4, Opus and Vorbis in Ogg. One of another kind,
// or that a source doesn't name, plays as a transcode.
func Playable(suffix string) bool {
	switch suffix {
	case "mp3", "flac", "wav", "m4a", "mp4", "opus", "ogg", "oga":
		return true
	}
	return false
}
