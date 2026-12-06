package main

// The user's music server in the windows (#641): Library › Music server,
// which shows its playlists, albums, artists and shelves with Shuffle all,
// then the songs the user starred there; and its section of search, as
// the music on this computer has its own (computer.go).

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// serverLibrary is Library › Music server: the server's whole library, as
// a service's library shows, its shelves, and the songs starred there. A
// server that doesn't answer says so, with Try again.
func (s *shell) serverLibrary(c *ui.Context) {
	col := s.svc.Collection
	source := media.SourceServer
	name := s.accounts().Server.Name
	ui.Row(c).Gap(8).Wrap().Margin(0, 0, 16).Children(func() {
		if s.button(c, "server-shuffle", locales.LibraryServerShuffleAll(), true).Clicked() {
			s.shuffleSource(source)
		}
	})
	s.serviceLibrary(c, "server",
		fetch(s, "server:playlists", func(ctx context.Context) ([]media.Playlist, error) { return col.SourcePlaylists(ctx, source) }),
		fetch(s, "server:albums", func(ctx context.Context) ([]media.Album, error) { return col.SourceAlbums(ctx, source) }),
		fetch(s, "server:artists", func(ctx context.Context) ([]media.Artist, error) { return col.SourceArtists(ctx, source) }),
		func(c *ui.Context) {
			shelves := fetch(s, "server:shelves", func(ctx context.Context) ([]media.Shelf, error) { return col.SourceShelves(ctx, source) })
			if shelves.done && shelves.err == nil {
				for _, sh := range shelves.value {
					s.shelf(c, "server-shelf-"+sh.Key, sh.Title, func() {
						for i, it := range sh.Items {
							if it.Album != nil {
								s.albumTile(c, "server-"+sh.Key+"-"+count(i), *it.Album)
							}
						}
					})
				}
			}
			s.sectionTitle(c, locales.LibraryStarredOn(name))
			liked := fetch(s, "server:liked", func(ctx context.Context) ([]media.Track, error) { return col.SourceLiked(ctx, source) })
			switch {
			case !liked.done:
				s.loading(c)
			case liked.err != nil:
				s.problem(c, liked.err, func() { s.forget("server:liked") })
			default:
				s.trackList(c, "server-liked", liked.value, trackListOptions{art: true, album: true, empty: locales.LibraryNoStarred(name)})
			}
		})
}

// shuffleSource plays songs of all of source, picked at random by it, as
// Shuffle all asks.
func (s *shell) shuffleSource(source media.Source) {
	go func() {
		tracks, err := s.svc.Collection.SourceShuffle(context.Background(), source)
		s.update(func() {
			switch {
			case err != nil:
				s.notes = append(s.notes, wordsNotice(err))
			case len(tracks) > 0:
				s.p.PlayAll(tracks, false)
			}
		})
	}()
}

// serverResults is the section of the music server in search: its songs,
// albums and artists that search3 or its search finds, while the user is
// signed in to one. A server that doesn't answer leaves it out, as a
// search of the services goes on.
func (s *shell) serverResults(c *ui.Context, q, pivot string) {
	if !s.accounts().Server.SignedIn {
		return
	}
	res := fetch(s, "searchserver:"+q, func(ctx context.Context) (media.SearchResults, error) {
		return s.svc.Catalog.SourceSearch(ctx, media.SourceServer, q)
	})
	if !res.done || res.err != nil {
		return
	}
	found := s.shownResults(res.value)
	title := locales.MusicServer()
	switch pivot {
	case "all", "songs":
		tracks := found.Tracks
		if len(tracks) == 0 {
			break
		}
		if pivot == "all" {
			tracks = tracks[:min(len(tracks), 5)]
		}
		s.sectionTitle(c, title)
		ui.Column(c).Margin(0, 0, 48).Children(func() {
			s.trackList(c, "server-results", tracks, trackListOptions{art: true, album: true})
		})
	}
	if (pivot == "all" || pivot == "albums") && len(found.Albums) > 0 {
		s.shelf(c, "server-albums", title, func() {
			for i, a := range found.Albums {
				s.albumTile(c, "server-album-"+count(i), a)
			}
		})
	}
	if (pivot == "all" || pivot == "artists") && len(found.Artists) > 0 {
		s.shelf(c, "server-artists", title, func() {
			for i, a := range found.Artists {
				s.artistTile(c, "server-artist-"+count(i), a)
			}
		})
	}
}
