// Package subsonictest is a Subsonic server for tests: it answers the
// calls MixMusic makes as the Subsonic API and OpenSubsonic document them,
// in JSON, with the shapes of the documentation's examples, from a small
// library, and checks each call's sign-in.
package subsonictest

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Song is a song of the server's library, with the bytes of its file.
type Song struct {
	ID, Title, Album, AlbumID, Artist, ArtistID, CoverArt string
	Suffix, ContentType                                   string
	Track, Duration, BitRate, BitDepth, SamplingRate      int
	Data                                                  []byte
}

// Server is a Subsonic server of one user, who signs in with Password,
// or APIKey where it takes API keys.
type Server struct {
	*httptest.Server
	User, Password, APIKey string
	// Type names the server in its answers, as OpenSubsonic's do; ""
	// answers as a server of the API before it.
	Type string
	// NoTokens refuses tokens, as a server checking passwords with LDAP
	// does (error 41).
	NoTokens bool
	// NoRanges answers a range of a file with the whole of it, as a server
	// without them does.
	NoRanges bool
	// Hold, when set, holds back a transcode after its first half, until it
	// closes or the request ends, as a slow server does. Drop, when set, ends
	// the connection after that half, once Hold closed.
	Hold chan struct{}
	Drop bool
	// Songs, Playlists (by name, of song IDs) are its library.
	Songs     []Song
	Playlists map[string][]string

	mu      sync.Mutex
	starred map[string]bool
	calls   []Call
}

// Transcode is the audio of a transcode the server makes, of any song.
var Transcode = append([]byte("ID3\x04"), bytes.Repeat([]byte{9}, 2048)...)

// Call is a call the server answered: its method, and its parameters
// without the sign-in.
type Call struct {
	Method string
	Params map[string][]string
	// Plain is set when the call signed in with the password itself.
	Plain bool
}

