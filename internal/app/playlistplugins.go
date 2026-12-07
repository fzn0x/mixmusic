package app

// Copying a playlist someone else made on Spotify into a mix (#654).
// Spotify shows apps in development mode, as MixMusic's sign-in is, none
// of the tracks of the playlists the user doesn't own or collaborate on,
// nor of its own, and MixMusic reads nothing more of them itself: plugins
// add sources of playlists with api.playlists.addSource
// (internal/plugins/playlists.go), and CopyPlaylist asks them, in the
// order they came, until one reads the playlist from its link. Its songs
// come in as an import's (playlistimport.go): those that carry their
// Spotify IDs need no search, the others are looked for as any import's
// are, and the user reviews them before they go to a new mix.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/playlistio"
	"github.com/fzn0x/mixmusic/locales"
)

// pluginPlaylistWait is how long a plugin's source of playlists may take
// to read one: long enough to read 20,000 tracks, a hundred at a time.
var pluginPlaylistWait = 2 * time.Minute

// PlaylistQuery is a playlist a plugin's source of playlists is asked to
// read: one of Spotify's whose tracks Spotify shows apps none of.
type PlaylistQuery struct {
	// ID is its ID in MixMusic, as "sp:…", Source its service, and URL
	// its link.
	ID     string
	Source media.Source
	URL    string
	// Title, Owner and TrackCount are what its service tells of it,
	// where MixMusic knows them: not of a link pasted while signed out.
	Title, Owner string
	TrackCount   int
}

// PlaylistQueryOf is the query of the playlist p, as its page shows it.
func PlaylistQueryOf(p media.Playlist) PlaylistQuery {
	q := PlaylistQuery{ID: p.ID, Source: p.Source, URL: p.URL, Title: p.Title, Owner: p.Owner, TrackCount: p.TrackCount}
	if _, native, err := media.ParseID(p.ID); err == nil && q.URL == "" && p.Source == media.SourceSpotify {
		q.URL = "https://open.spotify.com/playlist/" + native
	}
	return q
}

// PluginPlaylist is what a plugin's source read of a playlist.
type PluginPlaylist struct {
	// Title is its name, "" when the source doesn't tell it.
	Title string
	// Songs are its songs, in its order, as the source names them, which
	// playlistio.Checked holds to what a list's file gives.
	Songs []playlistio.Entry
	// Total is how many tracks its service says it has, 0 when the
	// source doesn't tell.
	Total int
}

// ErrNoPlaylist is what a source of playlists answers for a playlist it
// can't read, as one of another service.
var ErrNoPlaylist = errors.New("the source reads no such playlist")

// PluginPlaylistSource is a source of playlists a plugin adds.
type PluginPlaylistSource struct {
	// Plugin is the ID of the plugin that adds it, and PluginName its name.
	Plugin, PluginName string
	// ID names it among its plugin's sources.
	ID string
	// Read asks it for the songs of the playlist q names: ErrNoPlaylist
	// for one it can't read. It returns once ctx ends.
	Read func(ctx context.Context, q PlaylistQuery) (PluginPlaylist, error)
}

// playlistPlugins are the sources of playlists plugins add, in the order
// they came. Its methods are safe for concurrent use; the zero value has
// none.
type playlistPlugins struct {
	mu      sync.Mutex
	sources []*PluginPlaylistSource
}

// AddPlaylistSource adds a plugin's source of playlists, in place of one of
// the same plugin and ID, and returns what takes it away.
func (a *App) AddPlaylistSource(src PluginPlaylistSource) (remove func()) {
	s := &src
	p := &a.playlistPlugins
	p.mu.Lock()
	p.sources = slices.DeleteFunc(p.sources, func(o *PluginPlaylistSource) bool { return o.Plugin == s.Plugin && o.ID == s.ID })
	p.sources = append(p.sources, s)
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		p.sources = slices.DeleteFunc(p.sources, func(o *PluginPlaylistSource) bool { return o == s })
		p.mu.Unlock()
	}
}

