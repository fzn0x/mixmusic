package app

// The audio a cast device plays, which it fetches from MixMusic: the
// addresses the player plays are MixMusic's own, which no device can
// open, and YouTube's streams come through the proxy, which fetches them
// in chunks, waits for YouTube to serve them, and serves the cache and the
// downloads first. While casting, and only then, the proxy is served on
// the network the device is on, at an address of its own, to that device
// alone, under a path no one could guess.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/netutil"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/internal/upnp"
)

// castServer serves the proxy's audio to a cast device, while casting.
type castServer struct {
	ln     net.Listener
	srv    *http.Server
	token  string
	device net.IP
	proxy  http.Handler
	// dlna is set for a DLNA renderer, which gets DLNA's headers.
	dlna bool
	// fetched counts the requests of audio the device made.
	fetched atomic.Int64

	mu sync.Mutex
	// served are the addresses handed to the device, past the token,
	// by what they serve (castFormats); refused is set once a request
	// from another address was turned away.
	served  map[string]castServed
	refused bool
	// held are the files the songs cast and queued play from, by their paths
	// of the proxy, after their turns: a device asks for a song in parts, and
	// gets them all of the one it started with (#1662). turns counts, by the
	// songs' audio keys, the files let go before: a song's address has its
	// turn, as a device may keep what it fetched of an address, though told
	// not to, and would join it to another file.
	held  map[string]*stream.Held
	turns map[string]int
	// closing are the tracks of the music server let go of, whose audio the
	// offline cache may still be taking in.
	closing sync.WaitGroup
}

// castServed is what an address handed to a device serves: a path of the
// proxy, or the file of a song on this computer, as contentType, or song, a
// track of the user's music server; or, when cover is set, the cover of
// one, a file or what art gives. of is the stream whose audio or cover it
// is, as the player plays it: the address serves it only while that stream
// is cast or queued (keep).
type castServed struct {
	path, file  string
	contentType string
	song        *castSong
	cover       bool
	art         func(context.Context) ([]byte, error)
	of          string
}

// castConns is how many connections at once a renderer's server takes:
// a renderer opens one for each request, and some never close them.
const castConns = 8

// serveToCast serves proxy to the device at device, on the computer's
// address local, which reaches it, at a port of its own.
func serveToCast(local, device net.IP, proxy http.Handler) (*castServer, error) {
	return serveCast(local, device, proxy, false)
}

// serveCast is serveToCast, of a DLNA renderer when dlna: with DLNA's
// headers, over castConns connections at once.
func serveCast(local, device net.IP, proxy http.Handler, dlna bool) (*castServer, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(local.String(), "0"))
	if err != nil {
		return nil, err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		ln.Close()
		return nil, err
	}
	s := &castServer{ln: ln, token: hex.EncodeToString(b[:]), device: device, proxy: proxy, dlna: dlna,
		served: map[string]castServed{}, held: map[string]*stream.Held{}, turns: map[string]int{}}
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	if dlna {
		ln = netutil.LimitListener(ln, castConns)
	}
	go s.srv.Serve(ln)
	return s, nil
}

// serve hands the device the address at, past the token, which serves c. A
// track of the music server handed again there goes on with what was
// fetched of it, but over another sign-in: its address tells the audio, of
// the same quality.
func (s *castServer) serve(at string, c castServed) {
	c.of = streamKey(c.of)
	s.mu.Lock()
	defer s.mu.Unlock()
	if had := s.served[at].song; had != nil {
		if c.song != nil && c.song.conn == had.conn {
			c.song = had
		} else {
			s.drop(had)
		}
	}
	s.served[at] = c
}

// drop lets go of song, which no address serves any more. s.mu is held.
func (s *castServer) drop(song *castSong) {
	if song != nil {
		s.closing.Go(song.close)
	}
}