// New starts a server of user and password, with a library of two
// albums by one artist, and a playlist.
func New(user, password string) *Server {
	s := &Server{User: user, Password: password, Type: "navidrome", starred: map[string]bool{}}
	s.Songs = []Song{
		{ID: "s1", Title: "BrownSmoke", Album: "Colorsmoke EP", AlbumID: "al1", Artist: "Synthetic", ArtistID: "ar1", CoverArt: "al1",
			Suffix: "flac", ContentType: "audio/flac", Track: 1, Duration: 304, BitRate: 880, BitDepth: 16, SamplingRate: 44100,
			Data: append([]byte("fLaC"), bytes.Repeat([]byte{1}, 4096)...)},
		{ID: "s2", Title: "GreySmoke", Album: "Colorsmoke EP", AlbumID: "al1", Artist: "Synthetic", ArtistID: "ar1", CoverArt: "al1",
			Suffix: "mp3", ContentType: "audio/mpeg", Track: 2, Duration: 180, BitRate: 320, SamplingRate: 44100,
			Data: append([]byte("ID3\x04"), bytes.Repeat([]byte{2}, 4096)...)},
		{ID: "s3", Title: "Old Tape", Album: "Archive", AlbumID: "al2", Artist: "Synthetic", ArtistID: "ar1", CoverArt: "al2",
			Suffix: "wma", ContentType: "audio/x-ms-wma", Track: 1, Duration: 200, BitRate: 192, SamplingRate: 44100,
			Data: bytes.Repeat([]byte{3}, 4096)},
	}
	s.Playlists = map[string][]string{"Evening": {"s2", "s1"}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Calls returns the calls the server answered, the last last.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// Starred reports whether the song of id is starred.
func (s *Server) Starred(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starred[id]
}

// Star stars the song of id, as another app of the user's would.
func (s *Server) Star(id string) {
	s.mu.Lock()
	s.starred[id] = true
	s.mu.Unlock()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/rest/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	method = strings.TrimSuffix(method, ".view")
	q := r.URL.Query()
	plain, code := s.signIn(method, q)
	params := map[string][]string{}
	for k, v := range q {
		switch k {
		case "u", "p", "t", "s", "apiKey", "v", "c", "f":
		default:
			params[k] = v
		}
	}
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: method, Params: params, Plain: plain})
	s.mu.Unlock()
	if code != 0 {
		s.fail(w, code)
		return
	}
	switch method {
	case "ping":
		s.ok(w, nil)
	case "getOpenSubsonicExtensions":
		ext := []map[string]any{{"name": "transcodeOffset", "versions": []int{1}}}
		if s.APIKey != "" {
			ext = append(ext, map[string]any{"name": "apiKeyAuthentication", "versions": []int{1}})
		}
		s.ok(w, map[string]any{"openSubsonicExtensions": ext})
	case "tokenInfo":
		s.ok(w, map[string]any{"tokenInfo": map[string]any{"username": s.User}})
	case "search3":
		word := strings.ToLower(q.Get("query"))
		var songs []any
		albums := map[string]bool{}
		var albumList []any
		for _, song := range s.Songs {
			if strings.Contains(strings.ToLower(song.Title+" "+song.Album+" "+song.Artist), word) {
				songs = append(songs, s.child(song))
				if !albums[song.AlbumID] {
					albums[song.AlbumID] = true
					albumList = append(albumList, s.album(song.AlbumID, false))
				}
			}
		}
		s.ok(w, map[string]any{"searchResult3": map[string]any{"artist": []any{s.artist(false)}, "album": albumList, "song": songs}})
	case "getAlbum":
		if !s.hasAlbum(q.Get("id")) {
			s.fail(w, 70)
			return
		}
		s.ok(w, map[string]any{"album": s.album(q.Get("id"), true)})
	case "getArtist":
		if q.Get("id") != "ar1" {
			s.fail(w, 70)
			return
		}
		s.ok(w, map[string]any{"artist": s.artist(true)})
	case "getArtists":
		s.ok(w, map[string]any{"artists": map[string]any{"ignoredArticles": "The", "index": []any{
			map[string]any{"name": "S", "artist": []any{s.artist(false)}},
		}}})
	case "getAlbumList2":
		list := []any{s.album("al1", false), s.album("al2", false)}
		if off, _ := strconv.Atoi(q.Get("offset")); off > 0 {
			list = nil
		}
		s.ok(w, map[string]any{"albumList2": map[string]any{"album": list}})
	case "getPlaylists":
		var ps []any
		for name, ids := range s.Playlists {
			ps = append(ps, map[string]any{"id": "pl-" + name, "name": name, "owner": s.User, "public": true,
				"songCount": len(ids), "duration": 484, "created": "2023-03-16T03:18:41+00:00", "changed": "2023-03-16T03:18:41+00:00"})
		}
		s.ok(w, map[string]any{"playlists": map[string]any{"playlist": ps}})
	case "getPlaylist":
		name, _ := strings.CutPrefix(q.Get("id"), "pl-")
		ids, ok := s.Playlists[name]
		if !ok {
			s.fail(w, 70)
			return
		}
		var entry []any
		for _, id := range ids {
			if song, ok := s.song(id); ok {
				entry = append(entry, s.child(song))
			}
		}
		s.ok(w, map[string]any{"playlist": map[string]any{"id": "pl-" + name, "name": name, "owner": s.User, "public": true,
			"songCount": len(ids), "duration": 484, "entry": entry}})
	case "getStarred2":
		var songs []any
		for _, song := range s.Songs {
			if s.Starred(song.ID) {
				songs = append(songs, s.child(song))
			}
		}
		s.ok(w, map[string]any{"starred2": map[string]any{"artist": []any{}, "album": []any{}, "song": songs}})
	case "star", "unstar":
		s.mu.Lock()
		for _, id := range q["id"] {
			s.starred[id] = method == "star"
		}
		s.mu.Unlock()
		s.ok(w, nil)
	case "getRandomSongs":
		var songs []any
		for _, song := range s.Songs {
			songs = append(songs, s.child(song))
		}
		s.ok(w, map[string]any{"randomSongs": map[string]any{"song": songs}})
	case "getSong":
		song, ok := s.song(q.Get("id"))
		if !ok {
			s.fail(w, 70)
			return
		}
		s.ok(w, map[string]any{"song": s.child(song)})
	case "scrobble":
		s.ok(w, nil)
	case "stream":
		song, ok := s.song(q.Get("id"))
		if !ok {
			s.fail(w, 70)
			return
		}
		if q.Get("format") == "raw" {
			w.Header().Set("Content-Type", song.ContentType)
			if s.NoRanges {
				w.Header().Set("Content-Length", strconv.Itoa(len(song.Data)))
				w.Write(song.Data)
				return
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(song.Data))
			return
		}
		// A transcode, as it is made: no size, no ranges.
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write(Transcode[:len(Transcode)/2])
		if s.Hold != nil {
			w.(http.Flusher).Flush()
			select {
			case <-s.Hold:
			case <-r.Context().Done():
				return
			}
		}
		if s.Drop {
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		w.Write(Transcode[len(Transcode)/2:])
	case "getCoverArt":
		w.Header().Set("Content-Type", "image/png")
		w.Write(pixel)
	default:
		s.fail(w, 0)
	}
}

// signIn checks the sign-in of a call of method: it returns whether it
// signed in with the password itself, and the code of the error to answer
// with, 0 for none.
func (s *Server) signIn(method string, q map[string][]string) (plain bool, code int) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	if method == "getOpenSubsonicExtensions" {
		return false, 0 // OpenSubsonic: public
	}
	switch key, user := get("apiKey"), get("u"); {
	case key != "" && user != "":
		return false, 43
	case key != "" && s.APIKey == "":
		return false, 42
	case key != "":
		if key != s.APIKey {
			return false, 44
		}
		return false, 0
	case user != s.User:
		return false, 40
	}
	if p := get("p"); p != "" {
		pw := p
		if h, ok := strings.CutPrefix(p, "enc:"); ok {
			b, _ := hex.DecodeString(h)
			pw = string(b)
		}
		if pw != s.Password {
			return true, 40
		}
		return true, 0
	}
	if s.NoTokens {
		return false, 41
	}
	t, salt := get("t"), get("s")
	sum := md5.Sum([]byte(s.Password + salt))
	if len(salt) < 6 || t != hex.EncodeToString(sum[:]) {
		return false, 40
	}
	return false, 0
}