// list returns the sources, in the order they came.
func (p *playlistPlugins) list() []*PluginPlaylistSource {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.sources)
}

// PlaylistPlugins names the plugins that read playlists, each once, in the
// order their sources came: none while no plugin does.
func (i *Imports) PlaylistPlugins() []string {
	var names []string
	for _, s := range i.a.playlistPlugins.list() {
		if !slices.Contains(names, s.PluginName) {
			names = append(names, s.PluginName)
		}
	}
	return names
}

// errPlaylistUnread is why a playlist wasn't copied: no plugin's source
// could read it.
var errPlaylistUnread = wordedLater("no plugin could read it", locales.PlaylistCopyUnread, nil)

// PlaylistCopy is a playlist CopyPlaylist read: its name, the plugin that
// read it, and how many of its songs, of how many tracks its service says
// it has, 0 when no one tells.
type PlaylistCopy struct {
	Title, Plugin string
	Read, Total   int
}

// CopyPlaylist asks the plugins' sources of playlists, in the order they
// came, for the songs of the playlist q names, until one reads it, and
// starts an import of them, in place of one under way, as Open does: once
// the user reviewed them, they go to a new mix named as the playlist, and
// copied again, the new ones go to the same mix. A source that fails, or
// takes longer than pluginPlaylistWait, is passed over; when none reads
// the playlist, CopyPlaylist says why.
func (i *Imports) CopyPlaylist(ctx context.Context, q PlaylistQuery) (PlaylistCopy, error) {
	var failed error
	for _, s := range i.a.playlistPlugins.list() {
		read, err := s.read(ctx, q)
		switch {
		case ctx.Err() != nil:
			return PlaylistCopy{}, ctx.Err()
		case errors.Is(err, ErrNoPlaylist):
			continue
		case err != nil:
			if failed == nil {
				failed = err
			}
			continue
		}
		list := playlistio.List{Name: cmp.Or(strings.TrimSpace(read.Title), q.Title, locales.HiddenSpotifyPlaylist())}
		for _, e := range read.Songs {
			if e, ok := playlistio.Checked(e); ok {
				list.Entries = append(list.Entries, e)
			}
		}
		out := PlaylistCopy{Title: list.Name, Plugin: s.PluginName, Read: len(list.Entries), Total: read.Total}
		if out.Total <= 0 {
			out.Total = q.TrackCount
		}
		if len(list.Entries) == 0 {
			return out, importReadError(playlistio.ErrNoEntries)
		}
		// The mix it goes to is remembered by the playlist's ID alone,
		// whatever name the plugin reads.
		job := &importJob{}
		i.a.addSource(job, playlistio.Source{Lists: []playlistio.List{list}}, "")
		for k := range job.Lists {
			job.Lists[k].Source = "playlist:" + q.ID
		}
		if out.Read < out.Total {
			job.Read, job.Of = out.Read, out.Total
		}
		return out, i.start(job, &ImportOpened{})
	}
	if failed != nil {
		return PlaylistCopy{}, failed
	}
	return PlaylistCopy{}, errPlaylistUnread
}

// read asks the source for the songs of the playlist q names,
// pluginPlaylistWait at most: what fails is said as its plugin's failure.
func (s *PluginPlaylistSource) read(ctx context.Context, q PlaylistQuery) (PluginPlaylist, error) {
	wait, cancel := context.WithTimeout(ctx, pluginPlaylistWait)
	defer cancel()
	read, err := s.Read(wait, q)
	switch {
	case err == nil, errors.Is(err, ErrNoPlaylist), ctx.Err() != nil:
		return read, err
	case errors.Is(wait.Err(), context.DeadlineExceeded):
		err = fmt.Errorf("no answer in %v", pluginPlaylistWait)
	}
	name := s.PluginName
	return read, wordedLater(name+" couldn't read it: "+err.Error(), func() string { return locales.PlaylistCopyPluginFailed(name, err.Error()) }, err)
}
