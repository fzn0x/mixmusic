package recognize

// ACRCloud's Identification API, as
// https://docs.acrcloud.com/reference/identification-api documents it: a
// POST of multipart/form-data to https://<host>/v1/identify, the host of
// the listener's project, with the clip in sample, its size in
// sample_bytes, access_key, data_type "audio", signature_version 1, a
// timestamp in seconds since the epoch, and the signature: the base64 of
// the HMAC-SHA1, keyed by the access secret, of the method, the URI, the
// access key, the data type, the signature version and the timestamp,
// each on a line. It answers status.code 0 with metadata.music, 1001 when
// no song matches, or another of the codes its docs list
// (https://docs.acrcloud.com/sdk-reference/error-codes).

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// acrPath is the URI of ACRCloud's identification.
const acrPath = "/v1/identify"

// ErrHost is why an ACRCloud host isn't taken: one that isn't a host of
// ACRCloud's, as identify-eu-west-1.acrcloud.com.
var ErrHost = errors.New("recognize: the host isn't ACRCloud's")

// ACRCloud names songs through ACRCloud, with the listener's project: its
// host, access key and access secret.
type ACRCloud struct {
	Host, AccessKey, AccessSecret string
	HTTP                          *http.Client
	UserAgent                     string
	// Now is the time the signature takes, time.Now for nil.
	Now func() time.Time
	// scheme is https but in tests.
	scheme string
}

// ACRHost returns the host of an ACRCloud project as the listener writes
// it, with or without https:// and a slash after: one of acrcloud.com or
// acrcloud.cn, else ErrHost.
func ACRHost(s string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(s))
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimRight(h, "/")
	if strings.ContainsAny(h, "/:@?# ") || !(strings.HasSuffix(h, ".acrcloud.com") || strings.HasSuffix(h, ".acrcloud.cn")) {
		return "", ErrHost
	}
	return h, nil
}

// Name names ACRCloud.
func (a *ACRCloud) Name() string { return "ACRCloud" }

// Key tells the project apart from another.
func (a *ACRCloud) Key() string {
	return keyID(a.Host + "\x00" + a.AccessKey + "\x00" + a.AccessSecret)
}

