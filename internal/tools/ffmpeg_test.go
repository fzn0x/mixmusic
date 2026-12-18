package tools

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestFFmpegPrefersChosenThenManaged runs the ffmpeg the user chose, else
// the one MixMusic installed, else one on the system (#1378).
func TestFFmpegPrefersChosenThenManaged(t *testing.T) {
	dir := t.TempDir()
	system := t.TempDir()
	t.Setenv("PATH", system)
	noToolDirs(t)
	m := New(dir)
	if _, err := m.FFmpeg(); !errors.Is(err, ErrNoFFmpeg) {
		t.Fatalf("FFmpeg() error = %v, want ErrNoFFmpeg", err)
	}
	onPath := filepath.Join(system, exe("ffmpeg"))
	if err := os.WriteFile(onPath, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := m.FFmpeg(); err != nil || got != onPath {
		t.Errorf("FFmpeg() = %q, %v; want the system's", got, err)
	}
	managed := filepath.Join(dir, "ffmpeg", exe("ffmpeg"))
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := m.FFmpeg(); err != nil || got != managed {
		t.Errorf("FFmpeg() = %q, %v; want the managed copy", got, err)
	}
	chosen := filepath.Join(dir, "my-ffmpeg")
	if err := os.WriteFile(chosen, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	m.ConfigureFFmpeg(chosen)
	if got, err := m.FFmpeg(); err != nil || got != chosen {
		t.Errorf("FFmpeg() = %q, %v; want the chosen path", got, err)
	}
	gone := filepath.Join(dir, "gone-ffmpeg")
	m.ConfigureFFmpeg(gone)
	if _, err := m.FFmpeg(); !errors.Is(err, ErrNoFFmpeg) || err.Error() != "ffmpeg not found at "+gone {
		t.Errorf("FFmpeg() error = %v, want ErrNoFFmpeg saying where", err)
	}
	m.ConfigureFFmpeg("")
	m.Phone = true
	if _, err := m.FFmpeg(); !errors.Is(err, ErrNoFFmpeg) {
		t.Errorf("a phone found %v", err)
	}
}

func TestFFmpegVersion(t *testing.T) {
	for line, want := range map[string]string{
		"ffmpeg version 7.0.1-essentials_build-www.gyan.dev Copyright (c) 2000-2024 the FFmpeg developers": "7.0.1-essentials_build-www.gyan.dev",
		"ffmpeg version n7.1 Copyright (c) 2000-2024":                                                      "n7.1",
		"something else": "something else",
		"":               "",
	} {
		if got := ffmpegVersion(line); got != want {
			t.Errorf("ffmpegVersion(%q) = %q, want %q", line, got, want)
		}
	}
}