// keep serves, of the addresses handed to the device, only those of the
// streams of: the track cast, and the one queued on the device after it.
// The device can fetch no other file of this computer, nor its cover.
func (s *castServer) keep(of ...string) {
	for i := range of {
		of[i] = streamKey(of[i])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for at, c := range s.served {
		if c.of == "" || !slices.Contains(of, c.of) {
			delete(s.served, at)
			s.drop(c.song)
		}
	}
	gone := map[string]bool{}
	for path := range s.held {
		if key := castKey(path); !slices.ContainsFunc(of, func(of string) bool { return castKey(of) == key }) {
			delete(s.held, path)
			gone[key] = true
		}
	}
	for key := range gone {
		s.turns[key]++
	}
}

// anew has the song of the stream of play from the file found next, at an
// address of its own, as it's cast again: the one it started with may be gone
// from YouTube. What the device still asks for at the address before comes from
// the file before.
func (s *castServer) anew(of string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, before := castKey(of), false
	for path := range s.held {
		switch {
		case castKey(path) != key:
		case strings.HasPrefix(path, s.turn(key)+stream.Path("")):
			before = true
		default:
			delete(s.held, path) // of an address before the last
		}
	}
	if before {
		s.turns[key]++
	}
}

// turn is what the addresses of the song of key have before their path: nothing
// the first time it is cast. s.mu is held.
func (s *castServer) turn(key string) string {
	if n := s.turns[key]; key != "" && n > 0 {
		return "/" + strconv.Itoa(n)
	}
	return ""
}

// holds is the file the song at path, a path of the proxy, plays from at the
// address of turn.
func (s *castServer) holds(turn, path string) *stream.Held {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.held[turn+path]
	if h == nil {
		h = stream.NewHeld()
		s.held[turn+path] = h
	}
	return h
}

// castKey is the audio key of the video that a path of the proxy, or the
// address of a stream the player plays, is of, or "".
func castKey(path string) string {
	_, key, _ := strings.Cut(path, stream.Path(""))
	key, _, _ = strings.Cut(key, "/")
	key, _, _ = strings.Cut(key, "?")
	return key
}

// streamKey is the address of a stream the player plays, without its
// query, which changes as it tries again.
func streamKey(rawURL string) string {
	key, _, _ := strings.Cut(rawURL, "?")
	return key
}

// ours reports whether an address a device plays is one this server
// handed it: its token is in no other.
func (s *castServer) ours(uri string) bool { return strings.Contains(uri, "/"+s.token+"/") }

// url returns the address the device fetches the audio of path at, a path
// of the proxy, as /yt/<video id>, in its turn.
func (s *castServer) url(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	song := path
	if c, handed := s.served[path]; handed {
		song = c.path
	}
	return "http://" + s.ln.Addr().String() + "/" + s.token + s.turn(castKey(song)) + path
}

// close stops serving: the device can fetch nothing more.
func (s *castServer) close() {
	s.srv.Close()
	s.mu.Lock()
	for at, c := range s.served {
		delete(s.served, at)
		s.drop(c.song)
	}
	s.mu.Unlock()
	s.closing.Wait()
}

var errNotCast = errors.New("not found")

func (s *castServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip == nil || !ip.Equal(s.device) {
		s.turnedAway()
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/"+s.token+"/")
	turn := ""
	if n, rest, _ := strings.Cut(path, "/"); strings.HasPrefix(rest, "yt/") {
		if _, err := strconv.Atoi(n); err == nil {
			turn, path = "/"+n, rest
		}
	}
	s.mu.Lock()
	c, handed := s.served["/"+path]
	s.mu.Unlock()
	if !ok || !handed && !strings.HasPrefix(path, "yt/") {
		http.Error(w, errNotCast.Error(), http.StatusNotFound)
		return
	}
	if c.cover {
		// A cover is no audio: it comes whole, as its file's kind.
		if c.art != nil {
			serveCastArt(w, r, c.art)
			return
		}
		serveCastFile(w, r, c.file)
		return
	}
	s.fetched.Add(1)
	if s.dlna {
		// The audio comes as it plays, from its start or a byte range
		// (DLNA.ORG_OP=01).
		w.Header().Set("transferMode.dlna.org", "Streaming")
		w.Header().Set("contentFeatures.dlna.org", upnp.Features)
	}
	if c.song != nil {
		c.song.serve(w, r)
		return
	}
	if handed {
		w = &typedWriter{ResponseWriter: w, contentType: c.contentType, stream: c.file == ""}
		if c.file != "" {
			serveCastFile(w, r, c.file)
			return
		}
		path = strings.TrimPrefix(c.path, "/")
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/" + path
	r2.URL.RawPath = ""
	s.proxy.ServeHTTP(s.holds(turn, r2.URL.Path).Writer(w), r2)
}

// turnedAway logs, once, that a request from an address other than the
// device's was turned away: a member of a group of speakers that fetches
// in place of the one cast to would be.
func (s *castServer) turnedAway() {
	s.mu.Lock()
	first := !s.refused
	s.refused = true
	s.mu.Unlock()
	if first {
		log.Printf("mixmusic: the cast server turned away a request from an address other than the device's")
	}
}

// serveCastFile serves the file of a song on this computer, or its cover,
// by ranges, as the type of its extension.
func serveCastFile(w http.ResponseWriter, r *http.Request, file string) {
	f, err := os.Open(file)
	if err != nil {
		http.Error(w, errNotCast.Error(), http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, errNotCast.Error(), http.StatusNotFound)
		return
	}
	http.ServeContent(w, r, file, info.ModTime(), f)
}

// typedWriter answers with the content type the device was told of, in
// place of the proxy's, which names the codecs too. A stream found since
// may be of the other format, though, as a song YouTube has no AAC of while
// the settings ask for it (#1622): it goes by its own.
type typedWriter struct {
	http.ResponseWriter
	contentType string
	stream      bool
	wrote       bool
}

func (w *typedWriter) WriteHeader(code int) {
	if !w.wrote && code < 300 {
		t := w.contentType
		if w.stream {
			if own := baseType(w.Header().Get("Content-Type")); slices.Contains(formatWebM.types, own) != slices.Contains(formatWebM.types, t) {
				t = own
			}
		}
		w.Header().Set("Content-Type", t)
	}
	w.wrote = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *typedWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *typedWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// castArt serves server's device the cover the index keeps of t, a song
// on this computer, or that of a track of the user's music server, while its
// stream (of) is cast or queued, and returns its address: "" for a track
// with none.
func (a *App) castArt(server *castServer) func(t media.Track, of string) string {
	return func(t media.Track, of string) string {
		if t.Source == media.SourceServer {
			return a.castServerArt(server, t, of)
		}
		if a.localFiles == nil {
			return ""
		}
		for _, img := range t.Artwork {
			if file, ok := a.localFiles.ArtFile(img.URL); ok {
				at := "/art/" + filepath.Base(file)
				server.serve(at, castServed{file: file, cover: true, of: of})
				return server.url(at)
			}
		}
		return ""
	}
}

// castContentType returns the MIME type of the audio of a video the cast
// device fetches, as far as MixMusic knows it without fetching it: of its
// download, its cached audio, or its stream found, else the type of most
// of YouTube's audio in the format the settings ask for. A device picks its
// player by it.
func (a *App) castContentType(videoID string, surround bool) string {
	if surround {
		return "audio/mp4" // AC-3 or E-AC-3 in MP4
	}
	if a.downloads.Snapshot().HasVideo(videoID) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodHead, stream.Path(videoID), nil)
		if a.downloads.Serve(rec, req, videoID) {
			return baseType(rec.Header().Get("Content-Type"))
		}
	}
	if _, mt, ok := a.cache.Find(videoID); ok {
		return baseType(mt)
	}
	if a.resolver.Fresh(videoID) {
		// A stream found comes at once.
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if s, err := a.resolver.Resolve(ctx, videoID); err == nil && s.MimeType != "" {
			return baseType(s.MimeType)
		}
	}
	if a.asksForAAC() && a.resolver.Quality() != stream.QualitySaver {
		return "audio/mp4"
	}
	return "audio/webm"
}

// baseType returns a MIME type without its parameters, as "audio/webm" of
// `audio/webm; codecs="opus"`.
func baseType(t string) string {
	if mt, _, err := mime.ParseMediaType(t); err == nil {
		return mt
	}
	return "audio/webm"
}

// localIP returns the IP of a connection's local address.
func localIP(addr net.Addr) net.IP {
	if a, ok := addr.(*net.TCPAddr); ok {
		return a.IP
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}
