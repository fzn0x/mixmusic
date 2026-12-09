package audio

import (
	"bufio"
	"io"

	"github.com/fzn0x/mixmusic/aac"
)

// The first frame of a file after its ID3v2 tag, where something else
// comes between them (#1116): zero padding outside the size the tag tells,
// as some taggers write, a second tag, as a file tagged twice has, or
// junk. Players look for the first frame there, and so does MixMusic,
// rather than take the file for AAC: a syncword counts only where the
// header of the next frame follows the frame it starts, as a syncword in
// junk seldom has.

const (
	// maxGap bounds the bytes that are no tag a file passes over after its
	// tag to its first frame.
	maxGap = 64 << 10
	// maxTags bounds the tags after the first that it passes over.
	maxTags = 8
)

// firstFrame finds where the audio of a file starts from at, the end of
// its ID3v2 tag: an MP3 frame or an ADTS frame there, or past a gap of
// other tags and at most maxGap bytes, and whether it's MP3's or ADTS's.
// ok is false where it finds none.
func firstFrame(src io.ReadSeeker, at int64) (off int64, kind container, ok bool) {
	if _, err := src.Seek(at, io.SeekStart); err != nil {
		return 0, 0, false
	}
	r := bufio.NewReaderSize(src, 16<<10)
	for gap, tags := 0, 0; gap <= maxGap; {
		b, _ := r.Peek(id3Header)
		if len(b) < 4 {
			return 0, 0, false
		}
		if n, isTag := id3TagSize(b); isTag && tags < maxTags {
			// Another tag, which may hold a cover: the file seeks past it.
			tags++
			at += n
			if _, err := src.Seek(at, io.SeekStart); err != nil {
				return 0, 0, false
			}
			r.Reset(src)
			continue
		}
		switch {
		case mp3Follows(r):
			return at, mp3File, true
		case adtsFollows(r):
			return at, packedAudio, true
		}
		r.Discard(1)
		at++
		gap++
	}
	return 0, 0, false
}

// mp3Follows reports whether r reads an MP3 frame next: the header of a
// frame of Layer III, and that of another of the same version and sample
// rate where it ends, or the ID3v1 tag at a file's end, or the end, before
// which nothing tells it isn't one.
func mp3Follows(r *bufio.Reader) bool {
	b, _ := r.Peek(4)
	size, _, _ := mpegFrameOf(b)
	if size == 0 {
		return false
	}
	b, err := r.Peek(int(size) + 4)
	if len(b) < int(size)+4 {
		return err == io.EOF
	}
	next := b[size:]
	return mpegFrame(next) && next[1]&0xFE == b[1]&0xFE && next[2]&0x0C == b[2]&0x0C || string(next[:3]) == "TAG"
}

// adtsFollows reports whether r reads an ADTS frame next: a header that
// parses, and the syncword of another frame where it ends, or a tag, or
// the end, as a packed track takes one past junk (packed.go).
func adtsFollows(r *bufio.Reader) bool {
	b, _ := r.Peek(aac.ADTSHeaderSize)
	if len(b) < 2 || b[0] != 0xFF || b[1]&0xF6 != 0xF0 {
		return false // no syncword, as most bytes of a gap: no error made
	}
	h, err := aac.ParseADTS(b)
	if err != nil {
		return false
	}
	b, err = r.Peek(h.Length + 2)
	if len(b) < h.Length+2 {
		return len(b) == h.Length && err == io.EOF
	}
	return b[h.Length] == 0xFF && b[h.Length+1]&0xF6 == 0xF0 || string(b[h.Length:]) == "ID"
}

// fromOffset is a file from an offset on, as if it started there: go-mp3
// reads an MP3 file from its first frame, past its tag and a gap after it,
// which it would read as frames.
type fromOffset struct {
	io.ReadSeeker
	at int64
}

func (f *fromOffset) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart {
		offset += f.at
	}
	n, err := f.ReadSeeker.Seek(offset, whence)
	return n - f.at, err
}
