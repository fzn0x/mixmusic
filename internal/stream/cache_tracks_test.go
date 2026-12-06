package stream

import (
	"strings"
	"testing"
)

// TestCacheKeepsTracksOfOtherSources keeps the audio of a music server's
// track by its TrackKey, which names neither the server nor the track,
// and counts it among the cached tracks, a FLAC file too.
func TestCacheKeepsTracksOfOtherSources(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<20)
	key := TrackKey("srv", "https://music.example.org\x00alice\x00song-1")
	if strings.Contains(key, "example") || strings.Contains(key, "song") || !trackKeyRe.MatchString(key) {
		t.Fatalf("TrackKey = %q", key)
	}
	if TrackKey("srv", "https://music.example.org\x00alice\x00song-2") == key {
		t.Fatal("two tracks share a key")
	}
	if !c.Put(key, "audio/flac", []byte("fLaC....")) {
		t.Fatal("Put refused the audio of a track")
	}
	path, mime, ok := c.Find(key)
	if !ok || mime != "audio/flac" || !strings.HasSuffix(path, ".flac") {
		t.Fatalf("Find = %q, %q, %v", path, mime, ok)
	}
	if _, n := c.Usage(); n != 1 {
		t.Errorf("Usage counts %d tracks, want 1", n)
	}
	if c.Put(TrackKey("srv", "other"), "audio/x-ms-wma", []byte("wma")) {
		t.Error("Put took a kind the cache doesn't keep")
	}
}
