package sources

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// jumpAhead is how far beyond the download a read waits for it, of
	// a source that answers byte ranges: farther on, a download starts
	// there, as a file's reader seeks.
	jumpAhead = 512 << 10
	// stallTimeout is how long a download waits for its next bytes before
	// it gives up on its connection, and reconnectTries how many times a
	// download of the original connects again from the byte it reached.
	stallTimeout   = 20 * time.Second
	reconnectTries = 3
	readSize       = 32 << 10
)

var (
	// ErrInterrupted is returned by a Read that stopped waiting for bytes.
	ErrInterrupted = errors.New("sources: read interrupted")
	errClosed      = errors.New("sources: reader closed")
	errStalled     = errors.New("sources: no bytes came for a while")
)

// StatusError is a source's answer to a request of audio that isn't the
// audio: its HTTP status.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("the server answered HTTP %d", e.Status) }

// Reader reads the audio of a Stream, for the engine: from its start in
// the background, keeping what came in memory, so that reading again and
// seeking back cost nothing. A read far ahead of the download, of the
// original file, starts another there with a range request, as reading
// a file would; a transcode, which comes as it is made, is waited for, and
// its size is known once it came whole. Once all of the audio came from
// its start, Keep, if set, is given it, for the offline cache.
type Reader struct {
	client      *http.Client
	s           Stream
	ctx         context.Context
	cancel      context.CancelFunc
	interrupted func() bool
	keep        func(data []byte, mime string)
	once        bool

	mu   sync.Mutex
	cond *sync.Cond
	// spans are the bytes that came, in order, apart from one another.
	spans []span
	size  int64 // -1 while unknown
	// ranges is set once the source answered a range, or said it would.
	ranges bool
	mime   string
	dl     *download // the download under way, or nil
	err    error     // why the last download failed
	closed bool
	kept   bool
	pos    int64
	// keeping is the hand-off to Keep, which runs beside the reader, and
	// which Close waits for: a transcode's Read sees its end as Keep
	// starts, and a caller that closed the reader then and removed the
	// folder Keep writes in, as a test's folders go, raced the write.
	keeping sync.WaitGroup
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
	ready     chan struct{}
}

// Options are what a Reader does besides reading.
type Options struct {
	// Interrupted, if set, stops a Read that waits for bytes once it
	// returns true; Wake has the Read check it again.
	Interrupted func() bool
	// Keep, if set, is given the whole audio once it came from its start,
	// with its content type, which its first bytes tell, beside the
	// reader: the reader's Close waits for it to return.
	Keep func(data []byte, mime string)
	// Once has the audio downloaded once, from its start, however far apart
	// its views read (View), though the source answers byte ranges.
	Once bool
}

