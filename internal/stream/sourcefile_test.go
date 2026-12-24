package stream

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/store"
)

// fileKept is what is kept as the downloads keep it: files, which it
// serves, and opens sharing deletes.
type fileKept map[string]string

func (k fileKept) Serve(w http.ResponseWriter, r *http.Request, videoID string) bool {
	path, ok := k[videoID]
	if !ok {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	http.ServeContent(w, r, "", time.Time{}, f)
	return true
}

func (k fileKept) OpenFile(videoID string) (io.ReadSeekCloser, bool) {
	path, ok := k[videoID]
	if !ok {
		return nil, false
	}
	f, err := store.OpenShared(path)
	if err != nil {
		return nil, false
	}
	return f, true
}

// openOnly is what is kept as a download made while the song streams:
// the proxy doesn't serve it, as it served the stream already, and
// OpenFile opens it.
type openOnly struct{ fileKept }

func (openOnly) Serve(http.ResponseWriter, *http.Request, string) bool { return false }

// keptFileOf writes data to a file of its own and returns what is kept of
// the test's video: that file.
func keptFileOf(t *testing.T, data []byte) (fileKept, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), testID+".webm")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return fileKept{testID: path}, path
}

// readToEnd reads s to its end, from where it is.
func readToEnd(t *testing.T, s io.Reader) []byte {
	t.Helper()
	var got bytes.Buffer
	within(t, "reading to the end", func() error {
		_, err := io.Copy(&got, s)
		return err
	})
	return got.Bytes()
}

// untilFiled waits for s to read its audio from a copy on this computer.
func untilFiled(t *testing.T, s *Source) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		filed := s.file != nil
		s.mu.Unlock()
		if filed {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the source doesn't read the copy on this computer")
		}
	}
}

// TestKeptSourceReadsItsFile plays a download to its end: the source
// drops what it holds, and reads the file from then on, from its start,
// even with the file removed and no network.
func TestKeptSourceReadsItsFile(t *testing.T) {
	refuse := new(atomic.Int32)
	srv, data := upstream(t, 200000, refuse)
	p := testProxy(srv, len(data))
	kept, path := keptFileOf(t, data)
	p.Kept = kept
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("the download read back other bytes")
	}
	untilFiled(t, s)
	if n := held(s); n != 0 {
		t.Errorf("reading the file, the source holds %d bytes", n)
	}
	refuse.Store(1 << 20)
	if err := os.Remove(path); err != nil {
		t.Fatalf("the download couldn't be removed as it plays: %v", err)
	}
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("removed, the download read back other bytes")
	}
	if !s.Local() {
		t.Error("the source reading the file says it isn't on this computer")
	}
}

// TestStreamedSourceReadsTheCacheCopy streams a track to its end, which
// the cache keeps: the source reads the cache's copy from then on, even
// after the cache cleared, with no network.
func TestStreamedSourceReadsTheCacheCopy(t *testing.T) {
	refuse := new(atomic.Int32)
	srv, data := upstream(t, 200000, refuse)
	p := testProxy(srv, len(data))
	p.Cache = NewCache(t.TempDir(), 1<<20)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("the stream read back other bytes")
	}
	untilFiled(t, s)
	if n := held(s); n != 0 {
		t.Errorf("reading the cache's copy, the source holds %d bytes", n)
	}
	refuse.Store(1 << 20)
	if err := p.Cache.Clear(); err != nil {
		t.Fatalf("the cache didn't clear while its track plays: %v", err)
	}
	if p.Cache.Has(testID) {
		t.Error("the cache still has the track it cleared")
	}
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("cleared, the stream read back other bytes")
	}
}

// TestSourceSkipsACopyOfOtherBytes streams a track whose download, made
// meanwhile, is another file of the same size, as of another quality:
// the source reads the cache's copy, of the bytes it streamed, not the
// download's.
func TestSourceSkipsACopyOfOtherBytes(t *testing.T) {
	refuse := new(atomic.Int32)
	srv, data := upstream(t, 200000, refuse)
	p := testProxy(srv, len(data))
	p.Cache = NewCache(t.TempDir(), 1<<20)
	other := bytes.Clone(data)
	for i := range other {
		other[i]++
	}
	kept, _ := keptFileOf(t, other)
	p.Kept = openOnly{kept}
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("the stream read back other bytes")
	}
	untilFiled(t, s)
	refuse.Store(1 << 20)
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("the source read the download of other bytes")
	}
}

