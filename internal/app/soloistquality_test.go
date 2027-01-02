package app

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/player/playertest"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/soloist/soloisttest"
)

// unsavedServices are the app's, but for keeping the queue, which a test's
// app has no file for.
type unsavedServices struct{ playerServices }

func (unsavedServices) SaveQueue(player.Saved)        {}
func (unsavedServices) SaveQueues(player.SavedQueues) {}

// soloistSnapshot is Soloist's playback_state of soloistTrack playing, in
// the tier it names, with the bits of its source when bits isn't 0.
func soloistSnapshot(tier string, bits int) string {
	quality := `{"tier":"` + tier + `"}`
	if bits > 0 {
		quality = `{"tier":"` + tier + `","source_bit_depth":` + strconv.Itoa(bits) + `}`
	}
	return `{"type":"playback_state","status":"playing","audio_quality":` + quality + `,` +
		`"item":{"uri":"spotify:track:2JRo0gjbX4GrCqBYdRohoo","entity_type":"track","decorations":{"identity":{"name":"Song"},"playback":{"duration_ms":200000}}},` +
		`"position":{"position_ms":1000,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":1.0},"is_active":true}`
}

// TestSoloistTellsItsQuality has the quality of a Spotify track that plays on
// Spotify Soloist be the one Soloist tells, and change as it does, as when the
// listener turns Lossless on for MixMusic in a Spotify app, telling who
// watches it; Track info of the track says the same (#1951).
func TestSoloistTellsItsQuality(t *testing.T) {
	if !soloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	a := fileApp(t, "")
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.SpotifyOn, s.SpotifyPlayback = true, settings.SpotifyPlaybackSoloist
	}); err != nil {
		t.Fatal(err)
	}
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	soloistOf(t, a, f)
	p := player.New(unsavedServices{playerServices{a}}, playertest.Stream{}, connectDevice{a}, player.Saved{})
	p.SpotifyHere(ownSpotify{a})
	a.goPlayer.Store(p)
	a.FollowQuality(p)
	t.Cleanup(func() {
		<-a.soloistPlay.Stop()
		p.Close()
		p.Flush()
	})
	pl := &Player{a}
	var changes atomic.Int32
	was := soloistHeardChanged
	soloistHeardChanged = func(a *App) {
		changes.Add(1)
		was(a)
	}
	t.Cleanup(func() { soloistHeardChanged = was })
	var told atomic.Int32
	stop := pl.WatchQuality(func() { told.Add(1) })
	defer stop()

	want := func(what, short, long string) {
		t.Helper()
		var got string
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			q, of := pl.NowQuality()
			got = strconv.Quote(q.Short()) + ", " + strconv.Quote(q.Long()) + " of " + of
			if of == soloistTrack.ID && q.Short() == short && q.Long() == long {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %s, want %q, %q", what, got, short, long)
			}
		}
	}
	p.PlayTracks([]media.Track{soloistTrack}, 0)
	want("before Soloist tells its quality", "Spotify", "Spotify tells MixMusic nothing of its audio")
	if src := p.State().Source; src == nil || src.Mode != player.ModeSpotify {
		t.Fatalf("the track plays from %+v, not Soloist", src)
	}

	f.Send(soloistSnapshot("high", 16))
	want("as Soloist tells it", "High", "High")
	before := told.Load()
	f.Send(soloistSnapshot("lossless", 24))
	want("once Lossless is on", "Lossless", "Lossless, 24-bit")
	if told.Load() == before {
		t.Error("the change wasn't told")
	}
	// Each at once, not at the player's next look at Soloist.
	if n := changes.Load(); n != 2 {
		t.Errorf("the quality was worked out again %d times as Soloist told another, want 2", n)
	}
	info, err := a.trackInfo(context.Background(), soloistTrack, p.State().Source, sizedTrackFile)
	if err != nil || info.Plays != PlaysSpotify || info.Heard != (SpotifyHeard{Tier: TierLossless, BitDepth: 24}) {
		t.Errorf("Track info: %+v, %v", info, err)
	}
	// Another track of Spotify, which doesn't play, isn't told as the one that
	// does.
	other := media.Track{ID: media.ID(media.SourceSpotify, "other"), Source: media.SourceSpotify, Title: "Other"}
	if info, err := a.trackInfo(context.Background(), other, nil, sizedTrackFile); err != nil || info.Heard != (SpotifyHeard{}) {
		t.Errorf("Track info of a track that doesn't play: %+v, %v", info.Heard, err)
	}
}
