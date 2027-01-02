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

// soloistQualityTest is an app whose Spotify tracks play on f, a Soloist of
// the tests, through p, a player as the app's, whose quality it follows.
func soloistQualityTest(t *testing.T) (a *App, f *soloisttest.Fake, p *player.Player) {
	t.Helper()
	if !soloistRunsHere() {
		t.Skip("Spotify has no Soloist for this computer")
	}
	a = fileApp(t, "")
	if _, err := (&Preferences{a}).Update(func(s *settings.Settings) {
		s.SpotifyOn, s.SpotifyPlayback = true, settings.SpotifyPlaybackSoloist
	}); err != nil {
		t.Fatal(err)
	}
	f = soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	soloistOf(t, a, f)
	p = player.New(unsavedServices{playerServices{a}}, playertest.Stream{}, connectDevice{a}, player.Saved{})
	p.SpotifyHere(ownSpotify{a})
	a.goPlayer.Store(p)
	a.FollowQuality(p)
	t.Cleanup(func() {
		<-a.soloistPlay.Stop()
		p.Close()
		p.Flush()
	})
	return a, f, p
}

// nowQualityIs waits for the quality of the track of id, as the app keeps it
// once worked out, to be short and long.
func nowQualityIs(t *testing.T, a *App, what, id, short, long string) {
	t.Helper()
	pl, n := &Player{a}, &a.nowQuality
	var got string
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		n.mu.Lock()
		finding := n.finding
		n.mu.Unlock()
		q, of := pl.NowQuality()
		got = strconv.Quote(q.Short()) + ", " + strconv.Quote(q.Long()) + " of " + of
		if !finding && of == id && q.Short() == short && q.Long() == long {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %s, want %q, %q", what, got, short, long)
		}
	}
}

// TestSoloistTellsItsQuality has the quality of a Spotify track that plays on
// Spotify Soloist be the one Soloist tells, and change as it does, as when the
// listener turns Lossless on for MixMusic in a Spotify app, telling who
// watches it, each change worked out again as Soloist tells it; Track info of
// the track says the same (#1951).
func TestSoloistTellsItsQuality(t *testing.T) {
	a, f, p := soloistQualityTest(t)
	pl := &Player{a}
	var changes atomic.Int32
	was := soloistHeardChanged
	soloistHeardChanged = func(a *App) {
		changes.Add(1)
		was(a)
	}
	t.Cleanup(func() { soloistHeardChanged = was })
	var watched atomic.Int32
	stop := pl.WatchQuality(func() { watched.Add(1) })
	defer stop()

	want := func(what, short, long string) {
		t.Helper()
		nowQualityIs(t, a, what, soloistTrack.ID, short, long)
	}
	// told waits for follow to have the quality worked out again, as Soloist
	// told another, since changes was 0.
	told := func(what string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); changes.Load() == 0; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: not worked out again as Soloist told it", what)
			}
		}
	}
	p.PlayTracks([]media.Track{soloistTrack}, 0)
	want("before Soloist tells its quality", "Spotify", "Spotify tells MixMusic nothing of its audio")
	if src := p.State().Source; src == nil || src.Mode != player.ModeSpotify {
		t.Fatalf("the track plays from %+v, not Soloist", src)
	}

	changes.Store(0)
	f.Send(soloistSnapshot("high", 16))
	told("as Soloist tells it")
	want("as Soloist tells it", "High", "High")
	before := watched.Load()
	changes.Store(0)
	f.Send(soloistSnapshot("lossless", 24))
	told("once Lossless is on")
	want("once Lossless is on", "Lossless", "Lossless, 24-bit")
	if watched.Load() == before {
		t.Error("the change wasn't told")
	}
	info, err := a.trackInfo(context.Background(), soloistTrack, p.State().Source, sizedTrackFile)
	if err != nil || info.Plays != PlaysSpotify || info.Heard != (SpotifyHeard{Tier: TierLossless, BitDepth: 24}) {
		t.Errorf("Track info: %+v, %v", info, err)
	}
	// Another track of Spotify isn't told as the one Soloist plays, with the
	// source of what plays too.
	other := media.Track{ID: media.ID(media.SourceSpotify, "other"), Source: media.SourceSpotify, Title: "Other"}
	if info, err := a.trackInfo(context.Background(), other, p.State().Source, sizedTrackFile); err != nil || info.Heard != (SpotifyHeard{}) {
		t.Errorf("Track info of a track Soloist doesn't play: %+v, %v", info.Heard, err)
	}
}

// TestSoloistQualityOfTheTrackOnly tells no quality of a Spotify track the
// player loaded paused, which Soloist wasn't told to play, as a queue held
// aside and taken up again loads it, though Soloist still tells the one it
// played (#1951).
func TestSoloistQualityOfTheTrackOnly(t *testing.T) {
	a, f, p := soloistQualityTest(t)
	other := media.Track{ID: media.ID(media.SourceSpotify, "0000000000000000000000"), Source: media.SourceSpotify, Title: "Other", DurationMs: 180000}
	p.PlayTracks([]media.Track{soloistTrack, other}, 0)
	// Once Soloist plays it, connected: before, no one hears what it tells.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if st, _ := (ownSpotify{a}).State(context.Background()); st != nil && st.Track != nil && st.Track.ID == soloistTrack.ID {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Soloist doesn't play the first track")
		}
	}
	f.Send(soloistSnapshot("lossless", 24))
	nowQualityIs(t, a, "the track Soloist plays", soloistTrack.ID, "Lossless", "Lossless, 24-bit")

	p.Return(p.State().Queue[1].UID, 0, false)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		st := p.State()
		if cur, ok := st.Current(); ok && cur.Track.ID == other.ID && st.Source != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the other track isn't loaded: %+v", p.State().Source)
		}
	}
	// A word of the player has the quality worked out again.
	p.SetVolume(0.5)
	nowQualityIs(t, a, "the track loaded paused", other.ID, "Spotify", "Spotify tells MixMusic nothing of its audio")
	if info, err := a.trackInfo(context.Background(), other, p.State().Source, sizedTrackFile); err != nil || info.Heard != (SpotifyHeard{}) {
		t.Errorf("Track info of the track loaded paused: %+v, %v", info.Heard, err)
	}
}
