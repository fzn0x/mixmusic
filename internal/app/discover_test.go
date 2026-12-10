package app

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/affinity"
	"github.com/fzn0x/mixmusic/internal/discover"
	"github.com/fzn0x/mixmusic/internal/match"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// discoverFixture is an app whose services answer from a script, and the
// counts of what was asked.
type discoverFixture struct {
	a        *App
	passes   atomic.Int32
	finds    atomic.Int32
	names    atomic.Value
	explicit map[string]bool
}

func newDiscoverFixture(t *testing.T, recs []discover.Recording) *discoverFixture {
	t.Helper()
	nothing := func(w http.ResponseWriter, r *http.Request) {}
	return scriptDiscovery(t, dislikeApp(t, nothing, nothing), recs)
}

// scriptDiscovery has the services of a answer from a script: recs are
// what ListenBrainz gives, and YouTube Music's search finds each of them.
func scriptDiscovery(t *testing.T, a *App, recs []discover.Recording) *discoverFixture {
	t.Helper()
	f := &discoverFixture{a: a, explicit: map[string]bool{}}
	if a.matcher == nil {
		a.matcher = match.New(a.youtube, nil)
	}
	b := &f.a.discovery
	b.now = time.Now
	b.artists = func() []string { return []string{"Ann", "Bo"} }
	b.pass = func(ctx context.Context, names []string) ([]discover.Recording, error) {
		f.passes.Add(1)
		f.names.Store(names)
		return recs, nil
	}
	b.find = func(ctx context.Context, want media.Track) (match.Found, error) {
		f.finds.Add(1)
		tr := media.Track{ID: "yt:" + want.Title, Source: media.SourceYouTube, Title: want.Title, Artists: want.Artists,
			DurationMs: want.DurationMs, Explicit: f.explicit[want.Title]}
		if want.Title == "Nowhere" {
			return match.Found{}, nil
		}
		if want.Title == "Maybe" {
			return match.Found{Track: tr, Verdict: match.ToCheck}, nil
		}
		return match.Found{Track: tr, Verdict: match.Sure}, nil
	}
	t.Cleanup(f.a.stopDiscovery)
	return f
}

func (f *discoverFixture) turnOn(t *testing.T, edit func(*settings.Settings)) {
	t.Helper()
	st := f.a.settings.Get()
	st.FindNewMusic = true
	if edit != nil {
		edit(&st)
	}
	if err := f.a.settings.Set(st); err != nil {
		t.Fatal(err)
	}
}

// wait has the pass under way end.
func (f *discoverFixture) wait(t *testing.T) {
	t.Helper()
	b := &f.a.discovery
	b.mu.Lock()
	done := b.done
	b.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the pass didn't end")
	}
}

func recording(id, title string) discover.Recording {
	return discover.Recording{MBID: id, Title: title, Artists: []string{"Cy"}, LengthMs: 200000}
}

func ids(tracks []media.Track) []string {
	var out []string
	for _, t := range tracks {
		out = append(out, t.ID)
	}
	return out
}

// TestDiscoveryOffAsksNothing asks neither service while the setting is
// off, nor in a private session.
func TestDiscoveryOffAsksNothing(t *testing.T) {
	f := newDiscoverFixture(t, []discover.Recording{recording("1", "One")})
	if got := f.a.discovered(); got != nil {
		t.Errorf("off: found %v", got)
	}
	f.wait(t)
	if f.passes.Load() != 0 {
		t.Errorf("off: %d passes", f.passes.Load())
	}
	f.turnOn(t, func(s *settings.Settings) { s.Private.On = true })
	f.a.discovered()
	f.wait(t)
	if f.passes.Load() != 0 || f.finds.Load() != 0 {
		t.Errorf("private session: %d passes, %d matches", f.passes.Load(), f.finds.Load())
	}
	f.turnOn(t, func(s *settings.Settings) { s.Private.On = false; s.YouTubeMusicOn = false })
	f.a.discovered()
	f.wait(t)
	if f.passes.Load() != 0 {
		t.Errorf("without YouTube Music: %d passes", f.passes.Load())
	}
}

