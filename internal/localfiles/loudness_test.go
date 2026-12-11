package localfiles

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/loudness"
	"github.com/fzn0x/mixmusic/internal/tags"
)

// gainTags reads a test file as fakeTags does, and the loudness its tags
// tell after "#": "#replaygain=<track>,<album>" or "#r128=...", in LUFS,
// either left empty when the tags don't tell it.
func gainTags(r io.ReadSeeker) (tags.Tags, error) {
	t, err := fakeTags(r)
	if err != nil {
		return t, err
	}
	r.Seek(0, io.SeekStart)
	b, _ := io.ReadAll(r)
	_, g, ok := strings.Cut(string(b), "#")
	if !ok {
		return t, nil
	}
	kind, values, _ := strings.Cut(g, "=")
	track, album, _ := strings.Cut(values, ",")
	t.Gain = &tags.Gain{Kind: tags.GainKind(kind)}
	if v, err := strconv.ParseFloat(track, 64); err == nil {
		t.Gain.Track, t.Gain.HasTrack, t.Gain.TrackPeak = v, true, 0.9
	}
	if v, err := strconv.ParseFloat(album, 64); err == nil {
		t.Gain.Album, t.Gain.HasAlbum, t.Gain.AlbumPeak = v, true, 0.95
	}
	return t, nil
}

