package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestOutdated tells whether the yt-dlp MixMusic runs is older than the
// latest release, for a refusal of YouTube's audio to say whether updating
// it may help (#1520): not when it is the latest, nor when the latest or
// its own version isn't known, nor when it is MixMusic's package's, nor on
// a phone.
func TestOutdated(t *testing.T) {
	answer := "2026.12.06"
	saved := version
	version = func(context.Context, string, string) string { return answer }
	t.Cleanup(func() { version = saved })
	path := filepath.Join(t.TempDir(), exe("yt-dlp"))
	if err := os.WriteFile(path, []byte("yt-dlp"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := New(t.TempDir())
	m.Configure(path, "")
	known := func(latest string) {
		m.mu.Lock()
		m.latest, m.checked = latest, time.Now()
		m.mu.Unlock()
	}
	ctx := context.Background()
	known("2026.12.12")
	if !m.Outdated(ctx) {
		t.Error("2026.12.06 isn't outdated beside 2026.12.12")
	}
	known("2026.12.06")
	if m.Outdated(ctx) {
		t.Error("the latest is outdated")
	}
	known("")
	if m.Outdated(ctx) {
		t.Error("outdated while the latest isn't known")
	}
	known("2026.12.12")
	answer = ""
	if err := os.WriteFile(path, []byte("another yt-dlp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if m.Outdated(ctx) {
		t.Error("outdated while its version isn't known")
	}
	answer = "2026.12.06"
	m.Bundled = path
	if m.Outdated(ctx) {
		t.Error("MixMusic's package's yt-dlp is outdated")
	}
	m.Bundled, m.Phone = "", true
	if m.Outdated(ctx) {
		t.Error("a phone's yt-dlp is outdated")
	}
	// A check cut short keeps no GitHub answer it didn't get.
	m.Phone = false
	m.mu.Lock()
	m.latest, m.checked = "", time.Time{}
	m.mu.Unlock()
	gone, cancel := context.WithCancel(ctx)
	cancel()
	m.Outdated(gone)
	m.mu.Lock()
	checked := m.checked
	m.mu.Unlock()
	if !checked.IsZero() {
		t.Error("a check cut short counts as GitHub's answer")
	}
}

// TestUpdateKnowsTheLatest has the daily update of MixMusic's yt-dlp keep
// the latest version it found, which Outdated then knows without asking
// GitHub again.
func TestUpdateKnowsTheLatest(t *testing.T) {
	saved := version
	version = func(context.Context, string, string) string { return "2026.09.01" }
	t.Cleanup(func() { version = saved })
	newGitHub(t, &github{}) // its latest release is 2026.09.01
	m := New(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(m.managedPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.managedPath(), []byte("yt-dlp"), 0o755); err != nil {
		t.Fatal(err)
	}
	if updated, err := m.UpdateYTDLP(context.Background()); err != nil || updated {
		t.Fatalf("UpdateYTDLP = %v, %v", updated, err)
	}
	m.mu.Lock()
	latest, checked := m.latest, m.checked
	m.mu.Unlock()
	if latest != "2026.09.01" || checked.IsZero() {
		t.Errorf("kept the latest %q at %v", latest, checked)
	}
}
