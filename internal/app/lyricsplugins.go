package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The sources of lyrics plugins add with api.lyrics.addSource (#636):
// Catalog.Lyrics asks each as it asks its own (lyricssources.go), where
// the user puts it in Settings › Playback › Lyrics, after MixMusic's own
// until they move it (settings.Lyrics.SourceOrderWith). A plugin's source
// gets pluginLyricsWait to answer, and counts as out of reach when it
// takes longer or fails; the lyrics it gives are held to what MixMusic's
// own sources give (lyrics.Checked), and credited as it asks.

// pluginLyricsWait is how long a plugin's source of lyrics may take to
// answer, as long as MixMusic waits for Better Lyrics.
var pluginLyricsWait = 3 * time.Second

// PluginLyricsSource is a source of lyrics a plugin adds.
type PluginLyricsSource struct {
	// Plugin is the ID of the plugin that adds it, and PluginName its name.
	Plugin, PluginName string
	// ID names it among its plugin's sources.
	ID string
	// Name is what Settings › Playback › Lyrics sources and the lyrics
	// panel call it, beside its plugin's name.
	Name string
	// Credit is what the lyrics it finds are credited to, "lyrics from
	// <credit>": Name when "".
	Credit string
	// Get asks it for the lyrics of track, which q names, as MixMusic's own
	// sources are asked; lyrics.ErrNotFound for a track it has none of. It
	// returns once ctx ends.
	Get func(ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error)
}

// Key is the source's key in settings.Lyrics.LyricsSources.
func (s PluginLyricsSource) Key() string { return settings.PluginLyricsKey(s.Plugin, s.ID) }

// credit is what the lyrics of s are credited to.
func (s PluginLyricsSource) credit() string {
	if s.Credit != "" {
		return s.Credit
	}
	return s.Name
}

// AddLyricsSource adds a plugin's source of lyrics, in place of one of the
// same key, and returns what takes it away. The windows look the lyrics of
// the track that plays up again as it comes, and as it goes.
func (a *App) AddLyricsSource(src PluginLyricsSource) (remove func()) {
	s := &pluginLyrics{PluginLyricsSource: src}
	a.lyricsPlugins.add(s)
	a.lyricsSourcesChanged()
	return func() {
		if a.lyricsPlugins.remove(s) {
			a.lyricsSourcesChanged()
		}
	}
}

// lyricsSourcesChanged has the windows look the lyrics of the track that
// plays up again, as a plugin's source of lyrics came or went: those shown
// stay until the new ones come.
func (a *App) lyricsSourcesChanged() {
	// Settings › Playback lists them.
	notify()
	if id := a.playingID(); id != "" {
		a.lyricsTold.tell(id, true)
	}
}

// sourceOrder returns the sources of lyrics in the order set puts them,
// those plugins add now among them.
func (a *App) sourceOrder(set settings.Lyrics) []settings.LyricsSource {
	return set.SourceOrderWith(a.lyricsPlugins.keys())
}

// LyricsSourceOrder returns the sources of lyrics in the order set puts
// them, with whether each is off, those plugins add now among them, as
// Settings › Playback › Lyrics lists them.
func (c *Catalog) LyricsSourceOrder(set settings.Lyrics) []settings.LyricsSource {
	return c.a.sourceOrder(set)
}

// PluginLyricsSourceName names the source of lyrics key a plugin adds now,
// with its plugin, as "Archive (More Lyrics)"; "" for MixMusic's own
// sources, and those of plugins that are off.
func (c *Catalog) PluginLyricsSourceName(key string) string {
	s, ok := c.a.lyricsPlugins.get(key)
	if !ok {
		return ""
	}
	return locales.LyricsSourcePluginName(s.Name, s.PluginName)
}

// lookupOf returns the lookup of the source of lyrics key: one of
// MixMusic's own, or one a plugin adds now; nil for none.
func (c *Catalog) lookupOf(key string) lyricsLookup {
	if ask := lyricsLookups[key]; ask != nil {
		return ask
	}
	if s, ok := c.a.lyricsPlugins.get(key); ok {
		return s.ask
	}
	return nil
}

// pluginLyrics is a plugin's source of lyrics as the catalog asks it, with
// the tracks it is being asked for now: it isn't asked for one of them
// again meanwhile, as when its own lookup asks MixMusic for the lyrics of
// the track (api.catalog.lyrics), which would ask it again, and again.
type pluginLyrics struct {
	PluginLyricsSource
	mu     sync.Mutex
	asking map[string]bool
}

// ask asks the source for the lyrics of track, as a lyricsLookup.
func (s *pluginLyrics) ask(_ *Catalog, ctx context.Context, track media.Track, q lyrics.Query) (lyrics.Lyrics, error) {
	if !s.start(track.ID) {
		return lyrics.Lyrics{}, errNotAsked
	}
	defer s.done(track.ID)
	ctx, cancel := context.WithTimeout(ctx, pluginLyricsWait)
	defer cancel()
	l, err := s.Get(ctx, track, q)
	switch {
	case errors.Is(err, lyrics.ErrNotFound):
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return lyrics.Lyrics{}, pluginLyricsDown{s.Name, fmt.Errorf("no answer in %v", pluginLyricsWait)}
	case err != nil:
		return lyrics.Lyrics{}, pluginLyricsDown{s.Name, err}
	}
	l, ok := lyrics.Checked(l, s.credit())
	if !ok {
		return lyrics.Lyrics{}, lyrics.ErrNotFound
	}
	return l, nil
}

// start reports whether the source may be asked for the track id: it isn't
// being asked for it already. done tells that it answered.
func (s *pluginLyrics) start(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asking[id] {
		return false
	}
	if s.asking == nil {
		s.asking = map[string]bool{}
	}
	s.asking[id] = true
	return true
}

func (s *pluginLyrics) done(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.asking, id)
}

// pluginLyricsDown is a plugin's source of lyrics failing to answer, or
// taking too long to: lyrics.ErrUnavailable.
type pluginLyricsDown struct {
	source string
	err    error
}

func (e pluginLyricsDown) Error() string {
	return "lyrics: " + e.source + ", a plugin's source, isn't answering: " + e.err.Error()
}
func (e pluginLyricsDown) Unwrap() error        { return e.err }
func (e pluginLyricsDown) Is(target error) bool { return target == lyrics.ErrUnavailable }

// lyricsPlugins are the sources of lyrics plugins add, in the order they
// came. Its methods are safe for concurrent use; the zero value has none.
type lyricsPlugins struct {
	mu      sync.Mutex
	sources []*pluginLyrics
}

// add adds s, in place of a source of its key.
func (p *lyricsPlugins) add(s *pluginLyrics) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sources = slices.DeleteFunc(p.sources, func(o *pluginLyrics) bool { return o.Key() == s.Key() })
	p.sources = append(p.sources, s)
}

// remove takes s away, and reports whether it was there.
func (p *lyricsPlugins) remove(s *pluginLyrics) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.Index(p.sources, s)
	if i < 0 {
		return false
	}
	p.sources = slices.Delete(p.sources, i, i+1)
	return true
}

// get returns the source of key.
func (p *lyricsPlugins) get(key string) (*pluginLyrics, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.sources {
		if s.Key() == key {
			return s, true
		}
	}
	return nil, false
}

// keys returns the keys of the sources, in the order they came.
func (p *lyricsPlugins) keys() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	keys := make([]string, len(p.sources))
	for i, s := range p.sources {
		keys[i] = s.Key()
	}
	return keys
}
