package app

// The sources of music plugins add with api.music.addSource (#918): a
// service MixMusic's own code leaves out, which a plugin reaches with its
// user's own keys. A source is a sources.Source, as the user's music
// server is (sources.go): the app routes its items by their IDs, of the
// source's own prefix (media.PluginSource), to its search, its pages and
// its audio, which plays in MixMusic's engine and joins the offline cache
// (pluginplay.go). A source that gives none of a track's audio, as one
// whose service keeps it under DRM, has the track play from its recording
// on YouTube Music, as a Spotify track does. The items of a source whose
// plugin is off stay where they are kept, and open and play once it runs
// again.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/locales"
)

// pluginSourceWait is how long a plugin's source of music may take to
// answer a search, a page or a track's stream; a playlist gets
// pluginPlaylistWait, as it may read thousands of tracks.
var pluginSourceWait = 30 * time.Second

// PluginMusicSource is a source of music a plugin adds.
type PluginMusicSource struct {
	// Plugin is the ID of the plugin that adds it, and PluginName its name.
	Plugin, PluginName string
	// ID names it among its plugin's sources, and Name is what the windows
	// call it, as its service is named.
	ID, Name string
	// Icon is the SVG of a 24×24 icon drawn in currentColor, or "".
	Icon string
	// Search finds its songs, albums, artists and playlists. Album, Artist
	// and Playlist read one, by the source's own ID of it: nil for a
	// source of none of the kind, whose items link to none. Their items
	// carry the source's IDs (media.ID of Source). Each returns once ctx
	// ends.
	Search   func(ctx context.Context, query string) (media.SearchResults, error)
	Album    func(ctx context.Context, id string) (media.Album, error)
	Artist   func(ctx context.Context, id string) (media.Artist, error)
	Playlist func(ctx context.Context, id string) (media.Playlist, error)
	// Stream finds the audio of track, whose own ID is id: ErrNoStream for
	// one it gives none of, which plays from its recording on YouTube
	// Music. Nil for a source that gives none at all.
	Stream func(ctx context.Context, id string, track media.Track) (sources.Stream, error)
}

// Source is the source of the items of s.
func (s PluginMusicSource) Source() media.Source { return media.PluginSource(s.Plugin, s.ID) }

// ErrNoStream is what a plugin's source of music answers for a track it
// gives none of the audio of.
var ErrNoStream = errors.New("the source gives none of the track's audio")

// musicPlugins are the sources of music plugins add, in the order they
// came, and the streams they found last. Its methods are safe for
// concurrent use; the zero value has none.
type musicPlugins struct {
	mu      sync.Mutex
	sources []*PluginMusicSource
	// found are the streams found last of the tracks of the sources, by
	// pluginTrackKey, for the engine to open and Track info to tell.
	found map[string]foundStream
	// version counts the changes to sources and found, which tell
	// whether a track plays from the cache's copy of its recording
	// (SourcesVersion).
	version atomic.Uint64
}

// foundStream is what a source answered last for the audio of a track: a
// stream, or none, at a time.
type foundStream struct {
	stream sources.Stream
	track  media.Track
	none   bool
	at     time.Time
}

// AddMusicSource adds a plugin's source of music, in place of one of the
// same plugin and ID, and returns what takes it away.
func (a *App) AddMusicSource(src PluginMusicSource) (remove func()) {
	s := &src
	m := &a.musicPlugins
	m.mu.Lock()
	m.sources = slices.DeleteFunc(m.sources, func(o *PluginMusicSource) bool { return o.Plugin == s.Plugin && o.ID == s.ID })
	m.sources = append(m.sources, s)
	m.forget(s.Source())
	m.version.Add(1)
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if i := slices.Index(m.sources, s); i >= 0 {
			m.sources = slices.Delete(m.sources, i, i+1)
			m.forget(s.Source())
			m.version.Add(1)
		}
	}
}

// forget forgets the streams found of the tracks of source, as it comes
// and goes: another version of its plugin may answer otherwise. Its
// caller holds mu.
func (m *musicPlugins) forget(source media.Source) {
	for k, f := range m.found {
		if f.track.Source == source {
			delete(m.found, k)
		}
	}
}

// get returns the source of the items of source, while its plugin runs.
func (m *musicPlugins) get(source media.Source) (*PluginMusicSource, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sources {
		if s.Source() == source {
			return s, true
		}
	}
	return nil, false
}

// list returns the sources, in the order they came.
func (m *musicPlugins) list() []PluginMusicSource {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PluginMusicSource, len(m.sources))
	for i, s := range m.sources {
		out[i] = *s
	}
	return out
}

// MusicSources returns the sources of music plugins add, in the order
// they came: search shows a section of each.
func (c *Catalog) MusicSources() []PluginMusicSource { return c.a.musicPlugins.list() }

