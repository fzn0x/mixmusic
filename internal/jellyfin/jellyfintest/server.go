// Package jellyfintest is a Jellyfin server for tests: it answers the
// calls MixMusic makes as Jellyfin's API documents them
// (https://api.jellyfin.org/), in JSON whose fields are in PascalCase, from
// a small music library of one user, and checks each call's token. An Emby
// server (NewEmby) answers as Emby's API documents them
// (https://dev.emby.media/), and not the forms the client keeps for
// Jellyfin.
package jellyfintest

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Song is a song of the library, with the bytes of its file.
type Song struct {
	ID, Name, AlbumID, Album, ArtistID, Artist, Container, Codec string
	Index, Seconds, Kbps, SampleRate, BitDepth                   int
	Data                                                         []byte
}

// Server is a Jellyfin server of one user, who signs in with User and
// Password, or an Emby server when Emby is set.
type Server struct {
	*httptest.Server
	User, Password string
	Songs          []Song
	Emby           bool

	mu        sync.Mutex
	token     string
	favorites map[string]bool
	played    map[string]string
	calls     []Call
}

// Call is a request the server answered: its method, path, query, and
// Authorization header.
type Call struct {
	Method, Path  string
	Query         map[string][]string
	Authorization string
	Body          map[string]any
}

// Token is the access token the server gives its user.
const Token = "8ac3a7abaff943ba9adea7f8754da7f8"

// UserID is the user's ID.
const UserID = "4e4b7a2c90f84d6c8b1e2a3f5d6c7b8a"

// New starts a server of user and password, with two songs of one album,
// a song in Apple Lossless of another, and a playlist.
func New(user, password string) *Server {
	return start(user, password, false)
}

// NewEmby starts an Emby server of the library New's has.
func NewEmby(user, password string) *Server {
	return start(user, password, true)
}