// TestDiscoveryOfferedOnce finds songs in the background, offers them to
// the radios after the pass, once, and matches 3 recordings at most.
func TestDiscoveryOfferedOnce(t *testing.T) {
	f := newDiscoverFixture(t, []discover.Recording{
		recording("1", "One"), recording("2", "Nowhere"), recording("3", "Maybe"), recording("4", "Four"), recording("5", "Five")})
	f.turnOn(t, nil)
	if got := f.a.discovered(); len(got) != 0 {
		t.Fatalf("the first radio waited for the pass: %v", ids(got))
	}
	f.wait(t)
	if f.finds.Load() != 3 {
		t.Errorf("%d recordings matched, want 3", f.finds.Load())
	}
	if names, _ := f.names.Load().([]string); !slices.Equal(names, []string{"Ann", "Bo"}) {
		t.Errorf("the pass was given %v", names)
	}
	// "Nowhere" has no match and "Maybe" a doubtful one: neither plays.
	if got := ids(f.a.discovered()); !slices.Equal(got, []string{"yt:One"}) {
		t.Errorf("found %v, want only the sure match", got)
	}
	if got := f.a.discovered(); len(got) != 0 {
		t.Errorf("offered twice: %v", ids(got))
	}
	f.wait(t)
	if f.passes.Load() != 1 {
		t.Errorf("%d passes, want the first alone to stand for an hour", f.passes.Load())
	}
}

// TestDiscoveryFailureStaysSilent finds nothing when a service fails.
func TestDiscoveryFailureStaysSilent(t *testing.T) {
	f := newDiscoverFixture(t, nil)
	f.a.discovery.pass = func(context.Context, []string) ([]discover.Recording, error) {
		f.passes.Add(1)
		return nil, discover.ErrBusy
	}
	f.turnOn(t, nil)
	f.a.discovered()
	f.wait(t)
	if got := f.a.discovered(); len(got) != 0 || f.finds.Load() != 0 {
		t.Errorf("found %v after a failure", ids(got))
	}
}

// TestRadioWithDiscovered has the songs found pass the filters of radios:
// the songs disliked, explicit songs while they are hidden, and the songs
// already there, and join the radio from its third place.
func TestRadioWithDiscovered(t *testing.T) {
	f := newDiscoverFixture(t, []discover.Recording{
		recording("1", "Fresh"), recording("2", "Disliked"), recording("3", "Rude"), recording("4", "Again")})
	f.explicit["Rude"] = true
	f.turnOn(t, func(s *settings.Settings) { s.SkipDisliked, s.HideExplicit = true, true })
	if _, err := f.a.library.SetDisliked(media.Track{ID: "yt:Disliked", Source: media.SourceYouTube, Title: "Disliked",
		Artists: []media.Ref{{Name: "Cy"}}}, true); err != nil {
		t.Fatal(err)
	}
	c := &Catalog{f.a}
	song := func(id, title string) media.Track {
		return media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: title, Artists: []media.Ref{{Name: "Cy"}}}
	}
	radio := []media.Track{song("a", "A"), song("b", "B"), song("c", "C"), song("d", "D"), song("again", "Again")}
	if got := c.withDiscovered(song("seed", "Seed"), radio); !slices.Equal(ids(got), ids(radio)) {
		t.Fatalf("the first radio changed: %v", ids(got))
	}
	f.wait(t)
	got := ids(c.withDiscovered(song("seed", "Seed"), radio))
	if want := []string{"yt:a", "yt:b", "yt:Fresh", "yt:c", "yt:d", "yt:again"}; !slices.Equal(got, want) {
		t.Errorf("the radio is %v, want %v", got, want)
	}
}

// pickPass has the pass under way end, and then the songs it found wait.
func (f *discoverFixture) pickPass(t *testing.T) {
	t.Helper()
	f.a.discovered()
	f.wait(t)
}

