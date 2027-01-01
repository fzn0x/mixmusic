package app

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/soloist"
	"github.com/fzn0x/mixmusic/internal/soloist/soloisttest"
	"github.com/fzn0x/mixmusic/internal/volume"
	"github.com/fzn0x/mixmusic/locales"
)

// soloistOf has a's Soloist be f, a Soloist of the test, and returns its
// device.
func soloistOf(t *testing.T, a *App, f *soloisttest.Fake) soloistDevice {
	t.Helper()
	was := soloistConnects
	soloistConnects = func(ctx context.Context, _ *App) (*soloist.Client, func(), error) {
		c, err := soloist.Connect(ctx, f.Addr)
		return c, func() {}, err
	}
	t.Cleanup(func() {
		soloistConnects = was
		a.soloistPlay.Stop()
	})
	return soloistDevice{&a.soloistPlay}
}

// soloistPlaying answers Soloist's play of a track as Soloist does: taken, the track
// it plays, then that it plays; plays, if set, is the URI it plays instead,
// as Spotify's copy for the listener's country.
func soloistPlaying(plays string) func(cmd map[string]any) []string {
	return func(cmd map[string]any) []string {
		name := cmd["command"].(string)
		uri, _ := cmd["uri"].(string)
		if name != "play" || uri == "" {
			return []string{soloisttest.Result(name)}
		}
		if plays != "" {
			uri = plays
		}
		return []string{soloisttest.Result(name),
			`{"type":"track_changed","item":{"uri":"` + uri + `","entity_type":"track","decorations":{"identity":{"name":"Song"},"playback":{"duration_ms":200000}}}}`,
			`{"type":"playback_changed","status":"playing"}`,
			`{"type":"position_sync","position":{"position_ms":0,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":1.0}}`}
	}
}

var soloistTrack = media.Track{ID: media.ID(media.SourceSpotify, "2JRo0gjbX4GrCqBYdRohoo"), Source: media.SourceSpotify, Title: "Song", DurationMs: 200000}

// TestSoloistPlays plays a Spotify track on Soloist from where it was, at the
// player's volume on MixMusic's curve, follows what Soloist tells it plays,
// and sends it the player's commands.
func TestSoloistPlays(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d := soloistOf(t, a, f)
	ctx := context.Background()
	if err := d.Play(ctx, soloistTrack, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	cmds := f.Commands()
	if got := f.Names(); !slices.Equal(got, []string{"set_volume", "play", "seek"}) {
		t.Fatalf("commands %q", got)
	}
	if cmds[1]["uri"] != "spotify:track:2JRo0gjbX4GrCqBYdRohoo" || cmds[2]["position_ms"] != float64(30000) {
		t.Errorf("play %v, seek %v", cmds[1], cmds[2])
	}
	// The player's volume at first, on the settings' curve.
	want := int(math.Round(a.settings.Get().VolumeCurve.Gain(volume.Of(0.8)) * 100))
	if cmds[0]["volume"] != float64(want) {
		t.Errorf("the volume %v, want %d", cmds[0]["volume"], want)
	}
	st, err := d.State(ctx)
	if err != nil || st == nil || st.Track == nil || st.Track.ID != soloistTrack.ID || !st.Playing || st.Track.DurationMs != 200000 {
		t.Fatalf("state %+v, %v", st, err)
	}
	for _, c := range []struct {
		do   func() error
		want map[string]any
	}{
		{func() error { return d.Pause(ctx) }, map[string]any{"command": "pause"}},
		{func() error { return d.Resume(ctx) }, map[string]any{"command": "play"}},
		{func() error { return d.Seek(ctx, 90*time.Second) }, map[string]any{"command": "seek", "position_ms": float64(90000)}},
		{func() error { return d.SetVolume(ctx, 0.5) }, map[string]any{"command": "set_volume", "volume": float64(int(math.Round(a.settings.Get().VolumeCurve.Gain(0.5) * 100)))}},
	} {
		if err := c.do(); err != nil {
			t.Fatal(err)
		}
		got := f.Commands()[len(f.Commands())-1]
		delete(got, "type")
		if !equalMaps(got, c.want) {
			t.Errorf("sent %v, want %v", got, c.want)
		}
	}
	// Once let go, nothing is sent.
	a.soloistPlay.Stop()
	n := len(f.Commands())
	if err := d.Pause(ctx); err != nil || len(f.Commands()) != n {
		t.Errorf("a pause once let go: %v, %d commands", err, len(f.Commands())-n)
	}
	if st, _ := d.State(ctx); st != nil {
		t.Errorf("a state once let go: %+v", st)
	}
}

func equalMaps(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// TestSoloistRelinked takes a track Soloist plays in its copy for the
// listener's country, of another ID, as started: the player knows it by more
// than its ID.
func TestSoloistRelinked(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying("spotify:track:relinkedcopy0000000000"))
	d := soloistOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.State(context.Background()); st == nil || st.Track.ID != media.ID(media.SourceSpotify, "relinkedcopy0000000000") {
		t.Errorf("state %+v", st)
	}
}

// TestSoloistRefuses tells why a track doesn't play on Soloist: nobody chose
// it in a Spotify app yet, and it didn't start the track.
func TestSoloistRefuses(t *testing.T) {
	a := fileApp(t, "")
	unpaired := soloisttest.New(t, []string{soloisttest.SignedOut}, nil)
	d := soloistOf(t, a, unpaired)
	err := d.Play(context.Background(), soloistTrack, 0)
	if !errors.Is(err, errSoloistUnpaired) || ErrorWords(err) != locales.SoloistPairFirst() {
		t.Errorf("unpaired: %v (%q)", err, ErrorWords(err))
	}
	if got := unpaired.Names(); len(got) != 0 {
		t.Errorf("unpaired, it sent %q", got)
	}
	a.soloistPlay.Stop()

	saved := soloistSounds
	soloistSounds = 300 * time.Millisecond
	t.Cleanup(func() { soloistSounds = saved })
	silent := soloisttest.New(t, []string{soloisttest.SignedIn}, nil)
	d = soloistOf(t, a, silent)
	if err := d.Play(context.Background(), soloistTrack, 0); err == nil || ErrorWords(err) != locales.SoloistDidntStart() {
		t.Errorf("not started: %v (%q)", err, ErrorWords(err))
	}
}
