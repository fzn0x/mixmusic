package app

// The sources MixMusic reaches through an API with a sign-in of its own
// (internal/sources), beside YouTube Music, Spotify and the music on this
// computer: the user's music server (#641), and the sources of music
// plugins add (#918, musicplugins.go). Each part of the app routes an item
// of such a source by its ID to the source the user signed in to, or the
// plugin that runs it, here: its pages, its search, its library, its likes
// and its audio.

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/locales"
)

// apiSource reports whether the items of source come of a source MixMusic
// reaches through its API, with a sign-in of its own, or of a plugin's
// source of music.
func apiSource(source media.Source) bool { return source == media.SourceServer || source.FromPlugin() }

// sourceOf returns the source of the items of source, once the user signed
// in to it, or while the plugin that adds it runs: false for a source of
// another kind, or signed out.
func (a *App) sourceOf(source media.Source) (sources.Source, bool) {
	if source == media.SourceServer {
		if c := a.serverConnection(); c != nil {
			return c.src, true
		}
	}
	if s, ok := a.musicPlugins.get(source); ok {
		return pluginMusic{s}, true
	}
	return nil, false
}

// errSourceSignedOut is why an item of a source the user signed out of
// can't open, or play.
var errSourceSignedOut = errors.New("sign in to your music server again")

// signedOutOf is why an item of source can't open while the user isn't
// signed in to it, or its plugin is off, in the windows' words.
func (a *App) signedOutOf(source media.Source) error {
	if source.FromPlugin() {
		return a.pluginSourceOff(source)
	}
	return worded(errSourceSignedOut.Error(), locales.ServerSignedOut(), errSourceSignedOut)
}

// sourceErr is err, of a call of source, in the words the windows say:
// one of the network's marks the source down, as one that doesn't answer,
// and any answer marks it up. A plugin's source tells what its plugin
// said.
func (a *App) sourceErr(source media.Source, err error) error {
	if source.FromPlugin() {
		return a.pluginSourceErr(source, err)
	}
	c := a.serverConnection()
	if source != media.SourceServer || c == nil {
		return err
	}
	switch {
	case err == nil:
		c.down.Store(0)
		return nil
	case unreachable(err):
		c.down.Store(time.Now().UnixNano())
		return worded("can't reach your music server", locales.ServerUnreachable(), err)
	}
	return a.serverWords(c.creds, err)
}

// fromSource asks ask of the source of the items of source, signed in,
// and words its error.
func fromSource[T any](a *App, source media.Source, ask func(sources.Source) (T, error)) (T, error) {
	src, ok := a.sourceOf(source)
	if !ok {
		var zero T
		return zero, a.signedOutOf(source)
	}
	v, err := ask(src)
	return v, a.sourceErr(source, err)
}

// Sourced reports whether the user signed in to source, a source MixMusic
// reaches through its API: its items open, play and like as a service's.
func (c *Catalog) Sourced(source media.Source) bool {
	_, ok := c.a.sourceOf(source)
	return ok
}

// SourceName names the source of source as it tells its name, as
// "Navidrome", "" while the user isn't signed in to it. A plugin's source
// of music is named as its plugin names it, or after its plugin while it
// is off.
func (c *Catalog) SourceName(source media.Source) string {
	if source == media.SourceServer {
		if conn := c.a.serverConnection(); conn != nil {
			return conn.creds.Name
		}
	}
	if source.FromPlugin() {
		return c.a.pluginSourceName(source)
	}
	return ""
}

// SourceSearch searches a source the user signed in to: nothing while they
// aren't, or for nothing typed.
func (c *Catalog) SourceSearch(ctx context.Context, source media.Source, query string) (media.SearchResults, error) {
	if _, ok := c.a.sourceOf(source); !ok || query == "" {
		return emptyResults(), nil
	}
	return fromSource(c.a, source, func(s sources.Source) (media.SearchResults, error) { return s.Search(ctx, query) })
}

