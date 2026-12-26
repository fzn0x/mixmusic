package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestQualityOnMetered streams in Streaming's quality, and over a metered
// connection in the one chosen for it (#914, #1604), as the connection and
// the settings change.
func TestQualityOnMetered(t *testing.T) {
	a := newQuietApp(t, nil)
	set := func(q, onMetered settings.Quality) {
		t.Helper()
		if err := a.settings.Update(func(s *settings.Settings) error {
			s.Quality = q
			s.SetOnMetered(onMetered)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		a.apply(a.settings.Get())
	}
	for _, c := range []struct {
		quality   settings.Quality
		onMetered settings.Quality
		metered   bool
		want      stream.Quality
	}{
		{settings.QualityBest, settings.QualitySaver, true, stream.QualitySaver},
		{settings.QualityBest, settings.QualitySaver, false, stream.QualityBest},
		{settings.QualityBest, settings.QualityNormal, true, stream.QualityNormal},
		{settings.QualityBest, "", true, stream.QualityBest},
		{settings.QualitySaver, "", false, stream.QualitySaver},
		{settings.QualitySaver, "", true, stream.QualitySaver},
		{settings.QualitySaver, settings.QualityBest, true, stream.QualityBest},
		{settings.QualityNormal, "", false, stream.QualityNormal},
	} {
		set(c.quality, c.onMetered)
		a.setMetered(c.metered)
		if got := a.resolver.Quality(); got != c.want {
			t.Errorf("quality %s, on metered %q, metered %v: the streams are %s, want %s", c.quality, c.onMetered, c.metered, got, c.want)
		}
	}
	// The connection turning metered as it plays, and back.
	set(settings.QualityBest, settings.QualitySaver)
	a.setMetered(false)
	a.setMetered(true)
	if got := a.resolver.Quality(); got != stream.QualitySaver {
		t.Errorf("turning metered, the streams are %s", got)
	}
	a.setMetered(false)
	if got := a.resolver.Quality(); got != stream.QualityBest {
		t.Errorf("off the metered connection, the streams are %s", got)
	}
	// The setting changed while the connection is metered already.
	set(settings.QualityBest, "")
	a.setMetered(true)
	set(settings.QualityBest, settings.QualitySaver)
	if got := a.resolver.Quality(); got != stream.QualitySaver {
		t.Errorf("chosen over a metered connection, the streams are %s", got)
	}
}

// TestPhoneNormalKeepsStreams streams in one quality on a phone, whose best
// is Normal, whichever of the two is chosen: the streams found stay as it
// goes from Wi-Fi to mobile data.
func TestPhoneNormalKeepsStreams(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	a := newQuietApp(t, nil)
	s := a.settings.Get()
	s.Quality = settings.QualityBest
	s.SetOnMetered(settings.QualityNormal)
	for _, metered := range []bool{false, true} {
		a.metered.Store(metered)
		if got := a.streamQuality(s); got != settings.QualityBest {
			t.Errorf("metered %v: the streams are %s", metered, got)
		}
	}
}

// TestDataSaverSetsSurroundAside plays a track in stereo with data saver,
// though 5.1 is on, as its 5.1 audio streams at 384 kbit/s (#1604): over a
// metered connection alone when it's chosen for that, and never the 5.1
// audio the offline cache holds, which takes no data. YouTube telling of
// some late offers none either.
func TestDataSaverSetsSurroundAside(t *testing.T) {
	n := newNetTest(t)
	n.net.Store(true)
	n.ytdlp.Store(true)
	n.p.a.resolver.Run = func(context.Context, ...string) ([]byte, error) { return surroundYTDLP(true), nil }
	const found, stereo, both = "bbbbbbbbbbb", "ccccccccccc", "ddddddddddd"
	audio := filepath.Join(n.dir, "audio")
	if err := os.MkdirAll(audio, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{stereo + ".webm", both + ".webm", stream.SurroundKey(both) + ".m4a"} {
		if err := os.WriteFile(filepath.Join(audio, name), []byte("audio"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name      string
		streaming settings.Quality
		onMetered settings.Quality
		metered   bool
		aside     bool
	}{
		{"High", settings.QualityBest, "", false, false},
		{"Normal", settings.QualityNormal, "", false, false},
		{"data saver", settings.QualitySaver, "", false, true},
		{"data saver on mobile data, on Wi-Fi", settings.QualityBest, settings.QualitySaver, false, false},
		{"data saver on mobile data", settings.QualityBest, settings.QualitySaver, true, true},
	} {
		n.p.a.settings = testSettings(t, func(s *settings.Settings) {
			s.Surround, s.Quality = true, c.streaming
			s.SetOnMetered(c.onMetered)
		})
		set := n.p.a.settings.Get()
		n.p.a.metered.Store(c.metered)
		n.p.a.applyQuality(set)
		for range 2 { // found now, then found before
			for _, id := range []string{found, stereo, both} {
				want := ""
				if !c.aside || id == both {
					want = surroundStreamURL(id)
				}
				src, err := n.p.PrepareStream(context.Background(), ytTrack(id))
				if err != nil || src.SurroundURL != want {
					t.Errorf("%s, %s: 5.1 audio %q, %v; want %q", c.name, id, src.SurroundURL, err, want)
				}
			}
		}
		if got := n.p.a.knownSurround(found, true); got == c.aside {
			t.Errorf("%s: a cast device plays the 5.1 audio %v", c.name, got)
		}
		snap := waitAppCache(t, &System{a: n.p.a}, "the audio kept", func(s *stream.CacheSnapshot) bool { return s.Has(both) })
		for id, held := range map[string]bool{stereo: false, both: true} {
			want := stream.SurroundKey(id)
			if c.aside && !held {
				want = id
			}
			if _, got := n.p.a.trackCacheKeys(ytTrack(id), nil, snap, set); got != want {
				t.Errorf("%s: %s would play %q of the cache, want %q", c.name, id, got, want)
			}
		}
	}
}

// TestVideoSaverOnMetered gives a music video the smaller picture over a
// metered connection while the settings ask (#914), and the larger off it.
func TestVideoSaverOnMetered(t *testing.T) {
	set := settings.Default()
	set.SetOnMetered(settings.QualitySaver)
	for _, c := range []struct {
		metered bool
		width   int
	}{{true, 256}, {false, 640}} {
		a := videoApp(t, set)
		a.metered.Store(c.metered)
		src, err := (&Player{a}).Video(context.Background(), musicVideo, VideoAsk{Width: 630, Height: 354, Families: []string{"vp9"}})
		if err != nil || src.Width != c.width {
			t.Errorf("metered %v: %d × %d, %v; want %d wide", c.metered, src.Width, src.Height, err, c.width)
		}
	}
}

// TestOnMetered tells who follows the connection as it turns metered, once, and
// no more once they stop.
func TestOnMetered(t *testing.T) {
	a := newQuietApp(t, nil)
	told := 0
	stop := a.OnMetered(func() { told++ })
	for i, c := range []struct {
		metered bool
		told    int
	}{{false, 0}, {true, 1}, {true, 1}, {false, 2}} {
		if a.setMetered(c.metered); told != c.told || a.Metered() != c.metered {
			t.Errorf("%d: told %d times, not %d, metered %v", i, told, c.told, a.Metered())
		}
	}
	stop()
	if a.setMetered(true); told != 2 {
		t.Errorf("told %d times after it stopped", told)
	}
}
