package app

// The tracks of the user's music server on a cast device (#1819). The
// device fetches them from MixMusic, as it does the rest, and MixMusic from
// the server, or from the offline cache: neither the server's address nor
// the sign-in goes to the device. It gets the server's file, where it plays
// its kind, else an MP3 the server makes.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fzn0x/mixmusic/internal/blockfile"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/sources"
	"github.com/fzn0x/mixmusic/internal/store"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

var (
	// castTranscodeWait is how long a device waits for a transcode to come
	// whole from the server: whole, it has a length, and the device can
	// start in it and seek. One that takes longer goes to the device as it
	// comes. Tests shorten it.
	castTranscodeWait = 5 * time.Second
	// castLookAgain is how long after the server failed to tell of a track
	// that comes next it is asked of it again.
	castLookAgain = time.Minute
)

// castLookAhead is how many of the tracks that come next the server is
// asked of before the device's queue is brought in line with them.
const castLookAhead = 10

// castFits tells the type a device knows the format f by, or why it can't
// play this audio of it: the file at path, or, when path is "", the stream s
// of the music server.
type castFits func(f castFormat, s sources.Stream, path string) (string, error)

// castSourced returns the path server's device fetches the audio of the
// track of the user's music server at, whose stream rawURL is at path, and
// its type: of the copy the offline cache plays, of the stream the settings
// ask for, or, where the device plays neither, of an MP3 the server makes.
func (a *App) castSourced(path, rawURL string, server *castServer, fits castFits) (string, string, error) {
	source, native, ok := sourcedOf(path)
	if !ok || source != media.SourceServer {
		return "", "", errCantCast()
	}
	c := a.serverConnection()
	if c == nil {
		return "", "", a.signedOutOf(source)
	}
	q := a.serverQuality()
	key := serverCacheKey(c, native, q)
	mp3 := c.src.MP3(native, q)
	// hand hands it over at an address of name, what tells its audio.
	hand := func(name string, song *castSong, f castFormat, t string) (string, string, error) {
		at := "/src/" + name + f.ext
		song.a, song.conn, song.native, song.quality, song.format, song.contentType = a, c, native, q, f, t
		server.serve(at, castServed{contentType: t, of: rawURL, song: song.open()})
		return at, t, nil
	}
	var refused error
	s, known := c.stream(serverStreamKey(native, q))
	if file, kept, ok := a.serverCached(c, native, q, a.serverAnyCopy(c)); ok {
		if f, ok := sniffFormat(file); ok {
			t, err := fits(f, sources.Stream{}, file)
			if err == nil {
				i := slices.IndexFunc(serverQualities, func(q sources.Quality) bool { return serverCacheKey(c, native, q) == kept })
				return hand(kept, &castSong{key: kept, of: serverQualities[i]}, f, t)
			}
			refused = err
		}
	}
	if f, ok := fileFormats["."+s.Format]; known && ok {
		t, err := fits(f, s, "")
		if err == nil {
			return hand(key, &castSong{key: key, of: q, stream: s}, f, t)
		}
		refused = err
	}
	if refused != nil && a.offline() {
		return "", "", refused
	}
	t, err := fits(formatMP3, mp3, "")
	if err != nil {
		return "", "", err
	}
	// The cache keeps what the settings ask for alone.
	return hand(stream.TrackKey("mp", key), &castSong{of: q, stream: mp3}, formatMP3, t)
}

// sniffFormat is the format of the audio in the file at path, by its first
// bytes.
func sniffFormat(path string) (castFormat, bool) {
	f, err := store.OpenShared(path)
	if err != nil {
		return castFormat{}, false
	}
	defer f.Close()
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch sources.Sniff(head) {
	case "audio/flac":
		return formatFLAC, true
	case "audio/mpeg":
		return formatMP3, true
	case "audio/mp4":
		return formatAAC, true
	case "audio/wav":
		return formatWAV, true
	case "audio/ogg":
		if bytes.Contains(head, []byte("OpusHead")) {
			return formatOpus, true
		}
		return formatVorbis, true
	}
	return castFormat{}, false
}

