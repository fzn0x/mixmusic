package taste

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/media"
)

// crowd is the input of a listener of n artists, each with a track of
// their own, the first the most played; artists 2k and 2k+1 share a track.
func crowd(n int) Input {
	var in Input
	for i := 0; i < n; i++ {
		ref := media.Ref{ID: fmt.Sprintf("UC%d", i), Name: fmt.Sprintf("Artist %04d", i)}
		plays := n - i
		in.Artists = append(in.Artists, library.ArtistPlays{Artist: ref, Plays: plays, Minutes: plays * 3})
		artists := []media.Ref{ref}
		if i%2 == 0 && i+1 < n {
			artists = append(artists, media.Ref{ID: fmt.Sprintf("UC%d", i+1), Name: fmt.Sprintf("Artist %04d", i+1)})
		}
		in.Tracks = append(in.Tracks, library.TrackPlays{
			Track: media.Track{ID: fmt.Sprintf("t%d", i), Title: "T", Artists: artists, Artwork: []media.Image{{URL: fmt.Sprintf("https://img/%d", i)}}},
			Plays: plays})
	}
	return in
}

// TestBuildCaps keeps a listener of thousands of artists to sixty stars
// and a hundred and sixty links, quickly.
func TestBuildCaps(t *testing.T) {
	in := crowd(5000)
	for i := 0; i+2 < len(in.Artists) && i < 3000; i += 3 {
		in.Sittings = append(in.Sittings, library.Sitting{A: in.Artists[i].Artist, B: in.Artists[i+2].Artist, Count: 2})
	}
	start := time.Now()
	m := Build(in)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a map of 5000 artists took %v", took)
	}
	if len(m.Stars) != MaxStars {
		t.Fatalf("%d stars, want %d", len(m.Stars), MaxStars)
	}
	if len(m.Links) == 0 || len(m.Links) > MaxLinks {
		t.Errorf("%d links, want 1 to %d", len(m.Links), MaxLinks)
	}
	if m.Stars[0].Artist.Name != "Artist 0000" || m.Stars[0].Size != 1 {
		t.Errorf("the top star is %+v", m.Stars[0])
	}
	for i, s := range m.Stars {
		if (i < CoverStars) != (len(s.Cover) > 0) {
			t.Errorf("star %d has cover %v: only the first %d do", i, s.Cover, CoverStars)
		}
	}
}

// TestBuildLinkCap keeps the strongest of many bonds to MaxLinks, and the
// strongest of them is at full strength.
func TestBuildLinkCap(t *testing.T) {
	var in Input
	var track media.Track
	for i := 0; i < MaxStars; i++ {
		ref := media.Ref{Name: fmt.Sprintf("A%02d", i)}
		in.Artists = append(in.Artists, library.ArtistPlays{Artist: ref, Plays: 100 - i})
		track.Artists = append(track.Artists, ref)
	}
	// Every pair of sixty is credited on one track: 1770 bonds.
	in.Tracks = []library.TrackPlays{{Track: track, Plays: 3}}
	m := Build(in)
	if len(m.Links) != MaxLinks {
		t.Fatalf("%d links, want %d", len(m.Links), MaxLinks)
	}
	if m.Links[0].Strength != 1 {
		t.Errorf("the first link's strength is %v", m.Links[0].Strength)
	}
}

// TestBuildLeavesOut keeps off the map the artist of an untagged file and
// a "Various Artists" without an ID, and not one with an ID.
func TestBuildLeavesOut(t *testing.T) {
	in := Input{Artists: []library.ArtistPlays{
		{Artist: media.Ref{Name: "Unknown artist"}, Plays: 9},
		{Artist: media.Ref{Name: "Various Artists"}, Plays: 8},
		{Artist: media.Ref{ID: "UCva", Name: "Various Artists"}, Plays: 7},
		{Artist: media.Ref{Name: "Real"}, Plays: 6},
	}}
	m := Build(in)
	var names []string
	for _, s := range m.Stars {
		names = append(names, s.Artist.Name)
	}
	if !slices.Equal(names, []string{"Various Artists", "Real"}) || m.Stars[0].Size != 1 {
		t.Errorf("stars = %q, sizes %v %v", names, m.Stars[0].Size, m.Stars[1].Size)
	}
}

// TestBuildSizes sizes stars by the square root of their plays.
func TestBuildSizes(t *testing.T) {
	m := Build(Input{Artists: []library.ArtistPlays{{Artist: media.Ref{Name: "A"}, Plays: 100}, {Artist: media.Ref{Name: "B"}, Plays: 25}}})
	if got := m.Stars[1].Size; math.Abs(float64(got)-0.5) > 1e-6 {
		t.Errorf("a quarter of the plays has size %v, want 0.5", got)
	}
}

