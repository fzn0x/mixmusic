//go:build ((darwin && !ios) || (linux && !android)) && (amd64 || arm64)

package output

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// reading keeps what WatchOtherSound told, and when.
type reading struct {
	mu   sync.Mutex
	last OtherSound
	at   time.Time
	seen []OtherSound
}

func (r *reading) changed(o OtherSound) {
	r.mu.Lock()
	r.last, r.at = o, time.Now()
	r.seen = append(r.seen, o)
	r.mu.Unlock()
}

func (r *reading) now() OtherSound {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.last
}

// waitFor waits up to within for ok, and returns how long it took.
func waitFor(t *testing.T, what string, within time.Duration, ok func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for end := start.Add(within); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return time.Since(start)
		}
	}
	t.Fatalf("%s didn't happen within %v", what, within)
	return 0
}

// silentWAV writes a WAV file of secs seconds of silence, 16-bit stereo
// at 48 kHz, for a player of the system's to play as another app would:
// silent, as an open stream counts however quiet it is.
func silentWAV(t *testing.T, secs int) string {
	t.Helper()
	const rate, channels, bytes = 48000, 2, 2
	data := rate * channels * bytes * secs
	b := make([]byte, 44+data)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+data))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], channels)
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*channels*bytes)
	binary.LittleEndian.PutUint16(b[32:], channels*bytes)
	binary.LittleEndian.PutUint16(b[34:], 8*bytes)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(data))
	path := filepath.Join(t.TempDir(), "silence.wav")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
