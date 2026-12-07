package stream

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCacheKeepsWholeStreams(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<20)
	cp := c.Begin("w3XzgjlKFjc", `audio/webm; codecs="opus"`, 5)
	if cp == nil {
		t.Fatal("Begin refused a stream that fits")
	}
	io.WriteString(cp, "hello")
	cp.Commit()

	rec := httptest.NewRecorder()
	if !c.Has("w3XzgjlKFjc") || !c.Serve(rec, httptest.NewRequest("GET", "/yt/w3XzgjlKFjc", nil), "w3XzgjlKFjc") {
		t.Fatal("the committed stream is not served")
	}
	if rec.Body.String() != "hello" || rec.Header().Get("Content-Type") != "audio/webm" {
		t.Errorf("served %q as %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/yt/w3XzgjlKFjc", nil)
	req.Header.Set("Range", "bytes=1-2")
	c.Serve(rec, req, "w3XzgjlKFjc")
	if rec.Code != 206 || rec.Body.String() != "el" {
		t.Errorf("range: %d %q", rec.Code, rec.Body.String())
	}
}

func TestCacheDropsIncompleteStreams(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 1<<20)
	cp := c.Begin("w3XzgjlKFjc", "audio/webm", 10)
	io.WriteString(cp, "short")
	cp.Commit()
	cp = c.Begin("aaaaaaaaaaa", "audio/webm", 10)
	io.WriteString(cp, "0123456789")
	cp.Abort()
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left files behind: %v", entries)
	}
}

func TestCacheOffAndUnknownTypes(t *testing.T) {
	if NewCache(t.TempDir(), 0).Begin("w3XzgjlKFjc", "audio/webm", 5) != nil {
		t.Error("a cache of size 0 took a stream")
	}
	if NewCache(t.TempDir(), 100).Begin("w3XzgjlKFjc", "video/x-unknown", 5) != nil {
		t.Error("a stream of unknown type was taken")
	}
}