func start(user, password string, emby bool) *Server {
	s := &Server{User: user, Password: password, Emby: emby, favorites: map[string]bool{}, played: map[string]string{}}
	s.Songs = []Song{
		{ID: "a1", Name: "BrownSmoke", AlbumID: "al1", Album: "Colorsmoke EP", ArtistID: "ar1", Artist: "Synthetic", Container: "flac", Codec: "flac",
			Index: 1, Seconds: 304, Kbps: 880, SampleRate: 44100, BitDepth: 16, Data: append([]byte("fLaC"), bytes.Repeat([]byte{1}, 4096)...)},
		{ID: "a2", Name: "GreySmoke", AlbumID: "al1", Album: "Colorsmoke EP", ArtistID: "ar1", Artist: "Synthetic", Container: "mp3", Codec: "mp3",
			Index: 2, Seconds: 180, Kbps: 320, SampleRate: 44100, Data: append([]byte("ID3\x04"), bytes.Repeat([]byte{2}, 4096)...)},
		{ID: "a3", Name: "Old Tape", AlbumID: "al2", Album: "Archive", ArtistID: "ar1", Artist: "Synthetic", Container: "mov,mp4,m4a,3gp,3g2,mj2", Codec: "alac",
			Index: 1, Seconds: 200, Kbps: 900, SampleRate: 48000, Data: bytes.Repeat([]byte{3}, 4096)},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Calls returns the calls the server answered, the last last.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// Favorite reports whether the item of id is a favourite.
func (s *Server) Favorite(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.favorites[id]
}

// Played returns when the item of id was marked played, "" if never.
func (s *Server) Played(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.played[id]
}

// tokenRe reads the token of a MediaBrowser Authorization header.
var tokenRe = regexp.MustCompile(`Token="([^"]*)"`)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	var body map[string]any
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Authorization: auth, Body: body})
	token := s.token
	s.mu.Unlock()
	q := r.URL.Query()
	switch {
	case r.URL.Path == "/System/Info/Public" && s.Emby:
		// Emby 4.9's answer: no ProductName, which Jellyfin added.
		write(w, map[string]any{"LocalAddresses": []string{}, "RemoteAddresses": []string{}, "ServerName": "living-room",
			"Version": "4.9.1.21", "Id": "b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5"})
		return
	case r.URL.Path == "/System/Info/Public":
		write(w, map[string]any{"LocalAddress": "http://192.168.1.10:8096", "ServerName": "living-room", "Version": "10.11.0",
			"ProductName": "Jellyfin Server", "OperatingSystem": "", "Id": "f2a7c4f0b6c84e7da4f0e4d4b2d3e1a0", "StartupWizardCompleted": true})
		return
	case r.URL.Path == "/Users/AuthenticateByName" && r.Method == http.MethodPost:
		if s.Emby && !strings.Contains(auth, "Client=") {
			// Emby signs in only a client that names itself.
			http.Error(w, "Value cannot be null. (Parameter 'appName')", http.StatusBadRequest)
			return
		}
		if !strings.HasPrefix(auth, "MediaBrowser ") || !strings.Contains(auth, `Client="MixMusic"`) ||
			body["Username"] != s.User || body["Pw"] != s.Password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		s.mu.Lock()
		s.token = Token
		s.mu.Unlock()
		write(w, map[string]any{"User": map[string]any{"Name": s.User, "Id": UserID, "ServerId": "f2a7c4f0b6c84e7da4f0e4d4b2d3e1a0"},
			"AccessToken": Token, "ServerId": "f2a7c4f0b6c84e7da4f0e4d4b2d3e1a0"})
		return
	case strings.HasPrefix(r.URL.Path, "/Items/") && strings.Contains(r.URL.Path, "/Images/"):
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
		w.Header().Set("Content-Type", "image/png")
		w.Write(b.Bytes())
		return
	}
	if m := tokenRe.FindStringSubmatch(auth); m == nil || m[1] == "" || m[1] != token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := r.URL.Path
	if s.Emby {
		var ok bool
		if path, ok = embyPath(path); !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
	}
	switch {
	case path == "/Items":
		s.items(w, q)
	case path == "/Artists" || path == "/Artists/AlbumArtists":
		write(w, map[string]any{"Items": []any{s.artist()}, "TotalRecordCount": 1, "StartIndex": 0})
	case strings.HasPrefix(path, "/Items/"):
		id := strings.TrimPrefix(path, "/Items/")
		it, ok := s.item(id)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		write(w, it)
	case strings.HasPrefix(path, "/Playlists/") && strings.HasSuffix(path, "/Items"):
		write(w, map[string]any{"Items": []any{s.song(s.Songs[1]), s.song(s.Songs[0])}, "TotalRecordCount": 2, "StartIndex": 0})
	case strings.HasPrefix(path, "/UserFavoriteItems/"):
		id := strings.TrimPrefix(path, "/UserFavoriteItems/")
		s.mu.Lock()
		s.favorites[id] = r.Method == http.MethodPost
		s.mu.Unlock()
		write(w, map[string]any{"IsFavorite": r.Method == http.MethodPost, "ItemId": id})
	case strings.HasPrefix(path, "/UserPlayedItems/"):
		id := strings.TrimPrefix(path, "/UserPlayedItems/")
		date := q.Get("datePlayed")
		if s.Emby {
			// Emby's date, in UTC, of no other form.
			date = q.Get("DatePlayed")
			if _, err := time.Parse("20060102150405", date); err != nil {
				http.Error(w, "String was not recognized as a valid DateTime.", http.StatusBadRequest)
				return
			}
		}
		s.mu.Lock()
		s.played[id] = date
		s.mu.Unlock()
		write(w, map[string]any{"Played": true, "ItemId": id})
	case path == "/Sessions/Playing" || path == "/Sessions/Logout":
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(path, "/Audio/") && strings.HasSuffix(path, "/stream"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/Audio/"), "/stream")
		for _, song := range s.Songs {
			if song.ID != id {
				continue
			}
			if q.Get("static") == "true" {
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(song.Data))
				return
			}
			// A transcode, as it is made: no size, no ranges.
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Write([]byte("ID3\x04"))
			w.Write(bytes.Repeat([]byte{9}, 2048))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// embyPath is the path an Emby call of path is answered as: the calls of
// the user's items are of the user there, and the forms the client keeps
// for Jellyfin are not found.
func embyPath(path string) (string, bool) {
	user := "/Users/" + UserID
	switch {
	case path == "/Items" || strings.HasPrefix(path, "/Items/") || strings.HasPrefix(path, "/UserFavoriteItems/") ||
		strings.HasPrefix(path, "/UserPlayedItems/"):
		return "", false
	case path == user+"/Items" || strings.HasPrefix(path, user+"/Items/"):
		return strings.TrimPrefix(path, user), true
	case strings.HasPrefix(path, user+"/FavoriteItems/"):
		return "/UserFavoriteItems/" + strings.TrimPrefix(path, user+"/FavoriteItems/"), true
	case strings.HasPrefix(path, user+"/PlayedItems/"):
		return "/UserPlayedItems/" + strings.TrimPrefix(path, user+"/PlayedItems/"), true
	case strings.HasPrefix(path, "/Users/"):
		return "", false
	}
	return path, true
}

// items answers /Items, of the kinds and the filters asked.
func (s *Server) items(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	var out []any
	switch get("includeItemTypes") {
	case "Audio":
		for _, song := range s.Songs {
			if p := get("parentId"); p != "" && song.AlbumID != p {
				continue
			}
			if get("filters") == "IsFavorite" && !s.Favorite(song.ID) {
				continue
			}
			if t := strings.ToLower(get("searchTerm")); t != "" && !strings.Contains(strings.ToLower(song.Name), t) {
				continue
			}
			out = append(out, s.song(song))
		}
	case "MusicAlbum":
		out = []any{s.album("al1"), s.album("al2")}
		by := "albumArtistIds"
		if s.Emby {
			by = "ArtistIds"
		}
		if a := get(by); a != "" && a != "ar1" {
			out = nil
		}
		if s.Emby && get("ArtistIds") != "" && get("ArtistType") != "AlbumArtist" {
			// Emby's ArtistIds alone takes in the albums the artist has a
			// track on, as a compilation.
			out = append(out, map[string]any{"Id": "al9", "Name": "Night Drive", "Type": "MusicAlbum", "ProductionYear": 2010,
				"ImageTags": map[string]string{}, "AlbumArtists": []any{map[string]any{"Name": "Various Artists", "Id": "ar9"}},
				"AlbumArtist": "Various Artists", "ChildCount": 14})
		}
		if t := strings.ToLower(get("searchTerm")); t != "" {
			out = nil
			if strings.Contains("colorsmoke ep", t) {
				out = []any{s.album("al1")}
			}
		}
	case "Playlist":
		out = []any{map[string]any{"Id": "pl1", "Name": "Evening", "Type": "Playlist", "ChildCount": 2, "MediaType": "Audio",
			"ImageTags": map[string]string{"Primary": "t-pl1"}}}
	}
	if limit, err := strconv.Atoi(get("limit")); err == nil && len(out) > limit {
		out = out[:limit]
	}
	write(w, map[string]any{"Items": out, "TotalRecordCount": len(out), "StartIndex": 0})
}

// item is the item of id: a song, an album, the artist or the playlist.
func (s *Server) item(id string) (map[string]any, bool) {
	for _, song := range s.Songs {
		if song.ID == id {
			return s.song(song), true
		}
	}
	switch id {
	case "al1", "al2":
		return s.album(id), true
	case "ar1":
		return s.artist(), true
	case "pl1":
		return map[string]any{"Id": "pl1", "Name": "Evening", "Type": "Playlist", "ChildCount": 2}, true
	}
	return nil, false
}

// song is a song as a BaseItemDto, with its media source.
func (s *Server) song(song Song) map[string]any {
	var depth any // null for a codec with none
	if song.BitDepth > 0 {
		depth = song.BitDepth
	}
	return map[string]any{"Id": song.ID, "Name": song.Name, "Type": "Audio", "MediaType": "Audio", "Album": song.Album, "AlbumId": song.AlbumID,
		"AlbumPrimaryImageTag": "t-" + song.AlbumID, "Artists": []string{song.Artist}, "ArtistItems": []any{map[string]any{"Name": song.Artist, "Id": song.ArtistID}},
		"AlbumArtist": song.Artist, "RunTimeTicks": int64(song.Seconds) * 10000000, "IndexNumber": song.Index, "ParentIndexNumber": 1,
		"ProductionYear": 2007, "Container": song.Container, "ImageTags": map[string]string{},
		"UserData": map[string]any{"IsFavorite": s.Favorite(song.ID), "PlayCount": 8, "Played": true},
		"MediaSources": []any{map[string]any{"Container": song.Container, "Size": len(song.Data), "Bitrate": song.Kbps * 1000,
			"MediaStreams": []any{map[string]any{"Type": "Audio", "Codec": song.Codec, "SampleRate": song.SampleRate, "BitRate": song.Kbps * 1000, "BitDepth": depth}}}}}
}

// album is an album as a BaseItemDto.
func (s *Server) album(id string) map[string]any {
	a := map[string]any{"Id": id, "Type": "MusicAlbum", "ProductionYear": 2007, "ImageTags": map[string]string{"Primary": "t-" + id},
		"AlbumArtists": []any{map[string]any{"Name": "Synthetic", "Id": "ar1"}}, "AlbumArtist": "Synthetic"}
	n := 0
	for _, song := range s.Songs {
		if song.AlbumID == id {
			a["Name"] = song.Album
			n++
		}
	}
	a["ChildCount"] = n
	return a
}

// artist is the library's artist, as a BaseItemDto.
func (s *Server) artist() map[string]any {
	return map[string]any{"Id": "ar1", "Name": "Synthetic", "Type": "MusicArtist", "ImageTags": map[string]string{"Primary": "t-ar1"}}
}

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