// Open starts downloading the audio of s with client, and returns once the
// source answered: with a *StatusError when it answered with no audio, or
// the network's error when it didn't answer.
func Open(ctx context.Context, client *http.Client, s Stream, o Options) (*Reader, error) {
	ctx, cancel := context.WithCancel(ctx)
	r := &Reader{client: client, s: s, ctx: ctx, cancel: cancel, interrupted: o.Interrupted, keep: o.Keep, once: o.Once, size: -1, ranges: s.Original}
	r.cond = sync.NewCond(&r.mu)
	r.mu.Lock()
	d := r.fetch(0)
	r.mu.Unlock()
	select {
	case <-d.ready:
	case <-ctx.Done():
	}
	r.mu.Lock()
	err := r.err
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	r.mu.Unlock()
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// fetch starts downloading from off, in place of the download under way.
// Its caller holds mu.
func (r *Reader) fetch(off int64) *download {
	if r.dl != nil {
		r.dl.cancel()
	}
	ctx, cancel := context.WithCancel(r.ctx)
	d := &download{start: off, at: off, cancel: cancel, ready: make(chan struct{})}
	r.dl, r.err = d, nil
	go r.run(ctx, d)
	return d
}

// run downloads d, connecting again from the byte it reached when the
// connection of the original drops or stalls once the source answered: a
// source that doesn't answer at all fails at once.
func (r *Reader) run(ctx context.Context, d *download) {
	defer d.cancel()
	answered := false
	ready := sync.OnceFunc(func() {
		answered = true
		close(d.ready)
	})
	var err error
	for try := 0; ; try++ {
		var lost bool
		lost, err = r.request(ctx, d, ready)
		r.mu.Lock()
		ranges := r.ranges
		r.mu.Unlock()
		if err == nil || ctx.Err() != nil || !lost || !answered || !ranges || try == reconnectTries {
			break
		}
		select {
		case <-time.After(time.Duration(try+1) * time.Second):
		case <-ctx.Done():
		}
	}
	r.finish(d, err)
	if !answered {
		close(d.ready)
	}
}

// request asks for the audio from d.at, and keeps what comes. It reports
// whether the network lost the download, rather than the source refusing
// it: a download of the original that ends short of its size was lost.
func (r *Reader) request(ctx context.Context, d *download, ready func()) (lost bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.s.URL, nil)
	if err != nil {
		return false, err
	}
	initialURL := req.URL
	requireHTTPS := strings.EqualFold(initialURL.Scheme, "https")
	var authHeaders []string
	if r.s.Authorize != nil {
		r.s.Authorize(req)
		for k := range req.Header {
			authHeaders = append(authHeaders, k)
		}
	}
	r.mu.Lock()
	from := d.at
	r.mu.Unlock()
	if from > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
	}
	client := safeClient(r.client, initialURL, requireHTTPS, authHeaders)
	// A download that gets no bytes for stallTimeout is given up.
	stall := time.AfterFunc(stallTimeout, cancel)
	defer stall.Stop()
	res, err := client.Do(req)
	if err != nil {
		if stalled(ctx, stall) {
			err = errStalled
		}
		return !errors.Is(err, errHLS), err
	}
	defer res.Body.Close()
	r.mu.Lock()
	switch res.StatusCode {
	case http.StatusPartialContent:
		start, size, ok := contentRange(res.Header.Get("Content-Range"))
		if !ok || start != from {
			r.mu.Unlock()
			return false, &StatusError{Status: res.StatusCode}
		}
		r.ranges = true
		if size >= 0 {
			r.size = size
		}
	case http.StatusOK:
		// The whole audio, from its start, whatever was asked.
		d.at = 0
		if res.ContentLength >= 0 {
			r.size = res.ContentLength
		}
		if strings.EqualFold(res.Header.Get("Accept-Ranges"), "bytes") && r.size >= 0 {
			r.ranges = true
		} else if from > 0 {
			r.ranges = false // it ignored the range
		}
	default:
		r.mu.Unlock()
		return false, &StatusError{Status: res.StatusCode}
	}
	r.mu.Unlock()
	if from == 0 && res.StatusCode == http.StatusOK {
		head, playlist, isHLS, perr := readHLSStart(ctx, stall, res, r.s.Format)
		if perr != nil {
			if stalled(ctx, stall) {
				return true, errStalled
			}
			return !errors.Is(perr, errHLS), perr
		}
		if isHLS {
			res.Body.Close()
			stall.Stop()
			r.mu.Lock()
			r.ranges = false
			r.size = -1
			r.mu.Unlock()
			return false, r.downloadHLS(ctx, d, ready, initialURL, res.Request.URL, requireHTTPS, authHeaders, playlist)
		}
		if len(head) > 0 {
			r.mu.Lock()
			if r.dl != d {
				r.mu.Unlock()
				return false, nil
			}
			r.put(0, head)
			d.at = int64(len(head))
			r.keepWhole()
			r.cond.Broadcast()
			r.mu.Unlock()
		}
	}
	ready()
	buf := make([]byte, readSize)
	for {
		n, rerr := res.Body.Read(buf)
		if n > 0 {
			stall.Reset(stallTimeout)
			r.mu.Lock()
			if r.dl != d {
				r.mu.Unlock()
				return false, nil // another took over
			}
			r.put(d.at, buf[:n])
			d.at += int64(n)
			r.keepWhole()
			r.cond.Broadcast()
			r.mu.Unlock()
		}
		switch {
		case rerr == io.EOF:
			r.mu.Lock()
			short := r.ranges && r.size >= 0 && d.at < r.size
			r.mu.Unlock()
			if short {
				return true, io.ErrUnexpectedEOF
			}
			return false, nil
		case rerr != nil:
			if stalled(ctx, stall) {
				rerr = errStalled
			}
			return true, rerr
		}
	}
}

// stalled reports whether a request ended because its timer, stall, gave
// it up, rather than its caller.
func stalled(ctx context.Context, stall *time.Timer) bool {
	return ctx.Err() != nil && !stall.Stop()
}

