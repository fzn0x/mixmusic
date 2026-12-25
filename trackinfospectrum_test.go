package main

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/spectrum"
)

// fakeSpectra reads files' audio in place of internal/spectrum, until
// the test ends: it answers result, once its file's version is stamp,
// unless wait holds it until the reading stops.
type fakeSpectra struct {
	mu     sync.Mutex
	result spectrum.Result
	stamp  fileStamp
	wait   bool
	reads  int
	// stopped is closed when a reading held stops.
	stopped chan struct{}
}

func withSpectra(t *testing.T, r spectrum.Result) *fakeSpectra {
	t.Helper()
	f := &fakeSpectra{result: r, stamp: fileStamp{size: 1}, stopped: make(chan struct{})}
	wasOf, wasStamp, wasFiles := spectrumOf, stampOf, spectra.files
	spectra.files, spectra.open = map[string]*spectrumFile{}, false
	spectrumOf = func(ctx context.Context, _ string, done func(float64)) (spectrum.Result, error) {
		f.mu.Lock()
		f.reads++
		wait, r := f.wait, f.result
		f.mu.Unlock()
		done(0.5)
		if wait {
			<-ctx.Done()
			close(f.stopped)
			return spectrum.Result{}, ctx.Err()
		}
		return r, nil
	}
	stampOf = func(string) (fileStamp, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.stamp, nil
	}
	t.Cleanup(func() { spectrumOf, stampOf, spectra.files = wasOf, wasStamp, wasFiles })
	return f
}

func (f *fakeSpectra) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads
}

// spectrumFileInfo is the Track info of a 24-bit FLAC file at path.
func spectrumFileInfo(path string) app.TrackInfo {
	return app.TrackInfo{Plays: app.PlaysEngine, File: &app.TrackFile{Kind: app.FileMusic, Path: path, Size: 40_000_000,
		Format: audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 24, Channels: 2, Duration: 211 * time.Second}}}
}

// fakeSpectrum is what a 24-bit FLAC file made from an MP3 of 128 kbit/s
// holds.
func fakeSpectrum() spectrum.Result {
	return spectrum.Result{
		Format: audio.Format{Container: "FLAC", Codec: "FLAC", SampleRate: 44100, BitDepth: 24, Channels: 2},
		Rate:   44100, Length: 211 * time.Second, Image: image.NewRGBA(image.Rect(0, 0, 16, 8)),
		Finding: spectrum.Finding{Kind: spectrum.Lossy, Edge: 16890, Bitrate: 128}, Bits: 16,
	}
}

// TestTrackInfoSpectrogram shows the spectrogram of a file in Track info,
// with its scales, and warns that its audio is that of an MP3, in 16 bits;
// what it found is kept, until the file changes.
func TestTrackInfoSpectrogram(t *testing.T) {
	s := newTestShell(t)
	path := filepath.Join(t.TempDir(), "Slow Tide.flac")
	withTrackInfo(t, spectrumFileInfo(path))
	f := withSpectra(t, fakeSpectrum())
	tt := tester(t, s)
	track := media.Track{ID: "file:x", Source: media.SourceFile, Title: "Slow Tide", DurationMs: 211000}
	s.showTrackInfo(track)
	lossy := "Likely made from a lossy file: its audio cuts off at 16.9 kHz, as an MP3 of about 128 kbit/s does, with near silence above."
	until(t, s, tt, "the spectrogram", func() bool { return tt.HasText(lossy) })
	if !hasAll(t, tt, "its spectrogram", "22.05 kHz", "11 kHz", "0 dB", "−60 dB", "−120 dB", "0:00", "3:31",
		"Not really 24-bit: the lowest 8 bits of its samples are always zero, so it holds 16-bit audio.") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}

	// Shown again, the file is the same: it's not read again.
	click(t, s, tt, "close")
	s.showTrackInfo(track)
	until(t, s, tt, "the spectrogram again", func() bool { return tt.HasText(lossy) })
	// What was kept shows at once, while the file is still compared with it:
	// a slow comparison would find the file changed below, and read it once
	// more.
	until(t, s, tt, "the end of the comparison", func() bool { return spectra.files[path].cancel == nil })
	if n := f.count(); n != 1 {
		t.Errorf("read %d times", n)
	}

	// The file changed: it's read again, and tells what it holds now.
	click(t, s, tt, "close")
	f.mu.Lock()
	f.stamp.size = 2
	f.result.Finding, f.result.Bits = spectrum.Finding{Kind: spectrum.FullBand, Edge: 22050}, 24
	f.mu.Unlock()
	s.showTrackInfo(track)
	until(t, s, tt, "what the file holds now", func() bool {
		return tt.HasText("Full band: its audio reaches near half the sample rate, as a lossless recording's does.")
	})
	if f.count() != 2 || tt.HasText(lossy) || tt.HasText("Not really 24-bit") {
		t.Errorf("read %d times; the dialog shows %q", f.count(), tt.Texts())
	}
}

// TestTrackInfoSpectrogramStops shows the reading under way, and stops it
// once the dialog closes.
func TestTrackInfoSpectrogramStops(t *testing.T) {
	s := newTestShell(t)
	withTrackInfo(t, spectrumFileInfo(filepath.Join(t.TempDir(), "a.flac")))
	f := withSpectra(t, fakeSpectrum())
	f.wait = true
	tt := tester(t, s)
	s.showTrackInfo(media.Track{ID: "file:a", Source: media.SourceFile, Title: "A"})
	until(t, s, tt, "the reading", func() bool { return tt.HasText("Reading all of its audio…") })
	click(t, s, tt, "close")
	select {
	case <-f.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the reading didn't stop")
	}
}

