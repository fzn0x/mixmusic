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
	// began is when its Soloist started, and hold, if set, holds each
	// restart until it closes.
	began time.Time
	hold  chan struct{}
	// pid is its Soloist's process ID.
	pid uint32
}

func (u *soloistUsed) Started() time.Time {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.began
}

func (u *soloistUsed) PID() uint32 { return u.pid }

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
	hold := u.hold
	u.mu.Unlock()
	if hold != nil {
		<-hold
	}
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
	used := &soloistUsed{f: f, began: time.Now()}
	was := soloistConnects
	soloistConnects = func(ctx context.Context, _ *App) (*soloist.Client, soloistUse, error) {
		c, err := soloist.Connect(ctx, f.Addr)
		return c, used, err
	}
	t.Cleanup(func() {
		soloistConnects = was
		<-a.soloistPlay.Stop()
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
	sounds, still, restores := soloistSounds, soloistStill, soloistRestores
	soloistSounds, soloistStill, soloistRestores = d, d, d
	t.Cleanup(func() { soloistSounds, soloistStill, soloistRestores = sounds, still, restores })
}

// shortenStill has Soloist's wait for a track that stands still take d, and
// that for one to start as ever.
func shortenStill(t *testing.T, d time.Duration) {
	t.Helper()
	still := soloistStill
	soloistStill = d
	t.Cleanup(func() { soloistStill = still })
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
	// Let go of, it pauses what it plays, and nothing is sent after.
	<-a.soloistPlay.Stop()
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Errorf("let go of as it played: %q", got)
	}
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
// listener's country, of another ID, as started, and tells it plays that
// track, by the track's own ID: Soloist may not tell its name at first.
func TestSoloistRelinked(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying("spotify:track:relinkedcopy0000000000"))
	d := soloistOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.State(context.Background()); st == nil || st.Track.ID != soloistTrack.ID || !st.Playing {
		t.Errorf("state %+v", st)
	}
}

// TestSoloistGoesOn pauses Soloist as it goes on by itself, past the track it
// was told to play, to the next of its album, and tells it plays nothing of
// the player's: the player goes on to its own next track.
func TestSoloistGoesOn(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d := soloistOf(t, a, f)
	ctx := context.Background()
	if err := d.Play(ctx, soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	f.Send(`{"type":"track_changed","item":{"uri":"spotify:track:nextofthealbum00000000","entity_type":"track","decorations":{"playback":{"duration_ms":180000}}}}`)
	deadline := time.Now().Add(5 * time.Second)
	for f.Names()[len(f.Names())-1] != "pause" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Fatalf("gone on by itself, it was sent %q", got)
	}
	if st, _ := d.State(ctx); st != nil {
		t.Errorf("gone on by itself, it plays %+v", st)
	}
	// The next the player plays there plays as ever.
	next := soloistTrack
	next.ID = media.ID(media.SourceSpotify, "3n3Ppam7vgaVa1iaRUc9Lp")
	if err := d.Play(ctx, next, 0); err != nil {
		t.Fatal(err)
	}
	if st, _ := d.State(ctx); st == nil || st.Track.ID != next.ID {
		t.Errorf("the next plays %+v", st)
	}
}

