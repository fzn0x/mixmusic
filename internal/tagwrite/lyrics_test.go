package tagwrite

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/tags"
	"github.com/fzn0x/mixmusic/lyrics"
)

// syncedSong is synchronized lyrics of lines with words, a blank line and
// text that ISO-8859-1 doesn't hold.
func syncedSong() *lyrics.Lyrics {
	return &lyrics.Lyrics{Synced: true, Source: "LRCLIB", Lines: []lyrics.Line{
		{TimeMs: 1500, Text: "Paper lanterns", Words: []lyrics.Word{{Text: "Paper", StartMs: 1500, EndMs: 2000}, {Text: "lanterns", StartMs: 2000, EndMs: 2500}}},
		{TimeMs: 3500, Text: ""},
		{TimeMs: 61230, Text: "灯の海 over the bay"},
		{TimeMs: 90000, Text: "Café lights"},
	}}
}

// plainSong is lyrics without times.
func plainSong() *lyrics.Lyrics {
	return &lyrics.Lyrics{Source: "LRCLIB", Lines: []lyrics.Line{{Text: "Paper kites"}, {Text: ""}, {Text: "Over the river"}}}
}

// sameLines checks that text, as a tag holds lyrics, reads as the lines of
// want: with their times when synced, else as plain.
func sameLines(t *testing.T, where, text string, want *lyrics.Lyrics) {
	t.Helper()
	got, ok := lyrics.FromText(text, "tag")
	if !ok {
		t.Fatalf("%s: %q holds no lyrics", where, text)
	}
	if got.Synced != want.Synced || len(got.Lines) != len(want.Lines) {
		t.Fatalf("%s: read back %v with %d lines, want %v with %d: %q", where, got.Synced, len(got.Lines), want.Synced, len(want.Lines), text)
	}
	for i, line := range want.Lines {
		if got.Lines[i].Text != line.Text || want.Synced && got.Lines[i].TimeMs != line.TimeMs {
			t.Errorf("%s: line %d reads %+v, want %q at %d ms", where, i, got.Lines[i], line.Text, line.TimeMs)
		}
		if len(got.Lines[i].Words) > 0 {
			t.Errorf("%s: line %d holds the times of its words", where, i)
		}
	}
}

// lyricsCases are the files the lyrics are written to, as the test of each
// format reads them back: where the lyrics come back, as USLT and SYLT
// frames hold them, or as LRC in one text.
type lyricsCase struct {
	name, ext string
	file      func(t *testing.T) []byte
	// frames is set for ID3v2 tags: the plain text comes back as Lyrics,
	// the synchronized lines as SyncedLyrics. Else the one text holds them.
	frames bool
}

func lyricsCases() []lyricsCase {
	old := func(version byte) func(*testing.T) []byte {
		return func(t *testing.T) []byte {
			if version == 3 {
				return mp3File(id3Of(3, frame3("TIT2", append([]byte{0}, "Old Title"...)),
					frame3("USLT", append([]byte{0}, "eng\x00\x00old words"...))), 30, true)
			}
			return mp3File(id3Tag4(textFrame4("TIT2", "Old Title")), 30, true)
		}
	}
	return []lyricsCase{
		{"MP3 ID3v2.4", ".mp3", old(4), true},
		{"MP3 ID3v2.3", ".mp3", old(3), true},
		{"M4A", ".m4a", func(t *testing.T) []byte { return fixture(t, "../../mp4/testdata/faststart.m4a") }, false},
		{"M4A, moov last", ".m4a", func(t *testing.T) []byte { return fixture(t, "../../mp4/testdata/progressive.m4a") }, false},
		{"Ogg Opus", ".opus", func(t *testing.T) []byte { return fixture(t, "../../ogg/testdata/tone.opus") }, false},
		{"Ogg Vorbis", ".ogg", func(t *testing.T) []byte { return fixture(t, "../../ogg/testdata/tone.ogg") }, false},
		{"FLAC", ".flac", func(t *testing.T) []byte {
			return flacFile(t, [][2]string{{"TITLE", "Old"}, {"LYRICS", "old words"}, {"UNSYNCEDLYRICS", "older words"}}, 4096)
		}, false},
	}
}

