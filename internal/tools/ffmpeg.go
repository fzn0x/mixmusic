package tools

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// ffmpeg makes the videos of lyrics Share lines saves (#1378): MixMusic
// runs the user's own, or one on the system, else offers to download one
// into Dir, as it does yt-dlp. Only computers run it.

// ErrNoFFmpeg is returned when there is no ffmpeg to run.
var ErrNoFFmpeg = errors.New("ffmpeg is not installed")

// ffmpegMissing is ErrNoFFmpeg for an ffmpeg the user chose that isn't
// there, saying where they said it was.
type ffmpegMissing struct{ path string }

func (e ffmpegMissing) Error() string        { return "ffmpeg not found at " + e.path }
func (e ffmpegMissing) Is(target error) bool { return target == ErrNoFFmpeg }

// ConfigureFFmpeg sets the ffmpeg the user chose; "" searches for one.
func (m *Manager) ConfigureFFmpeg(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ffmpegPath = path
}

// ffmpegManaged is where InstallFFmpeg puts ffmpeg: in a folder of its
// own, beside the licence that comes with it.
func (m *Manager) ffmpegManaged() string {
	return filepath.Join(m.Dir, "ffmpeg", exe("ffmpeg"))
}

// FFmpeg returns the path of ffmpeg: the one the user chose, else the one
// MixMusic installed, else one installed on the system.
func (m *Manager) FFmpeg() (string, error) {
	if m.Phone {
		return "", ErrNoFFmpeg
	}
	m.mu.Lock()
	chosen := m.ffmpegPath
	m.mu.Unlock()
	if chosen != "" {
		if isFile(chosen) {
			return chosen, nil
		}
		return "", ffmpegMissing{chosen}
	}
	if p := m.ffmpegManaged(); isFile(p) {
		return p, nil
	}
	if p, err := lookPath("ffmpeg"); err == nil {
		return p, nil
	}
	return "", ErrNoFFmpeg
}

// ffmpegTool describes the ffmpeg at path, as Status tells it.
func (m *Manager) ffmpegTool(ctx context.Context, path string) Tool {
	v := ffmpegVersion(m.version(ctx, path, "-version"))
	return Tool{Found: true, Name: "ffmpeg", Path: path, Version: v, Managed: path == m.ffmpegManaged()}
}

// ffmpegVersion is the version of the first line ffmpeg -version prints,
// "ffmpeg version 7.1-full_build-www.gyan.dev Copyright ...": its third
// word; the line as it is when it isn't such.
func ffmpegVersion(line string) string {
	if f := strings.Fields(line); len(f) >= 3 && f[0] == "ffmpeg" && f[1] == "version" {
		return f[2]
	}
	return line
}