// measureOfSine is the measure of 10 s of a 1 kHz sine at a peak level,
// in dBFS, in stereo, as the loudness meter takes it.
func measureOfSine(t *testing.T, dbfs float64) Measure {
	t.Helper()
	m, err := loudness.New(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	a := math.Pow(10, dbfs/20)
	pcm := make([]float32, 2*48000*10)
	for n := range len(pcm) / 2 {
		v := float32(a * math.Sin(2*math.Pi*1000*float64(n)/48000))
		pcm[2*n], pcm[2*n+1] = v, v
	}
	m.Write(pcm)
	lufs, _ := m.Integrated()
	return Measure{LUFS: lufs, Peak: m.TruePeak(), Blocks: m.Blocks().Encode()}
}

// near reports whether a and b are within a hundredth of an LU.
func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// TestLoudnessOfTags tells how loud a file is as its tags tell: of its
// track and its album, as ReplayGain's or R128's, or its album's alone.
func TestLoudnessOfTags(t *testing.T) {
	ti := newIndex(t)
	ti.readTags = gainTags
	rg := ti.write(t, "Kites/01.flac", "Paper Lanterns|Juno Reyes|Kites||1#replaygain=-11.46,-10.79", time.Hour)
	opus := ti.write(t, "Kites/02.opus", "Kites|Juno Reyes|Kites||2#r128=-15,", time.Hour)
	album := ti.write(t, "Kites/03.mp3", "Wind|Juno Reyes|Kites||3#replaygain=,-10.79", time.Hour)
	none := ti.write(t, "Kites/04.mp3", "Calm|Juno Reyes|Kites||4", time.Hour)
	ti.scan(t)
	if l, ok := ti.Loudness(rg); !ok || l.From != FromReplayGain || !near(l.Track, -11.46) || l.Peak != 0.9 ||
		!l.HasAlbum || !near(l.Album, -10.79) || l.AlbumPeak != 0.95 {
		t.Errorf("of ReplayGain's tags: %+v, %v", l, ok)
	}
	// The album's loudness of R128 tags that don't tell it isn't known,
	// as a file of the album has none.
	if l, ok := ti.Loudness(opus); !ok || l.From != FromR128 || !near(l.Track, -15) || l.HasAlbum {
		t.Errorf("of R128's tags: %+v, %v", l, ok)
	}
	if l, ok := ti.Loudness(album); !ok || !near(l.Track, -10.79) || !near(l.Album, -10.79) {
		t.Errorf("of its album's alone: %+v, %v", l, ok)
	}
	if l, ok := ti.Loudness(none); ok {
		t.Errorf("of no tags: %+v", l)
	}
	if got := ti.Unmeasured(); !slices.Equal(got, []string{none}) {
		t.Errorf("unmeasured: %q", got)
	}
}

// TestMeasures keeps the measures of files, tells their album's loudness
// once all its files are measured, measures a changed file again, and
// keeps them in local-loudness.json, beside the index, but those of
// files gone.
func TestMeasures(t *testing.T) {
	ti := newIndex(t)
	ti.readTags = gainTags
	b2 := ti.write(t, "Bay/02.mp3", "Low Water|The Harbour Lights|Bay||2", time.Hour)
	b1 := ti.write(t, "Bay/01.mp3", "Slow Tide|The Harbour Lights|Bay||1", time.Hour)
	single := ti.write(t, "single.mp3", "Lone|Mira Holt", time.Hour)
	ti.scan(t)
	// An album at a time, in its order.
	if got := ti.Unmeasured(); !slices.Equal(got, []string{b1, b2, single}) && !slices.Equal(got, []string{single, b1, b2}) {
		t.Fatalf("unmeasured: %q", got)
	}
	keep := func(path string, m Measure) bool {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return ti.KeepMeasure(path, info.Size(), info.ModTime().UnixNano(), m)
	}
	loud, quiet := measureOfSine(t, -14), measureOfSine(t, -24)
	if !keep(b1, loud) {
		t.Fatal("the measure of a file wasn't kept")
	}
	if l, ok := ti.Loudness(b1); !ok || l.From != FromMeasure || !near(l.Track, -14) || l.HasAlbum {
		t.Errorf("measured, its album's not yet: %+v, %v", l, ok)
	}
	keep(b2, quiet)
	want, _ := loudness.Album(mustHistogram(t, loud.Blocks), mustHistogram(t, quiet.Blocks))
	if l, ok := ti.Loudness(b2); !ok || !near(l.Track, -24) || !l.HasAlbum || !near(l.Album, want) || !near(l.AlbumPeak, loud.Peak) {
		t.Errorf("its album measured: %+v, %v; want the album at %.3f", l, ok, want)
	}
	if got := ti.Unmeasured(); !slices.Equal(got, []string{single}) {
		t.Errorf("unmeasured: %q", got)
	}
	// Measured silent, it has no loudness, and isn't measured again.
	keep(single, Measure{Silent: true})
	if l, ok := ti.Loudness(single); ok {
		t.Errorf("silent: %+v", l)
	}
	if got := ti.Unmeasured(); len(got) != 0 {
		t.Errorf("unmeasured: %q", got)
	}
	// A measure of a file as it no longer is isn't kept.
	if ti.KeepMeasure(b1, 1, 2, loud) {
		t.Error("a measure of a file of another size was kept")
	}

	// Kept beside the index, they're there once it opens again; those of
	// files gone go.
	if err := os.Remove(single); err != nil {
		t.Fatal(err)
	}
	ti.scan(t)
	ti.FlushMeasures()
	b, err := os.ReadFile(filepath.Join(filepath.Dir(ti.dir), "local-loudness.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedLoudness
	if err := json.Unmarshal(b, &saved); err != nil || saved.Version != loudnessVersion || len(saved.Files) != 2 {
		t.Errorf("local-loudness.json: %s", b)
	}
	ti.Index = ti.open(t, filepath.Join(filepath.Dir(ti.dir), "local-files.json"), filepath.Join(t.TempDir(), "art"))
	ti.readTags = gainTags
	if l, ok := ti.Loudness(b1); !ok || !near(l.Track, -14) || !l.HasAlbum {
		t.Errorf("opened again: %+v, %v", l, ok)
	}

	// A file changed is measured again, and its album isn't known
	// meanwhile.
	ti.write(t, "Bay/02.mp3", "Low Water|The Harbour Lights|Bay||2|a longer file", 0)
	ti.scan(t)
	if got := ti.Unmeasured(); !slices.Equal(got, []string{b2}) {
		t.Errorf("unmeasured once changed: %q", got)
	}
	if l, ok := ti.Loudness(b1); !ok || l.HasAlbum {
		t.Errorf("its album, a file of which changed: %+v, %v", l, ok)
	}
}

func mustHistogram(t *testing.T, s string) loudness.Histogram {
	t.Helper()
	h, err := loudness.DecodeHistogram(s)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestLoudnessReadAgain reads the files of an index kept before it read
// the tags of loudness again.
func TestLoudnessReadAgain(t *testing.T) {
	ti := newIndex(t)
	ti.readTags = gainTags
	p := ti.write(t, "Kites/01.flac", "Paper Lanterns|Juno Reyes|Kites||1#replaygain=-11.46,", time.Hour)
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "local-files.json")
	old, _ := json.Marshal(map[string]any{"version": 3, "files": []map[string]any{
		{"path": p, "size": info.Size(), "modified": info.ModTime().UnixNano(), "title": "Paper Lanterns"}}})
	if err := os.WriteFile(path, old, 0o644); err != nil {
		t.Fatal(err)
	}
	ti.Index = ti.open(t, path, filepath.Join(t.TempDir(), "art"))
	ti.readTags = gainTags
	if n := ti.scan(t); n != 1 {
		t.Errorf("read %d files of an index of version 3", n)
	}
	if l, ok := ti.Loudness(p); !ok || !near(l.Track, -11.46) {
		t.Errorf("read again: %+v, %v", l, ok)
	}
}
