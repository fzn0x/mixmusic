// Package taste draws the taste map of Stats (#665): the artists a span
// played as stars, linked when they are credited on the same track or
// played in one sitting, grouped into constellations and laid out on a
// field. It works on what the stats rank, takes no clock and no random
// number, and so draws the same map from the same plays.
//
// Building a map reads every track of the span, which the history of a
// listener of thousands of artists makes long: the artists are capped
// first, to MaxStars, and a map's links to MaxLinks, so that the layout
// works on a few dozen points whatever the history holds.
package taste

import (
	"cmp"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/localfiles"
	"github.com/fzn0x/mixmusic/internal/media"
)

const (
	// MaxStars is how many artists a map holds, the most played first.
	MaxStars = 60
	// CoverStars is how many of them, the most played, show a cover.
	CoverStars = 24
	// MaxLinks is how many links a map draws, the strongest first.
	MaxLinks = 160
	// MaxRounds is how many rounds the constellations take at most.
	MaxRounds = 12
	// MinGroupsListed is how many constellations of two or more artists
	// the list beside the map shows, where the map has so many.
	MinGroupsListed = 6

	// FieldW and FieldH are the points of the field the stars lie on.
	FieldW, FieldH = 640, 400
	// MinGap is the least distance in points between two stars.
	MinGap = 8

	// creditWeight is what a play of a track adds to the bond of two
	// artists credited on it, and sittingWeight what one sitting adds:
	// credits weigh most.
	creditWeight  = 4
	sittingWeight = 1
	// steps is how many steps of the force layout run.
	steps = 240
)

// Input is what a map is built from: the artists of a span ranked by
// their plays, its tracks ranked the same way, and the pairs of artists
// played in one sitting. Stats keep these as All.
type Input struct {
	Artists  []library.ArtistPlays
	Tracks   []library.TrackPlays
	Sittings []library.Sitting
}

// Star is an artist of a map.
type Star struct {
	Artist         media.Ref
	Plays, Minutes int
	// Size is the star's size from 0 to 1: the square root of its plays
	// against the top artist's.
	Size float32
	// Cover is the artwork of the artist's most played track for the
	// first CoverStars stars; the others have none.
	Cover []media.Image
	// X and Y are its place on the field.
	X, Y float32
	// Group is the number of its constellation, the biggest being 0.
	Group int
	// Linked are the stars most linked with it, the first the most, at
	// most two.
	Linked []int
}

// Link joins two stars, A before B.
type Link struct {
	A, B int
	// Strength is how strong the bond is against the strongest, over 0
	// up to 1.
	Strength float32
}

// Group is a constellation: the stars bound together, the most played
// first.
type Group struct {
	Members []int
}

// Map is a taste map.
type Map struct {
	Stars  []Star
	Links  []Link
	Groups []Group
}

// Excluded reports whether an artist stays off the map: the "Unknown
// artist" of an untagged file, and a "Various Artists" without an ID, as
// a YouTube byline's plain text gives.
func Excluded(a media.Ref) bool {
	if a.ID != "" {
		return false
	}
	return a.Name == localfiles.UnknownArtist || strings.EqualFold(a.Name, localfiles.VariousArtists)
}

// Build lays out the map of in.
func Build(in Input) Map {
	var m Map
	index := map[string]int{}
	for _, a := range in.Artists {
		if len(m.Stars) == MaxStars {
			break
		}
		if Excluded(a.Artist) || a.Artist.Name == "" || a.Plays <= 0 {
			continue
		}
		index[a.Artist.Name] = len(m.Stars)
		m.Stars = append(m.Stars, Star{Artist: a.Artist, Plays: a.Plays, Minutes: a.Minutes})
	}
	n := len(m.Stars)
	if n == 0 {
		return m
	}
	top := float64(m.Stars[0].Plays)
	for i := range m.Stars {
		m.Stars[i].Size = float32(math.Sqrt(float64(m.Stars[i].Plays) / top))
	}
	weights := bonds(in, index)
	m.Links, m.Stars = linksOf(weights, m.Stars)
	m.Groups = constellations(weights, &m)
	covers(in.Tracks, &m)
	layout(&m, weights)
	return m
}

