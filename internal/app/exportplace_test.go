package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/downloads"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// downloadedForExport is an app whose downloads hold tracks, done.
func downloadedForExport(t *testing.T, tracks []media.Track) *App {
	t.Helper()
	a, _ := localApp(t)
	data, err := os.ReadFile(filepath.Join("..", "..", "webm", "testdata", "stereo-cues-front.webm"))
	if err != nil {
		t.Fatal(err)
	}
	a.downloads = downloads.Open(filepath.Join(t.TempDir(), "downloads"), downloads.Options{Fetcher: webmFetcher{data}})
	t.Cleanup(a.downloads.Close)
	a.downloads.Add(tracks, "best")
	a.downloads.Start()
	// Each download asks YouTube 3 s after the one before, and a busy
	// runner takes a while for each: as withDownloads waits.
	for deadline := time.Now().Add(time.Duration(len(tracks)) * 20 * time.Second); a.downloads.Status().Tracks < len(tracks); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the downloads didn't finish: %+v", a.downloads.Status())
		}
	}
	return a
}

// relative are the paths of files under dir.
func relative(t *testing.T, dir string, paths []string) []string {
	t.Helper()
	var out []string
	for _, p := range paths {
		r, err := filepath.Rel(dir, p)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(r))
	}
	return out
}

// TestExportByAlbum lays the copies out by artist and album (#550), as
// Jellyfin reads them, with what the album's page tells, and keeps the
// copies made before as they are when the tracks are exported again; the
// end says how many were there.
func TestExportByAlbum(t *testing.T) {
	tracks := []media.Track{
		{ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "Slow Ferry", Artists: []media.Ref{{Name: "Tam Reed"}},
			Album: &media.Ref{ID: "yt:al-harbour", Name: "Harbour Lights"}},
		{ID: "yt:bbbbbbbbbbb", Source: media.SourceYouTube, Title: "Tin Roof Rain", Artists: []media.Ref{{Name: "Ola Brine"}, {Name: "Tam Reed"}},
			Album: &media.Ref{ID: "yt:al-roof", Name: "Rooftops"}},
	}
	a := downloadedForExport(t, tracks)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.ExportLayout = settings.ExportByAlbum }); err != nil {
		t.Fatal(err)
	}
	d := &Downloads{a}
	dir := t.TempDir()
	o := ExportOptions{Album: func(_ context.Context, id string) (media.Album, error) {
		if id != "yt:al-harbour" {
			return media.Album{}, context.DeadlineExceeded
		}
		return media.Album{ID: id, Artists: []media.Ref{{Name: "Various Artists"}},
			Tracks: []media.Track{{ID: "yt:zzzzzzzzzzz", Title: "Paper Lanterns"}, {ID: "yt:yyyyyyyyyyy"}, tracks[0]}}, nil
	}}
	res := d.Export(context.Background(), tracks, dir, o)
	want := []string{"Various Artists/Harbour Lights/03 - Slow Ferry.opus", "Ola Brine/Rooftops/Tin Roof Rain.opus"}
	if got := relative(t, dir, res.Files); !slices.Equal(got, want) || len(res.Failed) > 0 {
		t.Fatalf("exported %q, want %q; failed %+v", got, want, res.Failed)
	}

	// Of the length the copies play, the same tracks are there already.
	f, err := os.Open(res.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	length, err := audio.Probe(f)
	f.Close()
	if err != nil || length <= 0 {
		t.Fatalf("the copy plays %v: %v", length, err)
	}
	for i := range tracks {
		tracks[i].DurationMs = int((length + time.Second) / time.Millisecond)
	}
	again := d.Export(context.Background(), tracks, dir, o)
	if len(again.Files) > 0 || !slices.Equal(relative(t, dir, again.There), want) {
		t.Errorf("exported again %q, there %q", relative(t, dir, again.Files), relative(t, dir, again.There))
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "Various Artists", "Harbour Lights"))
	if len(entries) != 1 {
		t.Errorf("the album's folder holds %d files", len(entries))
	}

	// Another track of the very name, of another length, gets a copy of
	// its own.
	tracks[0].DurationMs += 10000
	other := d.Export(context.Background(), tracks[:1], dir, o)
	if got := relative(t, dir, other.Files); !slices.Equal(got, []string{"Various Artists/Harbour Lights/03 - Slow Ferry (2).opus"}) {
		t.Errorf("another track of that name went to %q", got)
	}
}