// TestBuildDeterministic draws the same map twice, and keeps stars apart
// and on the field.
func TestBuildDeterministic(t *testing.T) {
	in := crowd(200)
	a, b := Build(in), Build(in)
	if !slices.EqualFunc(a.Stars, b.Stars, func(x, y Star) bool { return x.X == y.X && x.Y == y.Y && x.Group == y.Group }) {
		t.Error("the same plays drew two maps")
	}
	for i, s := range a.Stars {
		if s.X < 0 || s.X > FieldW || s.Y < 0 || s.Y > FieldH {
			t.Errorf("star %d is off the field at %v, %v", i, s.X, s.Y)
		}
		for j := i + 1; j < len(a.Stars); j++ {
			if d := math.Hypot(float64(s.X-a.Stars[j].X), float64(s.Y-a.Stars[j].Y)); d < MinGap {
				t.Errorf("stars %d and %d are %.2f apart", i, j, d)
			}
		}
	}
}

// TestConstellations groups the artists bound together, numbers the groups
// by size, and takes a sitting for a bond, lighter than a credit.
func TestConstellations(t *testing.T) {
	ref := func(n string) media.Ref { return media.Ref{Name: n} }
	artist := func(n string, plays int) library.ArtistPlays {
		return library.ArtistPlays{Artist: ref(n), Plays: plays}
	}
	in := Input{
		Artists: []library.ArtistPlays{artist("A", 90), artist("B", 80), artist("C", 70), artist("D", 60), artist("E", 50), artist("F", 40), artist("G", 30)},
		Tracks: []library.TrackPlays{
			{Track: media.Track{Artists: []media.Ref{ref("D"), ref("E")}}, Plays: 5},
			{Track: media.Track{Artists: []media.Ref{ref("E"), ref("F")}}, Plays: 5},
			{Track: media.Track{Artists: []media.Ref{ref("A"), ref("B")}}, Plays: 5},
		},
		Sittings: []library.Sitting{{A: ref("B"), B: ref("C"), Count: 3}, {A: ref("C"), B: ref("G"), Count: 1}},
	}
	m := Build(in)
	group := map[string]int{}
	for _, s := range m.Stars {
		group[s.Artist.Name] = s.Group
	}
	// D, E and F, and A, B, C and G: the first four are the bigger.
	if group["A"] != 0 || group["B"] != 0 || group["C"] != 0 || group["G"] != 0 {
		t.Errorf("A, B, C and G should be the first group: %v", group)
	}
	if group["D"] != 1 || group["E"] != 1 || group["F"] != 1 {
		t.Errorf("D, E and F should be the second group: %v", group)
	}
	if len(m.Groups) != 2 || m.Groups[0].Members[0] != 0 || len(m.Groups[0].Members) != 4 {
		t.Errorf("groups = %+v", m.Groups)
	}
	// A credit weighs more than a sitting: the link A-B is the strongest.
	if m.Links[0].A != 0 || m.Links[0].B != 1 || m.Links[0].Strength != 1 {
		t.Errorf("first link = %+v", m.Links[0])
	}
	if got := m.Stars[1].Linked; len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("B is most linked with %v, want A then C", got)
	}
	if got := m.Stars[0].Linked; len(got) != 1 || got[0] != 1 {
		t.Errorf("A is linked with %v, want B", got)
	}
}

// TestNear goes to the nearest star the arrow's way.
func TestNear(t *testing.T) {
	m := Map{Stars: []Star{{X: 100, Y: 100}, {X: 200, Y: 105}, {X: 100, Y: 300}, {X: 300, Y: 100}}}
	if got := m.Near(0, 1, 0); got != 1 {
		t.Errorf("right of 0 is %d, want 1", got)
	}
	if got := m.Near(0, 0, 1); got != 2 {
		t.Errorf("below 0 is %d, want 2", got)
	}
	if got := m.Near(0, -1, 0); got != -1 {
		t.Errorf("left of 0 is %d, want none", got)
	}
}

// TestLabelled always names the top three and at most max, none over
// another.
func TestLabelled(t *testing.T) {
	var m Map
	for i := 0; i < 40; i++ {
		m.Stars = append(m.Stars, Star{X: float32(i%8) * 80, Y: float32(i/8) * 60})
	}
	// The first three lie on one spot, so their names clash and show.
	m.Stars[1].X, m.Stars[1].Y, m.Stars[2].X, m.Stars[2].Y = m.Stars[0].X, m.Stars[0].Y, m.Stars[0].X, m.Stars[0].Y
	got := m.Labelled(24, 1, 1, func(string) float32 { return 60 }, 12)
	if len(got) > 24 || len(got) < 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Errorf("labelled = %v", got)
	}
}
