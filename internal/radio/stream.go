package radio

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// maxAhead is how many bytes the stream holds that the engine hasn't
	// read: past it the download waits, as a paused station does, and
	// the server holds the rest back. About 16 s of a 128 kbit/s stream.
	maxAhead = 256 << 10
	// keepBehind is how many bytes the stream keeps behind the reader,
	// which the engine seeks back into while it reads the headers.
	keepBehind = 256 << 10
	// connectTimeout bounds a request until its headers come.
	connectTimeout = 15 * time.Second
	// stallTimeout is how long a connection may give no bytes before it is
	// taken as dropped: stations send some every moment.
	stallTimeout = 20 * time.Second
	// maxAttempts is how many times in a row the stream connects again,
	// after a drop, before it gives up.
	maxAttempts = 10
	// openTimeout bounds opening a stream, the playlists it goes through
	// and their bodies included; maxEntries is how many streams of a
	// playlist are tried.
	openTimeout = 30 * time.Second
	maxEntries  = 5
	// maxHeader bounds the answer of an "ICY 200 OK" server before its
	// audio.
	maxHeader = 64 << 10
	// maxPlaylistDepth is how many playlists in a row point to another
	// playlist.
	maxPlaylistDepth = 3
	readSize         = 16 << 10
	// virtualEnd is what Seek from the end tells: a live stream has none.
	virtualEnd = int64(1) << 60
)

var (
	// ErrInterrupted is returned by a Read that stopped waiting for bytes.
	ErrInterrupted = errors.New("radio: read interrupted")
	// ErrNotStream is returned for an address that answers with a page or
	// something else than audio.
	ErrNotStream = errors.New("radio: this address is not an audio stream")
	// ErrHLS is returned for an address of an HLS playlist.
	ErrHLS = errors.New("radio: HLS streams are not played as radio")
	// ErrGone is returned once a stream that dropped could not be
	// reached again.
	ErrGone   = errors.New("radio: the station could not be reached again")
	errClosed = errors.New("radio: stream closed")
)

// StatusError is the answer of a server that isn't the stream: its HTTP
// status.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("the server answered HTTP %d", e.Status) }

// State tells how a stream is going, when it changes: it dropped and waits
// to connect again, or it is back.
type State struct {
	// Dropped is set while the stream is lost; Attempt counts the tries to
	// connect again, from 1, and Wait is how long before the next.
	Dropped bool
	Attempt int
	Wait    time.Duration
	// Err is why it dropped.
	Err error
}

// Info is what a station tells of its stream when it answers.
type Info struct {
	// Address is the stream's address, as the playlist said, if the
	// address opened was a playlist's.
	Address string
	// Name, Genre, Description and URL are the station's own words
	// (icy-name, icy-genre, icy-description, icy-url).
	Name, Genre, Description, URL string
	// ContentType is the stream's, as audio/mpeg, and Bitrate its
	// kbit/s (icy-br), 0 when it doesn't tell.
	ContentType string
	Bitrate     int
	// MetaInt is the audio bytes between blocks of metadata, 0 for none.
	MetaInt int
}

// Options are how a Stream connects, and what it tells.
type Options struct {
	// Client makes the requests; http.DefaultClient's transport without a
	// timeout where nil.
	Client *http.Client
	// Dial opens the connection of a station that answers as "ICY 200 OK",
	// which net/http can't read; net.Dialer's where nil.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Proxy tells the proxy the system chooses for a request, as
	// http.Transport's does: an "ICY 200 OK" answer can't come through one,
	// and its connection is refused rather than made around it.
	Proxy func(*http.Request) (*url.URL, error)
	// Stall is how long a connection may give no bytes before it is taken
	// as dropped, stallTimeout where 0, and Timeout how long Open may take,
	// openTimeout where 0.
	Stall, Timeout time.Duration
	// UserAgent names MixMusic to the servers.
	UserAgent string
	// OnTitle is told what is on air, as the audio of it comes to the
	// reader, once for each change; "" when the station says nothing.
	OnTitle func(Meta)
	// OnState is told when the stream drops and when it comes back.
	OnState func(State)
	// Interrupted stops a Read that waits for bytes, when it returns true.
	Interrupted func() bool
	// Wait is how long to wait before the attempt-th try to connect again
	// (from 1); Backoff where nil.
	Wait func(attempt int) time.Duration
}

// stableFor is how long a connection that was made after a drop must hold,
// for it to count as back: a station that drops every second is not, and
// is not told as one.
var stableFor = 10 * time.Second

