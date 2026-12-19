package webdav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	xwebdav "golang.org/x/net/webdav"
)

// davServer is a WebDAV server of the test's, of golang.org/x/net/webdav,
// that takes alice's sign-in alone, with its files in memory. requests
// counts the GETs of files, and ranges keeps the ranges they asked for.
type davServer struct {
	*httptest.Server
	fs       xwebdav.FileSystem
	requests atomic.Int32
	mu       sync.Mutex
	ranges   []string
}

func newDAV(t *testing.T) *davServer {
	t.Helper()
	d := &davServer{fs: xwebdav.NewMemFS()}
	h := &xwebdav.Handler{FileSystem: d.fs, LockSystem: xwebdav.NewMemLS()}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "alice" || pass != "sesame" {
			w.Header().Set("WWW-Authenticate", `Basic realm="music"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			d.requests.Add(1)
			d.mu.Lock()
			d.ranges = append(d.ranges, r.Header.Get("Range"))
			d.mu.Unlock()
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(d.Close)
	return d
}

// put writes a file of the server's.
func (d *davServer) put(t *testing.T, name string, data []byte) {
	t.Helper()
	ctx := context.Background()
	dir := name[:strings.LastIndex(name, "/")]
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	for i := range parts {
		if err := d.fs.Mkdir(ctx, "/"+strings.Join(parts[:i+1], "/"), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}
	f, err := d.fs.OpenFile(ctx, name, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// TestList lists a folder and the folders in it, as a scan walks them:
// what each holds, with sizes, times and ETags, and not what the folders
// in it hold.
func TestList(t *testing.T) {
	d := newDAV(t)
	d.put(t, "/music/a song.flac", make([]byte, 1000))
	d.put(t, "/music/Album/b#1.mp3", make([]byte, 20))
	d.put(t, "/music/cover.jpg", make([]byte, 5))
	d.put(t, "/other/secret.flac", make([]byte, 5))
	c, err := New(d.URL+"/music", "alice", "sesame", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := testCtx(t)
	items, err := c.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("%s dir=%v size=%d", it.Path, it.Dir, it.Size))
		if !it.Dir && (it.ETag == "" || it.Modified.IsZero()) {
			t.Errorf("%s has no ETag or time: %+v", it.Path, it)
		}
	}
	want := []string{"Album dir=true size=-1", "a song.flac dir=false size=1000", "cover.jpg dir=false size=5"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("List = %q, want %q", got, want)
	}
	items, err = c.List(ctx, "Album")
	if err != nil || len(items) != 1 || items[0].Path != "Album/b#1.mp3" || items[0].Name() != "b#1.mp3" {
		t.Fatalf("List(Album) = %+v, %v", items, err)
	}
	it, err := c.Stat(ctx, "")
	if err != nil || !it.Dir {
		t.Errorf("Stat of the folder = %+v, %v", it, err)
	}
	it, err = c.Stat(ctx, "Album/b#1.mp3")
	if err != nil || it.Dir || it.Size != 20 {
		t.Errorf("Stat of a file = %+v, %v", it, err)
	}
	if _, err := c.Stat(ctx, "gone.flac"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat of no file = %v, want fs.ErrNotExist", err)
	}
	if _, err := c.List(ctx, "../other"); err == nil {
		t.Error("List beyond the folder succeeds")
	}

	// A wrong password is refused; a web server that isn't WebDAV lists
	// nothing.
	wrong, _ := New(d.URL+"/music", "alice", "guess", nil)
	if _, err := wrong.Stat(ctx, ""); !errors.Is(err, ErrRefused) {
		t.Errorf("Stat with a wrong password = %v, want ErrRefused", err)
	}
	web := httptest.NewServer(http.FileServer(http.Dir(t.TempDir())))
	t.Cleanup(web.Close)
	plain, _ := New(web.URL, "alice", "sesame", nil)
	if _, err := plain.Stat(ctx, ""); !errors.Is(err, ErrNotWebDAV) {
		t.Errorf("Stat of a web server = %v, want ErrNotWebDAV", err)
	}
}

// TestFileRanges reads a file's head and tail, as a scan reads its tags,
// in blocks: each fetched once, the middle never, and reads in order a
// block ahead.
func TestFileRanges(t *testing.T) {
	d := newDAV(t)
	data := make([]byte, 5*blockSize+300)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range data {
		data[i] = byte(r.IntN(256))
	}
	d.put(t, "/music/long.flac", data)
	c, _ := New(d.URL+"/music/", "alice", "sesame", nil)
	f, err := c.Open(testCtx(t), "long.flac", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	head := make([]byte, 10)
	if _, err := io.ReadFull(f, head); err != nil || !bytes.Equal(head, data[:10]) {
		t.Fatalf("the head = %x, %v", head, err)
	}
	if end, err := f.Seek(-128, io.SeekEnd); err != nil || end != int64(len(data))-128 {
		t.Fatalf("Seek from the end = %d, %v", end, err)
	}
	tail, err := io.ReadAll(f)
	if err != nil || !bytes.Equal(tail, data[len(data)-128:]) {
		t.Fatalf("the tail = %d bytes, %v", len(tail), err)
	}
	// Read again, they're kept.
	f.ReadAt(head, 0)
	f.ReadAt(tail[:1], int64(len(data))-1)
	if n := d.requests.Load(); n != 2 {
		t.Errorf("the head and the tail took %d requests, want 2: %q", n, d.ranges)
	}

	// Read in order, from the start, each request asks for the next block
	// too.
	g, _ := c.Open(testCtx(t), "long.flac", -1)
	defer g.Close()
	d.requests.Store(0)
	all, err := io.ReadAll(g)
	if err != nil || !bytes.Equal(all, data) {
		t.Fatalf("the whole file = %d bytes, %v", len(all), err)
	}
	if n := d.requests.Load(); n > 4 {
		t.Errorf("reading 6 blocks in order took %d requests: %q", n, d.ranges)
	}
	if g.Size() != int64(len(data)) {
		t.Errorf("Size = %d, want %d", g.Size(), len(data))
	}
}

// TestFileWithoutRanges fails a read past the head of a server that
// answers files whole: it would fetch the whole file for each block.
func TestFileWithoutRanges(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 2*blockSize)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	t.Cleanup(srv.Close)
	c, _ := New(srv.URL, "", "", nil)
	f, _ := c.Open(testCtx(t), "a.mp3", int64(len(data)))
	defer f.Close()
	b := make([]byte, 4)
	if n, err := f.ReadAt(b, 0); n != 4 || err != nil {
		t.Errorf("reading the head = %d, %v", n, err)
	}
	if _, err := f.ReadAt(b, int64(len(data))-4); !errors.Is(err, ErrNoRanges) {
		t.Errorf("reading the tail = %v, want ErrNoRanges", err)
	}
}

// multistatus answers each PROPFIND with body, and counts the requests.
func multistatus(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// item is a response of a multistatus answer naming a file at href.
func item(href string) string {
	return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop><d:getcontentlength>4</d:getcontentlength>` +
		`<d:resourcetype/></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

// TestListStaysInFolder lists only what a server's answer names in the
// folder: no item of another host, beyond the folder, or of a folder in
// it, whatever its address says.
func TestListStaysInFolder(t *testing.T) {
	body := `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">` +
		`<d:response><d:href>/music/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop>` +
		`<d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>` +
		item("/music/ok.flac") + item("/music/../secret.flac") + item("/music/%2E%2E/secret2.flac") + item("/other/x.flac") +
		item("http://evil.example/music/y.flac") + item("/music/sub/deeper.flac") + item("/music/a%2Fb.flac") +
		item("/music/back%5Cslash.flac") + item("/musicplus/z.flac") + item("relative.flac") +
		`<d:response><d:href>/music/refused.flac</d:href><d:propstat><d:prop><d:getcontentlength>4</d:getcontentlength></d:prop>` +
		`<d:status>HTTP/1.1 403 Forbidden</d:status></d:propstat></d:response>` +
		`</d:multistatus>`
	srv, _ := multistatus(t, body)
	c, _ := New(srv.URL+"/music", "alice", "sesame", nil)
	items, err := c.List(testCtx(t), "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Path)
	}
	if want := []string{"ok.flac", "relative.flac"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("List = %q, want %q", got, want)
	}
}

// TestHostileListings refuses answers that declare entities, nest past
// the bound, or are longer or name more than the client reads.
func TestHostileListings(t *testing.T) {
	ctx := testCtx(t)
	head := `<?xml version="1.0"?>`
	for name, body := range map[string]string{
		"entities": head + `<!DOCTYPE d [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;">]>` +
			`<d:multistatus xmlns:d="DAV:">` + item("/music/&lol2;.flac") + `</d:multistatus>`,
		"external": head + `<!DOCTYPE d [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><d:multistatus xmlns:d="DAV:">` +
			item("/music/&xxe;") + `</d:multistatus>`,
		"undeclared": head + `<d:multistatus xmlns:d="DAV:">` + item("/music/&xxe;.flac") + `</d:multistatus>`,
		"deep":       head + `<d:multistatus xmlns:d="DAV:">` + strings.Repeat("<a>", 1000) + strings.Repeat("</a>", 1000) + `</d:multistatus>`,
	} {
		srv, _ := multistatus(t, body)
		c, _ := New(srv.URL+"/music", "", "", nil)
		if items, err := c.List(ctx, ""); !errors.Is(err, ErrNotWebDAV) {
			t.Errorf("%s: List = %v, %v, want ErrNotWebDAV", name, items, err)
		}
	}

	was, wasItems := maxListing, maxItems
	t.Cleanup(func() { maxListing, maxItems = was, wasItems })
	many := head + `<d:multistatus xmlns:d="DAV:">` + strings.Repeat(item("/music/a.flac"), 200) + `</d:multistatus>`
	srv, _ := multistatus(t, many)
	c, _ := New(srv.URL+"/music", "", "", nil)
	maxItems = 100
	if _, err := c.List(ctx, ""); !errors.Is(err, ErrTooBig) {
		t.Errorf("a listing of 200 items past 100 = %v, want ErrTooBig", err)
	}
	maxItems, maxListing = wasItems, 4096
	if _, err := c.List(ctx, ""); !errors.Is(err, ErrTooBig) {
		t.Errorf("a listing longer than 4 KiB = %v, want ErrTooBig", err)
	}
}

// TestRedirects follows a redirect within the folder's host, and refuses
// one to another host, or from https to http: the other host hears no
// sign-in, nor any request.
func TestRedirects(t *testing.T) {
	ctx := testCtx(t)
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Errorf("the other host was sent the sign-in for %s %s", r.Method, r.URL)
		}
	}))
	t.Cleanup(other.Close)
	// Another name of the test's own address is another host.
	away := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	d := newDAV(t)
	d.put(t, "/music/a.flac", []byte("flac"))
	mux := http.NewServeMux()
	mux.HandleFunc("/moved/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/music/"+strings.TrimPrefix(r.URL.Path, "/moved/"), http.StatusMovedPermanently)
	})
	mux.HandleFunc("/away/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, away+"/music/", http.StatusTemporaryRedirect)
	})
	mux.Handle("/", d.Config.Handler)
	front := httptest.NewServer(mux)
	t.Cleanup(front.Close)

	moved, _ := New(front.URL+"/moved", "alice", "sesame", nil)
	if it, err := moved.Stat(ctx, ""); err != nil || !it.Dir {
		t.Errorf("Stat through a redirect within the host = %+v, %v", it, err)
	}
	f, _ := moved.Open(ctx, "a.flac", 4)
	if b, err := io.ReadAll(f); err != nil || string(b) != "flac" {
		t.Errorf("reading through a redirect within the host = %q, %v", b, err)
	}
	f.Close()

	gone, _ := New(front.URL+"/away", "alice", "sesame", nil)
	if _, err := gone.Stat(ctx, ""); !errors.Is(err, ErrRedirect) {
		t.Errorf("Stat redirected to another host = %v, want ErrRedirect", err)
	}
	g, _ := gone.Open(ctx, "a.flac", 4)
	if _, err := io.ReadAll(g); !errors.Is(err, ErrRedirect) {
		t.Errorf("reading redirected to another host = %v, want ErrRedirect", err)
	}
	g.Close()
	if n := elsewhere.Load(); n != 0 {
		t.Errorf("the other host had %d requests", n)
	}

	// From https to http, on the same host.
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://"+r.Host+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(tls.Close)
	down, _ := New(tls.URL+"/music", "alice", "sesame", tls.Client().Transport)
	if _, err := down.Stat(ctx, ""); !errors.Is(err, ErrRedirect) {
		t.Errorf("Stat redirected from https to http = %v, want ErrRedirect", err)
	}
	dg, _ := down.Open(ctx, "a.flac", 4)
	if _, err := io.ReadAll(dg); !errors.Is(err, ErrRedirect) {
		t.Errorf("reading redirected from https to http = %v, want ErrRedirect", err)
	}
	dg.Close()
}