// pair names two stars, a before b.
type pair struct{ a, b int }

func pairOf(x, y int) pair { return pair{min(x, y), max(x, y)} }

// bonds sums the bond of each pair of the artists in index: the plays of
// the tracks crediting both, and their sittings.
func bonds(in Input, index map[string]int) map[pair]float64 {
	w := map[pair]float64{}
	var on []int
	for _, t := range in.Tracks {
		on = on[:0]
		for _, a := range t.Track.Artists {
			if i, ok := index[a.Name]; ok && !slices.Contains(on, i) {
				on = append(on, i)
			}
		}
		for x := range on {
			for y := x + 1; y < len(on); y++ {
				w[pairOf(on[x], on[y])] += float64(t.Plays * creditWeight)
			}
		}
	}
	for _, s := range in.Sittings {
		a, okA := index[s.A.Name]
		b, okB := index[s.B.Name]
		if okA && okB && a != b {
			w[pairOf(a, b)] += float64(s.Count * sittingWeight)
		}
	}
	return w
}

// linksOf keeps the MaxLinks strongest bonds as links, the strongest
// first, and tells each star the two it is most linked with.
func linksOf(weights map[pair]float64, stars []Star) ([]Link, []Star) {
	type bond struct {
		p pair
		w float64
	}
	all := make([]bond, 0, len(weights))
	for p, w := range weights {
		all = append(all, bond{p, w})
	}
	// Weight, then the stars' order, which is by plays and name.
	order := func(x, y bond) int {
		return cmp.Or(cmp.Compare(y.w, x.w), cmp.Compare(x.p.a, y.p.a), cmp.Compare(x.p.b, y.p.b))
	}
	slices.SortFunc(all, order)
	for _, b := range all {
		for _, side := range [2][2]int{{b.p.a, b.p.b}, {b.p.b, b.p.a}} {
			if s := &stars[side[0]]; len(s.Linked) < 2 {
				s.Linked = append(s.Linked, side[1])
			}
		}
	}
	if len(all) > MaxLinks {
		all = all[:MaxLinks]
	}
	links := make([]Link, len(all))
	for i, b := range all {
		links[i] = Link{A: b.p.a, B: b.p.b, Strength: float32(b.w / all[0].w)}
	}
	return links, stars
}

// neighbour is a star bound to another, and how hard.
type neighbour struct {
	to int
	w  float64
}

// constellations groups the stars by weighted label propagation of at most
// MaxRounds rounds: each star, in the order of its plays, takes the label
// the bonds of its neighbours weigh most for, ties going to the label of
// the artist whose name comes first. The groups are numbered by size, the
// biggest first, then by their most played artist, and each star gets its
// group's number.
func constellations(weights map[pair]float64, m *Map) []Group {
	n := len(m.Stars)
	near := make([][]neighbour, n)
	for p, w := range weights {
		near[p.a] = append(near[p.a], neighbour{p.b, w})
		near[p.b] = append(near[p.b], neighbour{p.a, w})
	}
	for _, ns := range near {
		slices.SortFunc(ns, func(x, y neighbour) int { return cmp.Compare(x.to, y.to) })
	}
	label := make([]int, n)
	for i := range label {
		label[i] = i
	}
	name := func(i int) string { return m.Stars[i].Artist.Name }
	for round := 0; round < MaxRounds; round++ {
		changed := false
		for i := range label {
			if len(near[i]) == 0 {
				continue
			}
			sum := map[int]float64{}
			for _, nb := range near[i] {
				sum[label[nb.to]] += nb.w
			}
			best, bestW := label[i], -1.0
			for l, w := range sum {
				if w > bestW || w == bestW && name(l) < name(best) {
					best, bestW = l, w
				}
			}
			if best != label[i] {
				label[i], changed = best, true
			}
		}
		if !changed {
			break
		}
	}
	byLabel := map[int][]int{}
	for i, l := range label {
		byLabel[l] = append(byLabel[l], i)
	}
	groups := make([]Group, 0, len(byLabel))
	for _, members := range byLabel {
		// The stars are in the order of their plays, so are the members.
		groups = append(groups, Group{Members: members})
	}
	slices.SortFunc(groups, func(x, y Group) int {
		return cmp.Or(cmp.Compare(len(y.Members), len(x.Members)), cmp.Compare(x.Members[0], y.Members[0]))
	})
	for g, grp := range groups {
		for _, i := range grp.Members {
			m.Stars[i].Group = g
		}
	}
	return groups
}

