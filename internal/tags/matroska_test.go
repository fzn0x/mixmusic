package tags

import (
	"encoding/binary"
	"slices"
	"testing"
)

// ebml is an element of EBML: its ID, its size on 8 bytes, its data.
func ebml(id uint32, data ...[]byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, id)
	for len(b) > 1 && b[0] == 0 {
		b = b[1:]
	}
	d := slices.Concat(data...)
	size := binary.BigEndian.AppendUint64(nil, uint64(len(d)))
	size[0] = 0x01 // the length marker of an 8-byte size
	return slices.Concat(b, size, d)
}

// mkTag is a Tag of the TargetTypeValue level, 0 for none, of a chapter
// when chapter is set, of SimpleTags of names and values in turn.
func mkTag(level byte, chapter bool, pairs ...string) []byte {
	var targets []byte
	if level > 0 {
		targets = ebml(0x68CA, []byte{level})
	}
	if chapter {
		targets = append(targets, ebml(0x63C4, []byte{9})...)
	}
	children := [][]byte{ebml(0x63C0, targets)}
	for i := 0; i < len(pairs); i += 2 {
		children = append(children, ebml(0x67C8, ebml(0x45A3, []byte(pairs[i])), ebml(0x4487, []byte(pairs[i+1]))))
	}
	return ebml(0x7373, children...)
}

// mka is a Matroska file of an Opus track, whose Info has the title
// title, and of the Tags of tags.
func mka(title string, tags ...[]byte) []byte {
	head := ebml(0x1A45DFA3, ebml(0x4282, []byte("matroska")))
	info := ebml(0x1549A966, ebml(0x2AD7B1, []byte{0x0F, 0x42, 0x40}))
	if title != "" {
		info = ebml(0x1549A966, ebml(0x2AD7B1, []byte{0x0F, 0x42, 0x40}), ebml(0x7BA9, []byte(title)))
	}
	track := ebml(0x1654AE6B, ebml(0xAE, ebml(0xD7, []byte{1}), ebml(0x83, []byte{2}), ebml(0x86, []byte("A_OPUS"))))
	return slices.Concat(head, ebml(0x18538067, info, track, ebml(0x1254C367, tags...)))
}

// TestMatroska reads the Tags of a Matroska file: those of the whole
// file, as ffmpeg writes them, an album's, and a set's, but not a
// chapter's, nor a movement's.
func TestMatroska(t *testing.T) {
	got := read(t, mka("The Info's title",
		mkTag(20, false, "TITLE", "A movement", "ARTIST", "Nobody"),
		mkTag(50, false, "TITLE", "Café Nights", "ARTIST", "Various Artists", "DATE_RELEASED", "1999", "PART_NUMBER", "7"),
		mkTag(0, false, "TITLE", "Lanterns", "ARTIST", "Ada Field", "PART_NUMBER", "3/12", "DATE_RELEASED", "2021-05-01",
			"GENRE", "Dream Pop", "ISRC", "QZES82100001", "LYRICS", "la la\nla", "ITUNESADVISORY", "1"),
		mkTag(60, false, "PART_NUMBER", "2", "TITLE", "A box set"),
		mkTag(0, true, "TITLE", "Chapter one", "ARTIST", "Nobody"),
	))
	lyrics := got.Lyrics
	got.Lyrics, got.lyricsRank = "", 0
	check(t, got, Tags{Title: "Lanterns", Artists: []string{"Ada Field"}, Album: "Café Nights", AlbumArtists: []string{"Various Artists"},
		Track: 3, Disc: 2, Year: 2021, Genre: "Dream Pop", ISRC: "QZES82100001", Explicit: true})
	if lyrics != "la la\nla\n" && lyrics != "la la\nla" {
		t.Errorf("lyrics %q", lyrics)
	}

	// A track's tags, as the specification has them, whose artist is the
	// album's; ffmpeg's title, in the Info.
	check(t, read(t, mka("", mkTag(30, false, "TITLE", "Lanterns"), mkTag(50, false, "TITLE", "Café Nights", "ARTIST", "The Band"))),
		Tags{Title: "Lanterns", Artists: []string{"The Band"}, Album: "Café Nights", AlbumArtists: []string{"The Band"}})
	check(t, read(t, mka("Lanterns", mkTag(0, false, "ARTIST", "Ada Field"))), Tags{Title: "Lanterns", Artists: []string{"Ada Field"}})
}