// Backoff is how long to wait before the attempt-th try, from 1: 1 s, then
// twice as long each time, up to 30 s.
func Backoff(attempt int) time.Duration {
	return min(time.Duration(1<<uint(max(attempt-1, 0)))*time.Second, 30*time.Second)
}

// conn is a connection to a station's stream, in its headers' words.
type conn struct {
	body   io.ReadCloser
	info   Info
	cancel context.CancelFunc
}

func (c *conn) close() {
	c.cancel()
	c.body.Close()
}

// Stream is the audio of a station, as the engine reads it: from the start
// of the connection on, as it comes, with the blocks of metadata taken out.
// It keeps a few seconds ahead of the reader and a window of what it
// read, so that the engine can read the headers again; it can't seek
// otherwise. When the connection drops it connects again, with a back-off,
// and its bytes go on from where they stopped; Restarts tells where. Its
// methods are safe for concurrent use.
type Stream struct {
	o      Options
	client *http.Client
	ctx    context.Context
	cancel context.CancelFunc

	mu   sync.Mutex
	cond *sync.Cond
	// data holds the bytes from base on, pos is where the reader is.
	data   []byte
	base   int64
	pos    int64
	err    error // why the stream ended for good
	closed bool
	info   Info
	// restarts are the offsets where the bytes of a new connection start.
	restarts []int64
	// titles are what came on air, by the offset of the audio they came
	// at, until the reader gets there.
	titles []onAir
	last   *Meta
}

type onAir struct {
	at int64
	m  Meta
}

// Open connects to the stream at address, which may be a playlist that
// names it, and returns once the station answered. Its errors say why in
// plain words: a status as a *StatusError, a page as ErrNotStream, an HLS
// playlist as ErrHLS.
func Open(ctx context.Context, address string, o Options) (*Stream, error) {
	if o.Wait == nil {
		o.Wait = Backoff
	}
	client := o.Client
	if client == nil {
		client = &http.Client{}
	}
	ctx, cancel := context.WithCancel(ctx)
	s := &Stream{o: o, client: client, ctx: ctx, cancel: cancel}
	s.cond = sync.NewCond(&s.mu)
	context.AfterFunc(ctx, s.Wake)
	c, err := s.dial(ctx, address, 0, s.deadline())
	if err != nil {
		cancel()
		return nil, err
	}
	s.info = c.info
	go s.run(c)
	return s, nil
}

// deadline is when an opening that starts now must be done.
func (s *Stream) deadline() time.Time {
	d := s.o.Timeout
	if d <= 0 {
		d = openTimeout
	}
	return time.Now().Add(d)
}

// stall is how long a connection may be silent.
func (s *Stream) stall() time.Duration {
	if s.o.Stall > 0 {
		return s.o.Stall
	}
	return stallTimeout
}

// Announce tells what is on air, as the comments of an Ogg stream say it:
// a station of Ogg streams sends no metadata between its audio.
func (s *Stream) Announce(title string) {
	if s.o.OnTitle == nil || title == "" {
		return
	}
	s.mu.Lock()
	same := s.last != nil && s.last.Title == title
	s.last = &Meta{Title: title}
	s.mu.Unlock()
	if !same {
		s.o.OnTitle(Meta{Title: title})
	}
}

// Info returns what the station told when it answered.
func (s *Stream) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info
}

// Live marks the stream for the engine: it plays on as it comes, has no
// length, and can't seek.
func (s *Stream) Live() bool { return true }

// Restarts returns the offsets where the bytes of a connection made after
// a drop start: a decoder that reads a codec whose frames a drop breaks
// goes on from there.
func (s *Stream) Restarts() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int64(nil), s.restarts...)
}

