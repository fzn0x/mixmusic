package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Long audio, as a podcast's episode of hours: a Source keeps only a window
// of it in memory, and the cache leaves it out. The window holds what was
// read lately, longBehind, and what the download brought ahead of the
// read, longAhead, which the download waits for before it goes on;
// longSlack spares cutting what's behind or beyond again at each write.
// longAudio is the size from which audio is long: about an hour and a
// half of Opus. Tests lower them.
var (
	longAudio  int64 = 96 << 20
	longBehind int64 = 8 << 20
	longAhead  int64 = 16 << 20
	longSlack  int64 = 4 << 20
)

// Long reports whether audio of size bytes is long: a Source holds only
// a window of it in memory, and the cache doesn't keep it.
func Long(size int64) bool { return size >= longAudio }

// jumpAhead is how far beyond the download a read waits for it: farther
// on, the download starts again there with a range request, as an audio
// element's does when it seeks.
const jumpAhead = 512 << 10

// roomAtOnce is the most room a span takes for the bytes to come (room):
// a song's, of about 15 minutes of Opus. Grown a quarter at a time as they
// come, a song would take over five times its size in all, as it's copied
// over and over.
const roomAtOnce = 16 << 20

var (
	// ErrInterrupted is returned by a Read that stopped waiting for bytes.
	ErrInterrupted = errors.New("stream: read interrupted")
	errClosed      = errors.New("stream: source closed")
	// errDropped stops a download the source no longer needs.
	errDropped = errors.New("stream: download dropped")
	// ErrLoad is why a download of a video's audio failed, when the proxy
	// didn't say.
	ErrLoad = errors.New("the network failed while loading the audio")
)

// Source is the audio of a video as MixMusic's own player reads it: what
// the proxy serves at the video's path, from the cache or YouTube, which it
// downloads from the start in the background and keeps in memory, so that
// reading again and seeking back cost nothing. A read far beyond the
// download has it start again there. A track it downloads whole from its
// start goes to the cache, as one the page played to its end did. Once
// all of it came, a copy on this computer with the same bytes is read in
// place of the memory (sourcefile.go).
type Source struct {
	p       *Proxy
	videoID string
	// path is what the source asks the proxy for: the video's Path, or its
	// SurroundPath.
	path        string
	ctx         context.Context
	cancel      context.CancelFunc
	interrupted func() bool

	mu   sync.Mutex
	cond *sync.Cond
	// spans are the bytes that came, in order, apart from one another.
	spans  []span
	size   int64     // from the first answer, or -1
	dl     *download // the download under way, or nil
	err    error     // why a download failed
	closed bool
	pos    int64

	// first is the download from the start, which goes on beside dl once
	// whole is set and a read far ahead started dl (KeepWhole). Long audio
	// has none: it isn't kept whole.
	first *download
	whole bool

	// stream is what YouTube served the first of the audio from, or nil: a
	// download that starts later goes on in it (goesOn).
	stream *Stream

	// local is set when the last download's audio came from this
	// computer: from what is kept, as a download, or from the cache.
	local bool

	// file is the copy on this computer of the audio that the source
	// reads once all of it came, in place of spans, which it drops; and
	// sparing is set once it looked for one (spareWhole).
	file    localCopy
	sparing bool
}

// span is bytes of the audio, from off.
type span struct {
	off  int64
	data []byte
}

func (s span) end() int64 { return s.off + int64(len(s.data)) }

// download is a request of the audio from start; at is where its next
// bytes go.
type download struct {
	start, at int64
	cancel    context.CancelFunc
}

// Open starts downloading the audio of a video, and returns once the proxy
// answered: with why it couldn't, in plain words, as Failure tells. A Read
// waiting for bytes returns ErrInterrupted when interrupted, if not nil,
// returns true; Wake makes such a Read check it again.
func (p *Proxy) Open(ctx context.Context, videoID string, interrupted func() bool) (*Source, error) {
	return p.open(ctx, videoID, Path(videoID), interrupted)
}

// OpenSurround is Open for a video's 5.1 surround audio, which it fails
// with why when YouTube has none of the video.
func (p *Proxy) OpenSurround(ctx context.Context, videoID string, interrupted func() bool) (*Source, error) {
	return p.open(ctx, videoID, SurroundPath(videoID), interrupted)
}

// OpenSignedOut is Open for the stream found signed out that a track
// started with (SignedOutPath, ResolveFirst), as the proxy serves it.
func (p *Proxy) OpenSignedOut(ctx context.Context, videoID string, interrupted func() bool) (*Source, error) {
	return p.open(ctx, videoID, SignedOutPath(videoID), interrupted)
}

