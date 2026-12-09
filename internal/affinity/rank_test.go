package affinity

import (
	"fmt"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// ready is a profile of 30 plays of artist "Fav", beyond MinPlays, an
// hour ago.
func ready(t *testing.T) (*Profile, *clock) {
	t.Helper()
	p, c := newTest(t)
	c.add(-8 * time.Hour)
	for i := 0; i < 30; i++ {
		p.Counted(tr(fmt.Sprintf("old %d", i), "Fav"))
		c.add(time.Minute)
	}
	c.at = epoch
	return p, c
}

// pool makes n songs by each of the artists, in turn.
func pool(n int, artists ...string) []media.Track {
	var out []media.Track
	for i := 0; i < n; i++ {
		for _, a := range artists {
			out = append(out, tr(fmt.Sprintf("%s song %d", a, i), a))
		}
	}
	return out
}

func newShare(p *Profile, tracks []media.Track) (fresh int) {
	for _, t := range tracks {
		if !p.Known(t.Artists[0]) {
			fresh++
		}
	}
	return fresh
}

func TestRankWaitsForPlays(t *testing.T) {
	p, c := newTest(t)
	learn(p, c, "Fav", MinPlays-1)
	if p.Ready() || p.Rank(Request{Pool: pool(10, "A", "B")}) != nil {
		t.Error("a profile under 20 plays ranks")
	}
	learn(p, c, "Fav", 1)
	if !p.Ready() || len(p.Rank(Request{Pool: pool(10, "A", "B")})) == 0 {
		t.Error("a profile of 20 plays doesn't")
	}
}

func TestRankLeansOnWhatYouPlay(t *testing.T) {
	p, _ := ready(t)
	loved := tr("Loved", "Fav")
	p.Liked(loved, true)
	disliked := tr("Hated", "Fav")
	in := append(pool(3, "A", "B", "C", "D"), tr("Fav new", "Fav"), loved, disliked)
	got := p.Rank(Request{Pool: in, Disliked: func(t media.Track) bool { return t.Title == "Hated" }})
	if len(got) == 0 || got[0].Title != "Loved" {
		t.Errorf("the liked song doesn't lead: %v", titles(got))
	}
	for _, g := range got {
		if g.Title == "Hated" {
			t.Error("a disliked song was picked")
		}
	}
}

func titles(tracks []media.Track) []string {
	var out []string
	for _, t := range tracks {
		out = append(out, t.Title)
	}
	return out
}

func TestRankShareOfNewArtists(t *testing.T) {
	for _, c := range []struct {
		lean     Lean
		want     float64
		low, top float64
	}{
		{Familiar, 1.0 / 6, 0.12, 0.24},
		{Balanced, 1.0 / 3, 0.22, 0.46},
		{Discover, 1.0 / 2, 0.40, 0.64},
	} {
		p, _ := ready(t)
		if got := p.Share(c.lean); got != c.want {
			t.Errorf("lean %d starts at %v, not %v", c.lean, got, c.want)
		}
		// Twelve artists the user plays, and twelve it never did, with
		// songs of each.
		var knownArtists, newArtists []string
		for i := 0; i < 12; i++ {
			knownArtists = append(knownArtists, fmt.Sprintf("Known%d", i))
			newArtists = append(newArtists, fmt.Sprintf("New%d", i))
			p.Counted(tr("seen", knownArtists[i]))
		}
		in := append(pool(4, knownArtists...), pool(4, newArtists...)...)
		got := p.Rank(Request{Pool: in, Lean: c.lean})
		if len(got) != Limit {
			t.Fatalf("lean %d: %d songs", c.lean, len(got))
		}
		share := float64(newShare(p, got)) / float64(len(got))
		if share < c.want-0.05 || share > c.want+0.05 {
			t.Errorf("lean %d: %v of the picks are new, near %v wanted", c.lean, share, c.want)
		}
	}
}

func TestShareMovesWithinItsRange(t *testing.T) {
	for _, l := range []Lean{Familiar, Balanced, Discover} {
		r := shares[l]
		p, c := ready(t)
		// New songs finished, familiar ones skipped: the top of the range.
		for i := 0; i < 6; i++ {
			p.note(finish{at: c.at.Unix(), fresh: true, good: true})
			p.note(finish{at: c.at.Unix(), fresh: false, good: false})
		}
		if got := p.Share(l); got != r.high {
			t.Errorf("lean %d, new songs liked: %v, not %v", l, got, r.high)
		}
		// The other way round: the bottom.
		p.finished = nil
		for i := 0; i < 6; i++ {
			p.note(finish{at: c.at.Unix(), fresh: true, good: false})
			p.note(finish{at: c.at.Unix(), fresh: false, good: true})
		}
		if got := p.Share(l); got != r.low {
			t.Errorf("lean %d, new songs skipped: %v, not %v", l, got, r.low)
		}
		// Alike: the Lean's own.
		p.finished = nil
		p.note(finish{at: c.at.Unix(), fresh: true, good: true})
		p.note(finish{at: c.at.Unix(), fresh: false, good: true})
		if got := p.Share(l); got != r.base {
			t.Errorf("lean %d, both liked: %v, not %v", l, got, r.base)
		}
	}
}

func TestShareLooksAtTheLast90MinutesAndFourOfEach(t *testing.T) {
	p, c := ready(t)
	// Old news: skipped new songs, 2 hours ago.
	for i := 0; i < 4; i++ {
		p.note(finish{at: c.at.Add(-2 * time.Hour).Unix(), fresh: true, good: false})
	}
	if got := p.Share(Balanced); got != 1.0/3 {
		t.Errorf("what is older than 90 minutes counts: %v", got)
	}
	// Four skipped new songs, then many finished ones: the last four.
	for i := 0; i < 4; i++ {
		p.note(finish{at: c.at.Add(-time.Hour).Unix(), fresh: true, good: false})
	}
	low := p.Share(Balanced)
	for i := 0; i < 4; i++ {
		p.note(finish{at: c.at.Unix(), fresh: true, good: true})
	}
	if high := p.Share(Balanced); !(low < 1.0/3 && high > 1.0/3) {
		t.Errorf("only the last four of a kind count: %v then %v", low, high)
	}
}

func TestSharesFromPlayingThem(t *testing.T) {
	p, c := ready(t)
	fresh := tr("Fresh", "Newcomer")
	p.Counted(fresh) // counts as a play of a new artist
	p.Finished(fresh)
	c.add(time.Minute)
	p.Skipped(tr("Known", "Fav"))
	if got := p.Share(Balanced); got <= 1.0/3 {
		t.Errorf("a finished new song and a skipped familiar one: %v", got)
	}
}

func TestRankArtistCapAndOrder(t *testing.T) {
	if got := ArtistCap(25, 20); got != 2 {
		t.Errorf("cap with 20 artists: %d", got)
	}
	if got := ArtistCap(25, 4); got != 7 {
		t.Errorf("cap with 4 artists: %d", got)
	}
	if got := ArtistCap(25, 100); got != 2 {
		t.Errorf("cap with 100 artists: %d", got)
	}
	if got := ArtistCap(25, 1); got != 25 {
		t.Errorf("cap with 1 artist: %d", got)
	}
	p, _ := ready(t)
	in := pool(10, "A", "B", "C", "D")
	got := p.Rank(Request{Pool: in})
	counts := map[string]int{}
	for i, g := range got {
		counts[g.Artists[0].Name]++
		if i > 0 && g.Artists[0].Name == got[i-1].Artists[0].Name {
			t.Errorf("%s twice in a row at %d", g.Artists[0].Name, i)
		}
	}
	for a, n := range counts {
		if n > ArtistCap(Limit, 4) {
			t.Errorf("%s takes %d, past %d", a, n, ArtistCap(Limit, 4))
		}
	}
	// The artist that played last is not first.
	got = p.Rank(Request{Pool: in, Queued: []media.Track{tr("last", "A")}})
	if got[0].Artists[0].Name == "A" {
		t.Error("the artist of the last queued song plays again at once")
	}
	// Songs the queue holds stay out, as do their other uploads.
	got = p.Rank(Request{Pool: in, Queued: []media.Track{tr("A song 0 (Official Video)", "A")}})
	for _, g := range got {
		if g.Title == "A song 0" {
			t.Error("a song of the queue was picked")
		}
	}
}

func TestRankRests(t *testing.T) {
	p, c := ready(t)
	played := tr("Just played", "Fav")
	p.Counted(played)
	in := []media.Track{played, tr("Other", "Fav"), tr("A", "A"), tr("B", "B")}
	for _, g := range p.Rank(Request{Pool: in}) {
		if g.Title == "Just played" {
			t.Error("a song rests 30 minutes after it counted")
		}
	}
	c.add(TrackRest + time.Minute)
	found := false
	for _, g := range p.Rank(Request{Pool: in}) {
		found = found || g.Title == "Just played"
	}
	if !found {
		t.Error("a song never comes back after its rest")
	}
	// Two early skips rest a song for 20 minutes.
	s := tr("Skipped", "A")
	p.Skipped(s)
	c.add(time.Minute)
	p.Skipped(s)
	for _, g := range p.Rank(Request{Pool: in, Limit: 25}) {
		if g.Title == "Skipped" {
			t.Error("a skipped song plays during its rest")
		}
	}
}

func TestRankHidesAndCoolsDown(t *testing.T) {
	p, c := ready(t)
	hid := tr("Hidden one", "A")
	p.Hide(hid)
	in := []media.Track{hid, tr("A2", "A"), tr("B", "B")}
	for _, g := range p.Rank(Request{Pool: in}) {
		if g.Title == "Hidden one" {
			t.Error("a hidden song was picked")
		}
	}
	// An artist cools down over six hours: Fav, played just now, comes after
	// a song by an artist the user liked long ago.
	p, c = ready(t)
	p.Liked(tr("L", "Liked"), true)
	c.add(7 * time.Hour)
	p.Counted(tr("recent", "Fav"))
	got := p.Rank(Request{Pool: []media.Track{tr("fav fresh", "Fav"), tr("liked fresh", "Liked")}})
	if len(got) < 2 || got[0].Title != "liked fresh" {
		t.Errorf("an artist played just now leads: %v", titles(got))
	}
}

func TestRankFollowed(t *testing.T) {
	p, _ := ready(t)
	in := []media.Track{tr("X", "X"), tr("Y", "Y"), tr("Followed one", "Z")}
	got := p.Rank(Request{Pool: in, Followed: map[string]bool{"z": true}, Lean: Familiar})
	if len(got) == 0 || got[0].Title != "Followed one" {
		t.Errorf("a followed artist doesn't lead: %v", titles(got))
	}
	// A followed artist is familiar, not new.
	if p.Share(Familiar) <= 0 {
		t.Error("share")
	}
}

func TestSeeds(t *testing.T) {
	p, c := ready(t)
	p.Liked(tr("Fave", "Beta"), true)
	p.Liked(tr("Fave 2", "Gamma"), true)
	p.Liked(tr("Own", "Delta"), true)
	own := tr("Own file", "Epsilon")
	own.Source = media.SourceFile
	p.Liked(own, true)
	_ = c
	got := p.Seeds(3, nil)
	if len(got) != 3 {
		t.Fatalf("%d seeds", len(got))
	}
	artists := map[string]bool{}
	for _, g := range got {
		if media.Owned(g.Source) {
			t.Error("a song on this computer seeds a radio")
		}
		if artists[g.Artists[0].Name] {
			t.Errorf("two seeds by %s", g.Artists[0].Name)
		}
		artists[g.Artists[0].Name] = true
	}
	top, ok := p.Top(nil)
	if !ok || top.Artists[0].Name == "" {
		t.Error("no top song")
	}
	if skipped := p.Seeds(10, func(media.Track) bool { return true }); len(skipped) != 0 {
		t.Errorf("seeds that were left out: %v", titles(skipped))
	}
}

// TestRankIsCheap ranks the longest pool the profile takes, from a profile
// at its caps, a thousand times: a rank is a few milliseconds at most.
func TestRankIsCheap(t *testing.T) {
	p, _ := ready(t)
	p.mu.Lock()
	for i := 0; i < MaxSongs; i++ {
		p.bump(tr(fmt.Sprintf("s%d", i), fmt.Sprintf("a%d", i%MaxArtists)), float64(i%5), 1, epoch)
	}
	p.mu.Unlock()
	in := pool(MaxPool, "A", "B", "C")
	start := time.Now()
	for i := 0; i < 20; i++ {
		if got := p.Rank(Request{Pool: in}); len(got) == 0 {
			t.Fatal("nothing ranked")
		}
	}
	if per := time.Since(start) / 20; per > 100*time.Millisecond {
		t.Errorf("a rank of %d songs took %v", MaxPool, per)
	}
	// A pool past the cap is cut to it.
	if got := p.Rank(Request{Pool: pool(MaxPool, "A", "B", "C", "D")}); len(got) > Limit {
		t.Errorf("%d picks", len(got))
	}
}

func BenchmarkRank(b *testing.B) {
	p := newProfile("")
	p.plays = MinPlays
	for i := 0; i < MaxSongs; i++ {
		p.bump(tr(fmt.Sprintf("s%d", i), fmt.Sprintf("a%d", i%MaxArtists)), float64(i%5), 1, epoch)
	}
	in := pool(MaxPool/4, "A", "B", "C", "D")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.Rank(Request{Pool: in})
	}
}