// dial connects to the stream at address, follows the playlists that name
// it, and returns the connection once its headers came.
func (s *Stream) dial(ctx context.Context, address string, depth int, by time.Time) (*conn, error) {
	c, body, err := s.request(ctx, address, by)
	if err != nil {
		return nil, err
	}
	if body == nil {
		c.info.Address = address
		return c, nil
	}
	// A playlist: the streams it lists, in turn.
	base, _ := url.Parse(address)
	streams, hls := ParsePlaylist(body, base)
	if hls {
		return nil, ErrHLS
	}
	if len(streams) == 0 {
		return nil, ErrNotStream
	}
	if depth >= maxPlaylistDepth {
		return nil, ErrNotStream
	}
	var first error
	for i, next := range streams {
		if i >= maxEntries || !time.Now().Before(by) {
			break
		}
		c, err := s.dial(ctx, next, depth+1, by)
		if err == nil {
			return c, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = context.DeadlineExceeded
	}
	return nil, first
}

// request asks the station at address for its stream: the connection, or,
// when the address answered a playlist, the playlist's bytes.
func (s *Stream) request(ctx context.Context, address string, by time.Time) (*conn, []byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, nil, fmt.Errorf("%w: %q", ErrNotStream, address)
	}
	wait := min(connectTimeout, time.Until(by))
	if wait <= 0 {
		return nil, nil, context.DeadlineExceeded
	}
	ctx, cancel := context.WithCancel(ctx)
	timer := time.AfterFunc(wait, cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		timer.Stop()
		cancel()
		return nil, nil, err
	}
	req.Header.Set("Icy-MetaData", "1")
	req.Header.Set("Accept", "*/*")
	if s.o.UserAgent != "" {
		req.Header.Set("User-Agent", s.o.UserAgent)
	}
	resp, err := s.client.Do(req)
	if err != nil && strings.Contains(err.Error(), "ICY") {
		// Shoutcast's older servers answer "ICY 200 OK".
		resp, err = s.rawICY(ctx, req)
	}
	if err != nil {
		timer.Stop()
		cancel()
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		timer.Stop()
		resp.Body.Close()
		cancel()
		return nil, nil, &StatusError{resp.StatusCode}
	}
	ct := resp.Header.Get("Content-Type")
	if LooksLikePlaylist(address, ct) || mediaType(ct) == "text/plain" && resp.Header.Get("Icy-Name") == "" && resp.Header.Get("Icy-Metaint") == "" {
		// The playlist's body is read under the same deadline as its headers.
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxPlaylist))
		timer.Stop()
		resp.Body.Close()
		cancel()
		if err != nil {
			return nil, nil, err
		}
		if body == nil {
			body = []byte{}
		}
		return nil, body, nil
	}
	timer.Stop()
	if t := mediaType(ct); strings.HasPrefix(t, "text/") || t == "application/json" || t == "application/xhtml+xml" {
		resp.Body.Close()
		cancel()
		return nil, nil, ErrNotStream
	}
	c := &conn{body: resp.Body, cancel: cancel}
	c.info = infoOf(resp.Header)
	return c, nil, nil
}

// infoOf reads the headers of an answer, as ICY servers send them.
func infoOf(h http.Header) Info {
	i := Info{
		ContentType: h.Get("Content-Type"),
		Name:        strings.TrimSpace(decode([]byte(h.Get("Icy-Name")))),
		Genre:       strings.TrimSpace(decode([]byte(h.Get("Icy-Genre")))),
		Description: strings.TrimSpace(decode([]byte(h.Get("Icy-Description")))),
		URL:         strings.TrimSpace(h.Get("Icy-Url")),
	}
	i.Bitrate, _ = strconv.Atoi(strings.TrimSpace(strings.Split(h.Get("Icy-Br"), ",")[0]))
	if n, err := strconv.Atoi(strings.TrimSpace(h.Get("Icy-Metaint"))); err == nil && n > 0 && n <= 1<<20 {
		i.MetaInt = n
	}
	return i
}

// rawICY asks for req over a connection of its own and reads an answer
// that starts "ICY 200 OK" as the HTTP one it stands for.
func (s *Stream) rawICY(ctx context.Context, req *http.Request) (*http.Response, error) {
	port := req.URL.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[req.URL.Scheme]
	}
	if s.o.Proxy != nil {
		if p, err := s.o.Proxy(req); err == nil && p != nil {
			// The connection of the system's choice isn't one to make around.
			return nil, errICYProxy
		}
	}
	addr := net.JoinHostPort(req.URL.Hostname(), port)
	dial := s.o.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	nc, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme == "https" {
		tc := tls.Client(nc, &tls.Config{ServerName: req.URL.Hostname()})
		if err := tc.HandshakeContext(ctx); err != nil {
			nc.Close()
			return nil, err
		}
		nc = tc
	}
	stop := context.AfterFunc(ctx, func() { nc.Close() })
	_ = stop
	r := req.Clone(ctx)
	r.Header.Set("Connection", "close")
	if err := r.Write(nc); err != nil {
		nc.Close()
		return nil, err
	}
	br := bufio.NewReaderSize(nc, 16<<10)
	// The answer's headers, which a server of any kind may make as long as
	// it likes: read to a limit.
	var head strings.Builder
	for {
		// A line of the buffer's size or more is no header's.
		chunk, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			nc.Close()
			return nil, fmt.Errorf("%w: a line of its headers is too long", ErrNotStream)
		}
		if err != nil {
			nc.Close()
			return nil, err
		}
		line := string(chunk)
		if head.Len() == 0 {
			line = strings.Replace(line, "ICY ", "HTTP/1.0 ", 1)
		}
		head.WriteString(line)
		if head.Len() > maxHeader {
			nc.Close()
			return nil, fmt.Errorf("%w: its headers are too long", ErrNotStream)
		}
		if strings.TrimSpace(line) == "" {
			break
		}
	}
	resp, err := http.ReadResponse(bufio.NewReader(io.MultiReader(strings.NewReader(head.String()), br)), req)
	if err != nil {
		nc.Close()
		return nil, err
	}
	resp.Body = &closing{Reader: resp.Body, c: nc}
	return resp, nil
}

