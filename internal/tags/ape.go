package tags

import (
	"bytes"
	"encoding/binary"
)

// The APEv2 tag some MP3 files hold at their end, before an ID3v1 tag,
// where MP3Gain writes ReplayGain's gains (#923): only those are taken,
// as the file's ID3 tags tell the rest.

// maxAPE bounds the bytes of an APEv2 tag read.
const maxAPE = 1 << 20

// ape reads the items of loudness of the APEv2 tag at the end of the
// file, or before its ID3v1 tag: its footer, "APETAGEX", tells its
// version, its size from its first item to the footer's end, and how many
// items it holds; each item is the size of its value, its flags, its key
// up to a NUL, and its value, text in UTF-8 when its flags say so.
func (f *file) ape(t *Tags) error {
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
	if version != 1000 && version != 2000 || size < 32 || size > end || size > maxAPE {
		return nil
	}
	b, err := f.bytesAt(end-size, size-32, maxAPE)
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
		key, value := string(b[:k]), b[k+1:k+1+int(n)]
		b = b[k+1+int(n):]
		// Bits 1 and 2 of the flags tell what the value is: 0 for text.
		if version == 1000 || flags>>1&3 == 0 {
			t.setGain(key, string(bytes.TrimRight(value, "\x00")))
		}
	}
	return nil
}