func TestCachePrunesLeastRecent(t *testing.T) {
	dir := t.TempDir()
	c := NewCache(dir, 25)
	old := time.Now().Add(-time.Hour)
	for i, id := range []string{"aaaaaaaaaaa", "bbbbbbbbbbb", "ccccccccccc"} {
		cp := c.Begin(id, "audio/webm", 10)
		io.WriteString(cp, strings.Repeat("x", 10))
		cp.Commit()
		at := old.Add(time.Duration(i) * time.Minute)
		os.Chtimes(filepath.Join(dir, id+".webm"), at, at)
	}
	c.SetLimit(25)
	if _, _, ok := c.find("aaaaaaaaaaa"); ok {
		t.Error("the least recently played track was kept")
	}
	if bytes, tracks := c.Usage(); bytes != 20 || tracks != 2 {
		t.Errorf("usage = %d bytes, %d tracks", bytes, tracks)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, tracks := c.Usage(); tracks != 0 {
		t.Error("Clear left tracks")
	}
}

func TestCacheTake(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<20)
	cp := c.Begin(testID, "audio/webm", 5)
	cp.Write([]byte("hello"))
	cp.Commit()
	dst := filepath.Join(t.TempDir(), "audio", testID+".webm")
	if ok, err := c.Take(testID, dst); !ok || err != nil {
		t.Fatalf("Take: %v, %v", ok, err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "hello" {
		t.Errorf("took %q, %v", b, err)
	}
	if c.Has(testID) {
		t.Error("the cache still holds what it gave")
	}
	if ok, err := c.Take("aaaaaaaaaaa", dst); ok || err != nil {
		t.Errorf("Take of a track it doesn't hold: %v, %v", ok, err)
	}
}

func TestCacheSnapshotAndWatch(t *testing.T) {
	var nilSnap *CacheSnapshot
	if nilSnap.Version() != 0 || nilSnap.Any() || nilSnap.Has("aaaaaaaaaaa") {
		t.Fatal("nil snapshot should report empty")
	}
	if p, ok := nilSnap.Writing("aaaaaaaaaaa"); ok || p != 0 {
		t.Fatalf("nil snapshot Writing = (%v, %v), want (0, false)", p, ok)
	}

	dir := t.TempDir()
	c := NewCache(dir, 1<<20)

	var calls int
	cancel := c.Watch(func() { calls++ })
	t.Cleanup(cancel)

	s0 := c.Snapshot()
	if s0.Any() {
		t.Fatalf("fresh snapshot should be empty")
	}
	if sAgain := c.Snapshot(); sAgain != s0 {
		t.Fatal("steady-state Snapshot should reuse cached pointer")
	}

	// Begin -> Write (throttled) -> Commit, including surround key mapping.
	cp := c.Begin(SurroundKey("aaaaaaaaaaa"), "audio/webm", 20)
	if cp == nil {
		t.Fatal("Begin returned nil")
	}
	if calls != 1 {
		t.Fatalf("Watch calls after Begin = %d, want 1", calls)
	}
	s1 := c.Snapshot()
	if !s1.Any() {
		t.Fatal("snapshot should report Any while writing")
	}
	if p, ok := s1.Writing("aaaaaaaaaaa"); !ok || p != 0 {
		t.Fatalf("Writing after Begin = (%v, %v), want (0, true)", p, ok)
	}
	if s1.Has("aaaaaaaaaaa") {
		t.Fatal("Has should be false before Commit")
	}

	// Simulate elapsed throttle interval before writing half.
	cp.lastNotify = time.Now().Add(-time.Second)
	io.WriteString(cp, "0123456789")
	if calls != 2 {
		t.Fatalf("Watch calls after throttled Write = %d, want 2", calls)
	}
	if p, ok := c.Snapshot().Writing("aaaaaaaaaaa"); !ok || p < 0.49 || p > 0.51 {
		t.Fatalf("Writing at halfway = (%v, %v), want (0.5, true)", p, ok)
	}

	io.WriteString(cp, "abcdefghij")
	cp.Commit()
	if calls != 3 {
		t.Fatalf("Watch calls after Commit = %d, want 3", calls)
	}
	s2 := c.Snapshot()
	if _, ok := s2.Writing("aaaaaaaaaaa"); ok {
		t.Fatal("Writing should clear after Commit")
	}
	if !s2.Has("aaaaaaaaaaa") {
		t.Fatal("Has should be true after Commit for surround key")
	}

	// Abort clears Writing and notifies.
	ab := c.Begin(AACKey("bbbbbbbbbbb"), "audio/mp4", 10)
	io.WriteString(ab, "1234")
	ab.Abort()
	if _, ok := c.Snapshot().Writing("bbbbbbbbbbb"); ok || c.Snapshot().Has("bbbbbbbbbbb") {
		t.Fatal("aborted capture lingered in snapshot")
	}

	// SetProtected hides owned files in merged downloads mode.
	c.SetProtected(func(_, name string) bool { return strings.HasPrefix(name, "aaaaaaaaaaa") })
	if c.Snapshot().Has("aaaaaaaaaaa") {
		t.Fatal("protected file should be excluded from Snapshot")
	}
	c.SetProtected(nil)
	if !c.Snapshot().Has("aaaaaaaaaaa") {
		t.Fatal("unprotected file should reappear in Snapshot")
	}

	// In-place Take (sameCachePath) invalidates and notifies.
	beforeTake := calls
	cp2 := c.Begin("ccccccccccc", "audio/webm", 4)
	io.WriteString(cp2, "test")
	cp2.Commit()
	sameDst := filepath.Join(dir, "ccccccccccc.webm")
	if ok, err := c.Take("ccccccccccc", sameDst); !ok || err != nil {
		t.Fatalf("in-place Take: %v, %v", ok, err)
	}
	if calls <= beforeTake+2 {
		t.Fatalf("expected Watch notification on in-place Take (calls=%d, before=%d)", calls, beforeTake)
	}

	// Move via Take drops from snapshot.
	other := filepath.Join(t.TempDir(), "ccccccccccc.webm")
	if ok, err := c.Take("ccccccccccc", other); !ok || err != nil {
		t.Fatalf("move Take: %v, %v", ok, err)
	}
	if c.Snapshot().Has("ccccccccccc") {
		t.Fatal("moved track still present in Snapshot")
	}

	// Clear drops all remaining cached tracks.
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if c.Snapshot().Any() {
		t.Fatal("Clear left tracks in Snapshot")
	}

	// Cancel stops notifications.
	cancel()
	stopped := calls
	c.Invalidate()
	if calls != stopped {
		t.Fatalf("Watch fired after cancel: %d -> %d", stopped, calls)
	}
}