// castSong is the audio of a track of the user's music server, as a device
// fetches it, by requests that know nothing of each other: of the offline
// cache's copy, of the server's file by ranges, or of what the server makes
// as it's asked, a transcode, which is fetched once for them all.
type castSong struct {
	a      *App
	conn   *serverConn
	native string
	// quality is what the settings ask for, and of what the audio is of, as
	// a copy may be of another.
	quality, of sources.Quality
	// key is the name the offline cache keeps the audio by, or "" for audio
	// it doesn't.
	key         string
	format      castFormat
	contentType string

	// ctx ends as the song does: neither cast nor queued.
	ctx  context.Context
	stop context.CancelFunc

	mu sync.Mutex
	// stream is what the server gives, with no address while only the copy
	// is known (source).
	stream sources.Stream
	// size is the size of the server's file, -1 until it told it, and
	// noRanges is set once it answered a range with the whole of it, or
	// without that size.
	size     int64
	noRanges bool
	// reader is what fetches the audio whole, once a request needed it.
	reader *sources.Reader
}

// open makes the song ready to serve, until close.
func (s *castSong) open() *castSong {
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.size = -1
	return s
}

// close ends what fetches the audio, once the song is neither cast nor
// queued, and waits for the offline cache to have what came whole.
func (s *castSong) close() {
	s.stop()
	s.mu.Lock()
	r := s.reader
	s.mu.Unlock()
	if r != nil {
		r.Close()
	}
}

// serve answers a request of the audio.
func (s *castSong) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	s.mu.Lock()
	fetching, noRanges := s.reader != nil, s.noRanges
	s.mu.Unlock()
	if !fetching {
		if f := s.copy(); f != nil {
			defer f.Close()
			s.conn.opens(s.native, openedAs{quality: s.quality, copy: f.Name()})
			s.serveWhole(w, r, f)
			return
		}
	}
	from, err := s.source(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	o := openedAs{quality: s.quality}
	if got, ok := s.conn.stream(serverStreamKey(s.native, s.quality)); !ok || got.URL != from.URL {
		o.stream = &from // the MP3, rather than what the settings ask for
	}
	s.conn.opens(s.native, o)
	if fetching || noRanges || !from.Original || !s.serveRanges(w, r, from) {
		s.serveFetched(w, r, from)
	}
}

// source returns what the server gives of the audio: it is asked now where a
// copy was to play that the offline cache has let go of since.
func (s *castSong) source(ctx context.Context) (sources.Stream, error) {
	s.mu.Lock()
	from := s.stream
	s.mu.Unlock()
	if from.URL != "" {
		return from, nil
	}
	if s.a.offline() {
		return from, player.ErrOffline
	}
	from, err := s.conn.src.Stream(ctx, s.native, s.of)
	if err != nil {
		return from, err
	}
	s.conn.keepStream(serverStreamKey(s.native, s.of), from)
	s.mu.Lock()
	s.stream = from
	s.mu.Unlock()
	return from, nil
}

// copy opens the offline cache's copy of the audio, or returns nil: one of
// another kind than the device was told of isn't it.
func (s *castSong) copy() *os.File {
	if s.key == "" || s.a.cache == nil {
		return nil
	}
	path, mime, ok := s.a.cache.Find(s.key)
	if !ok || !slices.Contains(s.format.types, baseType(mime)) {
		return nil
	}
	f, err := store.OpenShared(path)
	if err != nil {
		return nil
	}
	now := time.Now()
	os.Chtimes(path, now, now) // played again: the last to go
	return f
}

// serveRanges serves the server's file, from, by the parts of it a request
// asks for. It reports false, having answered nothing, for a server that
// doesn't answer ranges, whose file is fetched whole.
func (s *castSong) serveRanges(w http.ResponseWriter, r *http.Request, from sources.Stream) bool {
	s.mu.Lock()
	size := s.size
	s.mu.Unlock()
	_, client := s.a.serverClients()
	f := sources.Ranged(r.Context(), client, from, size)
	defer f.Close()
	size, err := f.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	noRanges := errors.Is(err, sources.ErrNoRanges) || errors.Is(err, blockfile.ErrNoSize)
	if err != nil && !noRanges {
		s.failed(w, r, err)
		return true
	}
	s.mu.Lock()
	s.size, s.noRanges = size, noRanges
	s.mu.Unlock()
	if noRanges {
		return false
	}
	w.Header().Set("Content-Type", s.contentType)
	s.serveAudio(w, r, &castAudio{ReadSeeker: f, came: func() { s.conn.down.Store(0) }})
	return true
}

// castAudio is audio of the server as http.ServeContent reads it, which
// doesn't tell why it stopped: err is that. came, if set, runs as its first
// bytes come.
type castAudio struct {
	io.ReadSeeker
	came func()
	err  error
}

func (a *castAudio) Read(b []byte) (int, error) {
	n, err := a.ReadSeeker.Read(b)
	if n > 0 && a.came != nil {
		a.came()
		a.came = nil
	}
	if err != nil && err != io.EOF {
		a.err = err
	}
	return n, err
}