// finish takes in the end of a download: one that stopped short of the
// end of the audio failed with err, unless it was a transcode, whose end
// is where it stopped, which tells that the audio came whole, for Keep.
func (r *Reader) finish(d *download, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dl != d {
		return // closed, or another took over
	}
	r.dl = nil
	switch reached := r.reach(d.start); {
	case err != nil:
		r.err = err
	case r.size < 0 || !r.ranges && d.start == 0 && reached < r.size:
		// A transcode, which is as long as what came of it.
		r.size = reached
	}
	r.cond.Broadcast()
	r.keepWhole()
}

// keepWhole hands the audio to Keep once all of it came from its start.
// Its caller holds mu. A download whose size is known calls it as its last
// bytes come, before a Read can see the end, so that a reader closed once
// it was read to the end, before its connection ended, keeps the audio
// too.
func (r *Reader) keepWhole() {
	if r.err == nil && !r.kept && r.keep != nil && len(r.spans) == 1 && r.spans[0].off == 0 && r.size > 0 && r.spans[0].end() == r.size {
		r.kept = true
		data := r.spans[0].data
		// Counted under mu, before a Read can see the end: Close, which
		// takes mu after, waits for it.
		r.keeping.Go(func() { r.keep(data, sniff(data)) })
	}
}

// put keeps b, the bytes from off, with those that came: what it holds
// already is dropped. Its caller holds mu.
func (r *Reader) put(off int64, b []byte) {
	i := sort.Search(len(r.spans), func(i int) bool { return r.spans[i].end() >= off })
	if i == len(r.spans) || r.spans[i].off > off {
		r.spans = slices.Insert(r.spans, i, span{off: off})
	}
	sp := &r.spans[i]
	if end := off + int64(len(b)); end > sp.end() {
		sp.data = append(sp.data, b[sp.end()-off:]...)
	}
	for i+1 < len(r.spans) && r.spans[i+1].off <= sp.end() {
		if next := r.spans[i+1]; next.end() > sp.end() {
			sp.data = append(sp.data, next.data[sp.end()-next.off:]...)
		}
		r.spans = slices.Delete(r.spans, i+1, i+2)
	}
}

// reach returns where the bytes that came from off end: off itself when
// the byte at off hasn't come. Its caller holds mu.
func (r *Reader) reach(off int64) int64 {
	i := sort.Search(len(r.spans), func(i int) bool { return r.spans[i].end() > off })
	if i < len(r.spans) && r.spans[i].off <= off {
		return r.spans[i].end()
	}
	return off
}

// Read reads the audio, waiting for bytes that haven't come yet.
func (r *Reader) Read(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, err := r.read(b, r.pos, r.stopped)
	r.pos += int64(n)
	return n, err
}

// stopped is why the Reader's own reads wait no longer, or nil.
func (r *Reader) stopped() error {
	if r.interrupted != nil && r.interrupted() {
		return ErrInterrupted
	}
	return nil
}

// read reads the audio from pos, waiting for bytes that haven't come yet
// until stopped tells why to wait no longer. Its caller holds mu.
func (r *Reader) read(b []byte, pos int64, stopped func() error) (int, error) {
	for {
		if r.closed {
			return 0, errClosed
		}
		if r.size >= 0 && pos >= r.size {
			return 0, io.EOF
		}
		i := sort.Search(len(r.spans), func(i int) bool { return r.spans[i].end() > pos })
		if i < len(r.spans) && r.spans[i].off <= pos {
			sp := r.spans[i]
			return copy(b, sp.data[pos-sp.off:]), nil
		}
		if r.err != nil {
			return 0, r.err
		}
		if err := stopped(); err != nil {
			return 0, err
		}
		d := r.dl
		switch {
		case r.ranges && !r.once && (d == nil || pos < d.start || pos > d.at+jumpAhead):
			r.fetch(pos)
		case d == nil:
			// A transcode, or what is downloaded once, that ended before pos.
			return 0, io.EOF
		}
		r.cond.Wait()
	}
}

// whole waits until the size of the audio is known, as that of a transcode
// is once it came whole, or until stopped tells why to wait no longer. Its
// caller holds mu.
func (r *Reader) whole(stopped func() error) (int64, error) {
	for r.size < 0 {
		if r.closed {
			return 0, errClosed
		}
		if r.err != nil {
			return 0, r.err
		}
		if err := stopped(); err != nil {
			return 0, err
		}
		if r.dl == nil {
			return 0, errors.New("sources: the size is unknown")
		}
		r.cond.Wait()
	}
	return r.size, nil
}

