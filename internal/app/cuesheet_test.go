package app

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/locales"
)

// toneSheet is the cue sheet of the album sheetApp writes.
const toneSheet = `REM DATE 1999
REM GENRE Folk
PERFORMER "Orin Vale"
TITLE "Long Shore"
FILE "Long Shore.wav" WAVE
  TRACK 01 AUDIO
    TITLE "Slack Water"
    INDEX 01 00:00:00
  TRACK 02 AUDIO
    TITLE "Spring Tide"
    PERFORMER "Ada Fenn"
    INDEX 01 00:02:00
  TRACK 03 AUDIO
    TITLE "Neap Tide"
    INDEX 01 00:04:00
`

// toneLevels are how loud each track of toneSheet is, in dBFS: each lasts
// 2 s, and the last ends with a second of silence.
var toneLevels = []float64{-12, -30, -20}

// sheetApp is localApp with an album kept as one WAV file too, of the
// tracks of toneSheet beside it, scanned. It returns the file.
func sheetApp(t *testing.T) (*App, string) {
	t.Helper()
	a, music := localApp(t)
	path := filepath.Join(music, "Shore", "Long Shore.wav")
	sineWAV(t, path, 2, 0, 6)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pcm, second := b[44:], 44100*4
	for i := 0; i < len(pcm); i += 2 {
		gain := math.Pow(10, toneLevels[i/(2*second)]/20)
		if i >= 5*second {
			gain = 0
		}
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
		binary.LittleEndian.PutUint16(pcm[i:], uint16(int16(math.Round(v*gain))))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(music, "Shore", "Long Shore.cue"), []byte(toneSheet), 0o644); err != nil {
		t.Fatal(err)
	}
	scanned(t, a)
	return a, path
}

// sheetTrack is the track n of the cue sheet of the file at path.
func sheetTrack(t *testing.T, a *App, path string, n int) media.Track {
	t.Helper()
	tr, ok := a.localFiles.PartTrack(localfiles.PartID(path, n))
	if !ok {
		t.Fatalf("no track %d of %s", n, filepath.Base(path))
	}
	return tr
}

// TestSheetTracksPlay plays each track of a cue sheet from its own part of
// the file, whose audio alone the engine gets, and measures.
func TestSheetTracksPlay(t *testing.T) {
	a, path := sheetApp(t)
	if n := len((&LocalFiles{a}).Tracks()); n != 5 {
		t.Fatalf("%d tracks, want the two files and the sheet's three", n)
	}
	for i, level := range toneLevels {
		tr := sheetTrack(t, a, path, i+1)
		src, err := (&Player{a}).Prepare(context.Background(), tr)
		if err != nil || src.Mode != PlaybackStream || !src.Cached || src.Track.ID != tr.ID {
			t.Fatalf("track %d: Prepare = %+v, %v", i+1, src, err)
		}
		if !a.playsOffline(tr) {
			t.Errorf("track %d doesn't play offline", i+1)
		}
		f, err := a.openNative(context.Background(), src.URL, func() bool { return false })
		if err != nil {
			t.Fatal(err)
		}
		from, to := f.(audio.Parted).Part()
		if want := time.Duration(i) * 2 * time.Second; from != want || to != 0 && to != want+2*time.Second || to == 0 && i != 2 {
			t.Errorf("track %d plays %v to %v", i+1, from, to)
		}
		m, err := measureAudio(context.Background(), f, nil)
		f.Close()
		if err != nil || math.Abs(20*math.Log10(m.Peak)-level) > 0.1 {
			t.Errorf("track %d peaks at %.1f dBFS, %v; want %.1f", i+1, 20*math.Log10(m.Peak), err, level)
		}
		shared, err := a.songAudio(context.Background(), tr)
		if err != nil {
			t.Fatal(err)
		}
		if m, err := measureAudio(context.Background(), shared, nil); err != nil || math.Abs(20*math.Log10(m.Peak)-level) > 0.1 {
			t.Errorf("a shared video's audio of track %d: %+v, %v", i+1, m, err)
		}
		shared.Close()
	}
}

