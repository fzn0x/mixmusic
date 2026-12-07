package app

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/youtube"
)

// fakeShows reads the shows' first pages from pages, as a service would,
// and counts the reads.
type fakeShows struct {
	mu    sync.Mutex
	pages map[string][]media.Track
	errs  map[string][]error
	reads []string
}

func (f *fakeShows) read(_ context.Context, id string) (media.Podcast, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads = append(f.reads, id)
	if errs := f.errs[id]; len(errs) > 0 {
		f.errs[id] = errs[1:]
		return media.Podcast{}, errs[0]
	}
	return media.Podcast{ID: id, Title: "Show " + id, Episodes: slices.Clone(f.pages[id])}, nil
}

// newEpisodeOf is an episode of the show, out on day.
func newEpisodeOf(show, id, day string) media.Track {
	return media.Track{ID: "yt:" + id, Source: media.SourceYouTube, Title: "Episode " + id,
		Episode: &media.Episode{Show: media.Ref{ID: show, Name: "Show " + show}, Released: day}}
}

// newEpisodesApp is a quiet app following the YouTube Music shows ids,
// whose checks read f, at the time *now, telling of what they found in
// told.
func newEpisodesApp(t *testing.T, f *fakeShows, now *time.Time, told *[]string, ids ...string) *App {
	t.Helper()
	a := newQuietApp(t, nil)
	b := &a.newEpisodes
	b.read, b.now = f.read, func() time.Time { return *now }
	b.wait = func(context.Context, time.Duration) error { return nil }
	b.tell = func(show media.Ref, found []media.Track) {
		for _, e := range found {
			*told = append(*told, show.Name+": "+e.Title)
		}
	}
	for _, id := range ids {
		if err := a.library.SetFollowed(media.Podcast{ID: id, Source: media.SourceYouTube, Title: "Show " + id}, true); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

// TestNewEpisodes records what a show has at its first check, and finds
// what came out after, the newest first, without those played, telling
// of each show's (#647).
func TestNewEpisodes(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	f := &fakeShows{pages: map[string][]media.Track{
		"yt:MPSPa": {newEpisodeOf("yt:MPSPa", "a2", "2026-12-01"), newEpisodeOf("yt:MPSPa", "a1", "2026-11-20")},
		"yt:MPSPb": {newEpisodeOf("yt:MPSPb", "b1", "2026-11-30")},
	}}
	var told []string
	a := newEpisodesApp(t, f, &now, &told, "yt:MPSPa", "yt:MPSPb")
	col := &Collection{a}
	a.newEpisodes.check(context.Background(), a)
	if got := col.NewEpisodes(); len(got) != 0 || len(told) != 0 || len(f.reads) != 2 {
		t.Fatalf("the first check found %v, told %v, read %v", got, told, f.reads)
	}

	now = now.Add(6 * time.Hour)
	f.pages["yt:MPSPa"] = append([]media.Track{newEpisodeOf("yt:MPSPa", "a3", "2026-12-07")}, f.pages["yt:MPSPa"]...)
	f.pages["yt:MPSPb"] = append([]media.Track{newEpisodeOf("yt:MPSPb", "b2", "2026-12-06"),
		// An old one the page lists anew isn't new.
		newEpisodeOf("yt:MPSPb", "b0", "2026-01-02")}, f.pages["yt:MPSPb"]...)
	a.newEpisodes.check(context.Background(), a)
	var ids []string
	for _, e := range col.NewEpisodes() {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(ids, []string{"yt:a3", "yt:b2"}) {
		t.Errorf("new episodes %v, want a3 and b2, the newest first", ids)
	}
	// The last followed is checked first.
	if !slices.Equal(told, []string{"Show yt:MPSPb: Episode b2", "Show yt:MPSPa: Episode a3"}) {
		t.Errorf("told %v", told)
	}
	// Played, it isn't new any more; a check again finds nothing more.
	col.SetPlayed(newEpisodeOf("yt:MPSPa", "a3", "2026-12-07"), true)
	told = nil
	a.newEpisodes.check(context.Background(), a)
	if got := col.NewEpisodes(); len(got) != 1 || got[0].ID != "yt:b2" || len(told) != 0 {
		t.Errorf("after a3 played: %v, told %v", got, told)
	}
	// A show no longer followed takes its new episodes with it.
	if err := col.SetPodcastFollowed(context.Background(), media.Podcast{ID: "yt:MPSPb", Source: media.SourceYouTube}, false); err != nil {
		t.Fatal(err)
	}
	if got := col.NewEpisodes(); len(got) != 0 {
		t.Errorf("unfollowed, its episodes stay: %v", got)
	}
}

// TestNewEpisodesBusy waits longer each time a service answers 429 or
// 503, and leaves its other shows to the next check after three; a show
// that fails is read again at the next check.
func TestNewEpisodesBusy(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	busy := &youtube.APIError{Status: http.StatusTooManyRequests}
	f := &fakeShows{pages: map[string][]media.Track{}, errs: map[string][]error{
		"yt:MPSPa": {busy, &youtube.APIError{Status: http.StatusServiceUnavailable}},
	}}
	var told []string
	a := newEpisodesApp(t, f, &now, &told, "yt:MPSPb", "yt:MPSPa")
	var waits []time.Duration
	a.newEpisodes.open(a)
	a.newEpisodes.wait = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	a.newEpisodes.check(context.Background(), a)
	// The last followed comes first: a, then b.
	if !slices.Equal(waits, []time.Duration{newEpisodesBusy, 2 * newEpisodesBusy}) || !slices.Equal(f.reads, []string{"yt:MPSPa", "yt:MPSPa", "yt:MPSPa", "yt:MPSPb"}) {
		t.Errorf("waited %v, read %v", waits, f.reads)
	}

	f.reads, waits = nil, nil
	f.errs["yt:MPSPa"] = []error{busy, busy, busy}
	a.newEpisodes.check(context.Background(), a)
	if !slices.Equal(f.reads, []string{"yt:MPSPa", "yt:MPSPa", "yt:MPSPa"}) {
		t.Errorf("a busy service's other shows were read: %v", f.reads)
	}
	f.reads = nil
	a.newEpisodes.check(context.Background(), a)
	if !slices.Equal(f.reads, []string{"yt:MPSPa", "yt:MPSPb"}) {
		t.Errorf("the next check read %v", f.reads)
	}
}

// TestNewEpisodesDue checks as Library › Podcasts shows, unless the last
// check started less than NewEpisodesStale ago.
func TestNewEpisodesDue(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	f := &fakeShows{pages: map[string][]media.Track{}}
	var told []string
	a := newEpisodesApp(t, f, &now, &told)
	b := &a.newEpisodes
	if !b.due(a, NewEpisodesStale) {
		t.Error("never checked, a check isn't due")
	}
	b.check(context.Background(), a)
	now = now.Add(29 * time.Minute)
	if b.due(a, NewEpisodesStale) {
		t.Error("29 minutes after a check, another is due")
	}
	now = now.Add(time.Minute)
	if !b.due(a, NewEpisodesStale) {
		t.Error("30 minutes after a check, none is due")
	}
}
