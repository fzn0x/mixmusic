package stream

import (
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A song that comes in parts, each with a request of its own, goes on in the
// file its first part came from, or a copy of it on this computer, whatever a
// search finds later: another quality is another file, and parts of two play
// noise, skip or stop (#1593, #1662). A Source asks for its parts itself; a
// cast device's requests know nothing of each other, and a Held tells what
// they started with.

// oneFile is the file a song that comes in parts started with.
type oneFile struct {
	size int64 // from the first answer, or -1
	// stream is what YouTube served the first of the audio from, or nil: a
	// download that starts later goes on in it (goesOn).
	stream *Stream
}

// started returns the stream the song started with, unless it's about to
// expire: false before it did, and for one that started with audio on this
// computer.
func (f *oneFile) started() (Stream, bool) {
	if s := f.stream; s != nil && time.Until(s.Expires) >= expiryMargin {
		return *s, true
	}
	return Stream{}, false
}

// startedHere reports whether the song started with audio on this computer, and
// of what size.
func (f *oneFile) startedHere() (size int64, ok bool) { return f.size, f.stream == nil && f.size >= 0 }

// goesOn reports whether s holds the same bytes as the audio the song started
// with, if any. The player starts the song again where it was once this one
// fails. Of audio that started on this computer, as a download deleted since,
// only the size tells.
func (f *oneFile) goesOn(s Stream) bool {
	if f.stream == nil {
		return f.size < 0 || f.size == s.Size
	}
	return f.stream.Version() == s.Version()
}

// differs reports whether a copy on this computer that answers with status and
// h is another file than the one the song started with, by its size: a
// download, say, of another quality, made as the song plays.
func (f *oneFile) differs(status int, h http.Header) bool {
	if f.size < 0 {
		return false // it starts with this one
	}
	n, ok := sizeTold(status, h)
	return !ok || n != f.size
}

// sizeTold is the length of the whole audio that an answer with status and h
// tells.
func sizeTold(status int, h http.Header) (int64, bool) {
	told := ""
	switch status {
	case http.StatusOK:
		told = h.Get("Content-Length")
	case http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		_, told, _ = strings.Cut(h.Get("Content-Range"), "/")
	}
	n, err := strconv.ParseInt(told, 10, 64)
	return n, err == nil
}

// client is the writer of an answer to a client whose requests are for parts of
// one song: started, startedHere and goesOn are oneFile's, start keeps s as the
// stream it goes on in, unless it meanwhile started with another, and fromHere
// has serve answer from audio on this computer, unless that is another file.
type client interface {
	started() (Stream, bool)
	startedHere() (size int64, ok bool)
	goesOn(s Stream) bool
	start(s Stream) bool
	fromHere(serve func() bool) bool
}

// clientOf is the client w answers, or one whose requests each stand alone.
func clientOf(w http.ResponseWriter) client {
	if c, ok := w.(client); ok {
		return c
	}
	return anyClient{}
}

type anyClient struct{}

func (anyClient) started() (Stream, bool)         { return Stream{}, false }
func (anyClient) startedHere() (int64, bool)      { return 0, false }
func (anyClient) goesOn(Stream) bool              { return true }
func (anyClient) start(Stream) bool               { return true }
func (anyClient) fromHere(serve func() bool) bool { return serve() }

// Held is the file a song goes on in for a client without a Source, as a cast
// device: the proxy answers each of its requests for the song through Writer.
// Once YouTube serves that file no more, the requests fail.
type Held struct {
	mu   sync.Mutex
	file oneFile
	// refused is set once YouTube refused the stream and a search found
	// another file: a request isn't sent to that stream again, but goes by
	// what is found, and passes once that is the file again.
	refused bool
}

// NewHeld is of a song that hasn't started.
func NewHeld() *Held { return &Held{file: oneFile{size: -1}} }

// Writer has the proxy answer w with a part of the file.
func (h *Held) Writer(w http.ResponseWriter) http.ResponseWriter {
	return &heldWriter{ResponseWriter: w, h: h}
}

// heldWriter is the answer to one request of a Held's client. held is set once it
// was given the stream the song started with, here while audio on this computer
// answers it, and passed once that turned out to be another file, whose answer
// goes nowhere.
type heldWriter struct {
	http.ResponseWriter
	h            *Held
	held         bool
	here, passed bool
	wrote        bool
}

func (w *heldWriter) started() (Stream, bool) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	if w.h.refused {
		return Stream{}, false
	}
	s, ok := w.h.file.started()
	w.held = ok
	return s, ok
}

func (w *heldWriter) startedHere() (int64, bool) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	return w.h.file.startedHere()
}

func (w *heldWriter) goesOn(s Stream) bool {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	ok := w.h.file.goesOn(s)
	// The stream it was given is searched for again only once it's refused.
	w.h.refused = w.h.refused || w.held && !ok
	return ok
}

func (w *heldWriter) start(s Stream) bool {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	if !w.h.file.goesOn(s) {
		return false
	}
	w.h.file, w.h.refused = oneFile{size: s.Size, stream: &s}, false
	return true
}

func (w *heldWriter) fromHere(serve func() bool) bool {
	was := w.Header().Clone()
	w.here = true
	served := serve()
	w.here = false
	if w.passed {
		w.passed, w.wrote = false, false
		clear(w.Header())
		maps.Copy(w.Header(), was)
		return false
	}
	return served
}

func (w *heldWriter) WriteHeader(status int) {
	if w.here && !w.wrote {
		w.h.mu.Lock()
		w.passed = w.h.file.differs(status, w.Header())
		if n, ok := sizeTold(status, w.Header()); ok && w.h.file.size < 0 {
			w.h.file.size = n
		}
		w.h.mu.Unlock()
	}
	w.wrote = true
	if !w.passed {
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *heldWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.passed {
		return 0, errDropped
	}
	return w.ResponseWriter.Write(b)
}

func (w *heldWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