// errICYProxy is why an "ICY 200 OK" station isn't reached through the
// proxy the settings choose, which net/http can't read it through.
var errICYProxy = errors.New("radio: this station's server can't be reached through a proxy")

// closing closes a connection along with the body read from it.
type closing struct {
	io.Reader
	c io.Closer
}

func (c *closing) Close() error { return c.c.Close() }

// run reads the stream into the buffer from c, and connects again after a
// drop, until the stream is closed or can't be reached.
func (s *Stream) run(c *conn) {
	attempt := 0
	reconnected := false
	for {
		since := time.Now()
		paused, stable, err := s.pump(c, reconnected)
		c.close()
		if s.ctx.Err() != nil {
			return
		}
		// A connection that held, or told it was back, starts the count over.
		if stable || !reconnected && time.Since(since) >= stableFor {
			attempt = 0
		}
		if err == nil || errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		// A station the player stopped reading, as while it was paused,
		// drops the listener who doesn't listen: that is no loss to tell of,
		// and connecting again at once is no wait.
		quiet := paused
		for {
			attempt++
			if attempt > maxAttempts {
				s.fail(fmt.Errorf("%w (%v)", ErrGone, err))
				return
			}
			if !quiet {
				wait := s.o.Wait(attempt)
				s.tell(State{Dropped: true, Attempt: attempt, Wait: wait, Err: err})
				if !s.sleep(wait) {
					return
				}
			}
			quiet = false
			var next *conn
			if next, err = s.dial(s.ctx, s.reconnectAddress(), 0, s.deadline()); err == nil {
				c = next
				break
			}
			if s.ctx.Err() != nil {
				return
			}
			var se *StatusError
			if errors.As(err, &se) && (se.Status == http.StatusNotFound || se.Status == http.StatusGone || se.Status == http.StatusForbidden || se.Status == http.StatusUnauthorized) {
				s.fail(err)
				return
			}
		}
		s.mu.Lock()
		s.restarts = append(s.restarts, s.base+int64(len(s.data)))
		s.mu.Unlock()
		reconnected = true
	}
}

// reconnectAddress is where a stream that dropped connects again: the
// stream's own address, as the playlist named it.
func (s *Stream) reconnectAddress() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info.Address
}

// tell passes a change of the stream's state on.
func (s *Stream) tell(st State) {
	if s.o.OnState != nil {
		s.o.OnState(st)
	}
}

// sleep waits for d, and reports whether the stream still runs.
func (s *Stream) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return s.ctx.Err() == nil
	case <-s.ctx.Done():
		return false
	}
}

// pump reads c to its end into the buffer, and tells whether it waited for
// the reader lately, as a player paused doesn't read,
// whether the connection held for stableFor, and why it ended. A connection
// made after a drop tells the stream is back once it holds that long, and
// never after it ended.
func (s *Stream) pump(c *conn, reconnected bool) (wasPaused, stable bool, err error) {
	var lastWait time.Time
	s.mu.Lock()
	if s.info.Address == "" {
		s.info.Address = c.info.Address
	}
	s.mu.Unlock()
	var held sync.Mutex
	over, holds := false, false
	defer func() {
		held.Lock()
		over = true
		held.Unlock()
	}()
	if reconnected {
		back := time.AfterFunc(stableFor, func() {
			held.Lock()
			defer held.Unlock()
			if !over {
				holds = true
				s.tell(State{})
			}
		})
		defer back.Stop()
	}
	// A connection that stalls is cut.
	stall := s.stall()
	watch := time.AfterFunc(stall, c.cancel)
	defer watch.Stop()
	r := newICYReader(c.body, c.info.MetaInt, func(m Meta) { s.title(m) })
	buf := make([]byte, readSize)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			// The wait for room in the buffer isn't the station's silence.
			watch.Stop()
			waited, ok := s.put(buf[:n])
			if waited {
				lastWait = time.Now()
			}
			if !ok {
				return paused(lastWait), readStable(&held, &holds), errClosed
			}
			watch.Reset(stall)
		}
		if err != nil {
			return paused(lastWait), readStable(&held, &holds), err
		}
	}
}

