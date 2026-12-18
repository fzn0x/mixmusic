package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/lyrics"
)

// TestExportLyrics carries the lyrics kept with a download in its copy's
// tags, with their times when synced, and writes a .lrc file beside it
// only when the setting asks. Lyrics of a source that asks a credit stay
// out, in the tags and the file, and a song without kept lyrics is
// exported as before (#679).
func TestExportLyrics(t *testing.T) {
	a, _ := localApp(t)
	free := exportTracks[0]
	credit := exportTracks[1]
	none := media.Track{ID: "yt:bbbbbbbbbbb", Source: media.SourceYouTube, Title: "Quiet Pier", Artists: []media.Ref{{Name: "Ola Brine"}}}
	withDownloads(t, a, matches{"sp:tin": {ID: "yt:ccccccccccc", Source: media.SourceYouTube, Title: "Tin Roof Rain"}}, free, credit, none)

	lrclib := lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
		{TimeMs: 500, Text: "Slow ferry", Words: []lyrics.Word{{Text: "Slow", StartMs: 500, EndMs: 900}, {Text: "ferry", StartMs: 900, EndMs: 1400}}},
		{TimeMs: 2000, Text: "Over the harbour"},
	}}
	unison := lrclib
	unison.Source, unison.SourceURL, unison.By = "Unison", "https://unison.example/", "a submitter"
	if !a.keepLyrics(free, "aaaaaaaaaaa", &lrclib) || !a.keepLyrics(credit, "ccccccccccc", &unison) {
		t.Fatal("the lyrics weren't kept")
	}

	d := &Downloads{a}
	export := func() ExportResult {
		dir := t.TempDir()
		res := d.Export(context.Background(), []media.Track{free, credit, none}, dir, ExportOptions{})
		if len(res.Failed) > 0 || len(res.Files) != 3 {
			t.Fatalf("exported %v, failed %+v", res.Files, res.Failed)
		}
		return res
	}

	res := export()
	got := readTagsOf(t, res.Files[0])
	if got.Lyrics != "[00:00.50]Slow ferry\n[00:02.00]Over the harbour" || got.SyncedLyrics != "" {
		t.Errorf("the copy's lyrics read %q and %q", got.Lyrics, got.SyncedLyrics)
	}
	for i, name := range map[int]string{1: "the song of a source that asks a credit", 2: "the song without lyrics"} {
		if got := readTagsOf(t, res.Files[i]); got.Lyrics != "" || got.SyncedLyrics != "" {
			t.Errorf("%s carries %q", name, got.Lyrics)
		}
	}
	for _, p := range res.Files {
		if _, err := os.Stat(strings.TrimSuffix(p, filepath.Ext(p)) + ".lrc"); err == nil {
			t.Errorf("an .lrc file beside %s without the setting", filepath.Base(p))
		}
	}

	a.settings.Update(func(st *settings.Settings) error { st.ExportLRC = true; return nil })
	res = export()
	lrc, err := os.ReadFile(strings.TrimSuffix(res.Files[0], filepath.Ext(res.Files[0])) + ".lrc")
	if err != nil {
		t.Fatal(err)
	}
	if want := "[00:00.50]<00:00.50>Slow <00:00.90>ferry\n[00:02.00]Over the harbour\n"; string(lrc) != want {
		t.Errorf("the .lrc file reads %q, want %q", lrc, want)
	}
	// The result names it, for a phone's export to hand to the picker
	// (#1379).
	if want := []string{strings.TrimSuffix(res.Files[0], filepath.Ext(res.Files[0])) + ".lrc"}; !slices.Equal(res.LRC, want) {
		t.Errorf("the result names the .lrc files %q, want %q", res.LRC, want)
	}
	for _, p := range res.Files[1:] {
		if _, err := os.Stat(strings.TrimSuffix(p, filepath.Ext(p)) + ".lrc"); err == nil {
			t.Errorf("an .lrc file beside %s, which has no lyrics to give", filepath.Base(p))
		}
	}
}