// TestSheetTrackGone fails a track of a cue sheet whose file is gone, or
// whose sheet lists it no more, as one whose file is gone.
func TestSheetTrackGone(t *testing.T) {
	a, path := sheetApp(t)
	third, p := sheetTrack(t, a, path, 3), &Player{a}
	src, err := p.Prepare(context.Background(), third)
	if err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(filepath.Dir(path), "Long Shore.cue")
	if err := os.WriteFile(sheet, []byte(toneSheet[:len(toneSheet)-len("  TRACK 03 AUDIO\n    TITLE \"Neap Tide\"\n    INDEX 01 00:04:00\n")]), 0o644); err != nil {
		t.Fatal(err)
	}
	scanned(t, a)
	if _, err := p.Prepare(context.Background(), third); !errors.Is(err, errFileMissing) {
		t.Errorf("a track the sheet lists no more: %v", err)
	}
	if _, err := a.openNative(context.Background(), src.URL, func() bool { return false }); !errors.Is(err, errFileMissing) {
		t.Errorf("the engine opens it: %v", err)
	}
	first := sheetTrack(t, a, path, 1)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Prepare(context.Background(), first); !errors.Is(err, errFileMissing) {
		t.Errorf("a track of a file gone: %v", err)
	}
	if !(&LocalFiles{a}).Missing(first.ID) {
		t.Error("the track of a file gone isn't missing")
	}
}

// TestSheetTrackMixes measures the ends of a track of a cue sheet in its
// own time, apart from the file's other tracks, for a mix between songs.
func TestSheetTrackMixes(t *testing.T) {
	a, path := sheetApp(t)
	s := playerServices{a}
	measure := func(n int, part automix.Part) automix.Edge {
		t.Helper()
		u := fileURLOf(localfiles.PartID(path, n))
		e, err := s.Measure(context.Background(), player.Source{Mode: player.ModeStream, URL: u}, u, part)
		if err != nil {
			t.Fatalf("track %d: %v", n, err)
		}
		if kept, ok := s.Measured(player.Source{Mode: player.ModeStream, URL: u}, u, part); !ok || kept.Sound.Truncate(time.Millisecond) != e.Sound.Truncate(time.Millisecond) {
			t.Errorf("track %d: kept %+v, %v; measured %+v", n, kept, ok, e)
		}
		return e
	}
	if e := measure(1, automix.End); (e.Sound - 2*time.Second).Abs() > 100*time.Millisecond {
		t.Errorf("the first track's sound ends at %v, want its end at 2 s", e.Sound)
	}
	if e := measure(3, automix.End); (e.Sound - time.Second).Abs() > 100*time.Millisecond {
		t.Errorf("the last track's sound ends at %v, want 1 s, before its silence", e.Sound)
	}
	if e := measure(2, automix.Start); e.Sound > 50*time.Millisecond {
		t.Errorf("the second track's sound starts at %v", e.Sound)
	}
	if _, err := a.mixKeyOf(fileURLOf(localfiles.PartID(path, 9))); err == nil {
		t.Error("a track the sheet doesn't list has a key")
	}
}

// TestSheetTrackInfo tells a track of a cue sheet's own length and tags,
// and its whole file's size and bitrate.
func TestSheetTrackInfo(t *testing.T) {
	a, path := sheetApp(t)
	info := infoOf(t, a, sheetTrack(t, a, path, 2), nil)
	f := info.File
	if f == nil || f.Path != path || f.Problem != "" || f.Format.Codec != "PCM" || f.Format.Duration != 2*time.Second || f.Whole != 6*time.Second {
		t.Fatalf("the file: %+v", f)
	}
	if got := f.Bitrate(); math.Abs(got-1411.2) > 1 {
		t.Errorf("%.1f kbit/s, want the WAV file's 1411.2", got)
	}
	if g := f.Tags; g == nil || g.Title != "Spring Tide" || g.Album != "Long Shore" || g.Track != 2 || g.Year != 1999 || g.Genre != "Folk" ||
		len(g.Artists) != 1 || g.Artists[0] != "Ada Fenn" || len(g.AlbumArtists) != 1 || g.AlbumArtists[0] != "Orin Vale" {
		t.Errorf("the tags: %+v", g)
	}
}

