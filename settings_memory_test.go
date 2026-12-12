package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/fzn0x/mixmusic/locales"
)

// TestRecordMemoryRow records MixMusic's memory use from Settings › About:
// a switch under the MixMusic group, off at first, which the keyboard
// reaches; while it's on, Save a heap profile saves one in the logs
// folder, which a toast names. A search for "memory" or "heap" finds it.
func TestRecordMemoryRow(t *testing.T) {
	s := newTestShell(t)
	t.Cleanup(func() { _ = s.svc.System.RecordMemory(false) })
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/about")
	var above float32
	for _, text := range []string{"report a problem", locales.MemoryRecordTitle(), locales.MemoryRecordAbout(), "licenses"} {
		r, ok := tt.Find(text)
		if !ok || r.Y <= above {
			t.Fatalf("Settings › About shows %q out of place: %q", text, tt.Texts())
		}
		above = r.Y
	}
	if s.svc.System.RecordingMemory() || tt.HasText("save a heap profile") {
		t.Fatal("recording at first")
	}
	focused := func() bool {
		return tt.Focused(locales.MemoryRecordTitle()) && !tt.Focused(locales.MemoryRecordAbout())
	}
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !focused() {
		t.Fatalf("Tab doesn't reach the switch: %q", tt.Texts())
	}
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if !s.svc.System.RecordingMemory() {
		t.Fatal("the switch didn't start recording")
	}
	logs := s.svc.System.LogsFolder()
	if _, err := os.Stat(filepath.Join(logs, "memory.log")); err != nil {
		t.Errorf("no memory.log: %v", err)
	}
	click(t, s, tt, "save a heap profile")
	until(t, s, tt, "the profile", func() bool { return tt.HasText(".pprof in the logs folder") })
	// The recording saves a profile of its own as it starts, past
	// diag.MemoryThreshold, where the whole package's tests can take the
	// test binary: the one the button saved is the newest.
	files := s.svc.System.MemoryFiles()
	n := len(files)
	if n < 2 || n > 3 || files[0] != "memory.log" || !strings.HasPrefix(files[n-1], "heap-") || !tt.HasText("Saved "+files[n-1]) {
		t.Errorf("the files %q; the window shows %q", files, tt.Texts())
	}
	// The click gave the button the focus.
	for i := 0; i < 200 && !focused(); i++ {
		tt.Key(0, ui.KeyTab)
	}
	tt.Key(0, ui.KeySpace)
	s.drain()
	tt.Frame()
	if s.svc.System.RecordingMemory() || tt.HasText("save a heap profile") {
		t.Errorf("turned off, still recording: %v", s.svc.System.RecordingMemory())
	}
	for _, q := range []string{"memory", "heap profile"} {
		show(s, tt, settingsPath("", q))
		if !tt.HasText(locales.MemoryRecordTitle()) {
			t.Errorf("searching %q doesn't find the row: %q", q, tt.Texts())
		}
	}
	if !slices.Contains(s.svc.System.MemoryFiles(), "memory.log") {
		t.Error("memory.log went once off")
	}
}

// TestMemoryFilesOnPhone offers the memory log to the system's save picker
// in place of the logs folder's button, which a phone can't open (#1287).
// The picker itself is faked in internal/app's TestSaveLogCopy.
func TestMemoryFilesOnPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	t.Cleanup(func() { _ = s.svc.System.RecordMemory(false) })
	if err := s.svc.System.RecordMemory(true); err != nil {
		t.Fatal(err)
	}
	tt := testerOf(t, s, 1280, 2400)
	show(s, tt, "/settings/about")
	for _, want := range []string{locales.MemorySaveLog(), locales.MemorySaveHeap()} {
		if !tt.HasText(want) {
			t.Errorf("the phone doesn't show %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.MemoryOpenLogs()) {
		t.Error("the phone offers the logs folder it can't open")
	}
}
