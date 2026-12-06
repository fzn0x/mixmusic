package app

import (
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestLeaveOutFollowsSettings leaves out of the library what the settings
// leave out: a file hidden at once, and a folder left out with a scan,
// which reads it again once it's taken back.
func TestLeaveOutFollowsSettings(t *testing.T) {
	a, music := localApp(t)
	a.startLocalFiles()
	scanned(t, a)
	l := &LocalFiles{a}
	if n := len(l.Tracks()); n != 2 {
		t.Fatalf("%d tracks, want 2", n)
	}
	first := filepath.Join(music, "Shore", "01 Slow Tide.flac")
	if !l.Holds(first) || l.Holds(filepath.Join(music, "elsewhere.flac")) {
		t.Error("Holds")
	}
	set := func(lf settings.LocalFiles) {
		t.Helper()
		st := a.settings.Get()
		st.LocalFiles = lf
		if err := a.settings.Set(st); err != nil {
			t.Fatal(err)
		}
		a.apply(a.settings.Get())
	}
	set(settings.LocalFiles{MusicFolders: []string{music}, HiddenFiles: []string{first}})
	if n := len(l.Tracks()); n != 1 {
		t.Errorf("%d tracks with one hidden, want 1", n)
	}
	set(settings.LocalFiles{MusicFolders: []string{music}, LeftOutFolders: []string{filepath.Join(music, "Shore")}})
	waitLocal(t, "the scan of the folder left out", func() bool {
		st := l.Status()
		return !st.Scanning && !l.Holds(first) && len(st.Folders) == 1 && len(st.Folders[0].LeftOut) == 1
	}, func() any { return l.Status() })
	if n := len(l.Tracks()); n != 0 {
		t.Errorf("%d tracks with their folder left out, want 0", n)
	}
	if lo := l.Status().Folders[0].LeftOut; lo[0].Tracks != 2 {
		t.Errorf("left out %+v, want Shore of 2 tracks", lo)
	}
	set(settings.LocalFiles{MusicFolders: []string{music}})
	waitLocal(t, "the scan of the folder taken back", func() bool { return len(l.Tracks()) == 2 }, func() any { return l.Status() })
}
