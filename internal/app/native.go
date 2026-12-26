package app

// The audio engine: MixMusic's own player, which plays the stream of each
// track, and the player's view of it.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/audio/output"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
	"github.com/fzn0x/mixmusic/locales"
)

// errNoNative is why MixMusic can't play where the system has no audio
// engine: noNative returns it, in the windows' words.
var errNoNative = errors.New("MixMusic's audio engine isn't available on this system")

func noNative() error { return worded(errNoNative.Error(), locales.PlayerNoEngine(), errNoNative) }

// engineEvents passes the engine's events to the player, once there is one.
type engineEvents struct{ a *App }

// to returns the events' destination: the player, or nowhere, as while
// the player plays on a cast device.
func (e engineEvents) to() audio.Events {
	if p := e.a.goPlayer.Load(); p != nil && !e.a.cast.remote.Load() {
		return p
	}
	return noEvents{}
}

func (e engineEvents) Time(position, duration time.Duration) { e.to().Time(position, duration) }
func (e engineEvents) Ended()                                { e.to().Ended() }
func (e engineEvents) Error(err error)                       { e.to().Error(engineWords(err)) }
func (e engineEvents) Playing(playing bool)                  { e.to().Playing(playing) }
func (e engineEvents) Buffering(buffering bool)              { e.to().Buffering(buffering) }

// Interrupted passes on that the system interrupted the engine's output, as
// audio.InterruptEvents.
func (e engineEvents) Interrupted() {
	if i, ok := e.to().(audio.InterruptEvents); ok {
		i.Interrupted()
	}
}

var _ audio.InterruptEvents = engineEvents{}

// noEvents are the events of the engine before the player is.
type noEvents struct{}

func (noEvents) Time(time.Duration, time.Duration) {}
func (noEvents) Ended()                            {}
func (noEvents) Error(error)                       {}
func (noEvents) Playing(bool)                      {}
func (noEvents) Buffering(bool)                    {}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func fromMs(v float64) time.Duration {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	return time.Duration(v * float64(time.Millisecond))
}

// nativeEngine returns the native engine, made at its first use, or nil
// where the system has none.
func (a *App) nativeEngine() *audio.Engine {
	if !settings.NativeAudio {
		return nil
	}
	a.nativeOnce.Do(func() {
		start := a.startNativeWith
		if Silent() {
			start = func(o audio.OutputOptions) (audio.Output, error) { return startSilentAt(o.Rate, o.Render) }
		}
		a.native = audio.NewEngineOf(a.openNative, start, engineEvents{a})
	})
	return a.native
}

// Silent reports whether the engine plays into no device, as
// MIXMUSIC_SILENT asks: for screenshots of what plays, its visualizer and
// lyrics moving, without a sound.
func Silent() bool { return os.Getenv("MIXMUSIC_SILENT") != "" }

// startSilent starts an output that plays into no device: it renders at a
// device's pace, in stereo, and drops what it renders.
func startSilent(_ int, render func([]float32, int), _ func(error)) (audio.Output, error) {
	return startSilentAt(output.Rate, render)
}

// startSilentAt is startSilent of an output at rate, Rate for 0.
func startSilentAt(rate int, render func([]float32, int)) (audio.Output, error) {
	log.Print("mixmusic: the audio engine plays into no device (MIXMUSIC_SILENT)")
	if rate <= 0 {
		rate = output.Rate
	}
	o := &silentOutput{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(o.done)
		period := make([]float32, 2*rate/100) // 10 ms, in stereo
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-o.stop:
				return
			case <-tick.C:
				render(period, 2)
			}
		}
	}()
	return o, nil
}

// silentOutput is the output of startSilent.
type silentOutput struct {
	once       sync.Once
	stop, done chan struct{}
}

func (o *silentOutput) Stop() {
	o.once.Do(func() { close(o.stop) })
	<-o.done
}

func (o *silentOutput) Delay() time.Duration { return 0 }

// openNative opens, for the native engine, the audio at a URL PrepareStream
// gave: with its loudness, when MixMusic knows it, for the engine to play
// it at an even loudness; or the live stream of a video, which has none;
// or the file of a track on this computer; or the audio of a track of the
// user's music server.
func (a *App) openNative(ctx context.Context, rawURL string, interrupted func() bool) (audio.Source, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if videoID, ok := strings.CutPrefix(u.Path, stream.LivePath("")); ok {
		if !stream.ValidVideoID(videoID) {
			return nil, fmt.Errorf("not the live stream of a video: %s", rawURL)
		}
		return a.proxy.OpenLive(ctx, videoID, interrupted)
	}
	if native, ok := radioOf(u.Path); ok {
		return a.openRadio(ctx, native, interrupted)
	}
	if native, ok := strings.CutPrefix(u.Path, "/file/"); ok {
		return a.openFile(native)
	}
	if native, ok := strings.CutPrefix(u.Path, sharePath); ok {
		return a.openShareFile(ctx, native, interrupted)
	}
	if source, native, ok := sourcedOf(u.Path); ok {
		return a.openSourced(ctx, source, native, interrupted)
	}
	// The audio of a video in one of its audio tracks is at its audio key.
	videoID, ok := strings.CutPrefix(u.Path, "/yt/")
	// A track that started on the stream found signed out plays it to its
	// end (#955), which is never of 5.1 audio.
	videoID, signedOut := strings.CutSuffix(videoID, stream.SignedOutSuffix)
	videoID, surround := strings.CutSuffix(videoID, stream.SurroundSuffix)
	if !ok || !stream.ValidKey(videoID) || signedOut && surround {
		return nil, fmt.Errorf("not the audio of a video: %s", rawURL)
	}
	open := a.proxy.Open
	switch {
	case surround:
		open = a.proxy.OpenSurround
	case signedOut:
		open = a.proxy.OpenSignedOut
	}
	src, err := open(ctx, videoID, interrupted)
	if err != nil {
		return nil, err
	}
	if lkfs, ok := a.loudness.soon(ctx, videoID, loudnessGrace); ok {
		return measured{src, lkfs}, nil
	}
	return src, nil
}

