package app

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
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
	d, _ := soloistUsedOf(t, a, f)
	return d
}

// soloistUsed counts what the device did with its uses of a Soloist of the
// tests: a restart ends its connections, as Soloist ending does.
type soloistUsed struct {
	f                          *soloisttest.Fake
	mu                         sync.Mutex
	played, restarts, releases int
}

func (u *soloistUsed) Release() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.releases++
}

func (u *soloistUsed) Played() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.played++
}

func (u *soloistUsed) Restart() {
	u.mu.Lock()
	u.restarts++
	u.mu.Unlock()
	u.f.Drop()
}

// counts returns how many times a track played, and Soloist restarted.
func (u *soloistUsed) counts() (played, restarts int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.played, u.restarts
}

// soloistUsedOf is soloistOf, with what the device did with Soloist.
func soloistUsedOf(t *testing.T, a *App, f *soloisttest.Fake) (soloistDevice, *soloistUsed) {
	t.Helper()
	used := &soloistUsed{f: f}
	was := soloistConnects
	soloistConnects = func(ctx context.Context, _ *App) (*soloist.Client, soloistUse, error) {
		c, err := soloist.Connect(ctx, f.Addr)
		return c, used, err
	}
	t.Cleanup(func() {
		soloistConnects = was
		a.soloistPlay.Stop()
	})
	return soloistDevice{&a.soloistPlay}, used
}

// soloistFailures has the player's HereFailed heard by the test, on the
// channel returned.
func soloistFailures(t *testing.T) <-chan error {
	t.Helper()
	failed := make(chan error, 8)
	was := soloistHereFailed
	soloistHereFailed = func(_ *App, why error) { failed <- why }
	t.Cleanup(func() { soloistHereFailed = was })
	return failed
}

// shorten has Soloist's waits take d.
func shorten(t *testing.T, d time.Duration) {
	t.Helper()
	sounds, restores := soloistSounds, soloistRestores
	soloistSounds, soloistRestores = d, d
	t.Cleanup(func() { soloistSounds, soloistRestores = sounds, restores })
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

// TestSoloistEpisode plays a podcast's episode on Soloist by its own URI.
func TestSoloistEpisode(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d := soloistOf(t, a, f)
	episode := media.Track{ID: media.ID(media.SourceSpotify, "512ojhOuo1ktJprKbVcKyQ"), Source: media.SourceSpotify, Title: "Episode", Episode: &media.Episode{}}
	if err := d.Play(context.Background(), episode, 0); err != nil {
		t.Fatal(err)
	}
	if cmds := f.Commands(); len(cmds) < 2 || cmds[1]["uri"] != "spotify:episode:512ojhOuo1ktJprKbVcKyQ" {
		t.Errorf("commands %v", cmds)
	}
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

// TestSoloistSignsInAgain plays on a Soloist just started, which tells it has
// no account until it signed in again with the one it keeps.
func TestSoloistSignsInAgain(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedOut}, soloistPlaying(""))
	d := soloistOf(t, a, f)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(300 * time.Millisecond):
				f.Send(soloisttest.SignedIn)
			}
		}
	}()
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	if got := f.Names(); !slices.Equal(got, []string{"set_volume", "play"}) {
		t.Errorf("commands %q", got)
	}
}

// TestSoloistRefuses tells why a track doesn't play on Soloist: nobody chose
// it in a Spotify app yet, and it didn't start the track.
func TestSoloistRefuses(t *testing.T) {
	shorten(t, 300*time.Millisecond)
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

	silent := soloisttest.New(t, []string{soloisttest.SignedIn}, nil)
	d = soloistOf(t, a, silent)
	if err := d.Play(context.Background(), soloistTrack, 0); err == nil || ErrorWords(err) != locales.SoloistDidntStart() {
		t.Errorf("not started: %v (%q)", err, ErrorWords(err))
	}
}

// standing answers Soloist's play of a track as a Soloist that takes it, says
// it plays it, but doesn't move.
func standing(cmd map[string]any) []string {
	name := cmd["command"].(string)
	if name != "play" || cmd["uri"] == nil {
		return []string{soloisttest.Result(name)}
	}
	return []string{soloisttest.Result(name),
		`{"type":"track_changed","item":{"uri":"` + cmd["uri"].(string) + `","entity_type":"track"}}`,
		`{"type":"playback_changed","status":"playing"}`,
		`{"type":"position_sync","position":{"position_ms":0,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":0.0}}`}
}

// soloistPlays counts Soloist's plays of a track.
func soloistPlays(f *soloisttest.Fake) int {
	n := 0
	for _, c := range f.Commands() {
		if c["command"] == "play" && c["uri"] != nil {
			n++
		}
	}
	return n
}

// TestSoloistTriesAgain starts a track Soloist didn't start, or that stood
// still, again on a Soloist started anew, and plays it the third time.
func TestSoloistTriesAgain(t *testing.T) {
	a := fileApp(t, "")
	shorten(t, 300*time.Millisecond)
	var n atomic.Int32
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		if cmd["command"] != "play" || cmd["uri"] == nil {
			return []string{soloisttest.Result(cmd["command"].(string))}
		}
		switch n.Add(1) {
		case 1:
			return []string{soloisttest.Result("play")}
		case 2:
			return standing(cmd)
		}
		return soloistPlaying("")(cmd)
	})
	d, used := soloistUsedOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	if played, restarts := used.counts(); soloistPlays(f) != 3 || restarts != 2 || played != 1 {
		t.Errorf("%d plays, %d restarts, played %d times", soloistPlays(f), restarts, played)
	}
}