// TestSoloistResumedByItself pauses what Spotify resumes by itself on a
// Soloist that started for a track the player no longer played once it did.
func TestSoloistResumedByItself(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, _, release, asked := heldSoloist(t, a, f)
	ctx, cancel := context.WithCancel(context.Background())
	played := make(chan error, 1)
	go func() { played <- d.Play(ctx, soloistTrack, 0) }()
	<-asked
	cancel()
	if err := <-played; !errors.Is(err, context.Canceled) {
		t.Errorf("the track: %v", err)
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for a.soloistPlay.open() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	f.Send(`{"type":"playback_state","status":"playing","item":{"uri":"spotify:track:lastplayedonit00000000","entity_type":"track","decorations":{"playback":{"duration_ms":180000}}},` +
		`"position":{"position_ms":0,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":1.0}}`)
	for !slices.Contains(f.Names(), "pause") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.Names(); !slices.Equal(got, []string{"pause"}) {
		t.Errorf("it was sent %q", got)
	}
}

// TestSoloistQuits pauses what plays on Soloist as MixMusic quits, and lets
// go of it first: its end fails no track, which would start it again.
func TestSoloistQuits(t *testing.T) {
	a := fileApp(t, "")
	failed := soloistFailures(t)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d := soloistOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	a.stopSoloist()
	f.Drop() // as the manager ends it
	if got := f.Names(); got[len(got)-1] != "pause" {
		t.Errorf("as MixMusic quit, it was sent %q", got)
	}
	select {
	case why := <-failed:
		t.Errorf("its end failed the track: %v", why)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestPairSoloist waits for a Spotify app to sign Soloist in, keeps that it
// did, for the settings, and pauses the song the app then moves onto it. A
// Soloist that runs without an account is kept as signed out.
// TestPairSoloistEnded tells, of a Soloist that ends as it waits for a Spotify
// app, as it does when it can't sign in with what the app gave it, that it
// stopped before a Spotify app signed it in, not that it didn't start (#1965).
func TestPairSoloistEnded(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedOut}, nil)
	soloistOf(t, a, f)
	paired := make(chan error, 1)
	go func() { paired <- a.PairSoloist(context.Background()) }()
	time.Sleep(200 * time.Millisecond)
	f.Drop()
	select {
	case err := <-paired:
		if got := ErrorWords(err); got != locales.SoloistPairEnded() {
			t.Errorf("Soloist ended as it waited: %q, want %q", got, locales.SoloistPairEnded())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the wait goes on once Soloist ended")
	}
}

func TestPairSoloist(t *testing.T) {
	a := fileApp(t, "")
	was := soloistHushes
	soloistHushes = 300 * time.Millisecond
	t.Cleanup(func() { soloistHushes = was })
	f := soloisttest.New(t, []string{soloisttest.SignedOut}, nil)
	soloistOf(t, a, f)
	signed := func() bool {
		st, _ := a.soloistState().manager.Status()
		return st.SignedIn
	}
	paired := make(chan error, 1)
	go func() { paired <- a.PairSoloist(context.Background()) }()
	time.Sleep(200 * time.Millisecond)
	if signed() {
		t.Fatal("signed in before an app chose it")
	}
	f.Send(soloisttest.SignedIn)
	f.Send(`{"type":"playback_state","status":"playing","item":{"uri":"spotify:track:fromthephone0000000000","entity_type":"track","decorations":{"playback":{"duration_ms":180000}}},` +
		`"position":{"position_ms":5000,"timestamp_ms":` + strconv.FormatInt(time.Now().UnixMilli(), 10) + `,"speed":1.0}}`)
	if err := <-paired; err != nil {
		t.Fatal(err)
	}
	if !signed() {
		t.Error("not kept as signed in")
	}
	if got := f.Names(); !slices.Contains(got, "pause") {
		t.Errorf("what the app moved onto it: %q", got)
	}

	// Later, a Soloist long without an account is signed out.
	unpaired := soloisttest.New(t, []string{soloisttest.SignedOut}, nil)
	d, used := soloistUsedOf(t, a, unpaired)
	used.mu.Lock()
	used.began = time.Now().Add(-time.Hour)
	used.mu.Unlock()
	if err := d.Play(context.Background(), soloistTrack, 0); !errors.Is(err, errSoloistUnpaired) {
		t.Fatalf("unpaired: %v", err)
	}
	if signed() {
		t.Error("still kept as signed in")
	}
}

// heldSoloist has the test's Soloist, f, start only once the channel
// returned closes, and tells on started each time it's asked to.
func heldSoloist(t *testing.T, a *App, f *soloisttest.Fake) (d soloistDevice, used *soloistUsed, release chan struct{}, asked <-chan struct{}) {
	t.Helper()
	d, used = soloistUsedOf(t, a, f)
	release = make(chan struct{})
	ask := make(chan struct{}, 8)
	connects := soloistConnects
	soloistConnects = func(ctx context.Context, a *App) (*soloist.Client, soloistUse, error) {
		ask <- struct{}{}
		<-release
		return connects(ctx, a)
	}
	return d, used, release, ask
}

// TestSoloistOvertaken plays the last of two tracks the player started on a
// Soloist that was still starting: the first is overtaken, and never sent.
func TestSoloistOvertaken(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, _, release, asked := heldSoloist(t, a, f)
	ctx := context.Background()
	first := make(chan error, 1)
	go func() { first <- d.Play(ctx, soloistTrack, 0) }()
	<-asked
	next := soloistTrack
	next.ID = media.ID(media.SourceSpotify, "3n3Ppam7vgaVa1iaRUc9Lp")
	second := make(chan error, 1)
	go func() { second <- d.Play(ctx, next, 0) }()
	// Both wait for the one start.
	time.Sleep(100 * time.Millisecond)
	close(release)
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if err := <-first; !errors.Is(err, errSoloistOvertaken) {
		t.Errorf("the first: %v", err)
	}
	var plays []any
	for _, c := range f.Commands() {
		if c["command"] == "play" {
			plays = append(plays, c["uri"])
		}
	}
	if len(plays) != 1 || plays[0] != "spotify:track:3n3Ppam7vgaVa1iaRUc9Lp" {
		t.Errorf("played %v", plays)
	}
}

// TestSoloistStopWhileStarting lets go of a Soloist that still starts at
// once, and of that Soloist once it did: the track that waited for it is
// overtaken, and never sent.
func TestSoloistStopWhileStarting(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used, release, asked := heldSoloist(t, a, f)
	played := make(chan error, 1)
	go func() { played <- d.Play(context.Background(), soloistTrack, 0) }()
	<-asked
	began := time.Now()
	done := a.soloistPlay.Stop()
	if waited := time.Since(began); waited > 100*time.Millisecond {
		t.Errorf("Stop waited %v for Soloist to start", waited)
	}
	<-done
	close(release)
	if err := <-played; !errors.Is(err, errSoloistOvertaken) {
		t.Errorf("the track: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		used.mu.Lock()
		releases := used.releases
		used.mu.Unlock()
		if releases == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d releases", releases)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.Names(); len(got) != 0 {
		t.Errorf("it was sent %q", got)
	}
}

// TestSoloistStopAsItStarts lets go of Soloist as a track it was told to play
// still starts there: the track is overtaken at once, and Soloist pauses
// after its play, which would start it with nobody to pause it.
func TestSoloistStopAsItStarts(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		return []string{soloisttest.Result(cmd["command"].(string))} // it takes the play, and starts later
	})
	d := soloistOf(t, a, f)
	played := make(chan error, 1)
	go func() { played <- d.Play(context.Background(), soloistTrack, 0) }()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(f.Names(), "play") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	done := a.soloistPlay.Stop()
	select {
	case err := <-played:
		if !errors.Is(err, errSoloistOvertaken) {
			t.Errorf("the track: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the track still starts")
	}
	<-done
	if got := f.Names(); !slices.Equal(got, []string{"set_volume", "play", "pause"}) {
		t.Errorf("it was sent %q", got)
	}
}

// TestSoloistPlayAfterStop plays a track the player starts on Soloist just
// after MixMusic let go of it, while Soloist still started for the one
// before: on a Soloist started anew, with no pause of the one before after
// its play.
func TestSoloistPlayAfterStop(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, _, release, asked := heldSoloist(t, a, f)
	ctx := context.Background()
	first := make(chan error, 1)
	go func() { first <- d.Play(ctx, soloistTrack, 0) }()
	<-asked
	done := a.soloistPlay.Stop()
	second := make(chan error, 1)
	go func() { second <- d.Play(ctx, soloistTrack, 0) }()
	<-asked // its own start
	close(release)
	if err := <-second; err != nil {
		t.Fatalf("the track played after Stop: %v", err)
	}
	if err := <-first; !errors.Is(err, errSoloistOvertaken) {
		t.Errorf("the one before: %v", err)
	}
	<-done
	names := f.Names()
	last := slices.Index(names, "play")
	if last < 0 || slices.Contains(names[last:], "pause") {
		t.Errorf("it was sent %q", names)
	}
}

// TestSoloistResumedFirst takes the track the player asked for as it plays
// on Soloist after what Spotify resumed there as Soloist started, which
// moved first: it isn't paused, and tells it plays that track.
func TestSoloistResumedFirst(t *testing.T) {
	a := fileApp(t, "")
	var f *soloisttest.Fake
	sent := make(chan struct{})
	f = soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		uri, _ := cmd["uri"].(string)
		if cmd["command"] != "play" || uri == "" {
			return []string{soloisttest.Result(cmd["command"].(string))}
		}
		go func() {
			time.Sleep(300 * time.Millisecond)
			for _, m := range soloistPlaying("")(cmd)[1:] {
				f.Send(m)
			}
			close(sent)
		}()
		// What Spotify resumed, which moves first.
		resumed := "spotify:track:resumedbyspotify00000"
		return soloistPlaying(resumed)(map[string]any{"command": "play", "uri": resumed})
	})
	d := soloistOf(t, a, f)
	if err := d.Play(context.Background(), soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	<-sent
	asked := "spotify:track:2JRo0gjbX4GrCqBYdRohoo"
	deadline := time.Now().Add(5 * time.Second)
	for c := a.soloistPlay.open(); c != nil && c.State().URI != asked && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	// What follow did of it, it did in turn of the change.
	time.Sleep(100 * time.Millisecond)
	if got := f.Names(); slices.Contains(got, "pause") {
		t.Errorf("the track asked for was paused: %q", got)
	}
	if st, _ := d.State(context.Background()); st == nil || st.Track.ID != soloistTrack.ID {
		t.Errorf("it plays %+v", st)
	}
}

// TestSoloistOvertakenStartsNone starts no Soloist anew for a track that
// MixMusic let go of Soloist for as it restarted it after a failure.
func TestSoloistOvertakenStartsNone(t *testing.T) {
	a := fileApp(t, "")
	shorten(t, 300*time.Millisecond)
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, nil) // takes the play, never starts it
	d, used := soloistUsedOf(t, a, f)
	hold := make(chan struct{})
	used.mu.Lock()
	used.hold = hold
	used.mu.Unlock()
	var connects atomic.Int32
	inner := soloistConnects
	soloistConnects = func(ctx context.Context, a *App) (*soloist.Client, soloistUse, error) {
		connects.Add(1)
		return inner(ctx, a)
	}
	t.Cleanup(func() { soloistConnects = inner })
	played := make(chan error, 1)
	go func() { played <- d.Play(context.Background(), soloistTrack, 0) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, restarts := used.counts(); restarts == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-a.soloistPlay.Stop()
	close(hold)
	if err := <-played; !errors.Is(err, errSoloistOvertaken) {
		t.Errorf("the track: %v", err)
	}
	if n := connects.Load(); n != 1 {
		t.Errorf("Soloist was connected to %d times", n)
	}
}

// TestSoloistStopPausesFirst pauses Soloist, let go of as a track's play
// waited for its answer, before the next track's play, which waits for it.
func TestSoloistStopPausesFirst(t *testing.T) {
	a := fileApp(t, "")
	answer := make(chan struct{})
	var plays atomic.Int32
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		if uri, _ := cmd["uri"].(string); cmd["command"] == "play" && uri != "" && plays.Add(1) == 1 {
			<-answer // its answer comes late
			return []string{soloisttest.Result("play")}
		}
		return soloistPlaying("")(cmd)
	})
	d := soloistOf(t, a, f)
	ctx := context.Background()
	first := make(chan error, 1)
	go func() { first <- d.Play(ctx, soloistTrack, 0) }()
	deadline := time.Now().Add(5 * time.Second)
	for plays.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	began := time.Now()
	done := a.soloistPlay.Stop()
	if waited := time.Since(began); waited > 100*time.Millisecond {
		t.Errorf("Stop waited %v", waited)
	}
	second := make(chan error, 1)
	go func() { second <- d.Play(ctx, soloistTrack, 0) }()
	time.Sleep(100 * time.Millisecond)
	close(answer)
	if err := <-first; !errors.Is(err, errSoloistOvertaken) {
		t.Errorf("the first: %v", err)
	}
	<-done
	if err := <-second; err != nil {
		t.Fatalf("the second: %v", err)
	}
	names := f.Names()
	var order []string
	for _, n := range names {
		if n == "play" || n == "pause" {
			order = append(order, n)
		}
	}
	if !slices.Equal(order, []string{"play", "pause", "play"}) {
		t.Errorf("it was sent %q", names)
	}
}