func (p *Proxy) open(ctx context.Context, videoID, path string, interrupted func() bool) (*Source, error) {
	ctx, cancel := context.WithCancel(ctx)
	s := &Source{p: p, videoID: videoID, path: path, ctx: ctx, cancel: cancel, interrupted: interrupted, size: -1}
	s.cond = sync.NewCond(&s.mu)
	s.mu.Lock()
	w, served := s.fetch(0)
	s.mu.Unlock()
	<-w.ready
	if w.status >= 400 {
		// The proxy says why once it returned.
		<-served
		s.Close()
		if err := p.Fault(videoID); err != nil {
			return nil, err
		}
		return nil, ErrLoad
	}
	p.opened(s)
	return s, nil
}

// fetch starts downloading from off, in place of the download under way:
// beside it, when it is the download from the start the source keeps
// whole. Its caller holds mu.
func (s *Source) fetch(off int64) (*sourceWriter, chan struct{}) {
	switch d := s.dl; {
	case d == nil:
	case s.whole && s.first == nil && d.start == 0 && off > 0:
		s.first = d
	default:
		d.cancel()
		s.fit(d.at)
	}
	ctx, cancel := context.WithCancel(s.ctx)
	d := &download{start: off, at: off, cancel: cancel}
	s.dl = d
	// A download of long audio that waits for the read stops now.
	s.cond.Broadcast()
	w := &sourceWriter{s: s, d: d, header: http.Header{}, ready: make(chan struct{})}
	served := make(chan struct{})
	go func() {
		defer close(served)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.path, nil)
		if err == nil {
			if off > 0 {
				req.Header.Set("Range", "bytes="+strconv.FormatInt(off, 10)+"-")
			}
			s.p.ServeHTTP(w, req)
		}
		w.answer(http.StatusBadGateway) // when nothing was written
		s.finish(d)
	}()
	return w, served
}

// finish takes in the end of a download: one that stopped before the end
// of the audio, unless the rest came already, failed.
func (s *Source) finish(d *download) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.first == d {
		// What it brought is kept; another serves the reads.
		s.first = nil
		s.spareWhole()
		return
	}
	if s.dl != d {
		return // closed, or another took over
	}
	s.dl = nil
	if s.size < 0 || s.reach(d.at) != s.size {
		if err := s.p.Fault(s.videoID); err != nil {
			s.err = err
		} else {
			s.err = ErrLoad
		}
	}
	s.spareWhole()
	s.cond.Broadcast()
}

// put keeps b, the bytes from off, with those that came: what it holds
// already is dropped.
func (s *Source) put(off int64, b []byte) {
	if len(b) == 0 {
		return
	}
	// The first span that ends at off or after.
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() >= off })
	if i == len(s.spans) || s.spans[i].off > off {
		s.spans = slices.Insert(s.spans, i, span{off: off})
	}
	sp := &s.spans[i]
	if more := off + int64(len(b)) - sp.end(); more > 0 {
		s.room(sp, more)
		sp.data = append(sp.data, b[int64(len(b))-more:]...)
	}
	// It may reach the spans after it now.
	for i+1 < len(s.spans) && s.spans[i+1].off <= sp.end() {
		if next := s.spans[i+1]; next.end() > sp.end() {
			sp.data = append(sp.data, next.data[sp.end()-next.off:]...)
		}
		s.spans = slices.Delete(s.spans, i+1, i+2)
	}
}

// room makes room in sp for more bytes, once it has too little, and for
// those to come after them, up to roomAtOnce. Long audio, and audio whose
// size isn't known, grows as append has it. Its caller holds mu.
func (s *Source) room(sp *span, more int64) {
	rest := min(s.size-sp.end(), roomAtOnce)
	if s.long() || rest < more || int64(cap(sp.data)-len(sp.data)) >= more {
		return
	}
	sp.data = append(make([]byte, 0, int64(len(sp.data))+rest), sp.data...)
}

// fit gives back the room of the span a download left at the byte at, when
// it's most of it: each seek far ahead in an hour of audio would hold
// roomAtOnce otherwise. Its caller holds mu.
func (s *Source) fit(at int64) {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() >= at })
	if i == len(s.spans) || s.spans[i].off > at {
		return // nothing came
	}
	if sp := &s.spans[i]; cap(sp.data) > 2*len(sp.data) {
		sp.data = slices.Clone(sp.data)
	}
}

// reach returns where the bytes that came from off end: off itself when
// the byte at off hasn't come.
func (s *Source) reach(off int64) int64 {
	i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > off })
	if i < len(s.spans) && s.spans[i].off <= off {
		return s.spans[i].end()
	}
	return off
}