// TestSoloistGivesUp tells why a track didn't play, once Soloist failed to
// start it three times, without starting it a fourth, and starts it three
// times again as it's asked again. Refused for want of a sign-in, or
// without Soloist set up, it isn't started again.
func TestSoloistGivesUp(t *testing.T) {
	a := fileApp(t, "")
	shorten(t, 200*time.Millisecond)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, standing)
	d, used := soloistUsedOf(t, a, f)
	err := d.Play(context.Background(), soloistTrack, 0)
	if ErrorWords(err) != locales.SoloistDidntStart() {
		t.Errorf("gave up with %v (%q)", err, ErrorWords(err))
	}
	if played, restarts := used.counts(); soloistPlays(f) != soloistTries || restarts != soloistTries || played != 0 {
		t.Errorf("%d plays, %d restarts, played %d times", soloistPlays(f), restarts, played)
	}
	if err := d.Play(context.Background(), soloistTrack, 0); err == nil || soloistPlays(f) != 2*soloistTries {
		t.Errorf("asked again: %v, %d plays", err, soloistPlays(f))
	}
	a.soloistPlay.Stop()

	refusing := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		return []string{`{"type":"error","message":"command requires authentication"}`}
	})
	d, used = soloistUsedOf(t, a, refusing)
	err = d.Play(context.Background(), soloistTrack, 0)
	if !errors.Is(err, errSoloistUnpaired) || ErrorWords(err) != locales.SoloistPairFirst() {
		t.Errorf("refused: %v (%q)", err, ErrorWords(err))
	}
	if _, restarts := used.counts(); restarts != 0 || len(refusing.Commands()) != 1 {
		t.Errorf("refused, %d restarts, commands %q", restarts, refusing.Names())
	}
	a.soloistPlay.Stop()

	for _, missing := range []error{soloist.ErrNotInstalled, soloist.ErrNoKey} {
		soloistConnects = func(context.Context, *App) (*soloist.Client, soloistUse, error) { return nil, nil, missing }
		if err := d.Play(context.Background(), soloistTrack, 0); !errors.Is(err, missing) || ErrorWords(err) != locales.SoloistSetUpFirst() {
			t.Errorf("%v: %v (%q)", missing, err, ErrorWords(err))
		}
	}
}

// TestSoloistStandsStill has the player play a track again where Soloist
// stood still on it, or ended, twice, and from YouTube Music the third
// time, with why. A Soloist MixMusic let go of fails nothing.
func TestSoloistStandsStill(t *testing.T) {
	a := fileApp(t, "")
	shorten(t, 200*time.Millisecond)
	failed := soloistFailures(t)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used := soloistUsedOf(t, a, f)
	heard := func(what string) error {
		t.Helper()
		select {
		case why := <-failed:
			return why
		case <-time.After(5 * time.Second):
			t.Fatalf("the player didn't hear %s", what)
		}
		return nil
	}
	for i := range 3 {
		if err := d.Play(context.Background(), soloistTrack, time.Minute); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			f.Drop() // it ended as it played
		} else {
			f.Send(`{"type":"position_sync","position":{"position_ms":61000,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":0.0}}`)
		}
		why := heard("a failure")
		switch {
		case i < 2 && why != nil:
			t.Errorf("failure %d: %v, rather than to play it again", i+1, why)
		case i == 2 && ErrorWords(why) != locales.SoloistStopped():
			t.Errorf("the last failure: %v (%q)", why, ErrorWords(why))
		}
	}
	if _, restarts := used.counts(); restarts != 3 {
		t.Errorf("%d restarts", restarts)
	}
	// Paused, it stands still as it should; let go of, it ends as it should.
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	f.Send(`{"type":"playback_changed","status":"paused"}`)
	f.Send(`{"type":"position_sync","position":{"position_ms":1000,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":0.0}}`)
	time.Sleep(400 * time.Millisecond)
	a.soloistPlay.Stop()
	time.Sleep(100 * time.Millisecond)
	select {
	case why := <-failed:
		t.Errorf("a pause or a Stop failed the track: %v", why)
	default:
	}
}

// TestSoloistLetsGo keeps Soloist while a track plays there, or is paused
// there as the player asks it what it plays, and lets go of it once the
// player used it no more for a while.
func TestSoloistLetsGo(t *testing.T) {
	a := fileApp(t, "")
	saved := soloistLetGo
	soloistLetGo = 200 * time.Millisecond
	t.Cleanup(func() { soloistLetGo = saved })
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used := soloistUsedOf(t, a, f)
	ctx := context.Background()
	if err := d.Play(ctx, soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if a.soloistPlay.open() == nil {
		t.Fatal("let go of as it plays")
	}
	f.Send(`{"type":"playback_changed","status":"paused"}`)
	for range 10 {
		if _, err := d.State(ctx); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if a.soloistPlay.open() == nil {
		t.Fatal("let go of as the player asks it")
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.soloistPlay.open() != nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	used.mu.Lock()
	releases := used.releases
	used.mu.Unlock()
	if a.soloistPlay.open() != nil || releases != 1 {
		t.Errorf("unused, it's kept: %d releases", releases)
	}
}
