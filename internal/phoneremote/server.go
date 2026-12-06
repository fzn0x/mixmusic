package phoneremote

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/fzn0x/mixmusic/internal/remote"
)

//go:embed page
var page embed.FS

// Config is what a Server serves.
type Config struct {
	// Addr is the address and port phones reach the server at, as
	// "192.168.1.20:8285": the only name of the computer it answers to.
	Addr string
	Host Host
	// Keep keeps phones paired while unused and from start to start:
	// Phones are those kept, and OnPhones is told as they change.
	Keep     bool
	Phones   []Phone
	OnPhones func([]Phone)
	Timing   Timing
	// Now is the clock; tests set theirs.
	Now func() time.Time
}

// Server serves the page and its calls.
type Server struct {
	cfg  Config
	http *http.Server
	ctx  context.Context
	stop context.CancelFunc

	mu sync.Mutex
	// phones are those paired; keep is Config.Keep, as SetKeep changes it.
	phones []Phone
	keep   bool
	// secret is the QR code's, which pairs one phone once, until
	// secretUntil; asking is set while a phone that used it waits for the
	// user's answer, and code while one pairs by a code.
	secret      string
	secretUntil time.Time
	asking      bool
	code        *codePairing
	// buckets are the calls left to each phone, or address before it
	// pairs; ids the last commands' IDs; streams the event streams open.
	buckets map[string]*bucket
	ids     []string
	streams int
}

// codePairing is a phone pairing by a code the computer shows.
type codePairing struct {
	ask, code, name string
	until           time.Time
	canceled        bool
	hide            func()
}

// bucket is the calls a key has left, as of at.
type bucket struct {
	left float64
	at   time.Time
}

// New returns the server of cfg; Serve serves it.
func New(cfg Config) *Server {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Server{cfg: cfg, keep: cfg.Keep, phones: slices.Clone(cfg.Phones), buckets: map[string]*bucket{}}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.http = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: headerWithin,
		MaxHeaderBytes:    maxHeader,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       time.Minute,
		BaseContext:       func(net.Listener) context.Context { return s.ctx },
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	return s
}

// Serve serves ln until Close.
func (s *Server) Serve(ln net.Listener) error {
	err := s.http.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close stops the server: every phone's stream and call ends at once.
func (s *Server) Close() {
	s.stop()
	_ = s.http.Close()
	s.mu.Lock()
	cp := s.code
	s.code = nil
	s.mu.Unlock()
	if cp != nil && cp.hide != nil {
		cp.hide()
	}
}

// URL is the address the QR code opens: the page, with a secret that
// pairs one phone once, until the time it returns. A secret used or run
// out is replaced.
func (s *Server) URL() (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	if s.secret == "" || !now.Before(s.secretUntil) {
		s.secret, s.secretUntil = newSecret(), now.Add(s.cfg.Timing.pairing())
	}
	return "http://" + s.cfg.Addr + "/#" + s.secret, s.secretUntil
}

// Phones are the phones paired, in the order they paired.
func (s *Server) Phones() []Phone {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	return slices.Clone(s.phones)
}

// Remove unpairs a phone: its calls are refused, and its streams end, at
// once.
func (s *Server) Remove(id string) {
	s.mu.Lock()
	n := len(s.phones)
	s.phones = slices.DeleteFunc(slices.Clone(s.phones), func(p Phone) bool { return p.ID == id })
	changed := len(s.phones) != n
	s.mu.Unlock()
	if changed {
		s.told()
	}
}

// SetKeep keeps phones paired while unused, and from start to start, or
// no longer.
func (s *Server) SetKeep(keep bool) {
	s.mu.Lock()
	s.keep = keep
	s.mu.Unlock()
	s.told()
}

// told tells Config.OnPhones of the phones paired.
func (s *Server) told() {
	if s.cfg.OnPhones != nil {
		s.cfg.OnPhones(s.Phones())
	}
}

// expireLocked unpairs the phones unused for longer than phones stay
// unused, unless phones are kept. s.mu is held.
func (s *Server) expireLocked() {
	if s.keep {
		return
	}
	now := s.cfg.Now()
	s.phones = slices.DeleteFunc(s.phones, func(p Phone) bool { return now.Sub(p.Used) > s.cfg.Timing.unused() })
}

// ServeHTTP refuses what doesn't come from the page at the computer's
// address, and serves the rest.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	// Another name of the computer, as a site that points its own name at
	// it, or another site's page, is refused.
	if !strings.EqualFold(r.Host, s.cfg.Addr) {
		http.Error(w, "unknown host", http.StatusMisdirectedRequest)
		return
	}
	// The page's own files open from anywhere, as from a link a chat app
	// opens; no other page frames them. Its calls come from it alone.
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		s.serveFile(w, r)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && !strings.EqualFold(o, "http://"+s.cfg.Addr) {
		http.Error(w, "another site", http.StatusForbidden)
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		http.Error(w, "another site", http.StatusForbidden)
		return
	}
	h.Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			http.Error(w, "JSON only", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	}
	switch r.URL.Path {
	case "/api/look":
		if s.allow(w, r, "") {
			writeJSON(w, s.cfg.Host.Look())
		}
	case "/api/code":
		s.post(w, r, "", s.askCode)
	case "/api/pair":
		s.post(w, r, "", s.pair)
	default:
		s.phoneCall(w, r)
	}
}