// Read reads the audio, waiting for bytes that haven't come yet.
func (s *Source) Read(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		if s.closed {
			return 0, errClosed
		}
		if s.size >= 0 && s.pos >= s.size {
			return 0, io.EOF
		}
		if f := s.file; f != nil {
			// Read outside mu, as a seek or Wake needn't wait on the disk:
			// a read from where the source no longer is reads again.
			pos := s.pos
			s.mu.Unlock()
			n, err := readCopy(f, b, pos)
			s.mu.Lock()
			if s.closed {
				return 0, errClosed
			}
			if s.pos != pos {
				continue
			}
			s.pos += int64(n)
			return n, err
		}
		i := sort.Search(len(s.spans), func(i int) bool { return s.spans[i].end() > s.pos })
		if i < len(s.spans) && s.spans[i].off <= s.pos {
			sp := s.spans[i]
			n := copy(b, sp.data[s.pos-sp.off:])
			s.pos += int64(n)
			if s.long() {
				s.cond.Broadcast() // the download may go on
			}
			return n, nil
		}
		if s.err != nil {
			return 0, s.err
		}
		if s.interrupted != nil && s.interrupted() {
			return 0, ErrInterrupted
		}
		// The download goes on to pos unless it ended, or is past it or far
		// from it; one asked for pos, which may send the audio from its
		// start, goes on, unless long audio dropped what it brought there.
		if d := s.dl; d == nil || (d.start != s.pos || s.long() && d.at > s.pos) && (d.at > s.pos || s.pos-d.at > jumpAhead) {
			s.fetch(s.pos)
		}
		s.cond.Wait()
	}
}

// Seek moves where Read reads.
func (s *Source) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		if s.size < 0 {
			return 0, errors.New("stream: the size is unknown")
		}
		offset += s.size
	default:
		return 0, errors.New("stream: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("stream: negative position")
	}
	s.pos = offset
	if s.long() {
		s.cond.Broadcast()
	}
	return offset, nil
}

// long reports whether the audio is long (Long): its size is known. Its
// caller holds mu.
func (s *Source) long() bool { return s.size >= 0 && Long(s.size) }

// trim drops the bytes far behind the read, and those far beyond what the
// download may bring ahead of it, of long audio: a read there starts the
// download again, as a read far ahead does. Its caller holds mu.
func (s *Source) trim() {
	lo, hi := s.pos-longBehind, s.pos+longAhead+longSlack
	for i := 0; i < len(s.spans); {
		sp := s.spans[i]
		switch {
		case sp.end() <= lo || sp.off >= hi:
			s.spans = slices.Delete(s.spans, i, i+1)
			continue
		case sp.off < lo-longSlack:
			s.spans[i] = span{off: lo, data: slices.Clone(sp.data[lo-sp.off:])}
		case sp.end() > hi+longSlack:
			s.spans[i].data = slices.Clone(sp.data[:hi-sp.off])
		}
		i++
	}
}

// KeepWhole has the source download its audio from the start to its end
// from now on, as audio.Whole asks: a read far ahead starts a download
// there beside it, rather than in its place, so that the track goes to
// the cache as one played through does. The engine asks it of a track it
// passes over parts of (#548).
func (s *Source) KeepWhole() {
	s.mu.Lock()
	s.whole = !s.long()
	s.mu.Unlock()
}

// Wake makes a Read that waits check its interrupted function again.
func (s *Source) Wake() {
	s.mu.Lock()
	s.cond.Broadcast()
	s.mu.Unlock()
}

// Close stops the download.
func (s *Source) Close() error {
	if s.p != nil {
		s.p.closed(s)
	}
	s.cancel()
	s.mu.Lock()
	s.closed = true
	s.dl, s.first = nil, nil
	if s.file != nil {
		s.file.Close()
		s.file = nil
	}
	s.cond.Broadcast()
	s.mu.Unlock()
	return nil
}

// sourceWriter is the response the proxy writes a download to.
type sourceWriter struct {
	s      *Source
	d      *download
	header http.Header
	status int
	once   sync.Once
	ready  chan struct{}

	// here is set while the proxy serves the download from this
	// computer, as fromHere does.
	here bool
	// passed is set while the copy the proxy serves is another file than
	// the one the source started with: fromHere passes over it.
	passed bool
}

func (w *sourceWriter) Header() http.Header { return w.header }

