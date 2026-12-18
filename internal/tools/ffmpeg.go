package tools

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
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

// FFmpegIsOurs reports whether path is the ffmpeg InstallFFmpeg put
// there.
func (m *Manager) FFmpegIsOurs(path string) bool { return path == m.ffmpegManaged() }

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

// ffmpegBuild is a build of ffmpeg MixMusic downloads: where from, its
// SHA-256, whether it is a zip that holds ffmpeg, how many bytes it is,
// and, for the README beside it, its version, its source and the scripts
// that built it. Each is a fixed build, checked by its hash: a build that
// changes isn't run.
type ffmpegBuild struct {
	url, sha256 string
	zip         bool
	size        int64
	version     string
	source      string
	builder     string
}

// ffmpegBuilds are the builds of ffmpeg MixMusic downloads, by system and
// processor: static ones with x264, the shaka project's for Windows and
// Linux, and Martin Riedl's for macOS, signed, and for macOS 12 on, as
// MixMusic is. Their scripts are open; FFmpeg's source of each version is
// on ffmpeg.org. It is a variable for tests.
var ffmpegBuilds = map[string]ffmpegBuild{
	"windows/amd64": {url: "https://github.com/shaka-project/static-ffmpeg-binaries/releases/download/n8.1.2-2/ffmpeg-win-x64.exe",
		sha256: "e86f2793c73ae6ab4256428a7b5a75a3d323fcd743a7272a948e77f916a87da0", size: 53738496,
		version: "8.1.2", source: "https://ffmpeg.org/releases/ffmpeg-8.1.2.tar.xz", builder: "https://github.com/shaka-project/static-ffmpeg-binaries/tree/n8.1.2-2"},
	"linux/amd64": {url: "https://github.com/shaka-project/static-ffmpeg-binaries/releases/download/n8.1.2-2/ffmpeg-linux-x64",
		sha256: "9eac5b2b5076db5ff853a6fa0dcd6b8de7d0cac8481eadda6c47cd935825f1ee", size: 48299480,
		version: "8.1.2", source: "https://ffmpeg.org/releases/ffmpeg-8.1.2.tar.xz", builder: "https://github.com/shaka-project/static-ffmpeg-binaries/tree/n8.1.2-2"},
	"linux/arm64": {url: "https://github.com/shaka-project/static-ffmpeg-binaries/releases/download/n8.1.2-2/ffmpeg-linux-arm64",
		sha256: "6e7b1d7d1aa8c35e3fedd78a140aa0968717aeb7386ecfb0ee00773d9f0a4503", size: 36523320,
		version: "8.1.2", source: "https://ffmpeg.org/releases/ffmpeg-8.1.2.tar.xz", builder: "https://github.com/shaka-project/static-ffmpeg-binaries/tree/n8.1.2-2"},
	// Windows on Arm runs the x64 build, as it emulates x64.
	"windows/arm64": {url: "https://github.com/shaka-project/static-ffmpeg-binaries/releases/download/n8.1.2-2/ffmpeg-win-x64.exe",
		sha256: "e86f2793c73ae6ab4256428a7b5a75a3d323fcd743a7272a948e77f916a87da0", size: 53738496,
		version: "8.1.2", source: "https://ffmpeg.org/releases/ffmpeg-8.1.2.tar.xz", builder: "https://github.com/shaka-project/static-ffmpeg-binaries/tree/n8.1.2-2"},
	"darwin/arm64": {url: "https://ffmpeg.martin-riedl.de/download/macos/arm64/1795207104_9.1/ffmpeg.zip", zip: true,
		sha256: "1f66e9a690a7f1c9e60b012379f8869c11818d1797f45b21dbb2f2564ba61ae1", size: 28623086,
		version: "9.1", source: "https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz", builder: "https://git.martin-riedl.de/ffmpeg/build-script"},
	"darwin/amd64": {url: "https://ffmpeg.martin-riedl.de/download/macos/amd64/1795212433_9.1/ffmpeg.zip", zip: true,
		sha256: "35b3d82cccc2c1d644d49d15f5e57eb913a08ef68f798042c90eecec62c51f1e", size: 34064287,
		version: "9.1", source: "https://ffmpeg.org/releases/ffmpeg-9.1.tar.xz", builder: "https://git.martin-riedl.de/ffmpeg/build-script"},
}

// ErrNoFFmpegBuild is returned on a computer MixMusic has no build of
// ffmpeg to download for.
var ErrNoFFmpegBuild = errors.New("there is no build of ffmpeg to download for this computer: install it with your package manager")

// FFmpegDownload tells what InstallFFmpeg downloads on this computer: the
// site it comes from and its size in bytes; false where there is none.
func (m *Manager) FFmpegDownload() (site string, size int64, ok bool) {
	b, ok := ffmpegBuilds[goos+"/"+goarch]
	if !ok || m.Phone {
		return "", 0, false
	}
	u, err := url.Parse(b.url)
	if err != nil {
		return "", 0, false
	}
	return u.Host, b.size, true
}

// ffmpegTimeout is how long a download of ffmpeg may take.
const ffmpegTimeout = time.Hour

// ffmpegMaxSize is the most an ffmpeg unpacked from a zip may be.
const ffmpegMaxSize = 300 << 20

// InstallFFmpeg downloads the build of ffmpeg for this computer into its
// folder in Dir, checked against its SHA-256, with a README beside it that
// tells its licence and where its source is (#1378).
func (m *Manager) InstallFFmpeg(ctx context.Context, progress Progress) error {
	b, ok := ffmpegBuilds[goos+"/"+goarch]
	if m.Phone || !ok {
		return ErrNoFFmpegBuild
	}
	// 30 to 55 MB: as long as an hour, which a slow connection takes,
	// rather than the 5 minutes of yt-dlp's.
	client := *m.HTTP
	client.Timeout = ffmpegTimeout
	data, err := m.fetchVia(ctx, &client, b.url, progress)
	if err != nil {
		return fetchError{fmt.Errorf("downloading ffmpeg: %w", err)}
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != b.sha256 {
		return errors.New("downloaded ffmpeg does not match its checksum")
	}
	if b.zip {
		if data, err = ffmpegOfZip(data); err != nil {
			return err
		}
	}
	dir := filepath.Dir(m.ffmpegManaged())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	readme := fmt.Sprintf("ffmpeg %s, downloaded by MixMusic from\n%s\nto make videos of lyrics.\n\n"+
		"FFmpeg is free software by the FFmpeg developers, under the GNU General\n"+
		"Public License, version 3 or later: https://www.gnu.org/licenses/gpl-3.0.txt\n"+
		"(ffmpeg -L shows it). Its source: %s\nThe scripts that built it: %s\n"+
		"Delete this folder to remove it; MixMusic offers it again when it needs it.\n",
		b.version, b.url, b.source, b.builder)
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte(readme), 0o644); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ffmpeg-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), m.ffmpegManaged())
}

// ffmpegOfZip returns the ffmpeg a zip holds.
func ffmpegOfZip(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("reading the ffmpeg download: %w", err)
	}
	for _, f := range zr.File {
		if path.Base(f.Name) != "ffmpeg" || f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > ffmpegMaxSize {
			return nil, errors.New("the ffmpeg download is too large")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, ffmpegMaxSize))
	}
	return nil, errors.New("the ffmpeg download holds no ffmpeg")
}