// startNative starts the output of the native engine, of channels: 2, or
// 6 for 5.1 surround where the device has it, on the output device chosen,
// or on the system's default device while that one isn't there.
func (a *App) startNative(channels int, render func([]float32, int), failed func(error)) (audio.Output, error) {
	return a.startNativeWith(audio.OutputOptions{Channels: channels, Render: render, Failed: failed})
}

// startNativeWith starts the output of the native engine as o asks, as
// startNative does, at the rate it asks, and to itself while Exclusive
// mode is on, for the bits and the rate of the track (exclusive.go).
func (a *App) startNativeWith(o audio.OutputOptions) (audio.Output, error) {
	chosen, exclusive := a.chosenOutput(), a.exclusiveOutput()
	failed := o.Failed
	s, err := output.Open(output.Options{
		Channels:    o.Channels,
		Render:      o.Render,
		Failed:      func(err error) { failed(engineFailure(err)) },
		Device:      chosen.ID,
		FirstOutput: chosen.FirstOutput,
		Moved:       func(fallback bool) { a.outputMoved(chosen, fallback) },
		Exclusive:   exclusive,
		Bits:        o.Bits,
		Rate:        o.Rate,
		Volume:      o.Gain,
		Mode:        func(m output.Mode) { a.outputMode(chosen, o, m) },
	})
	switch {
	case errors.Is(err, output.ErrNoDevice):
		return nil, audio.ErrNoOutput
	case err != nil:
		return nil, worded(fmt.Sprintf("the audio device couldn't start (%v)", err), locales.ErrorAudioCantStart(err.Error()), nil)
	}
	return s, nil
}

// engineFailure is why an output failed, as the native engine takes it:
// one the system interrupted, as a phone call does, wraps
// audio.ErrInterrupted, for the engine to pause with no error.
func engineFailure(err error) error {
	if errors.Is(err, output.ErrInterrupted) {
		return fmt.Errorf("%w: %w", audio.ErrInterrupted, err)
	}
	return err
}

// NativeAnalysis is what the native engine's analyser gives, as an
// AnalyserNode of fftSize 256: Bytes as getByteFrequencyData; Decibels, when
// asked, as getFloatFrequencyData, with -1000 for -Infinity; Waveform, when
// asked, as getFloatTimeDomainData.
type NativeAnalysis struct {
	Bytes    []int     `json:"bytes"`
	Decibels []float64 `json:"decibels"`
	Waveform []float64 `json:"waveform"`
}

// Beat has b follow what plays, as NativeAnalyser hears it, and tells whether
// a beat hit since b last did: none while nothing is heard.
func (p *Player) Beat(b *audio.Beats) bool {
	if l := p.a.listen.Load(); l != nil && l.outside.Load() {
		return l.beat(b)
	}
	if e := p.a.nativeEngine(); e != nil {
		return e.Beat(b)
	}
	return false
}

// NativeAnalyser returns what the analyser gives now: the native engine's,
// or, while the track plays outside the engine, the listener's, which hears
// Spotify where MixMusic can, while the analyser is read.
func (p *Player) NativeAnalyser(decibels, waveform bool) NativeAnalysis {
	var a audio.Analysis
	if l := p.a.listen.Load(); l != nil && l.outside.Load() {
		l.analyse(&a)
	} else {
		e := p.a.nativeEngine()
		if e == nil {
			return NativeAnalysis{}
		}
		e.Analyse(&a)
	}
	out := NativeAnalysis{Bytes: make([]int, len(a.Bytes))}
	for i, b := range a.Bytes {
		out.Bytes[i] = int(b)
	}
	if decibels {
		out.Decibels = make([]float64, len(a.Decibels))
		for i, db := range a.Decibels {
			out.Decibels[i] = max(float64(db), -1000)
		}
	}
	if waveform {
		out.Waveform = make([]float64, len(a.Waveform))
		for i, v := range a.Waveform {
			out.Waveform[i] = float64(v)
		}
	}
	return out
}
