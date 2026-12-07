package app

import (
	"context"
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/stream"
)

// TestSaverOnMetered streams at data saver's quality over a metered
// connection while the settings ask (#914), and at the best again off it;
// without the setting, a metered connection changes nothing, and data
// saver chosen stays.
func TestSaverOnMetered(t *testing.T) {
	a := newQuietApp(t, nil)
	set := func(q settings.Quality, onMetered bool) {
		t.Helper()
		if err := a.settings.Update(func(s *settings.Settings) error {
			s.Quality, s.SaverOnMetered = q, onMetered
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		a.apply(a.settings.Get())
	}
	for _, c := range []struct {
		quality   settings.Quality
		onMetered bool
		metered   bool
		want      stream.Quality
	}{
		{settings.QualityBest, true, true, stream.QualitySaver},
		{settings.QualityBest, true, false, stream.QualityBest},
		{settings.QualityBest, false, true, stream.QualityBest},
		{settings.QualitySaver, false, false, stream.QualitySaver},
		{settings.QualitySaver, true, true, stream.QualitySaver},
	} {
		set(c.quality, c.onMetered)
		a.setMetered(c.metered)
		if got := a.resolver.Quality(); got != c.want {
			t.Errorf("quality %s, on metered %v, metered %v: the streams are %s, want %s", c.quality, c.onMetered, c.metered, got, c.want)
		}
	}
	// The connection turning metered as it plays, and back.
	set(settings.QualityBest, true)
	a.setMetered(false)
	a.setMetered(true)
	if got := a.resolver.Quality(); got != stream.QualitySaver {
		t.Errorf("turning metered, the streams are %s", got)
	}
	a.setMetered(false)
	if got := a.resolver.Quality(); got != stream.QualityBest {
		t.Errorf("off the metered connection, the streams are %s", got)
	}
	// The setting turned on while the connection is metered already.
	set(settings.QualityBest, false)
	a.setMetered(true)
	set(settings.QualityBest, true)
	if got := a.resolver.Quality(); got != stream.QualitySaver {
		t.Errorf("turned on over a metered connection, the streams are %s", got)
	}
}

// TestVideoSaverOnMetered gives a music video the smaller picture over a
// metered connection while the settings ask (#914), and the larger off it.
func TestVideoSaverOnMetered(t *testing.T) {
	set := settings.Default()
	set.SaverOnMetered = true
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
