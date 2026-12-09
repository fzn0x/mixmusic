package app

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"
	"time"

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
	f := &discoverFixture{a: dislikeApp(t, nothing, nothing), explicit: map[string]bool{}}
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