// TestSheetGenre tells the genre of the file of a track whose sheet tells
// none.
func TestSheetGenre(t *testing.T) {
	a, music := localApp(t)
	path := filepath.Join(music, "Shore", "Long Shore.wav")
	sineWAV(t, path, 2, 0, 6)
	if err := os.WriteFile(strings.TrimSuffix(path, ".wav")+".cue", []byte(strings.Replace(toneSheet, "REM GENRE Folk\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	scanned(t, a)
	read := func(kind FileKind, path string, _ bool) *TrackFile {
		return &TrackFile{Kind: kind, Path: path, Tags: &tags.Tags{Title: "Whole", Genre: "Jazz"}}
	}
	if f := a.partFile(path, 2, read); f.Tags == nil || f.Tags.Title != "Spring Tide" || f.Tags.Genre != "Jazz" {
		t.Errorf("the tags: %+v", f.Tags)
	}
}

// TestSheetTracksStay casts and exports no track of a cue sheet: its file
// is the whole album.
func TestSheetTracksStay(t *testing.T) {
	a, path := sheetApp(t)
	tr := sheetTrack(t, a, path, 1)
	if (&Downloads{a}).Exportable(tr) {
		t.Error("a track of a sheet exports")
	}
	_, native, _ := media.ParseID(tr.ID)
	_, _, err := castFile(native, fileURLOf(tr.ID), nil, "TV", func(castFormat) string { return "audio/wav" }, nil)
	if !errors.Is(err, errLocalCast) || ErrorWords(err) != locales.CastSheetTrack() {
		t.Errorf("cast: %q, %v", ErrorWords(err), err)
	}
	if u, ok := a.castFileAhead(tr); ok {
		t.Errorf("cast ahead from %s", u)
	}
}

// TestSheetTracksInLists keeps a track of a cue sheet in a mix after a
// restart, and in a mix exported and imported back.
func TestSheetTracksInLists(t *testing.T) {
	a, path := sheetApp(t)
	tr := sheetTrack(t, a, path, 2)
	mix, err := a.library.CreatePlaylist("Tides", "", []media.Track{tr})
	if err != nil {
		t.Fatal(err)
	}
	im := (&Collection{a}).Imports()
	im.UseServices(ImportServices{Search: &fakeImportYT{fail: errors.New("no network in this test")}})
	for _, ext := range []string{".json", ".csv"} {
		list := filepath.Join(t.TempDir(), "list"+ext)
		if err := im.Export(list, im.Library()); err != nil {
			t.Fatal(err)
		}
		if _, err := im.Open([]string{list}); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		untilStep(t, im, ImportReview)
		var rows []ImportRow
		for _, l := range im.Lists() {
			rows = append(rows, l.Rows...)
		}
		if len(rows) != 1 || rows[0].Track == nil || rows[0].Track.ID != tr.ID || rows[0].Track.Title != "Spring Tide" || rows[0].State != ImportSure {
			t.Errorf("%s: read back as %+v", ext, rows)
		}
		im.Cancel()
	}

	opts := a.opts
	a.Close()
	b, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	_, native, _ := media.ParseID(mix.ID)
	kept, err := b.library.Playlist(native)
	if err != nil || len(kept.Tracks) != 1 || kept.Tracks[0].ID != tr.ID {
		t.Fatalf("the mix after a restart: %+v, %v", kept, err)
	}
	for _, when := range []string{"before a scan", "after one"} {
		src, err := (&Player{b}).Prepare(context.Background(), kept.Tracks[0])
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		f, err := b.openNative(context.Background(), src.URL, func() bool { return false })
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if from, to := f.(audio.Parted).Part(); from != 2*time.Second || to != 4*time.Second {
			t.Errorf("%s it plays %v to %v", when, from, to)
		}
		f.(io.Closer).Close()
		scanned(t, b)
	}
}

// TestOpenSheetAlbum opens a file of an album from the system as the
// tracks of its cue sheet.
func TestOpenSheetAlbum(t *testing.T) {
	a, path := sheetApp(t)
	o := (&LocalFiles{a}).Open([]string{path})
	if len(o.Tracks) != 3 || o.Files != 1 || o.Skipped != 0 || o.Tracks[2].Title != "Neap Tide" {
		t.Errorf("opened %+v", o)
	}
}