// messages are the API's messages of its errors.
var messages = map[int]string{
	0: "A generic error.", 40: "Wrong username or password.", 41: "Token authentication not supported for LDAP users.",
	42: "Provided authentication mechanism not supported.", 43: "Multiple conflicting authentication mechanisms provided.",
	44: "Invalid API key.", 70: "The requested data was not found.",
}

func (s *Server) envelope(status string) map[string]any {
	e := map[string]any{"status": status, "version": "1.16.1"}
	if s.Type != "" {
		e["type"], e["serverVersion"], e["openSubsonic"] = s.Type, "0.53.3 (test)", true
	}
	return e
}

func (s *Server) ok(w http.ResponseWriter, payload map[string]any) {
	e := s.envelope("ok")
	for k, v := range payload {
		e[k] = v
	}
	write(w, e)
}

func (s *Server) fail(w http.ResponseWriter, code int) {
	e := s.envelope("failed")
	e["error"] = map[string]any{"code": code, "message": messages[code]}
	write(w, e)
}

func write(w http.ResponseWriter, e map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"subsonic-response": e})
}

func (s *Server) song(id string) (Song, bool) {
	for _, song := range s.Songs {
		if song.ID == id {
			return song, true
		}
	}
	return Song{}, false
}

func (s *Server) hasAlbum(id string) bool {
	return slices.ContainsFunc(s.Songs, func(song Song) bool { return song.AlbumID == id })
}

// child is a song as the API gives it, the Child of OpenSubsonic's
// example of getPlaylist.
func (s *Server) child(song Song) map[string]any {
	c := map[string]any{"id": song.ID, "parent": song.AlbumID, "title": song.Title, "isDir": false, "isVideo": false, "type": "music",
		"albumId": song.AlbumID, "album": song.Album, "artistId": song.ArtistID, "artist": song.Artist, "coverArt": song.CoverArt,
		"duration": song.Duration, "bitRate": song.BitRate, "samplingRate": song.SamplingRate, "channelCount": 2,
		"track": song.Track, "year": 2007, "genre": "Electronic", "size": len(song.Data), "discNumber": 1,
		"suffix": song.Suffix, "contentType": song.ContentType, "playCount": 8,
		"path": song.Artist + "/" + song.Album + "/" + song.Title + "." + song.Suffix}
	if song.BitDepth > 0 {
		c["bitDepth"] = song.BitDepth
	}
	if s.Starred(song.ID) {
		c["starred"] = "2023-03-16T03:18:41+00:00"
	}
	return c
}

// album is an AlbumID3, with its songs when withSongs.
func (s *Server) album(id string, withSongs bool) map[string]any {
	var songs []any
	a := map[string]any{"id": id, "songCount": 0, "duration": 0, "created": "2023-03-16T03:18:41+00:00", "year": 2007}
	for _, song := range s.Songs {
		if song.AlbumID == id {
			a["name"], a["artist"], a["artistId"], a["coverArt"] = song.Album, song.Artist, song.ArtistID, song.CoverArt
			a["songCount"] = a["songCount"].(int) + 1
			songs = append(songs, s.child(song))
		}
	}
	if withSongs {
		a["song"] = songs
	}
	return a
}

// artist is the library's artist, with their albums when withAlbums.
func (s *Server) artist(withAlbums bool) map[string]any {
	a := map[string]any{"id": "ar1", "name": "Synthetic", "coverArt": "ar-ar1", "albumCount": 2}
	if withAlbums {
		a["album"] = []any{s.album("al1", false), s.album("al2", false)}
	}
	return a
}

// pixel is a PNG of one pixel, a cover.
var pixel = func() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	return b.Bytes()
}()
