// Package cuesheet reads cue sheets: the text beside an album kept as one
// file of audio, or in a FLAC file's CUESHEET tag, that tells where each
// of its tracks starts, its title and its performer. It reads them as
// they are found: in UTF-8 or UTF-16, or in the legacy encoding of the
// computer that made them (encoding.go).
//
// A sheet can be broken, or made to break what reads it: its size and its
// tracks are bounded, and a line it doesn't know is passed over.
package cuesheet

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// MaxSize bounds the bytes of a sheet: those of an album take some
	// kilobytes.
	MaxSize = 1 << 20
	// maxTracks bounds its tracks: a disc has 99 at most, and the sheet of
	// a long mix may list more.
	maxTracks = 999
	// maxMinutes bounds the minutes of a time, so that no time overflows.
	maxMinutes = 1 << 16
)

// Frames is a time of a sheet, in the frames of a disc, of which a second
// has 75.
type Frames int

// PerSecond is how many frames a second has.
const PerSecond = 75

// Duration is the time of f.
func (f Frames) Duration() time.Duration {
	return time.Duration(f/PerSecond)*time.Second + time.Duration(f%PerSecond)*time.Second/PerSecond
}

// Sheet is what a cue sheet tells of an album.
type Sheet struct {
	Title, Performer, Genre string
	// Year and Disc are the year of its date, and its disc's number: 0
	// when it tells none.
	Year, Disc int
	// Files are the files of audio it names, in its order.
	Files []File
}

// File is a file of audio a sheet names, and the tracks in it.
type File struct {
	// Name is the file's name as the sheet has it, without the folder it
	// may name, which is another computer's.
	Name   string
	Tracks []Track
}

// Track is a track of a sheet.
type Track struct {
	// Number is its number, as the sheet has it.
	Number int
	// Title and Performer are "" when the sheet tells none of the track's
	// own.
	Title, Performer string
	// Start is where its audio starts in its file, its INDEX 01.
	Start Frames
	// Data is set for a track of data, as of an enhanced CD, which doesn't
	// play.
	Data bool
}

// The errors of a sheet that doesn't tell the tracks of an album.
var (
	errNoTracks = errors.New("cuesheet: it lists no tracks")
	errTracks   = errors.New("cuesheet: its tracks are out of order")
	errTooLarge = errors.New("cuesheet: it's too large")
	errText     = errors.New("cuesheet: it isn't text")
)

// Parse reads the sheet of data. there tells whether its folder holds a
// file of a name, which tells the encoding of a sheet that names a file
// in letters beyond ASCII; nil knows none.
func Parse(data []byte, there func(name string) bool) (Sheet, error) {
	if len(data) > MaxSize {
		return Sheet{}, errTooLarge
	}
	text, ok := unicodeText(data)
	if !ok {
		text, ok = legacyText(data, func(text string) bool {
			if there == nil {
				return false
			}
			s, err := parse(text)
			if err != nil {
				return false
			}
			for _, f := range s.Files {
				if !ascii(f.Name) && there(f.Name) {
					return true
				}
			}
			return false
		})
	}
	if !ok {
		return Sheet{}, errText
	}
	return parse(text)
}

// ParseText is Parse of a sheet that is text already, as a tag.
func ParseText(text string) (Sheet, error) {
	if len(text) > MaxSize {
		return Sheet{}, errTooLarge
	}
	return parse(text)
}

