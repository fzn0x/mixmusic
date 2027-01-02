package cuesheet

// The encoding of a sheet. Most are in UTF-8, with a byte order mark or
// not, and some in UTF-16; older ones are in the encoding Windows had in
// the language of the computer that made them, which nothing in them
// tells. The one under which the sheet names a file that is there is it;
// else the one that makes the likeliest text of its letters: each reads
// most bytes as something, but only its own as common letters.

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	textunicode "golang.org/x/text/encoding/unicode"
)

// unicodeText is the text of data in UTF-8, or in UTF-16 after its byte
// order mark: false when it's in neither.
func unicodeText(data []byte) (string, bool) {
	if rest, ok := bytes.CutPrefix(data, []byte("\xEF\xBB\xBF")); ok {
		// Its mark tells, whatever few bytes of it are broken.
		return string(bytes.ToValidUTF8(rest, []byte("\uFFFD"))), true
	}
	if bytes.HasPrefix(data, []byte("\xFF\xFE")) || bytes.HasPrefix(data, []byte("\xFE\xFF")) {
		text, err := textunicode.UTF16(textunicode.LittleEndian, textunicode.UseBOM).NewDecoder().Bytes(data)
		return string(text), err == nil
	}
	return string(data), utf8.Valid(data)
}

// legacy are the encodings a sheet is tried in, each with how likely a
// letter it reads is in a text in it, from 0 to 1: b is its bytes, and r
// what it reads them as. alone tells whether the bytes beside them are
// ASCII.
var legacy = []struct {
	enc    encoding.Encoding
	letter func(b []byte, r rune, alone bool) float64
}{
	{japanese.ShiftJIS, func(b []byte, r rune, _ bool) float64 {
		switch {
		case len(b) == 1:
			return 0 // half-width kana, which titles hardly use, and other encodings' bytes read as
		case unicode.In(r, unicode.Hiragana, unicode.Katakana), b[0] == 0x81:
			return 1
		case b[0] >= 0x88 && b[0] <= 0x97:
			return 0.8 // the common kanji, of JIS level 1
		}
		return 0.2
	}},
	{simplifiedchinese.GB18030, func(b []byte, r rune, _ bool) float64 {
		switch {
		case len(b) != 2 || b[1] < 0xA1:
			return 0.1 // beyond GB 2312
		case b[0] >= 0xB0 && b[0] <= 0xD7:
			return 0.8 // the common hanzi, of its level 1
		case b[0] <= 0xA3:
			return 0.6 // its punctuation and full-width letters
		}
		return 0.2
	}},
	{traditionalchinese.Big5, func(b []byte, r rune, _ bool) float64 {
		switch {
		case len(b) != 2:
			return 0
		case b[0] >= 0xA4 && b[0] <= 0xC6 && unicode.IsLetter(rune(b[1])) && b[1] < utf8.RuneSelf:
			return 0.69 // or a capital with an accent, or a sign, before a letter, as "Är", which comes before
		case b[0] >= 0xA4 && b[0] <= 0xC6:
			return 0.79 // the common hanzi, after GB 2312's where either reads
		case b[0] < 0xA4:
			return 0.6
		}
		return 0.2
	}},
	{korean.EUCKR, func(b []byte, r rune, _ bool) float64 {
		switch {
		case len(b) != 2:
			return 0
		case b[0] >= 0xB0 && b[0] <= 0xC8 && b[1] >= 0xA1:
			return 1 // the syllables of KS X 1001
		case b[0] <= 0xA3 && b[1] >= 0xA1:
			return 0.6
		}
		return 0.1
	}},
	{charmap.Windows1251, func(b []byte, r rune, alone bool) float64 {
		if unicode.Is(unicode.Cyrillic, r) && b[0] >= 0xC0 && !alone {
			return 0.6
		}
		return 0.1
	}},
	{charmap.Windows1252, func(b []byte, r rune, alone bool) float64 {
		switch {
		case !alone:
			return 0.1 // letters with accents seldom come in a row
		case unicode.IsLetter(r), b[0] >= 0x91 && b[0] <= 0x97, b[0] == 0x85:
			return 0.7 // or the quotes, dashes and dots that programs type
		case r == '¡', r == '¿', r == '´':
			return 0.7 // Spanish's, and the accent many type as an apostrophe
		}
		return 0.3
	}},
}

// legacyText is the text of data, which isn't UTF-8, in the legacy
// encoding it's likeliest in: one under which names reports that the
// sheet names a file that's there comes before the others. It is false
// for what is text in none.
func legacyText(data []byte, names func(text string) bool) (string, bool) {
	best, found := "", false
	bestScore := -1.0
	for _, l := range legacy {
		text, score, ok := read(data, l.enc, l.letter)
		if !ok {
			continue
		}
		if names(text) {
			score += 1
		}
		if score > bestScore {
			best, bestScore, found = text, score, true
		}
	}
	return best, found
}

// read decodes data from enc, and returns how likely its letters beyond
// ASCII are, on average, as letter tells of each: false when data isn't
// text in it.
func read(data []byte, enc encoding.Encoding, letter func([]byte, rune, bool) float64) (string, float64, bool) {
	dec := enc.NewDecoder()
	out := make([]byte, 0, len(data)*3/2)
	sum, n := 0.0, 0
	for i := 0; i < len(data); {
		if data[i] < utf8.RuneSelf {
			if data[i] == 0 {
				return "", 0, false
			}
			out = append(out, data[i])
			i++
			continue
		}
		r, size := next(dec, data[i:])
		if size == 0 {
			return "", 0, false
		}
		alone := (i == 0 || data[i-1] < utf8.RuneSelf) && (i+size >= len(data) || data[i+size] < utf8.RuneSelf)
		sum += letter(data[i:i+size], r, alone)
		n++
		out = utf8.AppendRune(out, r)
		i += size
	}
	if n == 0 {
		return string(out), 0, true
	}
	return string(out), sum / float64(n), true
}

// next decodes the letter data starts with, of the fewest bytes that make
// one, and returns its size: 0 for bytes that make none.
func next(dec *encoding.Decoder, data []byte) (rune, int) {
	var dst [utf8.UTFMax * 2]byte
	for size := 1; size <= min(4, len(data)); size++ {
		dec.Reset()
		n, used, err := dec.Transformer.Transform(dst[:], data[:size], true)
		if err != nil || used != size {
			continue
		}
		r, width := utf8.DecodeRune(dst[:n])
		if width == n && r != utf8.RuneError {
			return r, size
		}
	}
	return 0, 0
}
