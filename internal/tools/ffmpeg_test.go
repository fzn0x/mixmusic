package tools

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// serveFFmpeg serves body as the build of ffmpeg for the test's system,
// zipped or not, with the checksum sum ("" for body's own), and returns
// the manager that downloads it.
func serveFFmpeg(t *testing.T, body []byte, zipped bool, sum string) *Manager {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	t.Cleanup(srv.Close)
	if sum == "" {
		h := sha256.Sum256(body)
		sum = hex.EncodeToString(h[:])
	}
	savedBuilds, savedOS, savedArch := ffmpegBuilds, goos, goarch
	t.Cleanup(func() { ffmpegBuilds, goos, goarch = savedBuilds, savedOS, savedArch })
	goos, goarch = "test", "cpu"
	ffmpegBuilds = map[string]ffmpegBuild{"test/cpu": {url: srv.URL + "/ffmpeg", sha256: sum, zip: zipped, size: int64(len(body)),
		version: "9.1", source: "https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz", builder: "https://example.com/scripts"}}
	return New(t.TempDir())
}

func TestInstallFFmpeg(t *testing.T) {
	m := serveFFmpeg(t, []byte("an ffmpeg"), false, "")
	if site, size, ok := m.FFmpegDownload(); !ok || !strings.HasPrefix(site, "127.0.0.1") || size != 9 {
		t.Errorf("FFmpegDownload() = %q, %d, %v", site, size, ok)
	}
	var got int64
	if err := m.InstallFFmpeg(context.Background(), func(done, total int64) { got = done }); err != nil {
		t.Fatal(err)
	}
	if p, err := m.FFmpeg(); err != nil || p != m.ffmpegManaged() {
		t.Errorf("FFmpeg() = %q, %v after the install", p, err)
	}
	if data, _ := os.ReadFile(m.ffmpegManaged()); string(data) != "an ffmpeg" || got != 9 {
		t.Errorf("installed %q, progress %d", data, got)
	}
	readme, err := os.ReadFile(filepath.Join(m.Dir, "ffmpeg", "README.txt"))
	if err != nil || !strings.Contains(string(readme), "GNU General") || !strings.Contains(string(readme), "ffmpeg-9.1.tar.xz") {
		t.Errorf("README %q, %v", readme, err)
	}
}

func TestInstallFFmpegUnzips(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"ffprobe": "not this", "ffmpeg": "the ffmpeg"} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	m := serveFFmpeg(t, buf.Bytes(), true, "")
	if err := m.InstallFFmpeg(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(m.ffmpegManaged()); string(data) != "the ffmpeg" {
		t.Errorf("installed %q", data)
	}
}

func TestInstallFFmpegChecksItsSum(t *testing.T) {
	m := serveFFmpeg(t, []byte("a changed ffmpeg"), false, strings.Repeat("0", 64))
	if err := m.InstallFFmpeg(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("InstallFFmpeg() = %v", err)
	}
	if _, err := os.Stat(m.ffmpegManaged()); err == nil {
		t.Error("a build that doesn't match is installed")
	}
}

func TestInstallFFmpegWithoutABuild(t *testing.T) {
	savedOS, savedArch := goos, goarch
	t.Cleanup(func() { goos, goarch = savedOS, savedArch })
	goos, goarch = "plan9", "386"
	m := New(t.TempDir())
	if _, _, ok := m.FFmpegDownload(); ok {
		t.Error("a download offered")
	}
	if err := m.InstallFFmpeg(context.Background(), nil); !errors.Is(err, ErrNoFFmpegBuild) {
		t.Errorf("InstallFFmpeg() = %v", err)
	}
}

// TestFFmpegBuildsArePinned keeps every build at a fixed address with a
// SHA-256 of its own.
func TestFFmpegBuildsArePinned(t *testing.T) {
	for _, p := range []string{"windows/amd64", "windows/arm64", "linux/amd64", "linux/arm64", "darwin/arm64", "darwin/amd64"} {
		b, ok := ffmpegBuilds[p]
		if !ok {
			t.Errorf("no build for %s", p)
			continue
		}
		if !strings.HasPrefix(b.url, "https://") || strings.Contains(b.url, "latest") || len(b.sha256) != 64 || b.size <= 0 ||
			b.version == "" || !strings.HasPrefix(b.source, "https://ffmpeg.org/releases/") || b.builder == "" {
			t.Errorf("%s: %+v", p, b)
		}
		if b.zip != strings.HasSuffix(b.url, ".zip") {
			t.Errorf("%s: zip %v for %s", p, b.zip, b.url)
		}
	}
}

// TestLiveInstallFFmpeg downloads this computer's build of ffmpeg and
// runs it. It runs with MIXMUSIC_LIVE=1:
//
//	MIXMUSIC_LIVE=1 go test ./internal/tools -run LiveInstallFFmpeg -v
func TestLiveInstallFFmpeg(t *testing.T) {
	if os.Getenv("MIXMUSIC_LIVE") == "" {
		t.Skip("set MIXMUSIC_LIVE=1 to download ffmpeg")
	}
	m := New(t.TempDir())
	if err := m.InstallFFmpeg(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	p, err := m.FFmpeg()
	if err != nil {
		t.Fatal(err)
	}
	st := m.Status(context.Background())
	if !st.FFmpeg.Found || !st.FFmpeg.Managed || st.FFmpeg.Version == "" {
		t.Errorf("status %+v", st.FFmpeg)
	}
	t.Logf("ffmpeg %s at %s", st.FFmpeg.Version, p)
}

// TestInstallFFmpegTakesItsTime downloads ffmpeg past the time yt-dlp's
// downloads may take, as a slow connection needs for 50 MB.
func TestInstallFFmpegTakesItsTime(t *testing.T) {
	body := []byte("a slow ffmpeg")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body[:4])
		w.(http.Flusher).Flush()
		time.Sleep(300 * time.Millisecond)
		w.Write(body[4:])
	}))
	t.Cleanup(srv.Close)
	h := sha256.Sum256(body)
	savedBuilds, savedOS, savedArch := ffmpegBuilds, goos, goarch
	t.Cleanup(func() { ffmpegBuilds, goos, goarch = savedBuilds, savedOS, savedArch })
	goos, goarch = "test", "cpu"
	ffmpegBuilds = map[string]ffmpegBuild{"test/cpu": {url: srv.URL + "/ffmpeg", sha256: hex.EncodeToString(h[:]), size: int64(len(body))}}
	m := New(t.TempDir())
	m.HTTP.Timeout = 100 * time.Millisecond
	if err := m.InstallFFmpeg(context.Background(), nil); err != nil {
		t.Fatalf("InstallFFmpeg() = %v", err)
	}
}
