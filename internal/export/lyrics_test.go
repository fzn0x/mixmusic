package export

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/tagwrite"
	"github.com/fzn0x/mixmusic/lyrics"
)

// songLyrics are synchronized lyrics of a song of three seconds, whose
// first line's words are timed.
func songLyrics() *lyrics.Lyrics {
	return &lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
		{TimeMs: 200, Text: "Paper lanterns", Words: []lyrics.Word{{Text: "Paper", StartMs: 200, EndMs: 600}, {Text: "lanterns", StartMs: 600, EndMs: 900}}},
		{TimeMs: 2000, Text: "Over the bay"},
		{TimeMs: 2600, Text: "Home"},
	}}
}

// TestWriteLyrics puts the lyrics in the tags of the copy of a download
// of Opus and of an M4A copy, and in a .lrc file beside each when asked,
// with the words' times alone there; the file of a copy that was there
// stays, as one that is there already; a file on this computer gets none.
func TestWriteLyrics(t *testing.T) {
	dir := t.TempDir()
	src := testdata(t, "webm/testdata/stereo-cues-front.webm")
	tr := Track{Path: src, Artists: []string{"Ola Brine"}, Title: "Paper Lanterns",
		Tags: tagwrite.Tags{Title: "Paper Lanterns", Artists: []string{"Ola Brine"}, Lyrics: songLyrics()},
	}

	// Without the switch, the tags alone.
	p, err := Write(dir, tr)
	if err != nil {
		t.Fatal(err)
	}
	sameLRC(t, readBack(t, p).Lyrics, "[00:00.20]Paper lanterns\n[00:02.00]Over the bay\n[00:02.60]Home")
	if _, err := os.Stat(filepath.Join(dir, "Ola Brine - Paper Lanterns.lrc")); err == nil {
		t.Error("an .lrc file was written without being asked")
	}

	// With it, a file beside the copy, of its name, numbered as it is.
	tr.LRC = true
	c, err := Put(dir, tr)
	if err != nil || c.LRCErr != nil {
		t.Fatal(err, c.LRCErr)
	}
	if want := filepath.Join(dir, "Ola Brine - Paper Lanterns (2).lrc"); c.LRC != want {
		t.Errorf("the .lrc file is %s, want %s", c.LRC, want)
	}
	got, _ := os.ReadFile(c.LRC)
	sameLRC(t, string(got), "[00:00.20]<00:00.20>Paper <00:00.60>lanterns\n[00:02.00]Over the bay\n[00:02.60]Home\n")

	// The stretches left out leave the lyrics too, in both.
	tr.Leave = func(time.Duration) []tagwrite.Cut { return []tagwrite.Cut{{From: 0, To: time.Second}} }
	tr.Title, tr.Tags.Title = "Cut", "Cut"
	tr.Artists, tr.Tags.Artists = nil, nil
	if c, err = Put(dir, tr); err != nil || c.LRCErr != nil {
		t.Fatal(err, c.LRCErr)
	}
	sameLRC(t, readBack(t, c.Path).Lyrics, "[00:01.00]Over the bay\n[00:01.60]Home")
	got, _ = os.ReadFile(c.LRC)
	sameLRC(t, string(got), "[00:01.00]Over the bay\n[00:01.60]Home\n")
	// The copy made is the one that was there, now.
	tr.Length, tr.Probe = 3008*time.Millisecond, func(io.ReadSeeker) (time.Duration, error) { return 2008 * time.Millisecond, nil }

	// A copy that was there is left as it is, its .lrc file written when
	// it has none, and one that's there left alone.
	if c, err = Put(dir, tr); err != nil || !c.There || c.LRC != "" {
		t.Errorf("a copy made before: %+v, %v", c, err)
	}
	if err := os.Remove(filepath.Join(dir, "Cut.lrc")); err != nil {
		t.Fatal(err)
	}
	if c, err = Put(dir, tr); err != nil || !c.There || filepath.Base(c.LRC) != "Cut.lrc" {
		t.Errorf("a copy made before, its file gone: %+v, %v", c, err)
	}
	got, _ = os.ReadFile(c.LRC)
	sameLRC(t, string(got), "[00:01.00]Over the bay\n[00:01.60]Home\n")

	// An M4A copy, with plain lyrics: unsynchronized in its tags and its file.
	m4a := filepath.Join(t.TempDir(), "x.m4a")
	data, err := os.ReadFile(testdata(t, "mp4/testdata/dash.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m4a, data, 0o644); err != nil {
		t.Fatal(err)
	}
	plain := lyrics.Plain("Paper kites\n\nOver the river", "LRCLIB")
	c, err = Put(dir, Track{Path: m4a, Artists: []string{"Tam Reed"}, Title: "Kites", LRC: true,
		Tags: tagwrite.Tags{Title: "Kites", Lyrics: &plain}})
	if err != nil || c.LRCErr != nil {
		t.Fatal(err, c.LRCErr)
	}
	sameLRC(t, readBack(t, c.Path).Lyrics, "Paper kites\n\nOver the river")
	got, _ = os.ReadFile(c.LRC)
	sameLRC(t, string(got), "Paper kites\n\nOver the river\n")
	if readBack(t, c.Path).SyncedLyrics != "" {
		t.Error("plain lyrics went in as synchronized")
	}

	// An .lrc file of the name already there stays as it is.
	mine := filepath.Join(dir, "Tam Reed - Mine.lrc")
	if err := os.WriteFile(mine, []byte("[00:01.00]mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = Put(dir, Track{Path: m4a, Artists: []string{"Tam Reed"}, Title: "Mine", LRC: true, Tags: tagwrite.Tags{Lyrics: &plain}})
	if err != nil || c.LRC != "" {
		t.Errorf("over an .lrc file of the user's: %+v, %v", c, err)
	}
	if got, _ = os.ReadFile(mine); string(got) != "[00:01.00]mine\n" {
		t.Errorf("their file reads %q", got)
	}

	// A file on this computer goes as it is, with none.
	local := testdata(t, "ogg/testdata/tone.opus")
	c, err = Put(dir, Track{Path: local, Artists: []string{"Tam Reed"}, Title: "Tone", AsIs: true, LRC: true,
		Tags: tagwrite.Tags{Lyrics: &plain}})
	if err != nil || c.LRC != "" || readBack(t, c.Path).Lyrics != "" {
		t.Errorf("a file on this computer: %+v, %v", c, err)
	}
	// And a copy of lyrics with no words has none.
	none := lyrics.Lyrics{Instrumental: true}
	if c, err = Put(dir, Track{Path: m4a, Title: "Quiet", LRC: true, Tags: tagwrite.Tags{Lyrics: &none}}); err != nil || c.LRC != "" {
		t.Errorf("an instrumental: %+v, %v", c, err)
	}
}

// sameLRC checks the text of lyrics, as a tag or a file holds them.
func sameLRC(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the lyrics read %q, want %q", got, want)
	}
}
