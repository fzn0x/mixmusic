package media

import (
	"encoding/base64"
	"strings"
)

// SourceRadio is internet radio (#924): a station of Radio Browser's
// directory, or the address of any Icecast or Shoutcast stream. MixMusic
// plays its stream in its own engine, and asks no service of it. The
// native part of an ID is the directory's UUID of the station, or, for an
// address typed or pasted, "u." and the address in base64.
const SourceRadio Source = "radio"

// addressPrefix starts the native ID of a station named by its address.
const addressPrefix = "u."

// Station is an internet radio station the user saved.
type Station struct {
	// ID is the station's, "radio:" and its own: see SourceRadio.
	ID   string `json:"id"`
	Name string `json:"name"`
	// URL is the stream's address, as last known: a station of the
	// directory is asked for its address as it starts, and plays from
	// this one while the directory doesn't answer.
	URL string `json:"url,omitempty"`
	// Homepage is the station's own page, and Logo the address of its
	// logo.
	Homepage string `json:"homepage,omitempty"`
	Logo     string `json:"logo,omitempty"`
	// Country, Language, Codec and Bitrate (kbit/s) tell its stream as the
	// directory knows it, and Tags what it plays.
	Country  string   `json:"country,omitempty"`
	Language string   `json:"language,omitempty"`
	Codec    string   `json:"codec,omitempty"`
	Bitrate  int      `json:"bitrate,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

// StationID returns the ID of the station of the directory whose UUID is
// uuid.
func StationID(uuid string) string { return ID(SourceRadio, uuid) }

// AddressID returns the ID of the station at a stream's address.
func AddressID(address string) string {
	return ID(SourceRadio, addressPrefix+base64.RawURLEncoding.EncodeToString([]byte(address)))
}

// StationOf reads the native part of the ID of a station: the UUID of one
// of the directory, or the address of one named by it.
func StationOf(native string) (uuid, address string, ok bool) {
	if rest, isAddress := strings.CutPrefix(native, addressPrefix); isAddress {
		b, err := base64.RawURLEncoding.DecodeString(rest)
		if err != nil || len(b) == 0 {
			return "", "", false
		}
		return "", string(b), true
	}
	if native == "" {
		return "", "", false
	}
	return native, "", true
}

// Track returns the station as a track of the queue: it has no length, and
// no artist until the station tells what is on air.
func (s Station) Track() Track {
	t := Track{ID: s.ID, Source: SourceRadio, Title: s.Name, Artists: []Ref{}, Artwork: []Image{}, URL: s.Homepage}
	if s.Logo != "" {
		t.Artwork = []Image{{URL: s.Logo}}
	}
	return t
}

// OnAir returns t, a track of the station that plays, as what the station
// tells is on air: "Artist - Title" becomes the track's artist and title,
// the station its album; other words are the title, by the station;
// nothing leaves the station's own name.
func (s Station) OnAir(on string) Track {
	t := s.Track()
	on = strings.TrimSpace(on)
	if on == "" {
		return t
	}
	station := Ref{Name: s.Name}
	if artist, title, ok := SplitOnAir(on); ok {
		t.Title, t.Artists, t.Album = title, []Ref{{Name: artist}}, &station
		return t
	}
	t.Title, t.Artists = on, []Ref{station}
	return t
}

// SplitOnAir reads what a station says is on air as an artist and a title,
// "Artist - Title": false for other words, as the station's name or an ad.
func SplitOnAir(on string) (artist, title string, ok bool) {
	artist, title, ok = strings.Cut(on, " - ")
	artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
	if !ok || artist == "" || title == "" {
		return "", "", false
	}
	return artist, title, true
}
