package settings

import (
	"slices"
	"strings"
)

// The sources of lyrics, by the keys LyricsSources names them by.
const (
	// LyricsBetterLyrics is Better Lyrics, for lyrics timed word by word.
	LyricsBetterLyrics = "betterlyrics"
	// LyricsUnison is Unison, the crowdsourced database of lyrics.
	LyricsUnison = "unison"
	// LyricsLrcRed is lrc.red, serving word- and line-synced TTML lyrics by ISRC.
	LyricsLrcRed = "lrcred"
	// LyricsSpotify is Spotify's own lyrics via a Spotify web session (sp_dc).
	LyricsSpotify = "spotify"
	// LyricsLRCLIB is LRCLIB, the open database of synced lyrics.
	LyricsLRCLIB = "lrclib"
	// LyricsQQMusic is QQ Music, serving synced lyrics and embedded translations.
	LyricsQQMusic = "qqmusic"
	// LyricsYouTubeMusic is YouTube Music's own lyrics.
	LyricsYouTubeMusic = "youtube"
	// LyricsCaptions is the captions of the video that plays, on YouTube.
	LyricsCaptions = "captions"
	// LyricsYouTubePage is plain lyrics found in YouTube video
	// descriptions and top comments.
	LyricsYouTubePage = "youtubepage"
)

// LyricsSourceKeys are the sources of lyrics in their own order, which a
// new install asks them in, every one on. A source a later version adds
// goes after the one it follows here.
var LyricsSourceKeys = []string{
	LyricsBetterLyrics,
	LyricsUnison,
	LyricsLrcRed,
	LyricsSpotify,
	LyricsLRCLIB,
	LyricsQQMusic,
	LyricsYouTubeMusic,
	LyricsCaptions,
	LyricsYouTubePage,
}

// PluginLyricsKey is the key of a source of lyrics a plugin adds (#636),
// by its plugin's ID and its own: the two joined by a dot, as
// "my-plugin.archive", as a plugin's commands are named. MixMusic's own
// keys have no dot.
func PluginLyricsKey(plugin, id string) string { return plugin + "." + id }

// IsPluginLyricsKey reports whether key names a source of lyrics a plugin
// adds.
func IsPluginLyricsKey(key string) bool { return strings.Contains(key, ".") }

// LyricsSource is a source of lyrics, where the user put it.
type LyricsSource struct {
	// Key names the source, one of LyricsSourceKeys, a plugin's
	// (PluginLyricsKey), or a later version's, which this one keeps but
	// doesn't ask.
	Key string `json:"key"`
	// Off keeps the source from being asked, until the user turns it on.
	Off bool `json:"off,omitempty"`
}

// These bound what LyricsSources holds: how many sources, and how long a
// key may be, in bytes: a plugin's source's, its plugin's ID and its own,
// of 64 bytes each, with the dot between.
const (
	maxLyricsSources = 32
	maxLyricsKey     = 129
)

// ArrangeKey is the key the source moves by, in Settings.
func (s LyricsSource) ArrangeKey() string { return s.Key }

// SourceOrder returns the sources of lyrics this version knows, each once,
// in the order the user put them, and whether each is off. Those
// LyricsSources doesn't name take their place after the one before them
// in LyricsSourceKeys, or first. One source is always on: the first, when
// the user switched every one off.
func (l Lyrics) SourceOrder() []LyricsSource { return l.SourceOrderWith(nil) }

// SourceOrderWith returns the sources of lyrics as SourceOrder does, with
// those plugins add now, by their keys in added (PluginLyricsKey): each
// where the user put it, else after all the others, on, in the order of
// added. LyricsSources keeps the place of a plugin's source while its
// plugin is off, and it takes that place again once its plugin adds it.
func (l Lyrics) SourceOrderWith(added []string) []LyricsSource {
	at := func(order []LyricsSource, key string) int {
		return slices.IndexFunc(order, func(s LyricsSource) bool { return s.Key == key })
	}
	known := func(key string) bool { return slices.Contains(LyricsSourceKeys, key) || slices.Contains(added, key) }
	order := make([]LyricsSource, 0, len(LyricsSourceKeys)+len(added))
	for _, s := range l.LyricsSources {
		if known(s.Key) && at(order, s.Key) < 0 {
			order = append(order, s)
		}
	}
	for i, key := range LyricsSourceKeys {
		if at(order, key) >= 0 {
			continue
		}
		after := 0
		if i > 0 {
			after = at(order, LyricsSourceKeys[i-1]) + 1
		}
		order = slices.Insert(order, after, LyricsSource{Key: key})
	}
	for _, key := range added {
		if at(order, key) < 0 {
			order = append(order, LyricsSource{Key: key})
		}
	}
	if !slices.ContainsFunc(order, func(s LyricsSource) bool { return !s.Off }) {
		order[0].Off = false
	}
	return order
}

// Arranged returns order, the sources as the user arranged them in
// Settings, which lists those of SourceOrderWith, with those LyricsSources
// names that order leaves out, as a plugin's source while its plugin is
// off: each after the one it followed in LyricsSources, or first, so that
// it keeps its place.
func (l Lyrics) Arranged(order []LyricsSource) []LyricsSource {
	at := func(order []LyricsSource, key string) int {
		return slices.IndexFunc(order, func(s LyricsSource) bool { return s.Key == key })
	}
	out := slices.Clone(order)
	for i, s := range l.LyricsSources {
		if at(out, s.Key) >= 0 {
			continue
		}
		after := 0
		if i > 0 {
			after = at(out, l.LyricsSources[i-1].Key) + 1
		}
		out = slices.Insert(out, after, s)
	}
	return out
}

// cleanSources is sources with each named once, by a key of its own,
// without those past maxLyricsSources.
func cleanSources(sources []LyricsSource) []LyricsSource {
	out := make([]LyricsSource, 0, len(sources))
	for _, s := range sources {
		if s.Key == "" || len(s.Key) > maxLyricsKey || len(out) == maxLyricsSources ||
			slices.ContainsFunc(out, func(o LyricsSource) bool { return o.Key == s.Key }) {
			continue
		}
		out = append(out, s)
	}
	return out
}
