package main

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
)

// TestExportedToast tells as an export ends how many tracks were
// exported, there already and failed (#550), when some were there, none
// was exported or it was stopped, with a way to the files.
func TestExportedToast(t *testing.T) {
	s, _ := newKeptShell(t, exportTracks...)
	dir := t.TempDir()
	for _, c := range []struct {
		name string
		res  app.ExportResult
		want string
	}{
		{"all written", app.ExportResult{Files: []string{"a", "b"}}, "Exported 2 tracks to " + dir},
		{"some failed", app.ExportResult{Files: []string{"a"}, Failed: []app.ExportFailure{{Track: exportTracks[1]}}},
			"Exported 1 of 2 tracks to " + dir},
		{"some there", app.ExportResult{Files: []string{"a"}, There: []string{"b"}},
			"Export to " + dir + " done: 1 exported, 1 already there, 0 failed"},
		{"none written", app.ExportResult{Failed: []app.ExportFailure{{Track: exportTracks[0]}, {Track: exportTracks[1]}}},
			"Export to " + dir + " done: 0 exported, 0 already there, 2 failed"},
		{"stopped", app.ExportResult{Files: []string{"a"}, Left: 1},
			"Export to " + dir + " stopped: 1 exported, 0 already there, 0 failed"},
	} {
		s.keyedToasts = nil
		s.exported("export-1", exportTracks, dir, c.res)
		if len(s.keyedToasts) != 1 || s.keyedToasts[0].Title != c.want || s.keyedToasts[0].ID != "export-1" {
			t.Errorf("%s: told %+v, want %q", c.name, s.keyedToasts, c.want)
			continue
		}
		if shows := s.keyedToasts[0].Action != ""; shows != (len(c.res.Files)+len(c.res.There) > 0) {
			t.Errorf("%s: show offered %v", c.name, shows)
		}
	}
}

// TestExportPlaylist names the playlist whose page shows, for the layout
// by playlist, once it came, and no other page.
func TestExportPlaylist(t *testing.T) {
	s, tt, _, _ := exportShell(t)
	if got := s.exportPlaylist(); got != "" {
		t.Errorf("the downloads' page named %q", got)
	}
	s.loads["playlist:pl-road"] = &loaded[media.Playlist]{done: true, value: media.Playlist{ID: "pl-road", Title: "Road trip",
		Source: media.SourceYouTube, Tracks: exportTracks}}
	show(s, tt, playlistPath("pl-road"))
	until(t, s, tt, "the playlist", func() bool { return tt.HasText(exportTracks[0].Title) })
	if got := s.exportPlaylist(); got != "Road trip" {
		t.Errorf("the playlist's page named %q", got)
	}
}