// Seek moves where Read reads. The end of a transcode is waited for.
func (r *Reader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.pos
	case io.SeekEnd:
		size, err := r.whole(r.stopped)
		if err != nil {
			return 0, err
		}
		offset += size
	default:
		return 0, errors.New("sources: invalid whence")
	}
	if offset < 0 {
		return 0, errors.New("sources: negative position")
	}
	r.pos = offset
	return offset, nil
}

// Wake makes a Read that waits check its interrupted function again.
func (r *Reader) Wake() {
	r.mu.Lock()
	r.cond.Broadcast()
	r.mu.Unlock()
}

// Local reports that the audio comes over the network.
func (r *Reader) Local() bool { return false }

// Close stops the download, drops what came, and waits for Keep, if it
// was given the audio, to return. The engine closes a track's source off
// its audio thread, so the wait holds up no sound.
func (r *Reader) Close() error {
	r.cancel()
	r.mu.Lock()
	r.closed = true
	r.dl = nil
	r.spans = nil
	r.cond.Broadcast()
	r.mu.Unlock()
	r.keeping.Wait()
	return nil
}

// contentRange reads a Content-Range header, "bytes 0-99/1234": where its
// bytes start, and the size of the whole, -1 for "*".
func contentRange(h string) (from, size int64, ok bool) {
	rest, ok := strings.CutPrefix(h, "bytes ")
	if !ok {
		return 0, 0, false
	}
	span, total, ok := strings.Cut(rest, "/")
	if !ok {
		return 0, 0, false
	}
	first, _, ok := strings.Cut(span, "-")
	if !ok {
		return 0, 0, false
	}
	from, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if total == "*" {
		return from, -1, true
	}
	size, err = strconv.ParseInt(total, 10, 64)
	return from, size, err == nil
}

// Sniff tells the content type of audio by its first bytes, as the offline
// cache names its files: "" for a kind it doesn't keep.
func Sniff(b []byte) string { return sniff(b) }

// sniff is Sniff.
func sniff(b []byte) string {
	switch {
	case len(b) >= 4 && string(b[:4]) == "fLaC":
		return "audio/flac"
	case len(b) >= 4 && string(b[:4]) == "OggS":
		return "audio/ogg"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return "audio/wav"
	case len(b) >= 8 && string(b[4:8]) == "ftyp":
		return "audio/mp4"
	case len(b) >= 3 && string(b[:3]) == "ID3", len(b) >= 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0 && b[1]>>1&3 == 1:
		// An ID3 tag, or a frame of MPEG audio Layer III.
		return "audio/mpeg"
	}
	return ""
}

// validScheme reports whether u has a host and an allowed scheme: https
// only when requireHTTPS is set, else http or https.
func validScheme(u *url.URL, requireHTTPS bool) bool {
	if u == nil || u.Host == "" {
		return false
	}
	if requireHTTPS {
		return strings.EqualFold(u.Scheme, "https")
	}
	return strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "http")
}

// sameOrigin reports whether a and b share scheme, host, and effective port.
func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && hostWithPort(a) == hostWithPort(b)
}

func hostWithPort(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return host + ":" + port
}

// safeClient returns a shallow copy of base that bounds redirects, enforces
// validScheme on every hop, and drops Authorization, Cookie, and authHeaders
// when a redirect changes origin relative to initialURL.
func safeClient(base *http.Client, initialURL *url.URL, requireHTTPS bool, authHeaders []string) *http.Client {
	if base == nil {
		base = http.DefaultClient
	}
	c := *base
	prev := base.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !validScheme(req.URL, requireHTTPS) {
			return fmt.Errorf("%w: redirect to %q isn't allowed", errHLS, req.URL.Scheme)
		}
		if !sameOrigin(req.URL, initialURL) {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			for _, k := range authHeaders {
				req.Header.Del(k)
			}
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &c
}

// hasEXTM3U reports whether b begins with #EXTM3U, with an optional UTF-8 BOM.
func hasEXTM3U(b []byte) bool {
	return bytes.HasPrefix(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), []byte("#EXTM3U"))
}