// TestAheadReadsTheFile reads ahead of a download the source reads the
// file of, as the engine does in a silence at the end (#552): its start
// and its end come, and the source's own reads stay where they were.
func TestAheadReadsTheFile(t *testing.T) {
	srv, data := upstream(t, 200000, new(atomic.Int32))
	p := testProxy(srv, len(data))
	p.Kept, _ = keptFileOf(t, data)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	readToEnd(t, s)
	untilFiled(t, s)
	if _, err := s.Seek(1000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	a, err := s.Ahead()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	head := make([]byte, 64)
	if _, err := io.ReadFull(a, head); err != nil || !bytes.Equal(head, data[:64]) {
		t.Fatalf("ahead, the start came as other bytes: %v", err)
	}
	if _, err := a.Seek(-64, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(a, head); err != nil || !bytes.Equal(head, data[len(data)-64:]) {
		t.Fatalf("ahead, the end came as other bytes: %v", err)
	}
	b := make([]byte, 64)
	if _, err := io.ReadFull(s, b); err != nil || !bytes.Equal(b, data[1000:1064]) {
		t.Fatalf("reading ahead moved the source's reads: %v", err)
	}
}

// TestCachedSurroundReadsItsFile plays 5.1 audio the cache keeps: the
// source reads its copy, under its own key, once it came.
func TestCachedSurroundReadsItsFile(t *testing.T) {
	refuse := new(atomic.Int32)
	srv, _ := upstream(t, 1000, refuse)
	data := bytes.Repeat([]byte("5.1 audio "), 20000)
	p := testProxy(srv, 1000)
	p.Cache = NewCache(t.TempDir(), 1<<20)
	if !p.Cache.Put(SurroundKey(testID), "audio/webm", data) {
		t.Fatal("the cache didn't take the 5.1 audio")
	}
	s, err := p.OpenSurround(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !bytes.Equal(readToEnd(t, s), data) {
		t.Fatal("the 5.1 audio read back other bytes")
	}
	untilFiled(t, s)
	if n := held(s); n != 0 {
		t.Errorf("reading the cache's copy, the source holds %d bytes", n)
	}
}

// TestClosedSourceClosesItsFile closes a source that reads a download:
// its file closes with it.
func TestClosedSourceClosesItsFile(t *testing.T) {
	srv, data := upstream(t, 200000, new(atomic.Int32))
	p := testProxy(srv, len(data))
	p.Kept, _ = keptFileOf(t, data)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	readToEnd(t, s)
	untilFiled(t, s)
	s.mu.Lock()
	f := s.file
	s.mu.Unlock()
	s.Close()
	if _, err := f.ReadAt(make([]byte, 1), 0); err == nil {
		t.Error("the file of a closed source is still open")
	}
	if _, err := s.Read(make([]byte, 1)); err == nil {
		t.Error("a closed source read on")
	}
}

// gatesUpstream serves data, holding each request whose range starts at
// one of offs until release closes that offset's channel; asked closes as
// it comes.
func gatesUpstream(t *testing.T, data []byte, offs ...int64) (srv *httptest.Server, release, asked map[int64]chan struct{}) {
	t.Helper()
	release, asked = map[int64]chan struct{}{}, map[int64]chan struct{}{}
	for _, o := range offs {
		release[o], asked[o] = make(chan struct{}), make(chan struct{})
	}
	var once sync.Map
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for o, ch := range release {
			if strings.HasPrefix(r.Header.Get("Range"), fmt.Sprintf("bytes=%d-", o)) {
				if _, seen := once.LoadOrStore(o, true); !seen {
					close(asked[o])
				}
				select {
				case <-ch:
				case <-r.Context().Done():
					return
				}
			}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv, release, asked
}

// until waits for ch, failing the test after 5 s.
func until(t *testing.T, ch chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("no %s", what)
	}
}

// TestKeptWholeReadsTheCacheCopy plays a track kept whole (#548) whose
// download ahead ends once the one from the start caught up with it,
// before that one ends and the cache keeps the track: the source reads
// the cache's copy once it does.
func TestKeptWholeReadsTheCacheCopy(t *testing.T) {
	size := 3*chunkSize + 5000
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i*7 + i>>9)
	}
	ahead := int64(chunkSize + 1<<20)
	srv, release, asked := gatesUpstream(t, data, chunkSize, 2*chunkSize, ahead+chunkSize)
	p := testProxy(srv, size)
	p.Cache = NewCache(t.TempDir(), 1<<30)
	s, err := p.Open(context.Background(), testID, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.KeepWhole()
	until(t, asked[chunkSize], "second chunk asked")
	// A read far ahead: the download from the start goes on beside.
	if _, err := s.Seek(ahead, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1000)
	within(t, "reading ahead", func() error { _, err := io.ReadFull(s, b); return err })
	if !bytes.Equal(b, data[ahead:ahead+1000]) {
		t.Fatal("ahead, other bytes came")
	}
	until(t, asked[ahead+chunkSize], "the second chunk ahead asked")
	// The download from the start catches up past the read, and waits at
	// its third chunk; the one ahead ends, all of the audio there.
	close(release[chunkSize])
	until(t, asked[2*chunkSize], "third chunk asked")
	close(release[ahead+chunkSize])
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		ended := s.dl == nil
		s.mu.Unlock()
		if ended {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the download ahead didn't end")
		}
	}
	// The one from the start ends, and the cache keeps the track.
	close(release[2*chunkSize])
	untilFiled(t, s)
	if n := held(s); n != 0 {
		t.Errorf("reading the cache's copy, the source holds %d bytes", n)
	}
}

// TestCopyOnRemovableStorageIsntRead finds a download on storage that may
// go, as an SD card: the source doesn't read it, nor keep it open.
func TestCopyOnRemovableStorageIsntRead(t *testing.T) {
	data := spareAudio(200000)
	p := NewProxy(NewResolver(nil, ""))
	p.Kept, _ = keptFileOf(t, data)
	was := lasting
	t.Cleanup(func() { lasting = was })
	lasting = func(string) bool { return false }
	if f := p.sameCopy(testID, Path(testID), data); f != nil {
		f.Close()
		t.Error("the source reads a download on storage that may go")
	}
	lasting = func(string) bool { return true }
	f := p.sameCopy(testID, Path(testID), data)
	if f == nil {
		t.Fatal("the source doesn't read a download on storage that stays")
	}
	f.Close()
}

// spareAudio is audio of size bytes, each unlike the next.
func spareAudio(size int) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i * 7)
	}
	return data
}

