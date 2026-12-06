// Package recognize names the song a few seconds of sound hold, through a
// service of music recognition with a key the listener brings: AudD or
// ACRCloud (#637). MixMusic owns no account with either, and sends
// nothing until the listener starts a take.
//
// A take hears a source, as the app gives it: what this computer plays,
// what MixMusic's own engine played last, or a file. Its sound comes to a
// Recording as 16 kHz mono, which Listen sends, as a WAV file, once 4
// seconds came, then at 8 and 12 with all the sound so far, until the
// service names the song. A file sends 12 seconds from 30 seconds in,
// then 12 from its middle.
//
// Client takes care of the service: one request at a time, a second
// apart; three tries when it answers that it's busy, waiting 2 then 4
// seconds; the answers of the last 5 minutes kept; timeouts of 8 seconds
// to connect and 20 in all, through the proxy MixMusic's other requests
// take; sound under the level of silence never sent, and each clip
// checked before it goes. What the service tells of the song is cleaned
// of control characters and cut to 240 characters, and a cover is kept
// only of an HTTPS address on the service's own hosts.
package recognize

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rate is the sample rate of the sound a take sends, in one channel.
const Rate = 16000

// MaxText is the most characters a song's field keeps.
const MaxText = 240

// Song is what a service told of a song it named.
type Song struct {
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	Genre  string `json:"genre,omitempty"`
	// Released is the date of its release as the service writes it, as
	// 2015-10-23, "" when it doesn't tell.
	Released string `json:"released,omitempty"`
	Label    string `json:"label,omitempty"`
	// ISRC is the recording's International Standard Recording Code.
	ISRC string `json:"isrc,omitempty"`
	// Cover is the address of its cover, HTTPS on the service's hosts, ""
	// for none.
	Cover string `json:"cover,omitempty"`
	// Link opens the song on the service, or on one it names, as Spotify,
	// whose name LinkName holds; "" for none.
	Link     string `json:"link,omitempty"`
	LinkName string `json:"linkName,omitempty"`
	// SpotifyID and YouTubeID are the recording's IDs there, where the
	// service names them.
	SpotifyID string `json:"spotifyId,omitempty"`
	YouTubeID string `json:"youtubeId,omitempty"`
	// Service names the service that named it, as AudD.
	Service string `json:"service"`
}

// Kind is why a take names no song.
type Kind int

const (
	// NoMatch: the service heard the sound and knows no song of it.
	NoMatch Kind = iota + 1
	// Silence: the source played nothing loud enough to send.
	Silence
	// Busy: the service asked to wait, or failed for a moment.
	Busy
	// Offline: no answer came, as without a network.
	Offline
	// Refused: the service doesn't take the key.
	Refused
	// Limit: the key has no requests left, of its plan or its trial.
	Limit
	// Unreadable: the service answered what MixMusic can't read.
	Unreadable
	// Capture: the source stopped giving sound, or never started.
	Capture
)

// Error is why a take, or a request of it, named no song.
type Error struct {
	Kind Kind
	// Service names the service, "" for what failed before it was asked.
	Service string
	// Code is the service's own code of the error, 0 for none.
	Code int
	// Message is what the service said of it, cleaned, if anything.
	Message string
	// Err is the error under it, if any.
	Err error
	// status is the HTTP status of the answer, 0 for none: a 429 is tried
	// again.
	status int
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("recognize: ")
	if e.Service != "" {
		b.WriteString(e.Service + ": ")
	}
	b.WriteString(e.Kind.String())
	if e.Code != 0 {
		fmt.Fprintf(&b, " (#%d)", e.Code)
	}
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	if e.Err != nil {
		b.WriteString(": " + e.Err.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() error { return e.Err }

func (k Kind) String() string {
	switch k {
	case NoMatch:
		return "no song matches the sound"
	case Silence:
		return "the sound was silent"
	case Busy:
		return "the service is busy"
	case Offline:
		return "no answer came"
	case Refused:
		return "the service refused the key"
	case Limit:
		return "the key has no requests left"
	case Unreadable:
		return "the answer can't be read"
	case Capture:
		return "the sound couldn't be heard"
	}
	return "failed"
}

// KindOf returns the Kind of err, an *Error, 0 for another error.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return 0
}

// clean returns s without control characters nor the marks that turn the
// direction of the text around, its spaces run together, cut to MaxText
// characters.
func clean(s string) string {
	var b strings.Builder
	space := false
	n := 0
	for _, r := range s {
		switch {
		case r == utf8.RuneError, unicode.IsControl(r) && !unicode.IsSpace(r), bidiControl(r):
			continue
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		}
		if n >= MaxText {
			break
		}
		if space {
			if n+1 >= MaxText {
				break
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// bidiControl reports whether r turns the direction of the text around,
// as a name could to look like another: the embeddings, overrides and
// isolates of Unicode's bidirectional algorithm.
func bidiControl(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// safeURL returns raw when it's an HTTPS address on one of hosts or their
// subdomains, "" otherwise.
func safeURL(raw string, hosts ...string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || len(raw) > 2048 {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	for _, want := range hosts {
		if h == want || strings.HasSuffix(h, "."+want) {
			return u.String()
		}
	}
	return ""
}

// The pages of a recording on the services a recognition names it on.
func spotifyLink(id string) string { return "https://open.spotify.com/track/" + id }
func youtubeLink(id string) string { return "https://music.youtube.com/watch?v=" + id }
func deezerLink(id string) string  { return "https://www.deezer.com/track/" + id }

// spotifyID returns id when it's a Spotify ID, of 22 letters and digits,
// "" otherwise.
func spotifyID(id string) string {
	if len(id) != 22 || strings.IndexFunc(id, func(r rune) bool { return !isAlnum(r) }) >= 0 {
		return ""
	}
	return id
}

// youtubeID returns id when it's a YouTube video's ID, "" otherwise.
func youtubeID(id string) string {
	if len(id) != 11 || strings.IndexFunc(id, func(r rune) bool { return !isAlnum(r) && r != '-' && r != '_' }) >= 0 {
		return ""
	}
	return id
}

// digits returns id when it's digits alone, as Deezer's IDs are, ""
// otherwise.
func digits(id string) string {
	if id == "" || len(id) > 20 || strings.IndexFunc(id, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return ""
	}
	return id
}

func isAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// isrc returns code when it's an ISRC, two letters, three letters or
// digits, and seven digits, in capitals; "" otherwise.
func isrc(code string) string {
	code = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	if len(code) != 12 {
		return ""
	}
	for i, r := range code {
		switch {
		case i < 2 && (r < 'A' || r > 'Z'):
			return ""
		case i >= 2 && i < 5 && !isAlnum(r):
			return ""
		case i >= 5 && (r < '0' || r > '9'):
			return ""
		}
	}
	return code
}

// cleaned returns the song with its text cleaned, as the services' text
// is anyone's.
func (s Song) cleaned() Song {
	for _, f := range []*string{&s.Title, &s.Artist, &s.Album, &s.Genre, &s.Released, &s.Label} {
		*f = clean(*f)
	}
	s.ISRC = isrc(s.ISRC)
	return s
}
