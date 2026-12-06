package subsonic

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// The answers of the API, in JSON, as the Subsonic API documents them and
// OpenSubsonic adds to them (https://opensubsonic.github.io/docs/responses/).
// Every field is optional but those a call needs: a server leaves out
// what it doesn't know.

// header is what every answer holds, beside its payload.
type header struct {
	Status        string    `json:"status"`
	Version       string    `json:"version"`
	Type          string    `json:"type"`
	ServerVersion string    `json:"serverVersion"`
	OpenSubsonic  bool      `json:"openSubsonic"`
	Error         *apiError `json:"error"`
}

// apiError is the error of an answer whose status is "failed".
type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	HelpURL string `json:"helpUrl"`
}

// id is an item's ID, which the API gives as a string, and some servers
// as a number.
type id string

func (i *id) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*i = id(s)
		return nil
	}
	if string(b) == "null" {
		return nil
	}
	*i = id(bytes.TrimSpace(b))
	return nil
}

// number is an integer, which some servers give as a string.
type number int64

func (n *number) UnmarshalJSON(b []byte) error {
	s := string(bytes.Trim(b, `"`))
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil // a field MixMusic can do without
	}
	*n = number(v)
	return nil
}

// list is a list of T, which the JSON that older servers make of their XML
// gives as a lone object when it holds one item.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case len(b) == 0 || string(b) == "null":
		return nil
	case b[0] == '[':
		return json.Unmarshal(b, (*[]T)(l))
	}
	var one T
	if err := json.Unmarshal(b, &one); err != nil {
		return err
	}
	*l = []T{one}
	return nil
}

// child is a song, the Child of the API.
type child struct {
	ID             id              `json:"id"`
	IsDir          bool            `json:"isDir"`
	IsVideo        bool            `json:"isVideo"`
	Title          string          `json:"title"`
	Album          string          `json:"album"`
	AlbumID        id              `json:"albumId"`
	Artist         string          `json:"artist"`
	ArtistID       id              `json:"artistId"`
	Artists        list[artistRef] `json:"artists"`
	Track          number          `json:"track"`
	DiscNumber     number          `json:"discNumber"`
	CoverArt       id              `json:"coverArt"`
	Size           number          `json:"size"`
	ContentType    string          `json:"contentType"`
	Suffix         string          `json:"suffix"`
	Duration       number          `json:"duration"`
	BitRate        number          `json:"bitRate"`
	BitDepth       number          `json:"bitDepth"`
	SamplingRate   number          `json:"samplingRate"`
	ChannelCount   number          `json:"channelCount"`
	PlayCount      number          `json:"playCount"`
	Starred        string          `json:"starred"`
	ExplicitStatus string          `json:"explicitStatus"`
	ISRC           list[string]    `json:"isrc"`
}

// artistRef is an artist as a song or an album names them: the ArtistID3
// of OpenSubsonic's lists of artists.
type artistRef struct {
	ID   id     `json:"id"`
	Name string `json:"name"`
}

// album is an AlbumID3, with its songs where the call gives them.
type album struct {
	ID             id              `json:"id"`
	Name           string          `json:"name"`
	Title          string          `json:"title"`
	Artist         string          `json:"artist"`
	ArtistID       id              `json:"artistId"`
	Artists        list[artistRef] `json:"artists"`
	CoverArt       id              `json:"coverArt"`
	SongCount      number          `json:"songCount"`
	Year           number          `json:"year"`
	Starred        string          `json:"starred"`
	ReleaseTypes   list[string]    `json:"releaseTypes"`
	ExplicitStatus string          `json:"explicitStatus"`
	Song           list[child]     `json:"song"`
}

// artist is an ArtistID3, with their albums where the call gives them.
type artist struct {
	ID         id          `json:"id"`
	Name       string      `json:"name"`
	CoverArt   id          `json:"coverArt"`
	AlbumCount number      `json:"albumCount"`
	Starred    string      `json:"starred"`
	Album      list[album] `json:"album"`
}

// playlist is a playlist, with its songs, entry, where the call gives
// them.
type playlist struct {
	ID        id          `json:"id"`
	Name      string      `json:"name"`
	Comment   string      `json:"comment"`
	Owner     string      `json:"owner"`
	SongCount number      `json:"songCount"`
	CoverArt  id          `json:"coverArt"`
	Entry     list[child] `json:"entry"`
}

// found is what search3 and getStarred2 give: artists, albums and songs.
type found struct {
	Artist list[artist] `json:"artist"`
	Album  list[album]  `json:"album"`
	Song   list[child]  `json:"song"`
}

// extension is an OpenSubsonic extension the server supports.
type extension struct {
	Name     string       `json:"name"`
	Versions list[number] `json:"versions"`
}
