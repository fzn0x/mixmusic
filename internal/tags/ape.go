package tags

import (
	"bytes"
	"encoding/binary"
	"strings"
)

// The APEv2 tag, at the end of a file, before its ID3v1 tag: the tag of
// Monkey's Audio files, whose song and cover it tells (#1929). Some MP3
// files hold one too, where MP3Gain writes ReplayGain's gains (#923): only
// those are taken of it, as the file's ID3 tags tell the rest.

// maxAPE bounds the bytes of an APEv2 tag read of an MP3 file.
const maxAPE = 1 << 20

// apeKeys are the keys of APEv2's items whose names differ from those of
// Vorbis comments, in upper case, with the fields they tell.
var apeKeys = map[string]string{"ALBUM ARTIST": "albumartist", "TRACK": "track", "DISC": "disc", "MEDIA": "disc", "YEAR": "year"}

// monkeys reads the tags of a Monkey's Audio file: its APEv2 tag, and then
// what only its ID3 tags tell, when it has an ID3v2 tag before it, as
// tagged tells, or an ID3v1 tag after it.
func (f *file) monkeys(t *Tags, tagged bool) error {
	err := f.apeItems(maxTag, func(key string, binary bool, value []byte) {
		key = strings.ToUpper(key)
		if binary {
			// A cover is its file's name, up to a NUL, and its image.
			if kind, ok := strings.CutPrefix(key, "COVER ART ("); ok {
				if _, image, ok := bytes.Cut(value, []byte{0}); ok {
					t.setPicture(&Picture{Data: image, front: kind == "FRONT)"})
				}
			}
			return
		}
		// The text of the first version of the tag isn't UTF-8.
		values := strings.Split(utf8OrLatin1(value), "\x00")
		switch {
		case apeKeys[key] != "":
			t.set(apeKeys[key], values...)
		case vorbisKeys[key] != "":
			t.set(vorbisKeys[key], values...)
		case advisoryKeys[key]:
			t.setAdvisory(key, values...)
		case isLyricsKey(key):
			t.setLyrics(key, values...)
		default:
			t.setGain(key, values...)
		}
	})
	if err == nil && tagged {
		_, err = f.id3v2(0, t)
	}
	if err == nil {
		err = f.id3v1(t)
	}
	return err
}

// ape reads the items of loudness of an MP3 file's APEv2 tag.
func (f *file) ape(t *Tags) error {
	return f.apeItems(maxAPE, func(key string, binary bool, value []byte) {
		if !binary {
			t.setGain(key, string(bytes.TrimRight(value, "\x00")))
		}
	})
}

// apeItems gives item each item of the APEv2 tag at the end of the file, or
// before its ID3v1 tag, of up to limit bytes: its footer, "APETAGEX", tells
// its version, its size from its first item to the footer's end, and how
// many items it holds; each item is the size of its value, its flags, its
// key up to a NUL, and its value, text in UTF-8, or bytes when its flags
// say so.
func (f *file) apeItems(limit int64, item func(key string, binary bool, value []byte)) error {
	end := f.size
	var v1 [3]byte
	if f.size >= 128 {
		if _, err := f.readAt(f.size-128, v1[:]); err == nil && string(v1[:]) == "TAG" {
			end -= 128
		}
	}
	if end < 32 {
		return nil
	}
	var foot [32]byte
	if _, err := f.readAt(end-32, foot[:]); err != nil {
		return nil
	}
	if string(foot[:8]) != "APETAGEX" {
		return nil
	}
	version := binary.LittleEndian.Uint32(foot[8:])
	size := int64(binary.LittleEndian.Uint32(foot[12:]))
	count := binary.LittleEndian.Uint32(foot[16:])
	if version != 1000 && version != 2000 || size < 32 || size > end || size > limit {
		return nil
	}
	b, err := f.bytesAt(end-size, size-32, limit)
	if err != nil {
		return err
	}
	for ; count > 0 && len(b) >= 9; count-- {
		n := int64(binary.LittleEndian.Uint32(b))
		flags := binary.LittleEndian.Uint32(b[4:])
		b = b[8:]
		k := bytes.IndexByte(b, 0)
		if k < 0 || n > int64(len(b)-k-1) {
			return nil
		}
		// Bits 1 and 2 of the flags tell what the value is: 0 for text.
		item(string(b[:k]), version != 1000 && flags>>1&3 != 0, b[k+1:k+1+int(n)])
		b = b[k+1+int(n):]
	}
	return nil
}