// TestExportByPlaylist puts the copies in a folder of the playlist the
// export started on, and in the folder chosen without one.
func TestExportByPlaylist(t *testing.T) {
	tracks := []media.Track{{ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "Slow Ferry", Artists: []media.Ref{{Name: "Tam Reed"}}}}
	a := downloadedForExport(t, tracks)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.ExportLayout = settings.ExportByPlaylist }); err != nil {
		t.Fatal(err)
	}
	d := &Downloads{a}
	dir := t.TempDir()
	res := d.Export(context.Background(), tracks, dir, ExportOptions{Playlist: "Road trip: 2026"})
	if got := relative(t, dir, res.Files); !slices.Equal(got, []string{"Road trip- 2026/Tam Reed - Slow Ferry.opus"}) {
		t.Errorf("exported from a playlist to %q", got)
	}
	res = d.Export(context.Background(), tracks, dir, ExportOptions{})
	if got := relative(t, dir, res.Files); !slices.Equal(got, []string{"Tam Reed - Slow Ferry.opus"}) {
		t.Errorf("exported from elsewhere to %q", got)
	}
}

// TestExportStopped ends an export the user stopped before its next
// track, and tells how many it left.
func TestExportStopped(t *testing.T) {
	tracks := []media.Track{
		{ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "One", Artists: []media.Ref{{Name: "Tam Reed"}}},
		{ID: "yt:bbbbbbbbbbb", Source: media.SourceYouTube, Title: "Two", Artists: []media.Ref{{Name: "Tam Reed"}}},
		{ID: "yt:ccccccccccc", Source: media.SourceYouTube, Title: "Three", Artists: []media.Ref{{Name: "Tam Reed"}}},
	}
	a := downloadedForExport(t, tracks)
	stop := false
	res := (&Downloads{a}).Export(context.Background(), tracks, t.TempDir(), ExportOptions{
		Progress: func(done, _ int) { stop = done == 1 },
		Stopped:  func() bool { return stop },
	})
	if len(res.Files) != 1 || res.Left != 2 || len(res.Failed) > 0 {
		t.Errorf("stopped after one: %d written, %d left, %+v failed", len(res.Files), res.Left, res.Failed)
	}
}

// TestExportOneFolder puts the copies in the folder itself, named "Artist -
// Title", whatever Export layout asks, when the export asks for one
// folder, as a phone's does, whose picker saves files, not folders
// (#1379).
func TestExportOneFolder(t *testing.T) {
	tracks := []media.Track{
		{ID: "yt:aaaaaaaaaaa", Source: media.SourceYouTube, Title: "Slow Ferry", Artists: []media.Ref{{Name: "Tam Reed"}},
			Album: &media.Ref{ID: "yt:al-harbour", Name: "Harbour Lights"}},
	}
	a := downloadedForExport(t, tracks)
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) { s.ExportLayout = settings.ExportByAlbum }); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	res := (&Downloads{a}).Export(context.Background(), tracks, dir, ExportOptions{OneFolder: true,
		Album: func(_ context.Context, id string) (media.Album, error) {
			return media.Album{ID: id, Artists: []media.Ref{{Name: "Various Artists"}}, Tracks: tracks}, nil
		}})
	if got, want := relative(t, dir, res.Files), []string{"Tam Reed - Slow Ferry.opus"}; !slices.Equal(got, want) || len(res.Failed) > 0 {
		t.Fatalf("exported %q, want %q; failed %+v", got, want, res.Failed)
	}
}
