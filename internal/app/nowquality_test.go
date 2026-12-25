package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
)

// qualityTest is a player whose engine plays what the test says, of an app
// that keeps the quality of it.
type qualityTest struct {
	*testing.T
	a      *App
	p      *player.Player
	pl     *Player
	stream *loadedStream
	// engine is what the engine tells it plays, and reads counts how many
	// times it was asked.
	engine atomic.Pointer[audio.Loaded]
	reads  atomic.Int32
	// onRead, when set, runs once the engine was asked.
	onRead atomic.Pointer[func()]
}

// loadedStream is a quietStream that keeps what it loaded last.
type loadedStream struct {
	quietStream
	url atomic.Pointer[string]
}

func (s *loadedStream) Load(url string, cue audio.Cue) error {
	s.url.Store(&url)
	return s.quietStream.Load(url, cue)
}

// withSurround are toldServices whose tracks have 5.1 surround audio.
type withSurround struct{ toldServices }

func (s withSurround) Prepare(ctx context.Context, t media.Track) (player.Source, error) {
	src, err := s.toldServices.Prepare(ctx, t)
	if _, videoID, bad := media.ParseID(t.ID); bad == nil {
		src.SurroundURL = surroundStreamURL(videoID)
	}
	return src, err
}

func (s withSurround) PrepareStream(ctx context.Context, t media.Track) (player.Source, error) {
	return s.Prepare(ctx, t)
}

const qualityOne, qualityTwo = "aaaaaaaaaaa", "bbbbbbbbbbb"

var (
	opusFormat = audio.Format{Container: "WebM", Codec: "Opus", SampleRate: 48000, Channels: 2}
	aacFormat  = audio.Format{Container: "MP4", Codec: "AAC", SampleRate: 44100, Channels: 2}
)

// newQualityTest has YouTube's streams of the two tracks found: Opus of 131
// kbit/s, and, where surround is set, 5.1 surround of 384.
func newQualityTest(t *testing.T, surround bool) *qualityTest {
	x := &qualityTest{T: t, a: newQuietApp(t, nil), stream: &loadedStream{}}
	x.a.resolver.Direct = nil
	x.a.resolver.Run = func(context.Context, ...string) ([]byte, error) {
		expire, more := time.Now().Add(6*time.Hour).Unix(), ""
		if surround {
			more = fmt.Sprintf(`, "formats": [{"format_id": "380", "url": "https://example.com/380?expire=%d", "ext": "m4a", "protocol": "https",
				"acodec": "ac-3", "vcodec": "none", "abr": 384, "audio_channels": 6}]`, expire)
		}
		return fmt.Appendf(nil, `{"url": "https://example.com/a?expire=%d", "ext": "webm", "acodec": "opus", "abr": 131.2, "duration": 200%s}`, expire, more), nil
	}
	for _, id := range []string{qualityOne, qualityTwo} {
		if _, err := x.a.resolver.Resolve(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	was := engineLoaded
	engineLoaded = func(*App) (audio.Loaded, bool) {
		x.reads.Add(1)
		l := x.engine.Load()
		if fn := x.onRead.Load(); fn != nil {
			(*fn)()
		}
		if l == nil {
			return audio.Loaded{}, false
		}
		return *l, true
	}
	t.Cleanup(func() { engineLoaded = was })
	told := toldServices{endingServices{offlineServices{playerServices{x.a}}, &plays{}}}
	var svc player.Services = told
	if surround {
		svc = withSurround{told}
	}
	x.p = player.New(svc, x.stream, connectDevice{x.a}, player.Saved{})
	x.pl = &Player{x.a}
	x.stream.p.Store(x.p)
	x.a.goPlayer.Store(x.p)
	x.a.followQuality(x.p)
	t.Cleanup(func() {
		x.p.Close()
		x.p.Flush()
		told.plays.end()
		x.onRead.Store(nil)
		eventually(t, "the last look at the engine", x.settled)
	})
	return x
}

// settled reports whether the quality is known, and told, of all the player
// said.
func (x *qualityTest) settled() bool {
	n := &x.a.nowQuality
	n.mu.Lock()
	defer n.mu.Unlock()
	return !n.finding
}

// plays has the engine play the audio at url, and the player hear of it.
func (x *qualityTest) plays(url string, f audio.Format) {
	x.engine.Store(&audio.Loaded{URL: url, Ready: true, Format: f})
	x.p.Time(time.Second, 200*time.Second)
}

// want waits for the track of video to be told as short.
func (x *qualityTest) want(what, video, short string) {
	x.Helper()
	x.p.Await()
	var got string
	ok := func() bool {
		q, of := x.pl.NowQuality()
		got = fmt.Sprintf("%q of %s", q.Short(), of)
		return x.settled() && of == ytTrack(video).ID && q.Short() == short
	}
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			x.Fatalf("%s: %s, want %q", what, got, short)
		}
	}
}

