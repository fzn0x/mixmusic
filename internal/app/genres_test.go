package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/musicbrainz"
)

// fakeMusicBrainz answers lookups of the artists it knows, by name, one at
// a time, and counts them.
type fakeMusicBrainz struct {
	mu      sync.Mutex
	genres  map[string][]musicbrainz.Genre
	asked   []string
	running int
	both    bool
}

func (f *fakeMusicBrainz) find(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	f.running++
	f.both = f.both || f.running > 1
	f.asked = append(f.asked, name)
	f.mu.Unlock()
	time.Sleep(time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running--
	if _, ok := f.genres[name]; !ok {
		return "", nil
	}
	return "mbid:" + name, nil
}

func (f *fakeMusicBrainz) lookup(_ context.Context, mbid string) ([]musicbrainz.Genre, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.genres[strings.TrimPrefix(mbid, "mbid:")], nil
}

// genresApp is a quiet app whose MusicBrainz is f.
func genresApp(t *testing.T, f *fakeMusicBrainz) *App {
	t.Helper()
	a := newQuietApp(t, nil)
	a.genres.find, a.genres.lookup = f.find, f.lookup
	t.Cleanup(a.stopGenres)
	return a
}

// artistsPlayed are artists as a span played them, the most first.
func artistsPlayed(plays map[string]int) []library.ArtistPlays {
	var out []library.ArtistPlays
	for name, n := range plays {
		out = append(out, library.ArtistPlays{Artist: media.Ref{Name: name}, Plays: n})
	}
	slices.SortFunc(out, func(a, b library.ArtistPlays) int { return b.Plays - a.Plays })
	return out
}

// TestTopGenres looks each artist up once, one at a time, keeps at most
// two of their genres that the stats count, and ranks the genres by the
// plays of their artists.
func TestTopGenres(t *testing.T) {
	f := &fakeMusicBrainz{genres: map[string][]musicbrainz.Genre{
		"North Pier":  {{Name: "shoegaze", Count: 5}, {Name: "seen live", Count: 4}, {Name: "dream pop", Count: 3}, {Name: "rock", Count: 1}},
		"Quiet Tide":  {{Name: "dream pop", Count: 2}},
		"Low Orchard": {{Name: "r&b", Count: 1}},
	}}
	a := genresApp(t, f)
	c := &Collection{a}
	artists := artistsPlayed(map[string]int{"North Pier": 6, "Quiet Tide": 3, "Low Orchard": 1, "Nobody Known": 9})
	if got, waits := c.TopGenres(artists); len(got) != 0 || !waits {
		t.Fatalf("at first: %+v, waits %v", got, waits)
	}
	var got []GenrePlays
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var waits bool
		if got, waits = c.TopGenres(artists); !waits {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the lookups don't end: %+v", got)
		}
	}
	want := []GenrePlays{{"Dream pop", 9}, {"Shoegaze", 6}, {"R&B", 1}}
	if !slices.Equal(got, want) {
		t.Errorf("top genres %+v, want %+v", got, want)
	}
	f.mu.Lock()
	asked, both := slices.Clone(f.asked), f.both
	f.mu.Unlock()
	if len(asked) != 4 || asked[0] != "Nobody Known" || both {
		t.Errorf("asked %q, two at once %v", asked, both)
	}
	// Known, they're never asked again, those not found until a while.
	c.TopGenres(artists)
	a.genres.now = func() time.Time { return time.Now().Add(genresAgain + time.Hour) }
	c.TopGenres(artists)
	a.stopGenres()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.asked) > 5 || len(f.asked) == 5 && f.asked[4] != "Nobody Known" {
		t.Errorf("asked again %q", f.asked[4:])
	}
	data, err := os.ReadFile(filepath.Join(a.opts.CacheDir, "artist-genres.json"))
	if err != nil || !strings.Contains(string(data), `"mbid:North Pier"`) {
		t.Errorf("artist-genres.json holds %s, %v", data, err)
	}
}

// TestTopGenresAskNothingInTests looks nothing up where no test set a
// MusicBrainz: a test binary never reaches the real one.
func TestTopGenresAskNothingInTests(t *testing.T) {
	a := newQuietApp(t, nil)
	if got, waits := (&Collection{a}).TopGenres(artistsPlayed(map[string]int{"North Pier": 1})); len(got) != 0 || waits {
		t.Errorf("%+v, waits %v", got, waits)
	}
}

// TestTopGenresWaitAfterAFailure stops looking up for a while once a
// lookup failed, as while MusicBrainz turns requests away.
func TestTopGenresWaitAfterAFailure(t *testing.T) {
	var mu sync.Mutex
	asked := 0
	a := newQuietApp(t, nil)
	a.genres.find = func(context.Context, string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		asked++
		return "", musicbrainz.ErrBusy
	}
	a.genres.lookup = func(context.Context, string) ([]musicbrainz.Genre, error) { return nil, nil }
	t.Cleanup(a.stopGenres)
	c := &Collection{a}
	artists := artistsPlayed(map[string]int{"North Pier": 2, "Quiet Tide": 1})
	c.TopGenres(artists)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, waits := c.TopGenres(artists); !waits {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the lookups don't stop")
		}
	}
	c.TopGenres(artists)
	mu.Lock()
	defer mu.Unlock()
	if asked != 1 {
		t.Errorf("asked %d times after a failure, want 1", asked)
	}
}

// TestGenresAskedOnce looks an artist up once though a look at the stats
// read the genres known before its lookup ended and asks after, as the
// window does every frame while lookups run: TestTopGenres asked North
// Pier twice so under load.
func TestGenresAskedOnce(t *testing.T) {
	f := &fakeMusicBrainz{genres: map[string][]musicbrainz.Genre{"North Pier": {{Name: "shoegaze", Count: 5}}}}
	a := genresApp(t, f)
	c := &Collection{a}
	artists := artistsPlayed(map[string]int{"North Pier": 6})
	c.TopGenres(artists)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, waits := c.TopGenres(artists); !waits {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the lookup doesn't end")
		}
	}
	// A look that read the genres before the lookup ended asks now.
	if a.genres.ask(a, []string{"North Pier"}) {
		t.Error("an artist known is looked up again")
	}
	a.stopGenres()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.asked, []string{"North Pier"}) {
		t.Errorf("asked %q", f.asked)
	}
}
