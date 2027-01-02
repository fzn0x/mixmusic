// Package plextest is Plex for tests: plex.tv's sign-in by a code and its
// list of an account's servers, and a Plex Media Server, in one server,
// which answer the calls MixMusic makes as Plex's API documents them
// (https://developer.plex.tv/pms/), in JSON, from a small music library,
// and check each call's token: the account's on plex.tv, the server's on
// the server.
package plextest

import (
	"bytes"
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

const (
	// AccountToken is the token plex.tv gives once the code was typed,
	// and ServerToken the one the server takes, which plex.tv lists.
	AccountToken = "acct-9f2e7d"
	ServerToken  = "srv-4c1a8b"
	// MachineID is the server's ID, and Code the code of the sign-in.
	MachineID = "5f0e3a9d2c7b4e1f8a6d0c3b9e2f7a14"
	Code      = "K7QX"
	// PinID is the ID of the code.
	PinID = 7781
	// User is the account's name.
	User = "ada"
)

// Song is a song of the library, with the bytes of its file.
type Song struct {
	Key, Title, AlbumKey, Album, Artist, Container, Codec string
	Index, Seconds, Kbps, SampleRate, BitDepth            int
	Data                                                  []byte
}

// Server is plex.tv and a Plex server of one account.
type Server struct {
	*httptest.Server
	Songs []Song

	mu sync.Mutex
	// linked is set once the user typed the code, gone once it ran out.
	linked, gone bool
	// others are more servers the account reaches, by name.
	others []string
	// refuse has the server refuse every stream, as one out of bandwidth;
	// lax has it ignore the filters of a list; page bounds its pages, 0
	// for none; second has it keep a second music library, of nothing.
	refuse   bool
	revoked  bool
	lax      bool
	page     int
	second   bool
	ratings  map[string]string
	played   map[string]int
	timeline []string
	calls    []Call
}

// Call is a request the server answered: its method, path, query, and
// the headers of who called.
type Call struct {
	Method, Path string
	Query        map[string][]string
	Header       http.Header
}

// New starts plex.tv and a server of two songs of one album, a song in
// Apple Lossless of another, and a playlist.
func New() *Server {
	s := &Server{ratings: map[string]string{}, played: map[string]int{}}
	s.Songs = []Song{
		{Key: "101", Title: "BrownSmoke", AlbumKey: "201", Album: "Colorsmoke EP", Artist: "Synthetic", Container: "flac", Codec: "flac",
			Index: 1, Seconds: 304, Kbps: 880, SampleRate: 44100, BitDepth: 16, Data: append([]byte("fLaC"), bytes.Repeat([]byte{1}, 4096)...)},
		{Key: "102", Title: "GreySmoke", AlbumKey: "201", Album: "Colorsmoke EP", Artist: "Synthetic", Container: "mp3", Codec: "mp3",
			Index: 2, Seconds: 180, Kbps: 320, SampleRate: 44100, Data: append([]byte("ID3\x04"), bytes.Repeat([]byte{2}, 4096)...)},
		{Key: "103", Title: "Old Tape", AlbumKey: "202", Album: "Archive", Artist: "Synthetic", Container: "mp4", Codec: "alac",
			Index: 1, Seconds: 200, Kbps: 900, SampleRate: 48000, BitDepth: 16, Data: bytes.Repeat([]byte{3}, 4096)},
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Link has the user type the code, as at plex.tv/link.
func (s *Server) Link() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.linked = true
}

// Expire has the code run out before it was typed.
func (s *Server) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = true
}

// AddServer has the account reach another server, of name, which answers
// at no address.
func (s *Server) AddServer(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.others = append(s.others, name)
}

// RefuseStreams has the server refuse every stream, as one with no
// bandwidth left.
func (s *Server) RefuseStreams() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = true
}

// Revoke has the server no longer take its token, as once it's no longer
// shared with the account.
func (s *Server) Revoke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revoked = true
}

// IgnoreFilters has the server ignore the filters of a list, as a server
// that doesn't know one does.
func (s *Server) IgnoreFilters() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lax = true
}

// PageSize has the server send at most n items a page, whatever the size
// asked, as Plex may.
func (s *Server) PageSize(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.page = n
}

// SecondLibrary has the server keep a second music library, empty, whose
// search finds what the first's does, as Plex's searches across them.
func (s *Server) SecondLibrary() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.second = true
}

// Rating returns the rating the song of key has, "" for none.
func (s *Server) Rating(key string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ratings[key]
}