// pausedFor is how long after the buffer made the connection wait a drop is
// taken as the station giving up on a listener who didn't listen.
const pausedFor = 5 * time.Second

// paused reports whether the connection waited for the reader lately.
func paused(lastWait time.Time) bool {
	return !lastWait.IsZero() && time.Since(lastWait) < pausedFor
}

// readStable reads what the timer of a connection set.
func readStable(m *sync.Mutex, stable *bool) bool {
	m.Lock()
	defer m.Unlock()
	return *stable
}

// title notes the metadata that came, at the offset of the audio after it,
// when it changes what is on air.
func (s *Stream) title(m Meta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last != nil && *s.last == m {
		return
	}
	s.last = &m
	s.titles = append(s.titles, onAir{at: s.base + int64(len(s.data)), m: m})
}

// put adds bytes to the buffer, waiting for room while the reader is far
// behind, which it tells; false once the stream is closed.
func (s *Stream) put(b []byte) (waited, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for !s.closed && s.base+int64(len(s.data))-s.pos >= maxAhead {
		waited = true
		s.cond.Wait()
	}
	if s.closed {
		return waited, false
	}
	s.data = append(s.data, b...)
	s.cond.Broadcast()
	return waited, true
}

// fail ends the stream for good, for its reader to hear.
func (s *Stream) fail(err error) {
	s.mu.Lock()
	s.err = err
	s.cond.Broadcast()
	s.mu.Unlock()
}

// Read reads the audio, waiting for what hasn't come yet. It tells what
// came on air once the reader reaches it.
func (s *Stream) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	for {
		if s.closed {
			s.mu.Unlock()
			return 0, errClosed
		}
		if end := s.base + int64(len(s.data)); s.pos < end {
			avail := s.data[s.pos-s.base:]
			// Never across the start of a new connection's bytes.
			for _, r := range s.restarts {
				if r > s.pos {
					avail = avail[:min(int64(len(avail)), r-s.pos)]
					break
				}
			}
			n := copy(b, avail)
			s.pos += int64(n)
			s.trim()
			told := s.reached()
			s.cond.Broadcast()
			s.mu.Unlock()
			s.say(told)
			return n, nil
		}
		if s.err != nil {
			err := s.err
			s.mu.Unlock()
			return 0, err
		}
		if s.o.Interrupted != nil && s.o.Interrupted() {
			s.mu.Unlock()
			return 0, ErrInterrupted
		}
		s.cond.Wait()
	}
}

// trim drops the bytes far behind the reader.
func (s *Stream) trim() {
	if drop := s.pos - s.base - keepBehind; drop > 0 {
		s.data = s.data[drop:]
		s.base += drop
		// A restart behind the window is behind the reader too.
		for len(s.restarts) > 0 && s.restarts[0] <= s.base {
			s.restarts = s.restarts[1:]
		}
	}
}

// reached takes the titles the reader got to.
func (s *Stream) reached() []Meta {
	var out []Meta
	for len(s.titles) > 0 && s.titles[0].at <= s.pos {
		out = append(out, s.titles[0].m)
		s.titles = s.titles[1:]
	}
	return out
}

func (s *Stream) say(ms []Meta) {
	if s.o.OnTitle == nil {
		return
	}
	for _, m := range ms {
		s.o.OnTitle(m)
	}
}

// Seek moves the reader within the window of what it read and what came:
// a live stream plays on from where it is. From the end, it tells a size
// no stream reaches.
func (s *Stream) Seek(offset int64, whence int) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += s.pos
	case io.SeekEnd:
		return virtualEnd + offset, nil
	default:
		return 0, errors.New("radio: bad whence")
	}
	if offset < s.base || offset > s.base+int64(len(s.data)) {
		return 0, errors.New("radio: a live stream can't seek there")
	}
	s.pos = offset
	return offset, nil
}

// Pos returns where the reader is.
func (s *Stream) Pos() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pos
}

// Wake makes a Read that waits check its interrupted function again.
func (s *Stream) Wake() {
	s.mu.Lock()
	s.cond.Broadcast()
	s.mu.Unlock()
}

// Close stops the stream.
func (s *Stream) Close() error {
	s.cancel()
	s.mu.Lock()
	s.closed = true
	s.data = nil
	s.cond.Broadcast()
	s.mu.Unlock()
	return nil
}