// covers gives the first CoverStars stars the artwork of their most played
// track: the first of the ranked tracks that credits them and has some.
func covers(tracks []library.TrackPlays, m *Map) {
	want := map[string]int{}
	for i := range min(CoverStars, len(m.Stars)) {
		want[m.Stars[i].Artist.Name] = i
	}
	for _, t := range tracks {
		if len(want) == 0 {
			return
		}
		if len(t.Track.Artwork) == 0 {
			continue
		}
		for _, a := range t.Track.Artists {
			if i, ok := want[a.Name]; ok {
				m.Stars[i].Cover = t.Track.Artwork
				delete(want, a.Name)
			}
		}
	}
}

// hashed returns two numbers from 0 up to 1 for a name, which place its
// star before the layout moves it.
func hashed(name string) (x, y float64) {
	h := fnv.New64a()
	h.Write([]byte(name))
	v := h.Sum64()
	return float64(v&0xffffffff) / (1 << 32), float64(v>>32) / (1 << 32)
}

// Radius is the radius in points of a star on the field: a point for the
// small, up to a cover for the first CoverStars.
func (s Star) Radius() float32 {
	if len(s.Cover) > 0 {
		return 12 + 14*s.Size
	}
	return 3 + 6*s.Size
}

// layout places the stars: each starts from a point its name hashes to, a
// fixed number of steps of a force layout move them, repelling each other
// and pulling the linked together by their bonds, and a last pass keeps
// them apart and on the field. No step depends on anything but the stars
// and their bonds, so the same plays lay the same map.
func layout(m *Map, weights map[pair]float64) {
	n := len(m.Stars)
	px, py := make([]float64, n), make([]float64, n)
	for i, s := range m.Stars {
		hx, hy := hashed(s.Artist.Name)
		px[i], py[i] = 40+hx*(FieldW-80), 40+hy*(FieldH-80)
	}
	most := 0.0
	for _, w := range weights {
		most = max(most, w)
	}
	// Each bond pulls toward a distance that shortens as it grows.
	type spring struct {
		a, b int
		pull float64
	}
	springs := make([]spring, 0, len(weights))
	for p, w := range weights {
		springs = append(springs, spring{p.a, p.b, w / most})
	}
	slices.SortFunc(springs, func(x, y spring) int {
		return cmp.Or(cmp.Compare(x.a, y.a), cmp.Compare(x.b, y.b))
	})
	fx, fy := make([]float64, n), make([]float64, n)
	for step := 0; step < steps; step++ {
		heat := 12 * (1 - float64(step)/steps)
		clear(fx)
		clear(fy)
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				dx, dy := px[i]-px[j], py[i]-py[j]
				d2 := dx*dx + dy*dy
				if d2 < 1 {
					// Stars on one point part along their order.
					dx, dy, d2 = float64(i-j), 1, 1+float64((i-j)*(i-j))
				}
				f := 2400 / d2
				d := math.Sqrt(d2)
				fx[i] += dx / d * f
				fy[i] += dy / d * f
				fx[j] -= dx / d * f
				fy[j] -= dy / d * f
			}
		}
		for _, sp := range springs {
			dx, dy := px[sp.b]-px[sp.a], py[sp.b]-py[sp.a]
			d := math.Max(math.Hypot(dx, dy), 1)
			rest := 150 - 110*sp.pull
			f := (d - rest) * 0.04 * (0.3 + sp.pull)
			fx[sp.a] += dx / d * f
			fy[sp.a] += dy / d * f
			fx[sp.b] -= dx / d * f
			fy[sp.b] -= dy / d * f
		}
		for i := range px {
			// A pull to the middle keeps the unlinked from drifting off.
			fx[i] += (FieldW/2 - px[i]) * 0.012
			fy[i] += (FieldH/2 - py[i]) * 0.012
			d := math.Hypot(fx[i], fy[i])
			if d > heat {
				fx[i], fy[i] = fx[i]/d*heat, fy[i]/d*heat
			}
			px[i] += fx[i]
			py[i] += fy[i]
		}
	}
	apart(m, px, py)
	for i := range m.Stars {
		m.Stars[i].X, m.Stars[i].Y = float32(px[i]), float32(py[i])
	}
}

