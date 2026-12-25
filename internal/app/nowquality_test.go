package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// TestNowQuality keeps the quality of what plays as it changes: nothing
// while a track loads, what the engine opened then, whatever YouTube's
// stream is forgotten since, and who plays it on a cast device; and it
// tells of each change, once (#1605).
func TestNowQuality(t *testing.T) {
	a := newQuietApp(t, nil)
	a.resolver.Direct = nil
	a.resolver.Run = func(context.Context, ...string) ([]byte, error) {
		return fmt.Appendf(nil, `{"url": "https://example.com/a?expire=%d", "ext": "webm", "acodec": "opus", "abr": 131.2, "duration": 200}`,
			time.Now().Add(6*time.Hour).Unix()), nil
	}
	const one, two = "aaaaaaaaaaa", "bbbbbbbbbbb"
	for _, id := range []string{one, two} {
		if _, err := a.resolver.Resolve(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	var engine atomic.Pointer[audio.Loaded]
	was := engineLoaded
	engineLoaded = func(*App) (audio.Loaded, bool) {
		if l := engine.Load(); l != nil {
			return *l, true
		}
		return audio.Loaded{}, false
	}
	t.Cleanup(func() { engineLoaded = was })
	stream := &quietStream{}
	svc := toldServices{endingServices{offlineServices{playerServices{a}}, &plays{}}}
	p := player.New(svc, stream, connectDevice{a}, player.Saved{})
	stream.p.Store(p)
	a.goPlayer.Store(p)
	a.followQuality(p)
	t.Cleanup(func() {
		p.Close()
		p.Flush()
		svc.plays.end()
	})
	pl := &Player{a}
	var told atomic.Int32
	stop := pl.WatchQuality(func() { told.Add(1) })
	quality := func(id string) func(want string) func() bool {
		return func(want string) func() bool {
			return func() bool {
				q, of := pl.NowQuality()
				return of == id && q.Short() == want
			}
		}
	}
	trackOne, trackTwo := ytTrack(one), ytTrack(two)
	opus := audio.Format{Container: "WebM", Codec: "Opus", SampleRate: 48000, Channels: 2}

	p.PlayTracks([]media.Track{trackOne, trackTwo}, 0)
	eventually(t, "nothing told while the first track loads", quality(trackOne.ID)(""))
	if got := a.discordQualityNow(trackOne); got != "" {
		t.Errorf("Discord is told %q while the track loads", got)
	}
	engine.Store(&audio.Loaded{URL: streamURL(one), Ready: true, Format: opus})
	p.Time(time.Second, 200*time.Second)
	eventually(t, "the first track's quality", quality(trackOne.ID)("Opus 130 kbit/s"))
	if got := a.discordQualityNow(trackOne); got != "Opus 130 kbit/s" {
		t.Errorf("Discord is told %q", got)
	}
	if got := a.discordQualityNow(trackTwo); got != "" {
		t.Errorf("Discord is told %q of a track that doesn't play", got)
	}

	// The time moving on changes nothing, and tells no one.
	before := told.Load()
	for i := range 20 {
		p.Time(time.Duration(i+2)*time.Second, 200*time.Second)
	}
	p.Await()
	if n := told.Load(); n != before {
		t.Errorf("told %d times as the time moved on", n-before)
	}

	// The output tells how it plays, once the stream is forgotten.
	a.resolver.Forget(one)
	engine.Store(&audio.Loaded{URL: streamURL(one), Ready: true, Format: opus, Rate: 48000, Played: audio.Played{Exclusive: true, Bits: 24, Rate: 48000}})
	p.Time(30*time.Second, 200*time.Second)
	eventually(t, "the output's rate", func() bool { q, _ := pl.NowQuality(); return q.OutputRate == 48000 && q.Output.Exclusive })
	if q, _ := pl.NowQuality(); q.Long() != "Opus, 131 kbit/s, 48 kHz, stereo" {
		t.Errorf("once the stream is forgotten: %q", q.Long())
	}

	// The next track, while the engine plays the one before still.
	p.Next()
	eventually(t, "nothing told while the next track loads", quality(trackTwo.ID)(""))
	engine.Store(&audio.Loaded{URL: streamURL(two), Ready: true, Format: audio.Format{Container: "MP4", Codec: "AAC", SampleRate: 44100, Channels: 2}})
	p.Time(time.Second, 200*time.Second)
	eventually(t, "the next track's quality", quality(trackTwo.ID)("AAC 130 kbit/s"))

	// A cast device chooses.
	a.cast.mu.Lock()
	a.cast.active = &casting{device: CastDevice{ID: "kitchen", Name: "Kitchen"}}
	a.cast.mu.Unlock()
	a.notifyCast("")
	eventually(t, "the cast device", quality(trackTwo.ID)("On Kitchen"))
	if got := a.discordQualityNow(trackTwo); got != "" {
		t.Errorf("Discord is told %q of a cast device", got)
	}
	a.cast.mu.Lock()
	a.cast.active = nil
	a.cast.mu.Unlock()
	a.notifyCast("")
	eventually(t, "the computer's quality again", quality(trackTwo.ID)("AAC 130 kbit/s"))

	stop()
	before = told.Load()
	p.PlayTracks([]media.Track{trackOne}, 0)
	eventually(t, "another track", quality(trackOne.ID)(""))
	if n := told.Load(); n != before {
		t.Errorf("told %d times once it stopped watching", n-before)
	}
}
