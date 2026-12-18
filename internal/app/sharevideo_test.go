package app

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/builtin"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/sharevideo"
)

// TestLyricsVideoAudioOfAFile cuts the stretches of a song on this
// computer, back to back, for a video of its lyrics (#1378).
func TestLyricsVideoAudioOfAFile(t *testing.T) {
	dir := t.TempDir()
	a, err := New(Options{DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache"), Builtin: builtin.FS, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)

	// A song of 4 s whose left channel says the second it is in.
	const rate = audio.Rate
	n := 4 * rate
	pcm := make([]byte, 44+4*n)
	copy(pcm, "RIFF")
	binary.LittleEndian.PutUint32(pcm[4:], uint32(36+4*n))
	copy(pcm[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(pcm[16:], 16)
	binary.LittleEndian.PutUint16(pcm[20:], 1)
	binary.LittleEndian.PutUint16(pcm[22:], 2)
	binary.LittleEndian.PutUint32(pcm[24:], rate)
	binary.LittleEndian.PutUint32(pcm[28:], rate*4)
	binary.LittleEndian.PutUint16(pcm[32:], 4)
	binary.LittleEndian.PutUint16(pcm[34:], 16)
	copy(pcm[36:], "data")
	binary.LittleEndian.PutUint32(pcm[40:], uint32(4*n))
	for i := range n {
		binary.LittleEndian.PutUint16(pcm[44+4*i:], uint16(int16(i/rate*8000)))
	}
	song := filepath.Join(dir, "song.wav")
	if err := os.WriteFile(song, pcm, 0o644); err != nil {
		t.Fatal(err)
	}
	track := media.Track{ID: localfiles.TrackID(song), Source: media.SourceFile, Title: "Song"}

	out, err := os.Create(filepath.Join(dir, "cut.wav"))
	if err != nil {
		t.Fatal(err)
	}
	stretches := []sharevideo.Stretch{{From: time.Second, To: 2 * time.Second}, {From: 3 * time.Second, To: 4 * time.Second}}
	if err := (&Player{a}).LyricsVideoAudio(context.Background(), track, stretches, out); err != nil {
		t.Fatal(err)
	}
	out.Close()
	data, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	const header = 58
	if got := len(data) - header; got != 2*rate*2*4 {
		t.Fatalf("%d bytes of audio, want 2 s of stereo floats", got)
	}
	left := func(frame int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(data[header+8*frame:])))
	}
	// Second 1 of the song, then second 3.
	for _, c := range []struct {
		frame int
		want  float64
	}{{rate / 2, 8000.0 / 32768}, {rate + rate/2, 24000.0 / 32768}} {
		if got := left(c.frame); math.Abs(got-c.want) > 0.001 {
			t.Errorf("frame %d = %v, want %v", c.frame, got, c.want)
		}
	}

	// A song MixMusic has no audio of.
	err = (&Player{a}).LyricsVideoAudio(context.Background(), media.Track{ID: "sp:none", Source: media.SourceSpotify}, stretches, out)
	if !errors.Is(err, ErrNoSongAudio) {
		t.Errorf("a Spotify song with no match: %v", err)
	}
}