// TestLastingPath tells the storage that stays from that which may go.
func TestLastingPath(t *testing.T) {
	for _, c := range []struct {
		goos, path string
		lasts      bool
	}{
		{"android", "/data/user/0/app.mixmusic/files/cache/audio/a.webm", true},
		{"android", "/storage/emulated/0/Android/data/app.mixmusic/files/a.webm", true},
		{"android", "/storage/self/primary/Android/data/app.mixmusic/files/a.webm", true},
		{"android", "/storage/1234-ABCD/Android/data/app.mixmusic/files/a.webm", false},
		{"android", "/mnt/media_rw/1234-ABCD/a.webm", false},
		{"darwin", "/Users/me/Library/Caches/MixMusic/audio/a.webm", true},
		{"darwin", "/Volumes/Card/MixMusic/a.webm", false},
		{"ios", "/var/mobile/Containers/Data/Application/x/a.webm", true},
		{"linux", "/home/me/.cache/mixmusic/audio/a.webm", true},
		{"linux", "/media/me/USB/a.webm", false},
		{"linux", "/run/media/me/USB/a.webm", false},
		{"linux", "/mnt/usb/a.webm", false},
	} {
		if got := lastingPath(c.goos, c.path); got != c.lasts {
			t.Errorf("lastingPath(%q, %q) = %v, want %v", c.goos, c.path, got, c.lasts)
		}
	}
}

// TestTempFolderLasts finds the temporary folder on storage that stays,
// as the tests' copies are.
func TestTempFolderLasts(t *testing.T) {
	if !lastingFile(filepath.Join(t.TempDir(), "a.webm")) {
		t.Error("the temporary folder is on storage that may go")
	}
}