// Played returns how many plays of the song of key were told.
func (s *Server) Played(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.played[key]
}

// Timeline returns the songs told as playing, the last last.
func (s *Server) Timeline() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.timeline)
}

// Calls returns the calls the server answered, the last last.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// token is the token of r: its header, else its query, as Plex takes both.
func token(r *http.Request) string {
	if t := r.Header.Get("X-Plex-Token"); t != "" {
		return t
	}
	return r.URL.Query().Get("X-Plex-Token")
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.calls = append(s.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone()})
	s.mu.Unlock()
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/v2/") {
		s.plexTV(w, r)
		return
	}
	// Every call says who calls, as Plex asks.
	if r.Header.Get("X-Plex-Client-Identifier") == "" || r.Header.Get("X-Plex-Product") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	switch path {
	case "/identity":
		write(w, map[string]any{"MediaContainer": map[string]any{"size": 0, "claimed": true, "machineIdentifier": MachineID, "version": "1.41.3.9314"}})
		return
	case "/photo/:/transcode":
		if token(r) != ServerToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
		w.Header().Set("Content-Type", "image/png")
		w.Write(b.Bytes())
		return
	}
	s.mu.Lock()
	revoked := s.revoked
	s.mu.Unlock()
	if token(r) != ServerToken || revoked {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte("<html><head><title>Unauthorized</title></head><body><h1>401 Unauthorized</h1></body></html>"))
		return
	}
	q := r.URL.Query()
	s.mu.Lock()
	refuse := s.refuse
	s.mu.Unlock()
	switch {
	case path == "/":
		write(w, container(map[string]any{"friendlyName": "Living room", "machineIdentifier": MachineID, "version": "1.41.3.9314"}))
	case path == "/library/sections":
		dirs := []any{
			map[string]any{"key": "1", "type": "artist", "title": "Music", "agent": "tv.plex.agents.music"},
			map[string]any{"key": "2", "type": "movie", "title": "Films"},
		}
		if s.hasSecond() {
			dirs = append(dirs, map[string]any{"key": "3", "type": "artist", "title": "Live"})
		}
		write(w, container(map[string]any{"size": len(dirs), "Directory": dirs}))
	case path == "/library/sections/1/all":
		s.all(w, q)
	case path == "/library/sections/3/all" && s.hasSecond():
		write(w, container(map[string]any{"size": 0, "totalSize": 0, "Metadata": []any{}}))
	case strings.HasPrefix(path, "/library/metadata/"):
		s.metadata(w, strings.TrimPrefix(path, "/library/metadata/"))
	case path == "/playlists":
		write(w, container(map[string]any{"size": 1, "Metadata": []any{s.playlist()}}))
	case path == "/playlists/401":
		write(w, container(map[string]any{"size": 1, "Metadata": []any{s.playlist()}}))
	case path == "/playlists/401/items":
		write(w, container(map[string]any{"size": 2, "totalSize": 2, "Metadata": []any{s.song(s.Songs[1]), s.song(s.Songs[0])}}))
	case path == "/hubs/search":
		s.search(w, strings.ToLower(q.Get("query")))
	case path == "/:/rate" && r.Method == http.MethodPut && q.Get("identifier") == "com.plexapp.plugins.library":
		s.mu.Lock()
		if q.Get("rating") == "-1" {
			delete(s.ratings, q.Get("key"))
		} else {
			s.ratings[q.Get("key")] = q.Get("rating")
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	case path == "/:/scrobble" && r.Method == http.MethodPut && q.Get("identifier") == "com.plexapp.plugins.library":
		s.mu.Lock()
		s.played[q.Get("key")]++
		s.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	case path == "/:/timeline" && r.Method == http.MethodPost:
		s.mu.Lock()
		s.timeline = append(s.timeline, q.Get("ratingKey")+" "+q.Get("state"))
		s.mu.Unlock()
		write(w, map[string]any{"MediaContainer": map[string]any{"size": 0}})
	case strings.HasPrefix(path, "/library/parts/"):
		if refuse {
			w.WriteHeader(509)
			return
		}
		for _, song := range s.Songs {
			if path == partKey(song) {
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(song.Data))
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	case path == "/music/:/transcode/universal/decision":
		// The Generic platform alone, as the query names it: another in a
		// header makes it fail, as Plex's did for Linux and Mac.
		if p := r.Header.Get("X-Plex-Platform"); p != "" && p != "Generic" || q.Get("X-Plex-Platform") != "Generic" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		code, text := 1001, "Direct play not available; Conversion OK."
		if refuse {
			code, text = 2000, "Not enough bandwidth"
		}
		write(w, container(map[string]any{"generalDecisionCode": code, "generalDecisionText": text}))
	case path == "/music/:/transcode/universal/start.mp3":
		if q.Get("X-Plex-Platform") != "Generic" || q.Get("musicBitrate") == "" || !strings.Contains(q.Get("X-Plex-Client-Profile-Extra"), "container=mp3") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// A transcode, as it is made: no size, no ranges.
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("ID3\x04"))
		w.Write(bytes.Repeat([]byte{9}, 2048))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// plexTV answers plex.tv's calls: the code, whether it was typed, the
// user and the servers.
func (s *Server) plexTV(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Plex-Client-Identifier") == "" || r.Header.Get("X-Plex-Product") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	linked, gone, others := s.linked, s.gone, slices.Clone(s.others)
	s.mu.Unlock()
	path := r.URL.Path
	switch {
	case path == "/api/v2/pins" && r.Method == http.MethodPost:
		write(w, map[string]any{"id": PinID, "code": Code, "trusted": false, "authToken": nil})
	case path == "/api/v2/pins/"+strconv.Itoa(PinID) && r.Method == http.MethodGet:
		if gone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var tok any
		if linked {
			tok = AccountToken
		}
		write(w, map[string]any{"id": PinID, "code": Code, "authToken": tok})
	case path == "/api/v2/user":
		if token(r) != AccountToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		write(w, map[string]any{"id": 1, "username": User, "title": User})
	case path == "/api/v2/resources":
		if token(r) != AccountToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		out := []any{
			map[string]any{"name": "Phone", "clientIdentifier": "c-phone", "provides": "client,player"},
			map[string]any{"name": "Living room", "clientIdentifier": MachineID, "accessToken": ServerToken, "provides": "server",
				"owned": true, "connections": []any{
					// An address that doesn't answer, over the internet, and
					// on the local network one of a name that doesn't
					// resolve, as behind a router that guards against DNS
					// rebinding, whose address and port answer.
					map[string]any{"protocol": "https", "uri": "https://127.0.0.1:9", "local": false, "relay": false},
					map[string]any{"protocol": "https", "uri": "https://127-0-0-1.x.plex.direct.invalid:" + s.port(), "address": "127.0.0.1",
						"port": s.port(), "local": true, "relay": false},
				}},
		}
		for i, name := range others {
			out = append(out, map[string]any{"name": name, "clientIdentifier": "other-" + strconv.Itoa(i), "accessToken": "other", "provides": "server",
				"owned": "0", "connections": []any{map[string]any{"protocol": "http", "uri": "http://127.0.0.1:9", "local": "0", "relay": "1"}}})
		}
		write(w, out)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// port is the port the server answers at.
func (s *Server) port() string {
	return s.URL[strings.LastIndex(s.URL, ":")+1:]
}

// all answers a music library's list, of the kind asked.
func (s *Server) all(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	var out []any
	switch get("type") {
	case "8":
		out = []any{s.artist()}
	case "9":
		out = []any{s.album("201"), s.album("202")}
	case "10":
		s.mu.Lock()
		lax := s.lax
		s.mu.Unlock()
		for _, song := range s.Songs {
			if min := get("userRating>>"); min != "" && !lax {
				r, err := strconv.Atoi(s.Rating(song.Key))
				if m, _ := strconv.Atoi(min); err != nil || r <= m {
					continue
				}
			}
			out = append(out, s.song(song))
		}
	}
	if limit, err := strconv.Atoi(get("limit")); err == nil && len(out) > limit {
		out = out[:limit]
	}
	total := len(out)
	start, _ := strconv.Atoi(get("X-Plex-Container-Start"))
	size, err := strconv.Atoi(get("X-Plex-Container-Size"))
	if err != nil {
		size = total
	}
	s.mu.Lock()
	if s.page > 0 && size > s.page {
		size = s.page
	}
	s.mu.Unlock()
	out = out[min(start, total):min(start+size, total)]
	write(w, container(map[string]any{"size": len(out), "totalSize": total, "offset": start, "Metadata": out}))
}

// hasSecond reports whether the server keeps a second music library.
func (s *Server) hasSecond() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.second
}

// metadata answers /library/metadata/<key>, and its children.
func (s *Server) metadata(w http.ResponseWriter, rest string) {
	key, children := strings.CutSuffix(rest, "/children")
	var out []any
	switch {
	case key == "301" && children:
		out = []any{s.album("201"), s.album("202")}
	case key == "301":
		out = []any{s.artist()}
	case (key == "201" || key == "202") && children:
		for _, song := range s.Songs {
			if song.AlbumKey == key {
				out = append(out, s.song(song))
			}
		}
	case key == "201" || key == "202":
		out = []any{s.album(key)}
	default:
		for _, song := range s.Songs {
			if song.Key == key && !children {
				out = []any{s.song(song)}
			}
		}
	}
	if out == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	write(w, container(map[string]any{"size": len(out), "Metadata": out}))
}

// search answers the hubs of a search for query.
func (s *Server) search(w http.ResponseWriter, query string) {
	var tracks, albums, artists []any
	for _, song := range s.Songs {
		if strings.Contains(strings.ToLower(song.Title), query) {
			tracks = append(tracks, s.song(song))
		}
	}
	if strings.Contains("colorsmoke ep", query) {
		albums = append(albums, s.album("201"))
	}
	if strings.Contains("synthetic", query) {
		artists = append(artists, s.artist())
	}
	// Plex names the items of some hubs Metadata, of others Directory.
	write(w, container(map[string]any{"size": 3, "Hub": []any{
		map[string]any{"type": "artist", "hubIdentifier": "artist", "size": len(artists), "Directory": artists},
		map[string]any{"type": "album", "hubIdentifier": "album", "size": len(albums), "Directory": albums},
		map[string]any{"type": "track", "hubIdentifier": "track", "size": len(tracks), "Metadata": tracks},
	}}))
}

// partKey is the path of the file of song.
func partKey(song Song) string {
	return "/library/parts/" + song.Key + "/1700000000/file." + song.Container
}

// song is a song as a track's Metadata, with its Media, its Part and its
// audio Stream, its numbers sometimes as strings, as Plex sends them.
func (s *Server) song(song Song) map[string]any {
	m := map[string]any{"ratingKey": song.Key, "key": "/library/metadata/" + song.Key, "type": "track", "title": song.Title,
		"parentRatingKey": song.AlbumKey, "grandparentRatingKey": "301", "parentTitle": song.Album, "grandparentTitle": song.Artist,
		"index": song.Index, "parentIndex": "1", "duration": song.Seconds * 1000, "parentYear": 2007,
		"thumb": "/library/metadata/" + song.AlbumKey + "/thumb/1700000000", "viewCount": 8,
		"Media": []any{map[string]any{"bitrate": song.Kbps, "audioCodec": song.Codec, "container": song.Container, "audioChannels": 2,
			"Part": []any{map[string]any{"key": partKey(song), "container": song.Container, "size": len(song.Data),
				"Stream": []any{map[string]any{"streamType": 2, "codec": song.Codec, "samplingRate": song.SampleRate, "bitDepth": song.BitDepth, "bitrate": song.Kbps}}}}}}}
	if r := s.Rating(song.Key); r != "" {
		m["userRating"] = r
	}
	return m
}

// album is an album as its Metadata.
func (s *Server) album(key string) map[string]any {
	a := map[string]any{"ratingKey": key, "key": "/library/metadata/" + key + "/children", "type": "album", "year": 2007,
		"parentRatingKey": "301", "parentTitle": "Synthetic", "thumb": "/library/metadata/" + key + "/thumb/1700000000"}
	n := 0
	for _, song := range s.Songs {
		if song.AlbumKey == key {
			a["title"] = song.Album
			n++
		}
	}
	a["leafCount"] = n
	return a
}

// artist is the library's artist, as their Metadata.
func (s *Server) artist() map[string]any {
	return map[string]any{"ratingKey": "301", "key": "/library/metadata/301/children", "type": "artist", "title": "Synthetic",
		"thumb": "/library/metadata/301/thumb/1700000000"}
}

// playlist is the account's playlist of music.
func (s *Server) playlist() map[string]any {
	return map[string]any{"ratingKey": "401", "key": "/playlists/401/items", "type": "playlist", "title": "Evening", "playlistType": "audio",
		"smart": "0", "leafCount": 2, "composite": "/playlists/401/composite/1700000000"}
}

// container is v as a MediaContainer.
func container(v map[string]any) map[string]any { return map[string]any{"MediaContainer": v} }

func write(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
