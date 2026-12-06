package tags

import "encoding/binary"

// The text chunks of an AIFF file the tags take: its name, and its
// author. Its annotations (ANNO) and copyright ("(c) ") name no field of
// the tags.
var aiffItems = map[string]string{"NAME": "title", "AUTH": "artist"}

// aiff reads the chunks of an AIFF or AIFF-C file, whose sizes are
// big-endian: an ID3v2 tag in an "ID3 " chunk, as iTunes and ffmpeg
// write, and its NAME and AUTH chunks, for what the tag leaves out.
func (f *file) aiff(t *Tags) error {
	at := int64(12)
	type text struct{ key, value string }
	var items []text
	for range 256 {
		var h [8]byte
		if _, err := f.readAt(at, h[:]); err != nil {
			break
		}
		size := int64(binary.BigEndian.Uint32(h[4:]))
		switch id := string(h[:4]); id {
		case "ID3 ", "id3 ":
			if _, err := f.id3v2(at+8, t); err != nil {
				return err
			}
		case "NAME", "AUTH":
			b, err := f.bytesAt(at+8, size, maxText)
			if err != nil {
				return err
			}
			for len(b) > 0 && b[len(b)-1] == 0 {
				b = b[:len(b)-1]
			}
			items = append(items, text{aiffItems[id], utf8OrLatin1(b)})
		}
		at += 8 + size + size&1
		if at >= f.size {
			break
		}
	}
	for _, it := range items {
		t.set(it.key, it.value)
	}
	return nil
}