// TestCertificate refuses a server whose certificate the system doesn't
// trust: the client never skips the check.
func TestCertificate(t *testing.T) {
	var heard atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { heard.Store(true) }))
	t.Cleanup(srv.Close)
	c, _ := New(srv.URL+"/music", "alice", "sesame", nil)
	if _, err := c.Stat(testCtx(t), ""); !errors.Is(err, ErrCertificate) {
		t.Errorf("Stat of a server of an unknown certificate = %v, want ErrCertificate", err)
	}
	if heard.Load() {
		t.Error("the server heard a request")
	}
}

// TestAuthorize signs in the requests of the folder's host alone.
func TestAuthorize(t *testing.T) {
	c, err := New("http://nas.local:8080/dav/music", "alice", "sesame", nil)
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]bool{
		"http://nas.local:8080/dav/music/a.flac": true,
		"https://nas.local/dav/music/a.flac":     true, // moved to https
		"http://nas.local:9090/a.flac":           false,
		"http://evil.example:8080/dav/music/":    false,
		"ftp://nas.local:8080/dav/music/":        false,
	} {
		req, _ := http.NewRequest(http.MethodGet, addr, nil)
		c.Authorize(req)
		if _, _, ok := req.BasicAuth(); ok != want {
			t.Errorf("Authorize(%s) signed in: %v, want %v", addr, ok, want)
		}
	}
	for _, bad := range []string{"", "nas.local/music", "ftp://nas.local/", "http://user:pw@nas.local/", "https:///music"} {
		if _, err := New(bad, "", "", nil); !errors.Is(err, ErrAddress) {
			t.Errorf("New(%q) = %v, want ErrAddress", bad, err)
		}
	}
	if _, err := c.URL("../secret"); err == nil {
		t.Error("URL of a path beyond the folder succeeds")
	}
	if u, _ := c.URL("Album/b #1?.flac"); u != "http://nas.local:8080/dav/music/Album/b%20%231%3F.flac" {
		t.Errorf("URL = %s", u)
	}
}

// TestListWithoutSizes tells a file whose listing gives no size as of a
// size unknown, -1, not of none: a reader of it learns its size as it
// reads.
func TestListWithoutSizes(t *testing.T) {
	body := `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">` +
		`<d:response><d:href>/music/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop>` +
		`<d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>` +
		`<d:response><d:href>/music/a.flac</d:href><d:propstat><d:prop><d:resourcetype/><d:getetag>"e"</d:getetag></d:prop>` +
		`<d:status>HTTP/1.1 200 OK</d:status></d:propstat>` +
		`<d:propstat><d:prop><d:getcontentlength/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>` +
		`</d:multistatus>`
	srv, _ := multistatus(t, body)
	c, _ := New(srv.URL+"/music", "", "", nil)
	items, err := c.List(testCtx(t), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Size != -1 || items[0].ETag != `"e"` {
		t.Errorf("List = %+v, want a.flac of a size unknown", items)
	}
}