// sign returns the signature of a request of data type audio at
// timestamp.
func (a *ACRCloud) sign(timestamp string) string {
	toSign := strings.Join([]string{http.MethodPost, acrPath, a.AccessKey, "audio", "1", timestamp}, "\n")
	mac := hmac.New(sha1.New, []byte(a.AccessSecret))
	mac.Write([]byte(toSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// Identify sends clip to ACRCloud.
func (a *ACRCloud) Identify(ctx context.Context, clip []byte) (Song, error) {
	host, err := ACRHost(a.Host)
	if err != nil && a.scheme == "" {
		return Song{}, &Error{Kind: Refused, Service: a.Name(), Err: err}
	}
	if a.scheme != "" {
		host = a.Host
	}
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	timestamp := strconv.FormatInt(now().Unix(), 10)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := writeClip(w, "sample", clip); err != nil {
		return Song{}, err
	}
	w.WriteField("sample_bytes", strconv.Itoa(len(clip)))
	w.WriteField("access_key", a.AccessKey)
	w.WriteField("data_type", "audio")
	w.WriteField("signature_version", "1")
	w.WriteField("signature", a.sign(timestamp))
	w.WriteField("timestamp", timestamp)
	w.Close()
	scheme := "https"
	if a.scheme != "" {
		scheme = a.scheme
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, scheme+"://"+host+acrPath, &body)
	if err != nil {
		return Song{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if a.UserAgent != "" {
		req.Header.Set("User-Agent", a.UserAgent)
	}
	res, err := httpOf(a.HTTP).Do(req)
	if err != nil {
		return Song{}, netFailure(ctx, a.Name(), err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return Song{}, netFailure(ctx, a.Name(), err)
	}
	song, err := parseACRCloud(data)
	if err != nil && res.StatusCode != http.StatusOK && KindOf(err) == Unreadable {
		return Song{}, statusFailure(a.Name(), res.StatusCode)
	}
	if e, ok := err.(*Error); ok && res.StatusCode == http.StatusTooManyRequests {
		e.status = res.StatusCode
	}
	return song, err
}

// acrAnswer is what parseACRCloud reads of ACRCloud's answer.
type acrAnswer struct {
	Status *struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"status"`
	Metadata struct {
		Music []acrSong `json:"music"`
	} `json:"metadata"`
}

type acrSong struct {
	Title   string `json:"title"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Name string `json:"name"`
	} `json:"album"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	ReleaseDate string `json:"release_date"`
	Label       string `json:"label"`
	ExternalIDs struct {
		ISRC json.RawMessage `json:"isrc"`
	} `json:"external_ids"`
	ExternalMetadata struct {
		Spotify json.RawMessage `json:"spotify"`
		Deezer  json.RawMessage `json:"deezer"`
		YouTube json.RawMessage `json:"youtube"`
	} `json:"external_metadata"`
}

// acrTrack is the track of a service in external_metadata.
type acrTrack struct {
	Track struct {
		ID json.RawMessage `json:"id"`
	} `json:"track"`
	Vid string `json:"vid"`
}

// parseACRCloud reads an answer of ACRCloud's identification.
func parseACRCloud(data []byte) (Song, error) {
	const name = "ACRCloud"
	var a acrAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return Song{}, &Error{Kind: Unreadable, Service: name, Err: err}
	}
	if a.Status == nil {
		return Song{}, &Error{Kind: Unreadable, Service: name}
	}
	if code := a.Status.Code; code != 0 {
		return Song{}, &Error{Kind: acrKind(code), Service: name, Code: code, Message: clean(a.Status.Msg)}
	}
	if len(a.Metadata.Music) == 0 || strings.TrimSpace(a.Metadata.Music[0].Title) == "" {
		return Song{}, &Error{Kind: NoMatch, Service: name}
	}
	m := a.Metadata.Music[0]
	var artists []string
	for _, ar := range m.Artists {
		if n := strings.TrimSpace(ar.Name); n != "" {
			artists = append(artists, n)
		}
	}
	song := Song{Title: m.Title, Artist: strings.Join(artists, ", "), Album: m.Album.Name, Released: m.ReleaseDate,
		Label: m.Label, ISRC: firstString(m.ExternalIDs.ISRC)}
	if len(m.Genres) > 0 {
		song.Genre = m.Genres[0].Name
	}
	spotify, deezer, youtube := acrTrackOf(m.ExternalMetadata.Spotify), acrTrackOf(m.ExternalMetadata.Deezer), acrTrackOf(m.ExternalMetadata.YouTube)
	song.SpotifyID = spotifyID(firstString(spotify.Track.ID))
	song.YouTubeID = youtubeID(youtube.Vid)
	// ACRCloud has no page of a song: the link is the first service's
	// it names.
	switch id := digits(firstString(deezer.Track.ID)); {
	case song.SpotifyID != "":
		song.Link, song.LinkName = spotifyLink(song.SpotifyID), "Spotify"
	case id != "":
		song.Link, song.LinkName = deezerLink(id), "Deezer"
	case song.YouTubeID != "":
		song.Link, song.LinkName = youtubeLink(song.YouTubeID), "YouTube Music"
	}
	return song, nil
}

// acrKind is the Kind of ACRCloud's status code.
func acrKind(code int) Kind {
	switch code {
	case 1001, 2004:
		// No song, or too little sound to fingerprint: more may do.
		return NoMatch
	case 3001, 3014:
		return Refused
	case 3003:
		return Limit
	case 3000, 3010, 3015:
		return Busy
	}
	return Unreadable
}

// acrTrackOf reads a service's entry of external_metadata, an object or a
// list of them, of which the first.
func acrTrackOf(raw json.RawMessage) acrTrack {
	var t acrTrack
	if json.Unmarshal(raw, &t) == nil {
		return t
	}
	var list []acrTrack
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return list[0]
	}
	return acrTrack{}
}

// firstString reads a string, a number, or the first of a list of them.
func firstString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		return firstString(list[0])
	}
	return ""
}
