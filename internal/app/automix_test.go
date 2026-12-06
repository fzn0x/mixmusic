package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/align/aligntest"
	"github.com/fzn0x/mixmusic/internal/automix"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// clickSong is the WAV file of a song of clicks at bpm, after lead of
// silence, for music, with tail of silence after.
func clickSong(bpm float64, lead, music, tail time.Duration) []byte {
	const rate = 48000
	n := func(d time.Duration) int { return int(d.Seconds() * rate) }
	pcm := make([]float32, n(lead)+n(music)+n(tail))
	period := 60 / bpm * rate
	for k := 0; ; k++ {
		at := n(lead) + int(math.Round(float64(k)*period))
		if at >= n(lead)+n(music) {
			break
		}
		for i := 0; i < rate/50 && at+i < len(pcm); i++ {
			t := float64(i) / rate
			pcm[at+i] = float32(0.5 * math.Exp(-t/0.004) * math.Sin(2*math.Pi*2000*t))
		}
	}
	return aligntest.WAV(rate, pcm)
}

type memAudio struct{ *bytes.Reader }

func (memAudio) Close() error { return nil }

// halfAudio is audio downloaded up to have, as stream.Downloaded reads it.
type halfAudio struct {
	memAudio
	have int64
}

func (h *halfAudio) Read(b []byte) (int, error) {
	at, _ := h.Seek(0, io.SeekCurrent)
	if at >= h.have {
		return 0, stream.ErrNotDownloaded
	}
	return h.memAudio.Read(b[:min(int64(len(b)), h.have-at)])
}

const songURL = "http://127.0.0.1:9/yt/dQw4w9WgXcQ"

func TestMixKey(t *testing.T) {
	for raw, want := range map[string]string{
		songURL:                         "yt:dQw4w9WgXcQ",
		songURL + stream.SurroundSuffix: "yt:dQw4w9WgXcQ",
		songURL + "?retry=12":           "yt:dQw4w9WgXcQ",
	} {
		if got, err := mixKey(raw); got != want || err != nil {
			t.Errorf("%s: %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"http://127.0.0.1:9/live/dQw4w9WgXcQ", "http://127.0.0.1:9/yt/short"} {
		if _, err := mixKey(raw); err == nil {
			t.Errorf("%s has a key", raw)
		}
	}
}

func TestMeasureTheEndsOfSongs(t *testing.T) {
	cache := t.TempDir()
	a := &App{}
	a.opts.CacheDir = cache
	song := clickSong(120, 2*time.Second, 80*time.Second, 6*time.Second)
	opens := 0
	a.mixpoints.open = func(key string) (io.ReadSeekCloser, error) {
		opens++
		if key != "yt:dQw4w9WgXcQ" {
			t.Errorf("opened %q", key)
		}
		return memAudio{bytes.NewReader(song)}, nil
	}
	s := playerServices{a}
	src := player.Source{Mode: player.ModeStream, URL: songURL}
	end, err := s.Measure(context.Background(), src, songURL, automix.End)
	if err != nil {
		t.Fatal(err)
	}
	if want := 81520 * time.Millisecond; (end.Sound - want).Abs() > 30*time.Millisecond {
		t.Errorf("the sound ends at %v, want %v", end.Sound, want)
	}
	if end.From != 18*time.Second || math.Abs(end.Grid.Tempo()-120) > 0.05 {
		t.Errorf("an end of %+v", end)
	}
	start, err := s.Measure(context.Background(), src, songURL, automix.Start)
	if err != nil {
		t.Fatal(err)
	}
	if (start.Sound-2*time.Second).Abs() > 10*time.Millisecond || start.To != 45*time.Second {
		t.Errorf("a start of %+v", start)
	}
	// Measured again, the song isn't read: what was measured comes back,
	// from the file too, to the millisecond, its beats to the microsecond.
	if _, err := s.Measure(context.Background(), src, songURL+"?retry=1", automix.End); err != nil || opens != 2 {
		t.Errorf("measured again: %d opens, %v", opens, err)
	}
	a.stopMixpoints()
	b := &App{}
	b.opts.CacheDir = cache
	kept, ok := playerServices{b}.Measured(src, songURL, automix.End)
	if !ok || kept.Sound != end.Sound.Truncate(time.Millisecond) || (kept.Grid.Period-end.Grid.Period).Abs() > time.Microsecond {
		t.Errorf("kept %+v, measured %+v", kept, end)
	}
}

func TestMeasureOnlyWhatIsDownloaded(t *testing.T) {
	a := &App{}
	s := playerServices{a}
	src := player.Source{Mode: player.ModeStream, URL: songURL}
	if _, err := s.Measure(context.Background(), src, songURL, automix.Start); !errors.Is(err, stream.ErrNotDownloaded) {
		t.Errorf("measured with nothing downloaded: %v", err)
	}
	// Half downloaded: its end can't be read.
	song := clickSong(120, 0, 60*time.Second, 0)
	a.mixpoints.open = func(string) (io.ReadSeekCloser, error) {
		return &halfAudio{memAudio{bytes.NewReader(song)}, int64(len(song) / 2)}, nil
	}
	if _, err := s.Measure(context.Background(), src, songURL, automix.End); err == nil {
		t.Error("measured the end of half a song")
	}
	live := player.Source{Mode: player.ModeStream, URL: songURL, Live: true}
	if _, err := s.Measure(context.Background(), live, songURL, automix.Start); err == nil {
		t.Error("measured a live stream")
	}
}
