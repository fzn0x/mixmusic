package media

import "strings"

// The sources of music plugins add (#918): a plugin's search, albums,
// artists, playlists and the audio of its tracks, from a service
// MixMusic's own code leaves out, with the user's own keys. Their items
// carry their source in their IDs as MixMusic's own do, so that they go
// wherever a track goes, the queue, mixes, likes and the history, and
// come back to the source that gave them.

// PluginSource is the source of music the plugin whose ID is plugin adds
// as id, one of its sources: "<plugin>.<id>", as "hifi.music". It is the
// prefix of the IDs of its items too, as "hifi.music:1234", which no
// source of MixMusic's own has: those have no dot.
func PluginSource(plugin, id string) Source { return Source(plugin + "." + id) }

// Plugin returns the ID of the plugin that adds s, and the source's own
// among the plugin's sources: false for a source of MixMusic's own.
func (s Source) Plugin() (plugin, id string, ok bool) {
	plugin, id, ok = strings.Cut(string(s), ".")
	if !ok || !pluginName(plugin) || !pluginName(id) {
		return "", "", false
	}
	return plugin, id, true
}

// FromPlugin reports whether a plugin adds s.
func (s Source) FromPlugin() bool {
	_, _, ok := s.Plugin()
	return ok
}

// pluginName reports whether name may be the ID of a plugin, or of one of
// its sources: lowercase letters, digits and dashes, from a letter or a
// digit, 64 at most, as plugins' IDs are.
func pluginName(name string) bool {
	if name == "" || len(name) > 64 || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}
