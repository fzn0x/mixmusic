package stream

import (
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitCacheScan(t *testing.T, c *Cache) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		c.mu.Lock()
		done := c.scanDone
		c.mu.Unlock()
		if done == nil {
			return
		}
		select {
		case <-done:
		case <-deadline:
			t.Fatal("timed out waiting for cache scan")
		}
	}
}

func waitSnapshot(t *testing.T, c *Cache, desc string, want func(*CacheSnapshot) bool) *CacheSnapshot {
	t.Helper()
	if s := c.Snapshot(); want(s) {
		return s
	}
	ch := make(chan struct{}, 1)
	cancel := c.Watch(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer cancel()
	deadline := time.After(5 * time.Second)
	for {
		if s := c.Snapshot(); want(s) {
			return s
		}
		select {
		case <-ch:
		case <-deadline:
			t.Fatalf("timed out waiting for snapshot: %s (version=%d, any=%v)", desc, c.Snapshot().Version(), c.Snapshot().Any())
		}
	}
}

func TestCacheSnapshotAsyncColdStartAndCoalescing(t *testing.T) {
	var nilSnap *CacheSnapshot
	if nilSnap.Version() != 0 || nilSnap.Any() || nilSnap.Has("aaaaaaaaaaa") {
		t.Fatal("nil snapshot should report empty")
	}
	if got, ok := nilSnap.FindTrack("aaaaaaaaaaa", "es"); ok || got != "" {
		t.Fatalf("nil snapshot FindTrack = (%q, %v), want (\"\", false)", got, ok)
	}
	var nilCache *Cache
	if nilCache.Snapshot() != nil {
		t.Fatal("nil cache Snapshot should be nil")
	}
	nilCache.Close()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aaaaaaaaaaa.webm"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	c := NewCache(dir, 1<<20)
	t.Cleanup(c.Close)

	var (
		gateMu  sync.Mutex
		entered chan struct{}
		release chan struct{}
		scans   atomic.Int32
	)
	armGate := func() (<-chan struct{}, chan struct{}) {
		en := make(chan struct{}, 1)
		rel := make(chan struct{})
		gateMu.Lock()
		entered, release = en, rel
		gateMu.Unlock()
		return en, rel
	}
	c.SetProtected(func(_, name string) bool {
		if name != "aaaaaaaaaaa.webm" {
			return false
		}
		scans.Add(1)
		gateMu.Lock()
		en, rel := entered, release
		entered, release = nil, nil
		gateMu.Unlock()
		if en != nil {
			en <- struct{}{}
			<-rel
		}
		return false
	})

	// Cold-start Snapshot returns immediately with an empty snapshot while the
	// background scan is blocked inside protected.
	en1, rel1 := armGate()
	s0 := c.Snapshot()
	if s0.Any() {
		t.Fatal("cold-start snapshot should return empty before scan completes")
	}
	if sAgain := c.Snapshot(); sAgain != s0 {
		t.Fatal("Snapshot should reuse last built snapshot pointer while scanning")
	}
	select {
	case <-en1:
	case <-time.After(5 * time.Second):
		t.Fatal("cold-start scan did not start")
	}

	close(rel1)
	s1 := waitSnapshot(t, c, "cold-start key", func(s *CacheSnapshot) bool {
		return s.Has("aaaaaaaaaaa")
	})
	if sAgain := c.Snapshot(); sAgain != s1 {
		t.Fatal("steady-state Snapshot should reuse cached pointer")
	}

	// Subsequent invalidations keep returning s1 while scanning and coalesce
	// concurrent invalidations into a single follow-up scan.
	if err := os.WriteFile(filepath.Join(dir, "bbbbbbbbbbb.webm"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	en2, rel2 := armGate()
	scansBefore := scans.Load()
	c.Invalidate()
	select {
	case <-en2:
	case <-time.After(5 * time.Second):
		t.Fatal("rebuild scan did not start")
	}
	if cur := c.Snapshot(); cur != s1 {
		t.Fatal("Snapshot dropped previous snapshot while rebuilding")
	}

	if err := os.WriteFile(filepath.Join(dir, "ccccccccccc.webm"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		c.Invalidate()
	}
	close(rel2)

	s2 := waitSnapshot(t, c, "coalesced keys", func(s *CacheSnapshot) bool {
		return s.Has("aaaaaaaaaaa") && s.Has("bbbbbbbbbbb") && s.Has("ccccccccccc")
	})
	if s2.Version() <= s1.Version() {
		t.Fatalf("version did not advance: %d -> %d", s1.Version(), s2.Version())
	}
	if delta := scans.Load() - scansBefore; delta != 2 {
		t.Fatalf("coalesced scans = %d, want 2 (in-flight + one rescan)", delta)
	}

	// No-op invalidation (same keys on disk) does not bump version or notify.
	var notified atomic.Int32
	cancel := c.Watch(func() { notified.Add(1) })
	defer cancel()
	vBefore := s2.Version()
	c.Invalidate()
	waitCacheScan(t, c)
	if c.Snapshot().Version() != vBefore || notified.Load() != 0 {
		t.Fatalf("no-op Invalidate bumped version or notified: v=%d->%d notified=%d", vBefore, c.Snapshot().Version(), notified.Load())
	}

	// SetDir with the same directory does not trigger a rescan.
	scansBefore = scans.Load()
	c.SetDir(dir, dir, false)
	waitCacheScan(t, c)
	if scans.Load() != scansBefore {
		t.Fatalf("SetDir with unchanged dir scanned %d extra times", scans.Load()-scansBefore)
	}
}

func TestCacheSnapshotVariantsAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	srvKey := TrackKey("srv", "https://music.example.org\x00alice\x00song-1\x000")
	for _, name := range []string{
		"abc12345678.es-US.webm",
		"abc12345678.es-desc.webm",
		"abc12345678.5.1.m4a",
		"abc12345678.aac.m4a",
		"abc12345678.es-US.5.1.m4a",
		"def12345678.5.1.m4a",
		"def12345678.fr.5.1.m4a",
		srvKey + ".flac",
		".mixcache-abc12345678-1.tmp",
		"abc12345678.part",
		"abc12345678.opus",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	c := NewCache(dir, 1<<20)
	t.Cleanup(c.Close)

	snap := waitSnapshot(t, c, "variant scan", func(s *CacheSnapshot) bool {
		return s.Has(srvKey)
	})

	for _, absent := range []string{
		"abc12345678",
		"abc12345678.es",
		"abc12345678.fr",
		"def12345678",
		"def12345678.fr",
	} {
		if snap.Has(absent) {
			t.Errorf("Has(%q) = true, want false (variants must not collapse)", absent)
		}
	}
	for _, present := range []string{
		"abc12345678.es-US",
		"abc12345678.es-desc",
		"abc12345678.5.1",
		"abc12345678.aac",
		"abc12345678.es-US.5.1",
		"def12345678.5.1",
		"def12345678.fr.5.1",
		srvKey,
	} {
		if !snap.Has(present) {
			t.Errorf("Has(%q) = false, want true", present)
		}
	}

	if got, ok := snap.FindTrack("abc12345678", "es"); !ok || got != "abc12345678.es-US" {
		t.Errorf("FindTrack(es) = (%q, %v), want (abc12345678.es-US, true)", got, ok)
	}
	if got, ok := snap.FindTrack("abc12345678", "es-US"); !ok || got != "abc12345678.es-US" {
		t.Errorf("FindTrack(es-US) = (%q, %v), want (abc12345678.es-US, true)", got, ok)
	}
	if got, ok := snap.FindTrack("abc12345678", "es-desc"); !ok || got != "abc12345678.es-desc" {
		t.Errorf("FindTrack(es-desc) = (%q, %v), want (abc12345678.es-desc, true)", got, ok)
	}
	if got, ok := snap.FindTrack("abc12345678", "fr"); ok || got != "" {
		t.Errorf("FindTrack(fr) = (%q, %v), want (\"\", false)", got, ok)
	}
	if got, ok := snap.FindTrack("def12345678", "fr"); ok || got != "" {
		t.Errorf("FindTrack(def, fr) = (%q, %v), want (\"\", false) for .5.1-only file", got, ok)
	}

	// Begin/Write/Abort do not publish or notify; Commit publishes exact key.
	var calls atomic.Int32
	cancel := c.Watch(func() { calls.Add(1) })
	defer cancel()

	ab := c.Begin(AACKey("uvw12345678"), "audio/mp4", 10)
	io.WriteString(ab, "1234")
	if c.Snapshot().Has("uvw12345678") || c.Snapshot().Has(AACKey("uvw12345678")) {
		t.Fatal("uncommitted capture appeared in Snapshot")
	}
	ab.Abort()
	if calls.Load() != 0 {
		t.Fatalf("Watch fired for aborted capture: %d", calls.Load())
	}

	cp := c.Begin(SurroundKey("xyz12345678"), "audio/mp4", 4)
	io.WriteString(cp, "data")
	cp.Commit()
	s := c.Snapshot()
	if s.Has("xyz12345678") || !s.Has(SurroundKey("xyz12345678")) {
		t.Fatalf("Commit collapsed surround key: base=%v surround=%v", s.Has("xyz12345678"), s.Has(SurroundKey("xyz12345678")))
	}
	if calls.Load() != 1 {
		t.Fatalf("Watch calls after Commit = %d, want 1", calls.Load())
	}

	// SetProtected hides owned files asynchronously, and clearing it restores them.
	c.SetProtected(func(_, name string) bool { return name == "xyz12345678.5.1.m4a" })
	waitSnapshot(t, c, "protected hidden", func(s *CacheSnapshot) bool {
		return !s.Has(SurroundKey("xyz12345678"))
	})
	c.SetProtected(nil)
	waitSnapshot(t, c, "protected restored", func(s *CacheSnapshot) bool {
		return s.Has(SurroundKey("xyz12345678"))
	})

	// Take (move) drops the moved key asynchronously.
	other := filepath.Join(t.TempDir(), "xyz12345678.5.1.m4a")
	if ok, err := c.Take(SurroundKey("xyz12345678"), other); !ok || err != nil {
		t.Fatalf("move Take: %v, %v", ok, err)
	}
	waitSnapshot(t, c, "moved key dropped", func(s *CacheSnapshot) bool {
		return !s.Has(SurroundKey("xyz12345678"))
	})

	// Clear drops all remaining cached keys.
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	waitSnapshot(t, c, "cleared", func(s *CacheSnapshot) bool { return !s.Any() })

	// Cancel stops further notifications.
	cancel()
	stopped := calls.Load()
	cp2 := c.Begin("qqq12345678", "audio/webm", 4)
	io.WriteString(cp2, "test")
	cp2.Commit()
	if calls.Load() != stopped {
		t.Fatalf("Watch fired after cancel: %d -> %d", stopped, calls.Load())
	}
}

func TestCacheCloseWaitsForActiveScan(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aaaaaaaaaaa.webm"), []byte("audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := NewCache(dir, 1<<20)
	entered := make(chan struct{})
	release := make(chan struct{})
	var count atomic.Int32
	c.SetProtected(func(_, _ string) bool {
		count.Add(1)
		close(entered)
		<-release
		return false
	})

	_ = c.Snapshot()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("scan did not start")
	}

	closed := make(chan struct{})
	go func() {
		c.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while scan was still running")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return after scan finished")
	}

	// Further invalidations after Close do not start new scans.
	c.Invalidate()
	waitCacheScan(t, c)
	if count.Load() != 1 {
		t.Fatalf("scan ran after Close: %d", count.Load())
	}
}
