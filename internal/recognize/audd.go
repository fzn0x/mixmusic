package recognize

// AudD's standard recognition, as https://docs.audd.io documents it: a
// POST of multipart/form-data to https://api.audd.io/ with api_token, the
// clip in file, and return naming the services whose metadata comes with
// the song. It answers {"status":"success","result":...}, result null or
// [] when no song matches, or {"status":"error","error":{"error_code":N,
// "error_message":"..."}}, whose codes its docs and its Go SDK
// (github.com/AudDMusic/audd-go, errors.go) list.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
)

// AudDEndpoint is AudD's standard recognition.
const AudDEndpoint = "https://api.audd.io/"

// maxAnswer is the most of an answer read.
const maxAnswer = 1 << 20

// AudD names songs through AudD, with the listener's API token.
type AudD struct {
	Token string
	// Endpoint is where requests go, AudDEndpoint for "".
	Endpoint  string
	HTTP      *http.Client
	UserAgent string
}

// Name names AudD.
func (a *AudD) Name() string { return "AudD" }

// Key tells the token apart from another.
func (a *AudD) Key() string { return keyID(a.Token) }

// Identify sends clip to AudD.
func (a *AudD) Identify(ctx context.Context, clip []byte) (Song, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	w.WriteField("api_token", a.Token)
	w.WriteField("return", "apple_music,spotify")
	if err := writeClip(w, "file", clip); err != nil {
		return Song{}, err
	}
	w.Close()
	endpoint := a.Endpoint
	if endpoint == "" {
		endpoint = AudDEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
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
	song, err := parseAudD(data)
	if err != nil && res.StatusCode != http.StatusOK && KindOf(err) == Unreadable {
		return Song{}, statusFailure(a.Name(), res.StatusCode)
	}
	if e, ok := err.(*Error); ok && res.StatusCode == http.StatusTooManyRequests {
		e.status = res.StatusCode
	}
	return song, err
}

// auddAnswer is what parseAudD reads of AudD's answer.
type auddAnswer struct {
	Status string          `json:"status"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"error_code"`
		Message string `json:"error_message"`
	} `json:"error"`
}

type auddSong struct {
	Artist      string `json:"artist"`
	Title       string `json:"title"`
	Album       string `json:"album"`
	ReleaseDate string `json:"release_date"`
	Label       string `json:"label"`
	SongLink    string `json:"song_link"`
	AppleMusic  *struct {
		ISRC       string   `json:"isrc"`
		GenreNames []string `json:"genreNames"`
		Artwork    struct {
			URL string `json:"url"`
		} `json:"artwork"`
	} `json:"apple_music"`
	Spotify *struct {
		ID          string `json:"id"`
		ExternalIDs struct {
			ISRC string `json:"isrc"`
		} `json:"external_ids"`
		Album struct {
			Images []struct {
				URL string `json:"url"`
			} `json:"images"`
		} `json:"album"`
	} `json:"spotify"`
}

// parseAudD reads an answer of AudD's standard recognition.
func parseAudD(data []byte) (Song, error) {
	const name = "AudD"
	var a auddAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return Song{}, &Error{Kind: Unreadable, Service: name, Err: err}
	}
	switch a.Status {
	case "error":
		e := &Error{Kind: Unreadable, Service: name}
		if a.Error != nil {
			e.Code, e.Message = a.Error.Code, clean(a.Error.Message)
		}
		e.Kind = auddKind(e.Code)
		return Song{}, e
	case "success":
	default:
		return Song{}, &Error{Kind: Unreadable, Service: name}
	}
	r := bytes.TrimSpace(a.Result)
	if len(r) == 0 || string(r) == "null" || string(r) == "[]" {
		return Song{}, &Error{Kind: NoMatch, Service: name}
	}
	var s auddSong
	if err := json.Unmarshal(r, &s); err != nil {
		return Song{}, &Error{Kind: Unreadable, Service: name, Err: err}
	}
	if strings.TrimSpace(s.Title) == "" {
		return Song{}, &Error{Kind: NoMatch, Service: name}
	}
	song := Song{Title: s.Title, Artist: s.Artist, Album: s.Album, Released: s.ReleaseDate, Label: s.Label}
	if link := safeURL(s.SongLink, "lis.tn", "audd.io"); link != "" {
		song.Link, song.LinkName = link, name
	}
	if am := s.AppleMusic; am != nil {
		song.ISRC = am.ISRC
		for _, g := range am.GenreNames {
			if g != "Music" {
				song.Genre = g
				break
			}
		}
		// Apple's artwork names the size it's cut to.
		art := strings.NewReplacer("{w}", "600", "{h}", "600").Replace(am.Artwork.URL)
		song.Cover = safeURL(art, "mzstatic.com")
	}
	if sp := s.Spotify; sp != nil {
		song.SpotifyID = spotifyID(sp.ID)
		if song.ISRC == "" {
			song.ISRC = sp.ExternalIDs.ISRC
		}
		if song.Cover == "" && len(sp.Album.Images) > 0 {
			song.Cover = safeURL(sp.Album.Images[0].URL, "scdn.co")
		}
		if song.Link == "" && song.SpotifyID != "" {
			song.Link, song.LinkName = spotifyLink(song.SpotifyID), "Spotify"
		}
	}
	return song, nil
}

// auddKind is the Kind of AudD's error of code.
func auddKind(code int) Kind {
	switch code {
	case 900, 901, 903, 19, 31337:
		// The token, or the address it comes from, isn't accepted.
		return Refused
	case 902:
		return Limit
	case 611:
		return Busy
	case 300:
		// Too little sound to fingerprint: more may do.
		return NoMatch
	}
	return Unreadable
}

// writeClip writes clip, a WAV file, as the file of field.
func writeClip(w *multipart.Writer, field string, clip []byte) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="`+field+`"; filename="clip.wav"`)
	h.Set("Content-Type", "audio/wav")
	part, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = part.Write(clip)
	return err
}

// httpOf returns c, or a client of NewHTTP for nil.
func httpOf(c *http.Client) *http.Client {
	if c == nil {
		return NewHTTP()
	}
	return c
}

// keyID tells a key apart from another without telling it.
func keyID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}
