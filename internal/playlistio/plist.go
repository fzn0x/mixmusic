package playlistio

import (
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxPlistDepth is how deep an XML property list may nest. Apple's
// libraries nest 4 levels.
const maxPlistDepth = 12

// maxPlistMillis is the longest song a plist may name: 1,000,000 seconds.
const maxPlistMillis = 1e9

// pv is a value of an XML property list: a string, a number or a flag as
// its text, a dictionary, or an array.
type pv struct {
	kind string
	text string
	dict map[string]*pv
	arr  []*pv
}

func (v *pv) get(key string) *pv {
	if v == nil || v.dict == nil {
		return nil
	}
	return v.dict[key]
}

func (v *pv) str(key string) string {
	if c := v.get(key); c != nil && c.kind == "string" {
		return strings.TrimSpace(c.text)
	}
	return ""
}

func (v *pv) flag(key string) bool {
	c := v.get(key)
	return c != nil && c.kind == "true"
}

func (v *pv) int(key string) int64 {
	c := v.get(key)
	if c == nil || (c.kind != "integer" && c.kind != "real") {
		return 0
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(c.text), 64)
	if err != nil || n < 0 || n > 1e12 {
		return 0
	}
	return int64(n)
}

// readPlist reads the playlists of an XML property list the Music app or
// iTunes writes: a file that Export Playlist… made, whose Tracks hold the
// playlist's songs, or the library's (Library.xml, "iTunes Music
// Library.xml"), whose Playlists the user picks from. The library's own
// playlists (Music, Movies, Podcasts, Downloaded and the like) and its
// folders are left out, as are the songs that are movies, shows, podcasts
// and audiobooks. A file with no playlist of the user's, as the export of
// the library's own Music or Purchased, gives its own one instead. A song's
// file is its Location, kept for those on this computer to play as they
// are.
func readPlist(name, dir, text string) ([]List, error) {
	root, err := parsePlist(text)
	if err != nil || root == nil || root.kind != "dict" {
		return nil, ErrNotAList
	}
	tracks, playlists := root.get("Tracks"), root.get("Playlists")
	if tracks == nil || tracks.kind != "dict" {
		return nil, ErrNotAList
	}
	byID := make(map[string]Entry, len(tracks.dict))
	for id, t := range tracks.dict {
		if e, ok := plistEntry(t); ok {
			byID[id] = e
		}
	}
	var lists []List
	if playlists == nil {
		// A file of tracks alone: all of them, in the order of their IDs.
		l := List{Name: name}
		for _, id := range sortedKeys(tracks.dict) {
			if e, ok := byID[id]; ok {
				l.Entries = append(l.Entries, e)
			}
		}
		if len(l.Entries) > 0 {
			lists = append(lists, l)
		}
		return lists, nil
	}
	if playlists.kind != "array" {
		return nil, ErrNotAList
	}
	// built are the library's own playlists, which an export of one of
	// them, or a library of no playlist of the user's, has alone.
	var built []List
	var master *List
	for _, p := range playlists.arr {
		isMaster := p.kind == "dict" && p.flag("Master")
		own := p.kind == "dict" && !isMaster && !p.flag("Folder") && p.get("Distinguished Kind") == nil
		if p.kind != "dict" || p.flag("Folder") {
			continue
		}
		items := p.get("Playlist Items")
		if items == nil || items.kind != "array" {
			continue
		}
		l := List{Name: or(p.str("Name"), name)}
		for _, it := range items.arr {
			id := ""
			if c := it.get("Track ID"); c != nil {
				id = strings.TrimSpace(c.text)
			}
			if e, ok := byID[id]; ok {
				l.Entries = append(l.Entries, e)
			}
		}
		switch {
		case len(l.Entries) == 0:
		case own:
			lists = append(lists, l)
		case isMaster:
			master = &l
		default:
			built = append(built, l)
		}
	}
	switch {
	case len(lists) > 0:
	case len(built) == 1 && master == nil:
		lists = built
	case master != nil:
		lists = []List{*master}
	default:
		lists = built
	}
	return lists, nil
}

// plistEntry is the song of a track dictionary, false for one that isn't
// music or has no name.
func plistEntry(t *pv) (Entry, bool) {
	if t == nil || t.kind != "dict" || t.flag("Movie") || t.flag("TV Show") || t.flag("Podcast") || t.flag("Audiobook") {
		return Entry{}, false
	}
	e := Entry{Title: t.str("Name"), Album: t.str("Album")}
	if e.Title == "" {
		return Entry{}, false
	}
	if a := t.str("Artist"); a != "" {
		e.Artists = []string{a}
	} else if a := t.str("Album Artist"); a != "" {
		e.Artists = []string{a}
	}
	if ms := t.int("Total Time"); ms > 0 && ms <= maxPlistMillis {
		e.Duration = time.Duration(ms) * time.Millisecond
	}
	if loc := t.str("Location"); loc != "" {
		e.Path = locationPath(loc)
	}
	return e, true
}

func sortedKeys(m map[string]*pv) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Track IDs are numbers: shorter first, then by digits.
	slices.SortFunc(keys, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return keys
}

// parsePlist reads the root value of an XML property list, whose parts
// that aren't text, numbers, flags, dictionaries and arrays (dates, data)
// are kept as their text.
func parsePlist(text string) (*pv, error) {
	d := xml.NewDecoder(strings.NewReader(text))
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		if s, ok := tok.(xml.StartElement); ok && s.Name.Local == "plist" {
			return parsePlistValue(d, 0)
		}
	}
}

// parsePlistValue reads the next value inside the element d is in, and
// stops at that element's end when it holds none.
func parsePlistValue(d *xml.Decoder, depth int) (*pv, error) {
	if depth > maxPlistDepth {
		return nil, ErrNotAList
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return nil, nil
		case xml.StartElement:
			return parsePlistElement(d, t.Name.Local, depth)
		}
	}
}

func parsePlistElement(d *xml.Decoder, kind string, depth int) (*pv, error) {
	if depth > maxPlistDepth {
		return nil, ErrNotAList
	}
	switch kind {
	case "dict":
		v := &pv{kind: kind, dict: map[string]*pv{}}
		key := ""
		for {
			tok, err := d.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				return v, nil
			case xml.StartElement:
				if t.Name.Local == "key" {
					k, err := plistText(d)
					if err != nil {
						return nil, err
					}
					key = k
					continue
				}
				c, err := parsePlistElement(d, t.Name.Local, depth+1)
				if err != nil {
					return nil, err
				}
				if key != "" {
					v.dict[key] = c
				}
				key = ""
			}
		}
	case "array":
		v := &pv{kind: kind}
		for {
			tok, err := d.Token()
			if err != nil {
				return nil, err
			}
			switch t := tok.(type) {
			case xml.EndElement:
				return v, nil
			case xml.StartElement:
				c, err := parsePlistElement(d, t.Name.Local, depth+1)
				if err != nil {
					return nil, err
				}
				v.arr = append(v.arr, c)
			}
		}
	case "true", "false":
		return &pv{kind: kind}, d.Skip()
	}
	s, err := plistText(d)
	return &pv{kind: kind, text: s}, err
}

// plistText reads the text of the element d is in, up to its end.
func plistText(d *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			return b.String(), nil
		case xml.StartElement:
			if err := d.Skip(); err != nil {
				return "", err
			}
		}
	}
}
