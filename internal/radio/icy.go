// Package radio plays internet radio: the streams of Icecast and Shoutcast
// servers, which a station's address names (#924). It reads what a station
// sends in between the audio, the title on air (ICY metadata), follows the
// playlists (.pls, .m3u) that name a stream, and keeps a stream going
// across drops, reconnecting with a back-off.
package radio

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// maxMeta is the most bytes of metadata a block holds: its length byte
// counts 16 bytes each, to 255.
const maxMeta = 255 * 16

// Meta is what a station tells of what is on air, in a block of metadata.
type Meta struct {
	// Title is the StreamTitle: what the station says plays, often as
	// "Artist - Title", "" when it says nothing.
	Title string
	// URL is the StreamUrl, a link the station gives, if any.
	URL string
}

// ParseMeta reads the text of a block of metadata, as
// StreamTitle='Artist - Title';StreamUrl='…';. The convention has no
// escaping: a title may hold quotes and semicolons, so a value ends at the
// quote and semicolon before the next field, or the last ones of the text.
// What is not UTF-8 is read as Windows-1252, as stations send it.
func ParseMeta(block []byte) Meta {
	block = bytes.TrimRight(block, "\x00")
	text := decode(block)
	var m Meta
	if title, _, ok := field(text, "StreamTitle"); ok {
		m.Title = strings.TrimSpace(title)
	}
	if u, _, ok := field(text, "StreamUrl"); ok {
		m.URL = strings.TrimSpace(u)
	}
	return m
}

// field returns the value of name in text, and what follows it: the value
// starts after name=' and ends at the quote and semicolon that start the
// next field, else the last quote and semicolon, else the last quote.
func field(text, name string) (value, rest string, ok bool) {
	start := strings.Index(text, name+"='")
	if start < 0 {
		return "", "", false
	}
	body := text[start+len(name)+2:]
	end := -1
	// The next field, as ;Name=' with a name of letters.
	for i := 0; i+2 < len(body); i++ {
		if body[i] == '\'' && body[i+1] == ';' && nextField(body[i+2:]) {
			end = i
			break
		}
	}
	if end < 0 {
		if i := strings.LastIndex(body, "';"); i >= 0 {
			end = i
		} else if i := strings.LastIndex(body, "'"); i >= 0 {
			end = i
		} else {
			end = len(body)
		}
	}
	return body[:end], body[min(end+2, len(body)):], true
}

// nextField reports whether s starts a field: letters, then =' .
func nextField(s string) bool {
	i := 0
	for i < len(s) && (s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
		i++
	}
	return i > 0 && strings.HasPrefix(s[i:], "='")
}

// decode reads b as UTF-8, or, when it isn't, as Windows-1252.
func decode(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for _, c := range b {
		switch {
		case c >= 0x80 && c < 0xA0:
			sb.WriteRune(windows1252[c-0x80])
		default:
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// windows1252 maps the bytes 0x80 to 0x9F of Windows-1252 to their runes;
// the five it leaves unused map to the controls of Latin-1.
var windows1252 = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// SplitTitle reads what is on air as an artist and a title, as stations
// write it, "Artist - Title". It is false when the text has no such split,
// or an empty side: a station's own words, as its name or an ad, are not a
// song, and scrobbling counts only songs.
func SplitTitle(on string) (artist, title string, ok bool) {
	artist, title, ok = strings.Cut(on, " - ")
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if !ok || artist == "" || title == "" {
		return "", "", false
	}
	return artist, title, true
}

// icyReader passes the audio of a response that carries metadata every
// interval bytes, and hands the blocks of metadata to onMeta.
type icyReader struct {
	r        io.Reader
	interval int
	left     int // audio bytes before the next block
	onMeta   func(Meta)
	buf      [maxMeta]byte
}

// newICYReader returns the audio of r, which holds a block of metadata
// after every interval bytes of it. With no interval, r is all audio.
func newICYReader(r io.Reader, interval int, onMeta func(Meta)) io.Reader {
	if interval <= 0 {
		return r
	}
	return &icyReader{r: r, interval: interval, left: interval, onMeta: onMeta}
}

func (i *icyReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if i.left == 0 {
		if err := i.block(); err != nil {
			return 0, err
		}
		i.left = i.interval
	}
	n, err := i.r.Read(p[:min(len(p), i.left)])
	i.left -= n
	return n, err
}

// block reads a block of metadata: its length in 16 bytes, then its text.
func (i *icyReader) block() error {
	var l [1]byte
	if _, err := io.ReadFull(i.r, l[:]); err != nil {
		return noEOF(err)
	}
	n := int(l[0]) * 16
	if n == 0 {
		return nil
	}
	if _, err := io.ReadFull(i.r, i.buf[:n]); err != nil {
		return noEOF(err)
	}
	if i.onMeta != nil {
		i.onMeta(ParseMeta(i.buf[:n]))
	}
	return nil
}

// noEOF is err, with an end cut short a failure, not the end.
func noEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}