// pluginSourceName names the source of the items of source, a plugin's,
// as its plugin names it while it runs; else its plugin, by the name it
// has installed, or by its ID once removed.
func (a *App) pluginSourceName(source media.Source) string {
	if s, ok := a.musicPlugins.get(source); ok {
		return s.Name
	}
	return a.pluginName(source)
}

// pluginName names the plugin that adds source: by its name, as
// installed, or by its ID.
func (a *App) pluginName(source media.Source) string {
	plugin, _, _ := source.Plugin()
	if s, ok := a.musicPlugins.get(source); ok {
		return s.PluginName
	}
	if a.addons != nil {
		for _, p := range a.addons.List().Plugins {
			if p.ID == plugin {
				return p.Name
			}
		}
	}
	return plugin
}

// errPluginSourceOff is why an item of a plugin's source can't open, or
// play, while its plugin is off.
var errPluginSourceOff = errors.New("the plugin of the source is off")

// pluginSourceOff is errPluginSourceOff of source, in the windows' words,
// which name its plugin.
func (a *App) pluginSourceOff(source media.Source) error {
	name := a.pluginName(source)
	return wordedLater(fmt.Sprintf("turn on the plugin %s to play and open its music", name),
		func() string { return locales.MusicSourceOff(name) }, errPluginSourceOff)
}

// pluginSourceErr is err, of a call of a plugin's source, in the windows'
// words: the source and its plugin, and why, as the plugin said it.
func (a *App) pluginSourceErr(source media.Source, err error) error {
	var words *wordedError
	if err == nil || errors.As(err, &words) {
		return err
	}
	name, plugin := a.pluginSourceName(source), a.pluginName(source)
	reason := err.Error()
	say := func() string { return reason }
	if errors.Is(err, context.DeadlineExceeded) {
		reason, say = "it took too long", locales.LyricsTranslatorTooLong
	}
	return wordedLater(fmt.Sprintf("%s (%s) couldn't answer: %s", name, plugin, reason), func() string {
		return locales.MusicSourceFailed(locales.LyricsSourcePluginName(name, plugin), say())
	}, err)
}

// pluginMusic is a plugin's source of music as the app asks a source it
// reaches through an API: its library there is none, and a like stays in
// MixMusic.
type pluginMusic struct{ s *PluginMusicSource }

// within asks ask of a source, for wait at most.
func within[T any](ctx context.Context, wait time.Duration, ask func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	return ask(ctx)
}

// none is why a source can't read an item of a kind it has none of.
func (p pluginMusic) none(kind string) error { return fmt.Errorf("%s has no %s", p.s.Name, kind) }

func (p pluginMusic) Search(ctx context.Context, query string) (media.SearchResults, error) {
	return within(ctx, pluginSourceWait, func(ctx context.Context) (media.SearchResults, error) { return p.s.Search(ctx, query) })
}

func (p pluginMusic) Album(ctx context.Context, id string) (media.Album, error) {
	if p.s.Album == nil {
		return media.Album{}, p.none("albums")
	}
	return within(ctx, pluginSourceWait, func(ctx context.Context) (media.Album, error) { return p.s.Album(ctx, id) })
}

func (p pluginMusic) Artist(ctx context.Context, id string) (media.Artist, error) {
	if p.s.Artist == nil {
		return media.Artist{}, p.none("artists")
	}
	return within(ctx, pluginSourceWait, func(ctx context.Context) (media.Artist, error) { return p.s.Artist(ctx, id) })
}

func (p pluginMusic) Playlist(ctx context.Context, id string) (media.Playlist, error) {
	if p.s.Playlist == nil {
		return media.Playlist{}, p.none("playlists")
	}
	return within(ctx, pluginPlaylistWait, func(ctx context.Context) (media.Playlist, error) { return p.s.Playlist(ctx, id) })
}

func (pluginMusic) Playlists(context.Context) ([]media.Playlist, error) { return nil, nil }
func (pluginMusic) Albums(context.Context) ([]media.Album, error)       { return nil, nil }
func (pluginMusic) Artists(context.Context) ([]media.Artist, error)     { return nil, nil }
func (pluginMusic) Liked(context.Context) ([]media.Track, error)        { return nil, nil }
func (pluginMusic) SetLiked(context.Context, string, bool) error        { return nil }

func (p pluginMusic) Stream(ctx context.Context, id string, _ sources.Quality) (sources.Stream, error) {
	if p.s.Stream == nil {
		return sources.Stream{}, ErrNoStream
	}
	source := p.s.Source()
	return within(ctx, pluginSourceWait, func(ctx context.Context) (sources.Stream, error) {
		return p.s.Stream(ctx, id, media.Track{ID: media.ID(source, id), Source: source})
	})
}
