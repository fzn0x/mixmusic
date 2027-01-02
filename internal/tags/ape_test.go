package tags

import (
	"bytes"
	"reflect"
	"testing"
)

// apeBytes is an item of an APEv2 tag of bytes, as a cover is.
func apeBytes(key string, value []byte) []byte {
	return cat(le32(len(value)), le32(1<<1), []byte(key), []byte{0}, value)
}

// TestMonkeysAudio reads the APEv2 tag of a Monkey's Audio file: every
// field it tells, of keys of any case, several artists between NULs, and
// the front cover before the back one. What only an ID3 tag tells, before
// the file or after it, fills the rest.
func TestMonkeysAudio(t *testing.T) {
	jpeg, png := []byte("\xFF\xD8\xFFa jpeg"), []byte("\x89PNG\r\n\x1a\na png")
	head := cat([]byte("MAC \x96\x0F\x00\x00"), make([]byte, 200))
	tag := apeTag(apeItem("Title", "Бумажные змеи"), apeItem("ARTIST", "Mira Holt\x00Juno Reyes"), apeItem("Album", "Kites"),
		apeItem("Album Artist", "Various"), apeItem("Track", "3/12"), apeItem("Disc", "2/2"), apeItem("Year", "1999-05-01"),
		apeItem("Genre", "Ambient"), apeItem("ISRC", "QZES52012345"), apeItem("Lyrics", "Over the bay\r\nAgain"),
		apeItem("REPLAYGAIN_TRACK_GAIN", "-6.54 dB"), apeItem("ITUNESADVISORY", "1"),
		apeBytes("Cover Art (Back)", cat([]byte("back.jpg\x00"), jpeg)), apeBytes("Cover Art (Front)", cat([]byte("front.png\x00"), png)))
	want := Tags{Title: "Бумажные змеи", Artists: []string{"Mira Holt", "Juno Reyes"}, Album: "Kites", AlbumArtists: []string{"Various"},
		Track: 3, Disc: 2, Year: 1999, Genre: "Ambient", ISRC: "QZES52012345", Explicit: true, Lyrics: "Over the bay\nAgain",
		lyricsRank: rankPlain, Picture: &Picture{MIME: "image/png", Data: png, front: true},
		Gain: &Gain{Kind: ReplayGain, Track: -11.46, HasTrack: true}}
	before := id3(4, 0, cat(frame4("TIT2", 0, append([]byte{3}, "An older title"...)), frame4("TCON", 0, append([]byte{3}, "Rock"...))))
	for name, b := range map[string][]byte{
		"alone":              cat(head, tag),
		"before ID3v1":       cat(head, tag, id3v1("an old t", "an old a", "an old b", "2001", 9)),
		"after an ID3v2 tag": cat(before, head, tag),
	} {
		got, err := Read(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !gainNear(got.Gain, *want.Gain) {
			t.Errorf("%s: gain %+v", name, got.Gain)
		}
		got.Gain = want.Gain
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n%+v, want\n%+v", name, got, want)
		}
	}
	got, err := Read(bytes.NewReader(cat(before, head, apeTag(apeItem("Artist", "Mira Holt")), id3v1("t", "a", "Kites", "2001", 9))))
	if err != nil || got.Title != "An older title" || got.Genre != "Rock" || got.Artists[0] != "Mira Holt" || got.Album != "Kites" || got.Year != 2001 {
		t.Errorf("of three tags: %+v, %v", got, err)
	}
	older := apeTag(apeItem("Artist", "Mot\xF6rhead"))
	copy(older[len(older)-24:], le32(1000))
	if got, err := Read(bytes.NewReader(cat(head, older))); err != nil || len(got.Artists) != 1 || got.Artists[0] != "Motörhead" {
		t.Errorf("of a tag of the first version: %+v, %v", got, err)
	}
	if got, err := Read(bytes.NewReader(head)); err != nil || !reflect.DeepEqual(got, Tags{}) {
		t.Errorf("without a tag: %+v, %v", got, err)
	}
}

// TestMP3KeepsItsAPETagForLoudness takes only how loud an MP3 file is from
// its APEv2 tag, as before: its ID3 tags tell the rest.
func TestMP3KeepsItsAPETagForLoudness(t *testing.T) {
	mp3 := cat([]byte{0xFF, 0xFB, 0x90, 0}, make([]byte, 400))
	got, err := Read(bytes.NewReader(cat(mp3, apeTag(apeItem("Title", "x"), apeItem("REPLAYGAIN_TRACK_GAIN", "-6.54 dB")))))
	if err != nil || got.Title != "" || got.Gain == nil {
		t.Errorf("%+v, %v", got, err)
	}
}