// sourceArtistSongs reads the songs of an artist of source, album after
// album, as their page lists them: each is given the songs of each album
// as it comes. An album that fails after the first returns what came, with
// a media.ShortList.
func (c *Catalog) sourceArtistSongs(ctx context.Context, source media.Source, native string, each func([]media.Track)) ([]media.Track, error) {
	artist, err := fromSource(c.a, source, func(s sources.Source) (media.Artist, error) { return s.Artist(ctx, native) })
	if err != nil {
		return nil, err
	}
	var songs []media.Track
	albums := slices.Concat(artist.Albums, artist.Singles)
	for i, al := range albums {
		_, id, err := media.ParseID(al.ID)
		if err != nil {
			continue
		}
		got, err := fromSource(c.a, source, func(s sources.Source) (media.Album, error) { return s.Album(ctx, id) })
		if err != nil {
			if i == 0 {
				return nil, err
			}
			return songs, &media.ShortList{Got: i, Total: len(albums), Err: err}
		}
		songs = append(songs, got.Tracks...)
		if each != nil && len(got.Tracks) > 0 {
			each(got.Tracks)
		}
	}
	return songs, nil
}

// SourcePlaylists returns the playlists of the user's library on source.
func (c *Collection) SourcePlaylists(ctx context.Context, source media.Source) ([]media.Playlist, error) {
	return fromSource(c.a, source, func(s sources.Source) ([]media.Playlist, error) { return s.Playlists(ctx) })
}

// SourceAlbums returns the albums of source, all of them.
func (c *Collection) SourceAlbums(ctx context.Context, source media.Source) ([]media.Album, error) {
	return fromSource(c.a, source, func(s sources.Source) ([]media.Album, error) { return s.Albums(ctx) })
}

// SourceArtists returns the artists of source, all of them.
func (c *Collection) SourceArtists(ctx context.Context, source media.Source) ([]media.Artist, error) {
	return fromSource(c.a, source, func(s sources.Source) ([]media.Artist, error) { return s.Artists(ctx) })
}

// SourceLiked returns the songs the user liked on source: those they
// starred on their music server, here or elsewhere.
func (c *Collection) SourceLiked(ctx context.Context, source media.Source) ([]media.Track, error) {
	return fromSource(c.a, source, func(s sources.Source) ([]media.Track, error) { return s.Liked(ctx) })
}

// SourceShelves returns the shelves of source, as its pivot of the
// library shows them under the user's lists, titled in the language the
// app shows: none of a source that has none.
func (c *Collection) SourceShelves(ctx context.Context, source media.Source) ([]media.Shelf, error) {
	shelves, err := fromSource(c.a, source, func(s sources.Source) ([]media.Shelf, error) {
		if sh, ok := s.(sources.Shelves); ok {
			return sh.Shelves(ctx)
		}
		return nil, nil
	})
	for i := range shelves {
		shelves[i].Title = shelfTitle(shelves[i].Key)
	}
	return shelves, err
}

// shelfTitle titles the shelf of a source of key.
func shelfTitle(key string) string {
	switch key {
	case sources.ShelfNewest:
		return locales.LibrarySortAdded()
	case sources.ShelfRecent:
		return locales.HomeShelfRecent()
	case sources.ShelfFrequent:
		return locales.SearchSortMostPlayed()
	case sources.ShelfRandom:
		return locales.LibraryServerRandom()
	}
	return key
}

// shuffleSize is how many songs Shuffle all plays.
const shuffleSize = 200

// SourceShuffle returns songs of all of source, picked at random, for
// Shuffle all.
func (c *Collection) SourceShuffle(ctx context.Context, source media.Source) ([]media.Track, error) {
	return fromSource(c.a, source, func(s sources.Source) ([]media.Track, error) {
		if sh, ok := s.(sources.Shuffler); ok {
			return sh.Shuffle(ctx, shuffleSize)
		}
		return nil, nil
	})
}

// syncSourceLike likes or unlikes a track of a source the user signed in
// to, there too: it stars the song on their music server, or takes the
// star back.
func (a *App) syncSourceLike(ctx context.Context, track media.Track, liked bool) {
	src, ok := a.sourceOf(track.Source)
	if !ok {
		return
	}
	_, native, err := media.ParseID(track.ID)
	if err != nil {
		return
	}
	if err := a.sourceErr(track.Source, src.SetLiked(ctx, native, liked)); err != nil {
		log.Printf("mixmusic: syncing a like with the music server: %v", err)
	}
}