// TestSoloistUnpairedAtOnce tells at once that a track doesn't play on a
// Soloist that ran long without an account: nobody chose it in a Spotify app.
func TestSoloistUnpairedAtOnce(t *testing.T) {
	a := fileApp(t, "")
	f := soloisttest.New(t, []string{soloisttest.SignedOut}, nil)
	d, used := soloistUsedOf(t, a, f)
	used.mu.Lock()
	used.began = time.Now().Add(-time.Hour)
	used.mu.Unlock()
	began := time.Now()
	if err := d.Play(context.Background(), soloistTrack, 0); !errors.Is(err, errSoloistUnpaired) {
		t.Errorf("unpaired: %v", err)
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("it took %v to tell", took)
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
	shorten(t, time.Second)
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
// times again as it's asked again, and in words of its own where Soloist
// refused it. Refused for want of a sign-in, or without Soloist set up, it
// isn't started again.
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

	// Soloist's own words of a play it refused reach nobody as they are.
	erring := soloisttest.New(t, []string{soloisttest.SignedIn}, func(cmd map[string]any) []string {
		if cmd["command"] == "play" {
			return []string{`{"type":"error","message":"playback failed"}`}
		}
		return []string{soloisttest.Result(cmd["command"].(string))}
	})
	d, _ = soloistUsedOf(t, a, erring)
	if err := d.Play(context.Background(), soloistTrack, 0); ErrorWords(err) != locales.SoloistDidntStart() {
		t.Errorf("refused thrice: %v (%q)", err, ErrorWords(err))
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
	shortenStill(t, 200*time.Millisecond)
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
	soloistLetGo = 600 * time.Millisecond
	t.Cleanup(func() { soloistLetGo = saved })
	f := soloisttest.New(t, []string{soloisttest.SignedIn}, soloistPlaying(""))
	d, used := soloistUsedOf(t, a, f)
	ctx := context.Background()
	if err := d.Play(ctx, soloistTrack, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if a.soloistPlay.open() == nil {
		t.Fatal("let go of as it plays")
	}
	f.Send(`{"type":"playback_changed","status":"paused"}`)
	for range 30 {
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