// TestNowQuality keeps the quality of what plays as it changes: nothing
// while a track loads, what the engine opened then, whatever YouTube's
// stream is forgotten since, and who plays it on a cast device; and it
// tells of each change, once (#1605).
func TestNowQuality(t *testing.T) {
	x := newQualityTest(t, false)
	a, p, pl := x.a, x.p, x.pl
	var told atomic.Int32
	stop := pl.WatchQuality(func() { told.Add(1) })
	trackOne, trackTwo := ytTrack(qualityOne), ytTrack(qualityTwo)

	p.PlayTracks([]media.Track{trackOne, trackTwo}, 0)
	x.want("while the first track loads", qualityOne, "")
	if got := a.discordQualityNow(trackOne); got != "" {
		t.Errorf("Discord is told %q while the track loads", got)
	}
	if words, ok := pl.DiscordQualityNow(trackOne); ok {
		t.Errorf("Settings shows %q while the track loads", words)
	}
	x.plays(streamURL(qualityOne), opusFormat)
	x.want("the first track", qualityOne, "Opus 130 kbit/s")
	if got := a.discordQualityNow(trackOne); got != "Opus 130 kbit/s" {
		t.Errorf("Discord is told %q", got)
	}
	if got := a.discordQualityNow(trackTwo); got != "" {
		t.Errorf("Discord is told %q of a track that doesn't play", got)
	}
	if _, ok := pl.DiscordQualityNow(trackTwo); ok {
		t.Error("Settings shows a track that doesn't play as the one that does")
	}

	// The time moving on changes nothing, and tells no one.
	before := told.Load()
	for i := range 20 {
		p.Time(time.Duration(i+2)*time.Second, 200*time.Second)
	}
	x.want("as the time moves on", qualityOne, "Opus 130 kbit/s")
	if n := told.Load(); n != before {
		t.Errorf("told %d times as the time moved on", n-before)
	}

	// The output tells how it plays, once the stream is forgotten.
	a.resolver.Forget(qualityOne)
	x.engine.Store(&audio.Loaded{URL: streamURL(qualityOne), Ready: true, Format: opusFormat, Rate: 48000,
		Played: audio.Played{Exclusive: true, Bits: 24, Rate: 48000}})
	p.Time(30*time.Second, 200*time.Second)
	x.want("once the stream is forgotten", qualityOne, "Opus 130 kbit/s")
	if q, _ := pl.NowQuality(); q.OutputRate != 48000 || !q.Output.Exclusive || q.Long() != "Opus, 131 kbit/s, 48 kHz, stereo" {
		t.Errorf("on another output: %+v, %q", q, q.Long())
	}

	// The next track, while the engine plays the one before still.
	p.Next()
	x.want("while the next track loads", qualityTwo, "")
	x.plays(streamURL(qualityTwo), aacFormat)
	x.want("the next track", qualityTwo, "AAC 130 kbit/s")

	// A cast device chooses.
	casts := func(c *casting) {
		a.cast.mu.Lock()
		a.cast.active = c
		a.cast.mu.Unlock()
		a.notifyCast("")
	}
	casts(&casting{device: CastDevice{ID: "kitchen", Name: "Kitchen"}})
	x.want("on a cast device", qualityTwo, "On Kitchen")
	if got := a.discordQualityNow(trackTwo); got != "" {
		t.Errorf("Discord is told %q of a cast device", got)
	}
	if words, ok := pl.DiscordQualityNow(trackTwo); words != "" || !ok {
		t.Errorf("Settings shows %q, %v of a cast device", words, ok)
	}
	casts(nil)
	x.want("on the computer again", qualityTwo, "AAC 130 kbit/s")

	stop()
	before = told.Load()
	p.PlayTracks([]media.Track{trackOne}, 0)
	x.want("another track", qualityOne, "")
	if n := told.Load(); n != before {
		t.Errorf("told %d times once it stopped watching", n-before)
	}
}