// TestDiscoveryNeedsALeanToNew asks neither service while Autoplay plays
// is Familiar, and does while it is Balanced or Discover.
func TestDiscoveryNeedsALeanToNew(t *testing.T) {
	for _, tc := range []struct {
		lean   settings.AutoplayPlays
		passes int32
	}{{settings.AutoplayFamiliar, 0}, {settings.AutoplayBalanced, 1}, {settings.AutoplayDiscover, 1}} {
		f := newDiscoverFixture(t, []discover.Recording{recording("1", "Fresh")})
		f.turnOn(t, func(s *settings.Settings) { s.AutoplayPlays = tc.lean })
		f.pickPass(t)
		got := f.a.discovered()
		if f.passes.Load() != tc.passes || (tc.passes == 0) != (len(got) == 0) {
			t.Errorf("%s: %d passes, found %v", tc.lean, f.passes.Load(), ids(got))
		}
	}
}

// TestStartedRadioHasNoDiscovered keeps the songs found out of a radio the
// user starts, and out of its way: they stay for autoplay.
func TestStartedRadioHasNoDiscovered(t *testing.T) {
	c := newFakeMusic(t).catalog(t)
	f := scriptDiscovery(t, c.a, []discover.Recording{recording("1", "Fresh")})
	f.turnOn(t, func(s *settings.Settings) { s.AutoplayPlays = settings.AutoplayDiscover })
	f.pickPass(t)
	got, err := c.Radio(t.Context(), instantCrushSong)
	if err != nil || len(got) == 0 || slices.Contains(trackIDs(got), "yt:Fresh") {
		t.Fatalf("the radio is %v, %v", trackIDs(got), err)
	}
	if again := c.a.discovered(); !slices.Equal(ids(again), []string{"yt:Fresh"}) {
		t.Errorf("the radio took the songs found: %v left", ids(again))
	}
}

// TestAutoplayCarriesDiscovered adds the songs found to autoplay's radio,
// before the profile counted enough plays and after, while Autoplay plays
// leans to new artists, and not while it is Familiar.
func TestAutoplayCarriesDiscovered(t *testing.T) {
	for _, tc := range []struct {
		plays int
		lean  settings.AutoplayPlays
		want  bool
	}{
		{affinity.MinPlays - 1, settings.AutoplayBalanced, true},
		{affinity.MinPlays - 1, settings.AutoplayFamiliar, false},
		{30, settings.AutoplayDiscover, true},
		{30, settings.AutoplayFamiliar, false},
	} {
		c := newFakeMusic(t).catalog(t)
		withTaste(t, c, tc.plays)
		f := scriptDiscovery(t, c.a, []discover.Recording{recording("1", "Fresh"), recording("2", "Newer")})
		f.turnOn(t, func(s *settings.Settings) { s.AutoplayPlays = tc.lean })
		f.pickPass(t)
		got, err := c.autoRadio(t.Context(), instantCrushSong, nil)
		if err != nil {
			t.Fatal(err)
		}
		if has := slices.Contains(trackIDs(got), "yt:Fresh"); has != tc.want {
			t.Errorf("%d plays, %s: autoplay's songs are %v", tc.plays, tc.lean, trackIDs(got))
		}
	}
}

// TestPickedCarriesDiscovered puts the songs found on Picked for you, as
// songs by artists new to the user, while Autoplay plays leans to new
// artists, and not while it is Familiar.
func TestPickedCarriesDiscovered(t *testing.T) {
	for _, tc := range []struct {
		lean settings.AutoplayPlays
		want bool
	}{{settings.AutoplayDiscover, true}, {settings.AutoplayBalanced, true}, {settings.AutoplayFamiliar, false}} {
		c := newFakeMusic(t).catalog(t)
		withTaste(t, c, 30)
		f := scriptDiscovery(t, c.a, []discover.Recording{recording("1", "Fresh")})
		f.turnOn(t, func(s *settings.Settings) { s.AutoplayPlays = tc.lean })
		f.pickPass(t)
		picks, err := (&Collection{c.a}).Picked(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var got *Pick
		for i, p := range picks {
			if p.Track.ID == "yt:Fresh" {
				got = &picks[i]
			}
		}
		if (got != nil) != tc.want || got != nil && got.Reason != PickNew {
			t.Errorf("%s: the shelf is %v, the found song %+v", tc.lean, trackIDs(pickTracks(picks)), got)
		}
	}
}

func pickTracks(picks []Pick) []media.Track {
	out := make([]media.Track, len(picks))
	for i, p := range picks {
		out[i] = p.Track
	}
	return out
}