// parse reads the lines of a sheet: each a command, and what it tells.
func parse(text string) (Sheet, error) {
	var s Sheet
	var (
		file   string // the file the lines are of
		track  *Track // the track they're of, nil before the first
		placed = true // whether the track's INDEX 01 came
		count  int
		// at are the places of the files in s.Files, by their names as
		// the sheet has them, so that one named twice is one.
		at = map[string]int{}
	)
	for line := range strings.Lines(text) {
		command, rest := cutWord(line)
		switch strings.ToUpper(command) {
		case "FILE":
			file = fileName(rest)
		case "TRACK":
			if !placed {
				return Sheet{}, errTracks // the one before starts nowhere
			}
			if count++; count > maxTracks {
				return Sheet{}, errTooLarge
			}
			number, kind := cutWord(rest)
			n, err := strconv.Atoi(number)
			if err != nil || n < 1 || n > maxTracks {
				return Sheet{}, errTracks
			}
			track, placed = &Track{Number: n, Data: kind != "" && !strings.EqualFold(kind, "AUDIO")}, false
		case "INDEX":
			number, at01 := cutWord(rest)
			if n, err := strconv.Atoi(number); err != nil || n != 1 || track == nil || placed {
				continue // INDEX 00 is the gap before a track, the others within it
			}
			start, ok := parseTime(at01)
			if !ok {
				return Sheet{}, errTracks
			}
			track.Start, placed = start, true
			i, ok := at[file]
			if !ok {
				i = len(s.Files)
				at[file] = i
				s.Files = append(s.Files, File{Name: file})
			}
			f := &s.Files[i]
			for _, t := range f.Tracks {
				if t.Number == track.Number {
					return Sheet{}, errTracks
				}
			}
			if n := len(f.Tracks); n > 0 && f.Tracks[n-1].Start >= start {
				return Sheet{}, errTracks
			}
			f.Tracks = append(f.Tracks, *track)
			track = &f.Tracks[len(f.Tracks)-1]
		case "TITLE":
			if track != nil {
				track.Title = value(rest)
			} else {
				s.Title = value(rest)
			}
		case "PERFORMER":
			if track != nil {
				track.Performer = value(rest)
			} else {
				s.Performer = value(rest)
			}
		case "REM":
			if track != nil {
				continue // what programs tell of a track, as its gain
			}
			what, rest := cutWord(rest)
			switch strings.ToUpper(what) {
			case "DATE", "YEAR":
				s.Year = year(value(rest))
			case "GENRE":
				s.Genre = value(rest)
			case "DISCNUMBER":
				number, _, _ := strings.Cut(value(rest), "/")
				if n, err := strconv.Atoi(strings.TrimSpace(number)); err == nil && n > 0 && n < 1000 {
					s.Disc = n
				}
			}
		}
	}
	if !placed {
		return Sheet{}, errTracks
	}
	if len(s.Files) == 0 {
		return Sheet{}, errNoTracks
	}
	return s, nil
}

// cutWord cuts the first word of s, and what follows it, both without the
// spaces around them.
func cutWord(s string) (word, rest string) {
	s = strings.TrimFunc(s, blank)
	i := strings.IndexFunc(s, blank)
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeftFunc(s[i:], blank)
}

// blank reports whether r is a space, or what a program left at the end
// of a text.
func blank(r rune) bool { return unicode.IsSpace(r) || r == 0 }

// value is the text a command tells: between its first quote and its
// last, as a title may hold quotes itself, or all of it without quotes.
func value(s string) string {
	if rest, ok := strings.CutPrefix(s, `"`); ok {
		if i := strings.LastIndexByte(rest, '"'); i >= 0 {
			rest = rest[:i]
		}
		s = rest
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

// fileName is the name of the file a FILE command names, without the kind
// after it, as WAVE, and the folder before it.
func fileName(s string) string {
	if !strings.HasPrefix(s, `"`) {
		if i := strings.LastIndexFunc(s, unicode.IsSpace); i >= 0 {
			s = s[:i]
		}
	}
	name := value(s)
	return strings.TrimSpace(name[strings.LastIndexAny(name, `/\`)+1:])
}

// parseTime reads a time, as "04:32:58": minutes, of any number, seconds
// and frames.
func parseTime(s string) (Frames, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0, false
	}
	var n [3]int
	for i, limit := range [3]int{maxMinutes, 60, PerSecond} {
		v, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil || v < 0 || v >= limit {
			return 0, false
		}
		n[i] = v
	}
	return Frames((n[0]*60+n[1])*PerSecond + n[2]), true
}

// year is the year of a date, as "1997", "1997-05-21" or "21/05/1997":
// its first four digits in a row, 0 for none.
func year(s string) int {
	run := 0
	for i := range len(s) + 1 {
		if i < len(s) && s[i] >= '0' && s[i] <= '9' {
			run++
			continue
		}
		if run == 4 {
			n, _ := strconv.Atoi(s[i-4 : i])
			return n
		}
		run = 0
	}
	return 0
}

func ascii(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) < 0
}