// TestNowQualityOfARetry keeps the quality of a stream that broke off and
// plays again, which the engine loads by another URL.
func TestNowQualityOfARetry(t *testing.T) {
	x := newQualityTest(t, false)
	x.p.PlayTracks([]media.Track{ytTrack(qualityOne)}, 0)
	x.want("while it loads", qualityOne, "")
	x.plays(streamURL(qualityOne), opusFormat)
	x.want("the track", qualityOne, "Opus 130 kbit/s")
	x.p.Error(errors.New("the stream broke off"))
	eventually(t, "the stream tried again", func() bool {
		u := x.stream.url.Load()
		return u != nil && strings.HasPrefix(*u, streamURL(qualityOne)+"?")
	})
	x.engine.Store(&audio.Loaded{URL: *x.stream.url.Load()})
	x.p.Time(time.Second, 200*time.Second)
	x.want("while it loads again", qualityOne, "")
	x.plays(*x.stream.url.Load(), opusFormat)
	x.want("tried again", qualityOne, "Opus 130 kbit/s")
}

// TestNowQualityOfSurround tells the audio that plays of a track with 5.1
// surround audio: its stereo audio until the 5.1 is ready, and once that
// fails.
func TestNowQualityOfSurround(t *testing.T) {
	x := newQualityTest(t, true)
	st := x.a.settings.Get()
	st.Surround = true
	if err := x.a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
	if s, ok := x.a.resolver.KnownSurround(qualityOne); !ok || s.Bitrate != 384 {
		t.Fatalf("the 5.1 stream: %+v, %v", s, ok)
	}
	x.p.PlayTracks([]media.Track{ytTrack(qualityOne)}, 0)
	x.want("while it loads", qualityOne, "")
	stereo := func(when string) {
		t.Helper()
		x.plays(streamURL(qualityOne), opusFormat)
		x.want(when, qualityOne, "Opus 130 kbit/s")
		if q, _ := x.pl.NowQuality(); q.Long() != "Opus, 131 kbit/s, 48 kHz, stereo" {
			t.Errorf("%s: %q", when, q.Long())
		}
	}
	stereo("in stereo, before its 5.1 is ready")
	x.plays(surroundStreamURL(qualityOne), audio.Format{Container: "MP4", Codec: "AC-3", SampleRate: 48000, Channels: 6})
	x.want("in 5.1", qualityOne, "5.1 AC-3")
	if q, _ := x.pl.NowQuality(); q.Long() != "5.1 surround, AC-3, 384 kbit/s" {
		t.Errorf("in 5.1: %q", q.Long())
	}
	stereo("in stereo again, once its 5.1 failed")
}

// TestNowQualityRests looks at the engine no more once it told of all the
// player said, though the engine changed since: only the player's next word
// has it look again.
func TestNowQualityRests(t *testing.T) {
	x := newQualityTest(t, false)
	x.p.PlayTracks([]media.Track{ytTrack(qualityOne)}, 0)
	x.want("while it loads", qualityOne, "")
	// The engine is ready, and changes each time after it was asked.
	at := func(rate int) {
		x.engine.Store(&audio.Loaded{URL: streamURL(qualityOne), Ready: true, Format: opusFormat, Rate: rate})
	}
	at(44100)
	var n atomic.Int32
	fn := func() { at(44100 + int(n.Add(1))) }
	x.onRead.Store(&fn)
	x.p.Time(time.Second, 200*time.Second)
	x.p.Await()
	eventually(t, "the end of the search", x.settled)
	if q, _ := x.pl.NowQuality(); q.Short() != "Opus 130 kbit/s" || q.OutputRate == 0 {
		t.Errorf("it found %q at %d Hz", q.Short(), q.OutputRate)
	}
	before := x.reads.Load()
	time.Sleep(20 * time.Millisecond)
	if after := x.reads.Load(); after != before {
		t.Errorf("the engine was asked %d times more while nothing changed", after-before)
	}
}