// TestTrackInfoSpectrogramOfNoFile shows none of a stream, or of a file
// that isn't there, and why it can't of a file it can't read.
func TestTrackInfoSpectrogramOfNoFile(t *testing.T) {
	s := newTestShell(t)
	f := withSpectra(t, fakeSpectrum())
	tt := tester(t, s)
	withTrackInfo(t, app.TrackInfo{Plays: app.PlaysEngine, Stream: &app.TrackStream{Codec: "Opus", Container: "WebM"}})
	s.showTrackInfo(media.Track{ID: "yt:x", Source: media.SourceYouTube, Title: "A stream"})
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("Opus in WebM") })
	gone := spectrumFileInfo("/gone.flac")
	gone.File.Problem = "File not found"
	withTrackInfo(t, gone)
	s.showTrackInfo(media.Track{ID: "file:gone", Source: media.SourceFile, Title: "Gone"})
	until(t, s, tt, "the dialog", func() bool { return tt.HasText("/gone.flac · File not found") })
	if tt.HasText("its spectrogram") || f.count() != 0 {
		t.Errorf("a spectrogram of no file: %q", tt.Texts())
	}

	spectrumOf = func(context.Context, string, func(float64)) (spectrum.Result, error) {
		return spectrum.Result{}, errors.New("no such file")
	}
	withTrackInfo(t, spectrumFileInfo("/unread.flac"))
	s.showTrackInfo(media.Track{ID: "file:unread", Source: media.SourceFile, Title: "Unread"})
	until(t, s, tt, "why", func() bool { return tt.HasText("its spectrogram") && tt.HasText("Can't read the file") })
}

// TestTrackInfoSpectrogramOnAPhone shows the spectrogram in Track info on
// a phone, as wide as the phone.
func TestTrackInfoSpectrogramOnAPhone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	withTrackInfo(t, spectrumFileInfo("/phone/a.flac"))
	withSpectra(t, fakeSpectrum())
	tt := testerOf(t, s, 390, 844)
	s.showTrackInfo(media.Track{ID: "file:a", Source: media.SourceFile, Title: "A"})
	until(t, s, tt, "the spectrogram", func() bool { return tt.HasText("0 dB") })
	if !hasAll(t, tt, "22.05 kHz", "−120 dB", "3:31") {
		t.Fatalf("the dialog shows %q", tt.Texts())
	}
}

// TestSpectrumLines tells what a spectrogram finds, as a warning only of a
// lossless file whose audio isn't.
func TestSpectrumLines(t *testing.T) {
	lossless := audio.Format{Codec: "FLAC", BitDepth: 16}
	mp3 := audio.Format{Codec: "MP3"}
	for _, tc := range []struct {
		format  audio.Format
		finding spectrum.Finding
		want    string
		warn    bool
	}{
		{lossless, spectrum.Finding{Kind: spectrum.FullBand, Edge: 22050}, "Full band: its audio reaches near half the sample rate, as a lossless recording's does.", false},
		{lossless, spectrum.Finding{Kind: spectrum.Lossy, Edge: 15460, Bitrate: 96}, "Likely made from a lossy file: its audio cuts off at 15.5 kHz, as an MP3 of about 96 kbit/s does, with near silence above.", true},
		{lossless, spectrum.Finding{Kind: spectrum.Lossy, Edge: 11020}, "Likely made from a lossy file: its audio cuts off at 11.0 kHz, well below half the sample rate, with near silence above.", true},
		{mp3, spectrum.Finding{Kind: spectrum.Lossy, Edge: 16890, Bitrate: 128}, "Its audio cuts off at 16.9 kHz, as a lossy file's does.", false},
		{audio.Format{Codec: "PCM", BitDepth: 24}, spectrum.Finding{Kind: spectrum.Upsampled, Edge: 21950}, "Likely upsampled: nothing above 22.0 kHz, as a file of CD quality converted to a higher sample rate has.", true},
		{lossless, spectrum.Finding{Kind: spectrum.BandLimited, Edge: 9900}, "Band-limited: its audio rolls off gently from about 9.9 kHz, as an old analogue recording's does. Not a sign of a lossy source.", false},
		{lossless, spectrum.Finding{}, "Can't tell what its audio holds: it's too short or too quiet.", false},
	} {
		lines := spectrumLines(spectrum.Result{Format: tc.format, Finding: tc.finding})
		if len(lines) != 1 || lines[0].text != tc.want || lines[0].warn != tc.warn {
			t.Errorf("%+v: %+v", tc.finding, lines)
		}
	}
	r := spectrum.Result{Format: audio.Format{Codec: "ALAC", BitDepth: 24}, Finding: spectrum.Finding{Kind: spectrum.FullBand}, Bits: 23}
	if lines := spectrumLines(r); len(lines) != 2 || lines[1].text != "Not really 24-bit: the lowest bit of its samples is always zero, so it holds 23-bit audio." || !lines[1].warn {
		t.Errorf("%+v", lines)
	}
	r.Bits = 24
	if lines := spectrumLines(r); len(lines) != 1 {
		t.Errorf("all 24 bits: %+v", lines)
	}
}