// serveFile serves the page's own files, and nothing else, under a
// policy that runs and loads those alone.
func (s *Server) serveFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	types := map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8",
		"app.css": "text/css; charset=utf-8", "icon.svg": "image/svg+xml"}
	typ, ok := types[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := page.ReadFile("page/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; "+
		"connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	_, _ = w.Write(data)
}

// allow takes a call from the burst of key, or of the address the call
// comes from for "", and refuses it when none is left.
func (s *Server) allow(w http.ResponseWriter, r *http.Request, key string) bool {
	if key == "" {
		key, _, _ = net.SplitHostPort(r.RemoteAddr)
		key = "addr:" + key
	}
	s.mu.Lock()
	now := s.cfg.Now()
	b := s.buckets[key]
	if b == nil {
		if len(s.buckets) > 256 {
			for k, o := range s.buckets {
				if now.Sub(o.at) > time.Minute {
					delete(s.buckets, k)
				}
			}
		}
		b = &bucket{left: burst, at: now}
		s.buckets[key] = b
	}
	b.left = min(burst, b.left+float64(now.Sub(b.at))/float64(s.cfg.Timing.every()))
	b.at = now
	ok := b.left >= 1
	if ok {
		b.left--
	}
	s.mu.Unlock()
	if !ok {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "too many calls", http.StatusTooManyRequests)
	}
	return ok
}

// post runs a POST call of the burst of key, reading its JSON into fn's
// argument.
func (s *Server) post(w http.ResponseWriter, r *http.Request, key string, fn func(w http.ResponseWriter, r *http.Request, body []byte)) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if !s.allow(w, r, key) {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "too long", http.StatusRequestEntityTooLarge)
		return
	}
	fn(w, r, body)
}

// phone returns the phone whose token the call sends, in its
// Authorization header, and keeps that it was heard from now.
func (s *Server) phone(r *http.Request) (Phone, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" || len(token) > 100 {
		return Phone{}, false
	}
	hash := hashOf(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	for i, p := range s.phones {
		if same(p.Hash, hash) {
			s.phones[i].Used = s.cfg.Now()
			return s.phones[i], true
		}
	}
	return Phone{}, false
}

// paired tells whether the phone of id is still paired: a stream it keeps
// open counts as its use.
func (s *Server) paired(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked()
	i := slices.IndexFunc(s.phones, func(p Phone) bool { return p.ID == id })
	if i < 0 {
		return false
	}
	s.phones[i].Used = s.cfg.Now()
	return true
}

// phoneCall serves the calls of a phone paired.
func (s *Server) phoneCall(w http.ResponseWriter, r *http.Request) {
	p, ok := s.phone(r)
	if !ok {
		http.Error(w, "not paired", http.StatusUnauthorized)
		return
	}
	key := "phone:" + p.ID
	switch r.URL.Path {
	case "/api/state":
		if s.allow(w, r, key) {
			writeJSON(w, s.cfg.Host.State())
		}
	case "/api/events":
		if s.allow(w, r, key) {
			s.events(w, r, p)
		}
	case "/api/cover":
		if s.allow(w, r, key) {
			s.cover(w, r)
		}
	case "/api/command":
		s.post(w, r, key, s.command)
	case "/api/search":
		s.post(w, r, key, s.search)
	case "/api/play":
		s.post(w, r, key, s.play)
	default:
		http.NotFound(w, r)
	}
}

