package tagwrite

import (
	"encoding/binary"
	"math"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/fzn0x/mixmusic/lyrics"
)

// Lyrics in tags (#679). A file holds them as each format does: an ID3v2
// tag in a USLT frame, of the lines as plain text, and, of synchronized
// lyrics, in a SYLT frame, each line with its time in milliseconds; an MP4
// file in its ©lyr item; Vorbis comments, FLAC's, Ogg Opus's and Ogg
// Vorbis's, in a LYRICS comment. ©lyr and LYRICS hold synchronized lyrics
// as LRC, a line each after its time, which players of those formats read,
// and plain lyrics as lines of text. The lines come as the tags hold them,
// without the times of their words.
//
// Lyrics are no part of All: changing the tags of a file with it would
// take away the lyrics it holds. A write that names Lyrics replaces them,
// those of every place a file keeps them, and with none of them in Tags,
// takes them away.

// lyricsKeys are the Vorbis comments that hold lyrics, in upper case.
var lyricsKeys = []string{"LYRICS", "UNSYNCEDLYRICS", "UNSYNCED LYRICS", "SYNCEDLYRICS", "SYNCLYRICS"}

// lyricsOf is the lyrics of t as they're written: without control
// characters but line breaks and tabs, and none when they have no words.
func (t Tags) lyricsOf() (l lyrics.Lyrics, ok bool) {
	if t.Lyrics == nil || !t.Lyrics.HasText() {
		return l, false
	}
	l = *t.Lyrics
	lines := make([]lyrics.Line, len(l.Lines))
	for i, line := range l.Lines {
		lines[i] = lyrics.Line{TimeMs: line.TimeMs, Text: lyricsLine(line.Text), Words: line.Words}
	}
	l.Lines, l.Translation, l.Singers = lines, nil, nil
	return l, true
}

// lyricsLine is the text of a line on one line, without control
// characters.
func lyricsLine(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(strings.ToValidUTF8(s, ""))
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' {
			return -1
		}
		return r
	}, s))
}

// lyricsText is the lyrics of t as the text of an item or comment: LRC
// when they're synchronized.
func (t Tags) lyricsText() string {
	l, ok := t.lyricsOf()
	if !ok {
		return ""
	}
	return strings.TrimSuffix(l.TagText(), "\n")
}

// id3Encoded encodes strings in one encoding, as a frame of ID3v2 holds
// them: of 2.4 in UTF-8, of 2.3 in ISO-8859-1 when it holds them all, else
// in UTF-16 with a byte order mark each. Its terminator ends a string
// where the frame has one after it.
type id3Encoded struct {
	enc  byte
	utf  bool
	term []byte
}

// id3Encoding is the encoding of a tag of version for the strings.
func id3Encoding(version byte, strs ...string) id3Encoded {
	if version == 4 {
		return id3Encoded{enc: 3, term: []byte{0}}
	}
	if _, ok := latin1(strings.Join(strs, "")); ok {
		return id3Encoded{enc: 0, term: []byte{0}}
	}
	return id3Encoded{enc: 1, utf: true, term: []byte{0, 0}}
}

// bytes is s as the encoding writes it, without its terminator.
func (e id3Encoded) bytes(s string) []byte {
	switch {
	case e.utf:
		b := []byte{0xFF, 0xFE}
		for _, u := range utf16.Encode([]rune(s)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		return b
	case e.enc == 0:
		b, _ := latin1(s)
		return b
	}
	return []byte(s)
}

// usltFrame is the frame of the lyrics as plain text, in a language that
// isn't told.
func usltFrame(version byte, l lyrics.Lyrics) id3Frame {
	text := strings.TrimSuffix(l.PlainText(), "\n")
	e := id3Encoding(version, text)
	b := []byte{e.enc}
	b = append(b, "XXX"...)
	b = append(b, e.term...) // the description, empty
	b = append(b, e.bytes(text)...)
	return id3Frame{id: "USLT", data: b}
}

// syltFrame is the frame of synchronized lyrics: each line with the
// millisecond it is sung at. It is none for plain lyrics.
func syltFrame(version byte, l lyrics.Lyrics) (id3Frame, bool) {
	if !l.Synced {
		return id3Frame{}, false
	}
	strs := make([]string, len(l.Lines))
	for i, line := range l.Lines {
		strs[i] = line.Text
	}
	e := id3Encoding(version, strs...)
	b := []byte{e.enc}
	b = append(b, "XXX"...)
	b = append(b, 2, 1) // times in milliseconds, of lyrics
	b = append(b, e.term...)
	for _, line := range l.Lines {
		b = append(b, e.bytes(line.Text)...)
		b = append(b, e.term...)
		b = binary.BigEndian.AppendUint32(b, uint32(min(max(line.TimeMs, 0), math.MaxInt32)))
	}
	return id3Frame{id: "SYLT", data: b}, true
}

// id3Lyrics are the frames that hold the lyrics of t.
func id3Lyrics(version byte, t Tags) []id3Frame {
	l, ok := t.lyricsOf()
	if !ok {
		return nil
	}
	frames := []id3Frame{usltFrame(version, l)}
	if f, ok := syltFrame(version, l); ok {
		frames = append(frames, f)
	}
	return frames
}

// Spans are the cuts of a remux as the stretches of a song that lyrics
// leave out (lyrics.Lyrics.Without).
func Spans(cuts []Cut) []lyrics.Span {
	spans := make([]lyrics.Span, len(cuts))
	for i, c := range cuts {
		spans[i] = lyrics.Span{FromMs: int(min(c.From.Milliseconds(), math.MaxInt32)), ToMs: int(min(c.To.Milliseconds(), math.MaxInt32))}
	}
	return spans
}