// apart moves the stars, which are the more played the less, until none
// lies within MinGap points of another, or its radii, and all lie on the
// field.
func apart(m *Map, px, py []float64) {
	n := len(m.Stars)
	keep := func(i int) {
		r := float64(m.Stars[i].Radius()) + 4
		px[i] = math.Min(math.Max(px[i], r), FieldW-r)
		py[i] = math.Min(math.Max(py[i], r), FieldH-r)
	}
	for i := range px {
		keep(i)
	}
	for pass := 0; pass < 200; pass++ {
		moved := false
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				least := math.Max(MinGap, float64(m.Stars[i].Radius()+m.Stars[j].Radius())+2)
				dx, dy := px[j]-px[i], py[j]-py[i]
				d := math.Hypot(dx, dy)
				if d >= least {
					continue
				}
				if d < 1e-6 {
					dx, dy, d = 1, 0, 1
				}
				// The first of the two, the more played, moves the less.
				push := (least - d) / 2 * 1.01
				px[i] -= dx / d * push * 0.4
				py[i] -= dy / d * push * 0.4
				px[j] += dx / d * push * 1.6
				py[j] += dy / d * push * 1.6
				keep(i)
				keep(j)
				moved = true
			}
		}
		if !moved {
			return
		}
	}
}

// Near returns the index of the star nearest to star i in the direction
// of (dx, dy), which is one of the four ways, or -1 where none lies that
// way: the stars within the quarter of the circle around the direction,
// the nearest by distance, a little off-axis counting more.
func (m Map) Near(i int, dx, dy float32) int {
	best, bestScore := -1, math.MaxFloat64
	from := m.Stars[i]
	for j, s := range m.Stars {
		if j == i {
			continue
		}
		vx, vy := float64(s.X-from.X), float64(s.Y-from.Y)
		along := vx*float64(dx) + vy*float64(dy)
		across := math.Abs(vx*float64(dy) - vy*float64(dx))
		if along <= 0 || across > along {
			continue
		}
		if score := along + 2*across; score < bestScore {
			best, bestScore = j, score
		}
	}
	return best
}

// Labelled returns which stars get their names written, the most played
// first: the top three always, then as many as fit up to max, a name
// being left out where it would cover another's. The field shows at sx
// and sy times its points, where the stars' radii keep their size; width
// measures a name's width and height is its line's; a name is written to
// the right of its star.
func (m Map) Labelled(max int, sx, sy float32, width func(string) float32, height float32) []int {
	type box struct{ x0, y0, x1, y1 float32 }
	var placed []box
	var out []int
	for i, s := range m.Stars {
		if len(out) == max {
			break
		}
		x, y := s.X*sx+s.Radius()+3, s.Y*sy
		b := box{x, y - height/2, x + width(s.Artist.Name), y + height/2}
		clash := slices.ContainsFunc(placed, func(o box) bool {
			return b.x0 < o.x1 && o.x0 < b.x1 && b.y0 < o.y1 && o.y0 < b.y1
		})
		if i < 3 || !clash {
			placed = append(placed, b)
			out = append(out, i)
		}
	}
	return out
}