// command runs a command once: one sent again, by its ID, runs no more.
func (s *Server) command(w http.ResponseWriter, _ *http.Request, body []byte) {
	var in struct {
		ID string `json:"id"`
		remote.Command
	}
	if json.Unmarshal(body, &in) != nil || in.ID == "" || len(in.ID) > 64 {
		http.Error(w, "bad command", http.StatusBadRequest)
		return
	}
	switch in.Op {
	case remote.OpLike, remote.OpOutput:
		http.Error(w, "bad command", http.StatusBadRequest)
		return
	}
	c, ok := in.Command.Clean()
	if !ok {
		http.Error(w, "bad command", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	ran := slices.Contains(s.ids, in.ID)
	if !ran {
		s.ids = append(s.ids, in.ID)
		if len(s.ids) > keptIDs {
			s.ids = slices.Delete(s.ids, 0, len(s.ids)-keptIDs)
		}
	}
	s.mu.Unlock()
	if !ran {
		s.cfg.Host.Do(c)
	}
	w.WriteHeader(http.StatusNoContent)
}

// search finds what the page's search box asks for.
func (s *Server) search(w http.ResponseWriter, r *http.Request, body []byte) {
	var in struct {
		Query string `json:"query"`
	}
	if json.Unmarshal(body, &in) != nil || strings.TrimSpace(in.Query) == "" || utf8.RuneCountInString(in.Query) > 200 {
		http.Error(w, "bad search", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, err := s.cfg.Host.Search(ctx, strings.TrimSpace(in.Query))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}

// play plays what a search found, now, next or last.
func (s *Server) play(w http.ResponseWriter, r *http.Request, body []byte) {
	var in struct {
		ID   string `json:"id"`
		When string `json:"when"`
	}
	if json.Unmarshal(body, &in) != nil || in.ID == "" || !slices.Contains([]string{"now", "next", "last"}, in.When) {
		http.Error(w, "bad play", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.cfg.Host.Play(ctx, in.ID, in.When); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cover serves the cover of a queue's entry, which the page shows from
// the computer alone: a music file's cover too, and no other site is
// asked.
func (s *Server) cover(w http.ResponseWriter, r *http.Request) {
	entry := r.URL.Query().Get("entry")
	if len(entry) > 64 {
		http.Error(w, "bad entry", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, err := s.cfg.Host.Cover(ctx, entry)
	if err != nil || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	typ := http.DetectContentType(data)
	if !strings.HasPrefix(typ, "image/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(data)
}

// events streams the state to a phone, as Server-Sent Events: at once,
// then as it changes, a fifth of a second apart at most, and a comment
// every 15 seconds, until the phone goes, is removed, or the server stops.
func (s *Server) events(w http.ResponseWriter, r *http.Request, p Phone) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	full := s.streams >= maxStreams
	if !full {
		s.streams++
	}
	s.mu.Unlock()
	if full {
		http.Error(w, "too many streams", http.StatusServiceUnavailable)
		return
	}
	defer func() {
		s.mu.Lock()
		s.streams--
		s.mu.Unlock()
	}()
	// The stream ends when the server's write deadline would end it.
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	wake := make(chan struct{}, 1)
	stop := s.cfg.Host.Watch(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	defer stop()
	send := func() bool {
		data, err := json.Marshal(s.cfg.Host.State())
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	check := time.NewTicker(time.Second)
	defer check.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-wake:
			if !s.paired(p.ID) || !send() {
				return
			}
			// Changes that come close together go as one.
			select {
			case <-r.Context().Done():
				return
			case <-time.After(s.cfg.Timing.every()):
			}
		case <-beat.C:
			if _, err := io.WriteString(w, ": still here\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-check.C:
			if !s.paired(p.ID) {
				return
			}
		}
	}
}

// writeJSON writes v as JSON.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// errorJSON writes an error the page tells by its word, with status.
func errorJSON(w http.ResponseWriter, status int, word string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": word})
}