// serveAudio serves audio by ranges. One the server doesn't give to its end is
// cut short, as the device was told its length.
func (s *castSong) serveAudio(w http.ResponseWriter, r *http.Request, audio *castAudio) {
	http.ServeContent(w, r, "", time.Time{}, audio)
	if audio.err != nil {
		s.lost(r, audio.err)
	}
}

// serveFetched serves the audio the server makes as it's asked, from: by
// ranges once it came whole, which a request waits castTranscodeWait for, and
// one of a part past its start for as long as it takes; else as it comes.
func (s *castSong) serveFetched(w http.ResponseWriter, r *http.Request, from sources.Stream) {
	reader, err := s.fetch(from)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	wait, cancel := r.Context(), context.CancelFunc(func() {})
	if fromStart(r) {
		wait, cancel = context.WithTimeout(wait, castTranscodeWait)
	}
	_, err = reader.Size(wait)
	cancel()
	view := reader.View(r.Context())
	if err == nil {
		s.serveWhole(w, r, view)
		return
	}
	if failure := reader.Err(); failure != nil {
		s.failed(w, r, failure)
		return
	}
	if r.Context().Err() != nil || s.ctx.Err() != nil {
		s.failed(w, r, err)
		return
	}
	head := make([]byte, 12)
	n, err := io.ReadFull(view, head)
	if n == 0 {
		s.failed(w, r, err)
		return
	}
	w.Header().Set("Content-Type", s.typeOf(head[:n]))
	w.Header().Set("Accept-Ranges", "none")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	audio := &castAudio{ReadSeeker: view}
	if _, err = w.Write(head[:n]); err == nil {
		_, err = io.Copy(w, audio)
	}
	if audio.err != nil { // else the device went
		s.lost(r, audio.err)
	}
	if err != nil {
		// Cut short, rather than ended: the device isn't told it has it all.
		panic(http.ErrAbortHandler)
	}
}

// fromStart reports whether r asks for the audio from its start.
func fromStart(r *http.Request) bool {
	rg, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes=")
	from, _, _ := strings.Cut(rg, "-")
	n, err := strconv.ParseInt(from, 10, 64)
	return !ok || err == nil && n == 0
}

// serveWhole serves audio whose size is known, by ranges.
func (s *castSong) serveWhole(w http.ResponseWriter, r *http.Request, audio io.ReadSeeker) {
	head := make([]byte, 12)
	n, err := io.ReadFull(audio, head)
	if n > 0 {
		_, err = audio.Seek(0, io.SeekStart)
	}
	if err != nil {
		s.failed(w, r, err)
		return
	}
	w.Header().Set("Content-Type", s.typeOf(head[:n]))
	s.serveAudio(w, r, &castAudio{ReadSeeker: audio})
}

// typeOf is the type the device was told of, unless head, the audio's first
// bytes, is of another kind, as of a server that makes another than asked.
func (s *castSong) typeOf(head []byte) string {
	if t := sources.Sniff(head); t != "" && !slices.Contains(s.format.types, t) {
		return t
	}
	return s.contentType
}

// fetch returns what fetches the audio whole, from, started by the first
// request that needs it, and again once it failed. The offline cache keeps
// what came, by key.
func (s *castSong) fetch(from sources.Stream) (*sources.Reader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reader != nil {
		if s.reader.Err() == nil {
			return s.reader, nil
		}
		s.reader.Close()
		s.reader = nil
	}
	o := sources.Options{Once: true}
	if s.key != "" && !from.NoCache && s.a.cache != nil {
		o.Keep = func(data []byte, mime string) {
			if mime != "" {
				s.a.cache.Put(s.key, mime, data)
			}
		}
	}
	_, client := s.a.serverClients()
	r, err := sources.Open(s.ctx, client, from, o)
	if err != nil {
		return nil, err
	}
	s.conn.down.Store(0)
	s.reader = r
	return r, nil
}

// failed answers a request of audio the server didn't give (lost).
func (s *castSong) failed(w http.ResponseWriter, r *http.Request, err error) {
	s.lost(r, err)
	http.Error(w, "the music server didn't give this track's audio", http.StatusBadGateway)
}

// lost takes in that the server didn't give r its audio, or not to its end: a
// server that didn't answer is marked down. The log tells neither its address
// nor the sign-in, which the errors of its requests hold. A copy of the offline
// cache that can't be read tells nothing of the server.
func (s *castSong) lost(r *http.Request, err error) {
	if r.Context().Err() != nil || s.ctx.Err() != nil {
		return // the device let go of it, or the cast did
	}
	if copied := (*fs.PathError)(nil); errors.As(err, &copied) {
		log.Printf("mixmusic: the cast device's audio in the offline cache: %v", copied.Err)
		return
	}
	why := err.Error()
	if unreachable(err) {
		s.conn.down.Store(time.Now().UnixNano())
		why = "it didn't answer"
		if errno := syscall.Errno(0); errors.As(err, &errno) {
			why = errno.Error()
		}
	}
	log.Printf("mixmusic: the cast device's audio didn't come from the music server: %s", why)
}

