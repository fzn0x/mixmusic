package media

import (
	"errors"
	"testing"
)

// TestPluginSourceIDs gives the items of a source a plugin adds IDs of
// their own prefix, the plugin's and the source's, which read back to
// that source, kept apart from MixMusic's own.
func TestPluginSourceIDs(t *testing.T) {
	source := PluginSource("hifi", "music")
	if source != "hifi.music" {
		t.Fatalf("PluginSource = %q", source)
	}
	if plugin, id, ok := source.Plugin(); !ok || plugin != "hifi" || id != "music" {
		t.Errorf("Plugin() = %q, %q, %v", plugin, id, ok)
	}
	id := ID(source, "album:12/3")
	if id != "hifi.music:album:12/3" {
		t.Errorf("ID = %q", id)
	}
	if got, native, err := ParseID(id); err != nil || got != source || native != "album:12/3" {
		t.Errorf("ParseID(%q) = %q, %q, %v", id, got, native, err)
	}
	for _, s := range []Source{SourceYouTube, SourceSpotify, SourceLocal, SourceFile, SourceServer, "", "hifi", ".music", "hifi.",
		"Hifi.music", "-hifi.music", "hifi.mu.sic", "hifi.mu_sic"} {
		if s.FromPlugin() {
			t.Errorf("%q is taken for a plugin's source", s)
		}
	}
	for _, bad := range []string{"hifi.music:", "hifi:1", "HIFI.music:1", "hi fi.music:1"} {
		if _, _, err := ParseID(bad); !errors.Is(err, ErrBadID) {
			t.Errorf("ParseID(%q) = %v, want ErrBadID", bad, err)
		}
	}
	if Owned(source) {
		t.Error("a plugin's source is taken for the user's own music")
	}
}