// TestLyricsWritten writes synchronized lyrics to a file of each format,
// and reads them back as the format holds them: with their times, and as
// plain text where the format has a field for it; then plain lyrics, which
// take their place as unsynchronized; then none, which take them away.
func TestLyricsWritten(t *testing.T) {
	for _, c := range lyricsCases() {
		t.Run(c.name, func(t *testing.T) {
			data := c.file(t)
			path := save(t, "song"+c.ext, data)
			before := readTags(t, path)

			synced := syncedSong()
			write(t, path, Tags{Lyrics: synced}, Lyrics)
			got := readTags(t, path)
			if got.Title != before.Title {
				t.Errorf("the title went from %q to %q", before.Title, got.Title)
			}
			if c.frames {
				sameLines(t, "SYLT", got.SyncedLyrics, synced)
				un := synced.Untimed()
				sameLines(t, "USLT", got.Lyrics, &un)
			} else {
				sameLines(t, "the comment", got.Lyrics, synced)
				if got.SyncedLyrics != "" {
					t.Errorf("synchronized lyrics %q beside the text", got.SyncedLyrics)
				}
			}
			if strings.Contains(got.Lyrics+got.SyncedLyrics, "old words") {
				t.Error("the old lyrics stayed")
			}

			// Writing the other fields leaves them.
			write(t, path, Tags{Title: "Renamed"}, All&^Cover&^Artists&^Album&^AlbumArtists&^Track&^Disc&^Year&^Genre&^ISRC)
			if kept := readTags(t, path); kept.Title != "Renamed" || kept.Lyrics != got.Lyrics || kept.SyncedLyrics != got.SyncedLyrics {
				t.Errorf("a write of the title changed the lyrics")
			}
			write(t, path, song(t), All)
			if kept := readTags(t, path); kept.Lyrics != got.Lyrics || kept.SyncedLyrics != got.SyncedLyrics {
				t.Errorf("a write of All changed the lyrics")
			}

			plain := plainSong()
			write(t, path, Tags{Lyrics: plain}, Lyrics)
			got = readTags(t, path)
			sameLines(t, "plain", got.Lyrics, plain)
			if got.SyncedLyrics != "" {
				t.Errorf("synchronized lyrics %q stayed beside plain ones", got.SyncedLyrics)
			}

			for _, none := range []*lyrics.Lyrics{nil, {Instrumental: true}, {Lines: []lyrics.Line{{Text: "  "}}}} {
				write(t, path, Tags{Lyrics: syncedSong()}, Lyrics)
				write(t, path, Tags{Lyrics: none}, Lyrics)
				if got = readTags(t, path); got.Lyrics != "" || got.SyncedLyrics != "" {
					t.Errorf("lyrics of none left %q and %q", got.Lyrics, got.SyncedLyrics)
				}
			}
		})
	}
}

// TestLyricsHold writes no times of words, nor a translation, and no
// breaks of lines.
func TestLyricsHold(t *testing.T) {
	l := syncedSong()
	l.Lines[0].Text = "Paper\nlanterns\x00"
	l.Translation = &lyrics.Translation{To: "en", Lines: []lyrics.TranslatedLine{{Text: "a"}, {Text: "b"}, {Text: "c"}, {Text: "d"}}}
	for _, name := range []string{"song.m4a", "song.opus"} {
		file := "../../mp4/testdata/faststart.m4a"
		if strings.HasSuffix(name, ".opus") {
			file = "../../ogg/testdata/tone.opus"
		}
		path := save(t, name, fixture(t, file))
		write(t, path, Tags{Lyrics: l}, Lyrics)
		got := readTags(t, path).Lyrics
		if strings.ContainsAny(got, "<>\x00") || strings.Contains(got, "---") || !strings.Contains(got, "[00:01.50]Paper lanterns\n") {
			t.Errorf("%s holds %q", name, got)
		}
	}
}

// TestLyricsRemuxCuts writes the lyrics into an Ogg Opus copy made of a
// WebM file that leaves stretches out: the lines in a stretch are left
// out, and the times after it move earlier by its length.
func TestLyricsRemuxCuts(t *testing.T) {
	var packets [][]byte
	for i := range 500 { // 10 s
		packets = append(packets, opusPacket(i, 1, 120+i%40))
	}
	file, _ := webmFile(t, "A_OPUS", packets, 0)
	l := &lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{
		{TimeMs: 500, Text: "one"}, {TimeMs: 2500, Text: "two"}, {TimeMs: 4500, Text: "three"}, {TimeMs: 8000, Text: "four"},
	}}
	var out bytes.Buffer
	err := RemuxWebMWith(&out, bytes.NewReader(file), Tags{Title: "Cut", Lyrics: l}, Title|Lyrics, Remux{
		Leave: func(time.Duration) []Cut { return []Cut{{2 * time.Second, 3 * time.Second}} }})
	if err != nil {
		t.Fatal(err)
	}
	got, err := readTagsOf(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := &lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{TimeMs: 500, Text: "one"}, {TimeMs: 3500, Text: "three"}, {TimeMs: 7000, Text: "four"}}}
	sameLines(t, "the cut copy", got.Lyrics, want)
	if l.Lines[1].Text != "two" || len(l.Lines) != 4 {
		t.Error("the lyrics given were changed")
	}

	out.Reset()
	if err := RemuxWebM(&out, bytes.NewReader(file), Tags{Title: "Whole", Lyrics: l}, Title|Lyrics); err != nil {
		t.Fatal(err)
	}
	if got, err = readTagsOf(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	sameLines(t, "the whole copy", got.Lyrics, l)
}

// readTagsOf reads the tags of a file held in memory.
func readTagsOf(b []byte) (tags.Tags, error) { return tags.Read(bytes.NewReader(b)) }