// castLook looks for the streams of the tracks of the user's music server
// that come next on a cast device, one after another beside the player.
type castLook struct {
	mu sync.Mutex
	on bool
	// failed is when the server last failed to tell of a track, by its ID.
	failed map[string]time.Time
}

// castSourcedAhead returns the address of the stream of t, a track of the
// user's music server, as prepareSourced gives it, once the audio the
// device would get is known: the offline cache holds it, or the server told
// of it. It is asked then of t and the tracks out plays after it, and the
// device's queue brought in line once it told.
func (a *App) castSourcedAhead(out *castOut, look *castLook, t media.Track) (string, bool) {
	c := a.serverConnection()
	native, ok := serverNative(t.ID)
	if c == nil || !ok {
		return "", false
	}
	q := a.serverQuality()
	known := func(native string) bool {
		if _, _, ok := a.serverCached(c, native, q, a.serverAnyCopy(c)); ok {
			return true
		}
		_, ok := c.stream(serverStreamKey(native, q))
		return ok && !a.offline()
	}
	if known(native) {
		return sourcedURL(t.Source, native), true
	}
	look.mu.Lock()
	defer look.mu.Unlock()
	if look.on || a.offline() || time.Since(look.failed[t.ID]) < castLookAgain {
		return "", false
	}
	look.on = true
	go func() {
		ctx, cancel := context.WithTimeout(out.ctx, castMatchTimeout)
		defer cancel()
		found := false
		for _, next := range out.comingFrom(t, castLookAhead) {
			native, ok := serverNative(next.ID)
			if !ok || known(native) {
				continue
			}
			s, err := c.src.Stream(ctx, native, q)
			if err != nil {
				if unreachable(err) && out.ctx.Err() == nil {
					c.down.Store(time.Now().UnixNano())
				}
				look.mu.Lock()
				look.failed[next.ID] = time.Now()
				look.mu.Unlock()
				break
			}
			c.keepStream(serverStreamKey(native, q), s)
			found = true
		}
		look.mu.Lock()
		look.on = false
		look.mu.Unlock()
		if found {
			out.syncSoon()
		}
	}()
	return "", false
}

// comingFrom returns t, a track that comes next, and those after it, n at
// most.
func (o *castOut) comingFrom(t media.Track, n int) []media.Track {
	o.mu.Lock()
	defer o.mu.Unlock()
	tracks := []media.Track{t}
	at := slices.IndexFunc(o.toldAhead, func(a player.Ahead) bool { return a.Track.ID == t.ID })
	if at < 0 {
		return tracks
	}
	for _, a := range o.toldAhead[at+1:] {
		if len(tracks) == n {
			break
		}
		tracks = append(tracks, a.Track)
	}
	return tracks
}

// castServerArt serves server's device the cover of t, a track of the
// user's music server, as the windows show it, while its stream (of) is
// cast or queued, and returns its address: "" for a track with none. It is one
// of the track's own, as an album's tracks share a cover, and one that plays
// keeps it as another goes. The cover's address on the server is of no use to
// the device without the sign-in.
func (a *App) castServerArt(server *castServer, t media.Track, of string) string {
	from := largestCover(t)
	if from == "" || a.artStore == nil {
		return ""
	}
	at := "/art/" + stream.TrackKey("srv", streamKey(of)+"\x00"+from)
	server.serve(at, castServed{of: of, cover: true, art: func(ctx context.Context) ([]byte, error) { return a.artStore.Bytes(ctx, from) }})
	return server.url(at)
}

// serveCastArt serves the cover art gives.
func serveCastArt(w http.ResponseWriter, r *http.Request, art func(context.Context) ([]byte, error)) {
	ctx, cancel := context.WithTimeout(r.Context(), castCommandTimeout)
	defer cancel()
	data, err := art(ctx)
	kind := http.DetectContentType(data)
	if err != nil || !strings.HasPrefix(kind, "image/") {
		http.Error(w, errNotCast.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// errCantCast tells that a device can't play the track's audio, of a kind
// that doesn't cast.
func errCantCast() error {
	return worded("this track's audio can't play on a cast device", locales.CastCantPlayAudio(), nil)
}