// started returns the stream the source of w started with, unless it's
// about to expire: false for the first download of a source, one that
// started with audio on this computer, and a nil w, as of another client of
// the proxy.
func (w *sourceWriter) started() (Stream, bool) {
	if w == nil {
		return Stream{}, false
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	if s := w.s.stream; s != nil && time.Until(s.Expires) >= expiryMargin {
		return *s, true
	}
	return Stream{}, false
}

// goesOn reports whether s holds the same bytes as the audio the source of
// w started with, if any: joined to another's, the song would play noise,
// or stop. The player starts it again where it was once this one fails. Of
// audio that started on this computer, as a download deleted since, only
// the size tells.
func (w *sourceWriter) goesOn(s Stream) bool {
	if w == nil {
		return true
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	if w.s.stream == nil {
		return w.s.size < 0 || w.s.size == s.Size
	}
	return w.s.stream.Version() == s.Version()
}

// start keeps s as the stream the source of w goes on in.
func (w *sourceWriter) start(s Stream) {
	if w == nil {
		return
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	w.s.stream = &s
}

func (w *sourceWriter) WriteHeader(status int) {
	if !w.pass(status) {
		w.answer(status)
	}
}

// pass reports whether the copy on this computer that the proxy answers
// with status from is another file than the one the source started with, by
// its size: a download, say, of another quality, made as the song plays.
func (w *sourceWriter) pass(status int) bool {
	if !w.here || w.passed {
		return w.passed
	}
	w.s.mu.Lock()
	size := w.s.size
	w.s.mu.Unlock()
	if size < 0 {
		return false // it starts with this one
	}
	n := int64(-1)
	switch status {
	case http.StatusOK:
		if v, err := strconv.ParseInt(w.header.Get("Content-Length"), 10, 64); err == nil {
			n = v
		}
	case http.StatusPartialContent:
		if _, v, ok := contentRange(w.header.Get("Content-Range")); ok {
			n = v
		}
	}
	w.passed = n != size
	return w.passed
}

// answer takes the proxy's status, once, and where its bytes start: the
// whole audio may come for a range.
func (w *sourceWriter) answer(status int) {
	w.once.Do(func() {
		w.status = status
		s := w.s
		s.mu.Lock()
		switch status {
		case http.StatusOK:
			w.d.at = 0
			if n, err := strconv.ParseInt(w.header.Get("Content-Length"), 10, 64); err == nil && s.size < 0 {
				s.size = n
			}
		case http.StatusPartialContent:
			if from, size, ok := contentRange(w.header.Get("Content-Range")); ok {
				w.d.at = from
				if s.size < 0 {
					s.size = size
				}
			}
		}
		if s.dl == w.d && (status == http.StatusOK || status == http.StatusPartialContent) {
			s.local = w.here
		}
		s.mu.Unlock()
		close(w.ready)
	})
}

// fromHere has serve answer w from audio on this computer, as a download
// or the cache, and reports whether it had it: a Source the proxy answers
// learns so before the first of its bytes.
func fromHere(w http.ResponseWriter, serve func() bool) bool {
	sw, ok := w.(*sourceWriter)
	if ok {
		sw.here = true
	}
	served := serve()
	if ok && sw.passed {
		served, sw.passed = false, false
		clear(sw.header)
	}
	if ok && !served {
		sw.here = false
	}
	return served
}

// Local reports whether the audio comes from this computer, as
// audio.Local: a download, or the cache, whose failure to read is the
// file's, not the network's.
func (s *Source) Local() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.local
}

func (w *sourceWriter) Write(b []byte) (int, error) {
	if w.status == 0 && !w.passed {
		w.WriteHeader(http.StatusOK)
	}
	if w.passed {
		return 0, errDropped
	}
	s, d := w.s, w.d
	s.mu.Lock()
	defer s.mu.Unlock()
	var kept bool
	for {
		kept = s.first == d
		if s.dl != d && !kept || s.file != nil {
			// Closed, or another took over, or the source reads the copy
			// on this computer: the proxy stops.
			return 0, errDropped
		}
		if w.status != http.StatusOK && w.status != http.StatusPartialContent {
			return len(b), nil // the text of an error
		}
		// Long audio is held a window of: the download waits for the read
		// to come up to what it brought.
		if kept || !s.long() || d.at-s.pos < longAhead {
			break
		}
		s.cond.Wait()
	}
	s.put(d.at, b)
	if s.long() {
		s.trim()
	}
	d.at += int64(len(b))
	s.cond.Broadcast()
	if !kept && d.at < s.size && s.reach(d.at) == s.size {
		return len(b), errDropped // the rest came already
	}
	return len(b), nil
}

func (w *sourceWriter) Flush() {}

// contentRange reads the first byte and the size of a Content-Range, as
// "bytes 100-199/1000".
func contentRange(h string) (from, size int64, ok bool) {
	spec, found := strings.CutPrefix(h, "bytes ")
	first, rest, found2 := strings.Cut(spec, "-")
	_, total, found3 := strings.Cut(rest, "/")
	from, err1 := strconv.ParseInt(first, 10, 64)
	size, err2 := strconv.ParseInt(total, 10, 64)
	return from, size, found && found2 && found3 && err1 == nil && err2 == nil
}
