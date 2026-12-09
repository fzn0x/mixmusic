package main

// The taste map of Stats (#665): the artists of a range or a period, up to
// sixty, as stars sized by their plays and joined when they share a track
// or play in one sitting, in constellations coloured alike, with the list
// of the constellations beside it. internal/taste builds and lays it out
// on a background goroutine, once per span and change of the library; the
// page only draws it.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/library"
	"github.com/fzn0x/mixmusic/internal/taste"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// tasteLabels is how many names show on the map at most.
	tasteLabels = 24
	// tasteListed is how many constellations the list beside the map shows
	// at most, besides the groups of one artist, which it leaves out.
	tasteListed = 8
	// tasteNames is how many of a constellation's artists, after its most
	// played, its row names.
	tasteNames = 3
	// tasteReveal is how long the map takes to reveal itself.
	tasteReveal = 1200 * time.Millisecond
)

// tasteState is what the taste map keeps between frames.
type tasteState struct {
	// of is the ranking the map was built from, and m the map: nil while
	// it builds. building is the ranking being built.
	of, building *library.Ranking
	m            *taste.Map
	// since is when the map first drew, for its reveal; zero before.
	since time.Time
	// over is the star the pointer is on, and focus the one the keys went
	// to, both from 1; group is the constellation a click focused, from 1,
	// and hover the one whose row the pointer is on, from 1.
	over, focus, group, hover int
	// focused is whether the map had the focus in the last frame, and told
	// asks to read the star out, as the keys went to it.
	focused, told bool
	// names holds which stars show their names, for the size they were
	// worked out at.
	names     []int
	namesFor  ui.Rect
	namesSize float32
}

// tasteOf returns the map of the stats' ranking, nil until it is built:
// the first call for a ranking builds it beside the window, and keeps it
// until the stats change. The state of the map starts over with each.
func (s *shell) tasteOf(all *library.Ranking) *taste.Map {
	t := &s.taste
	switch {
	case t.of == all:
		return t.m
	case t.building == all:
		return nil
	}
	t.building = all
	in := taste.Input{Artists: all.Artists, Tracks: all.Tracks, Sittings: all.Sittings}
	go func() {
		m := taste.Build(in)
		s.update(func() {
			if t.building != all {
				return
			}
			*t = tasteState{of: all, m: &m}
		})
	}()
	return nil
}

// constellation is the colour of the constellation numbered g: the theme's
// four tile colours, and a shade of each.
func (k *look) constellation(g int) ui.Color {
	c := k.tile(g)
	if g%8 >= 4 {
		c = c.Mix(k.text, 0.4)
	}
	return c
}

// tasteGroupName names a constellation after its most played artist.
func tasteGroupName(m *taste.Map, g int) string {
	return locales.StatsTasteGroup(m.Stars[m.Groups[g].Members[0]].Artist.Name)
}

// tasteTip tells an artist's star: its plays and minutes, and the artists
// it is most linked with.
func tasteTip(m *taste.Map, i int) (line, linked string) {
	st := m.Stars[i]
	line = locales.StatsTasteTip(st.Artist.Name, st.Plays, st.Minutes)
	switch len(st.Linked) {
	case 1:
		linked = locales.StatsTasteLinked(1, m.Stars[st.Linked[0]].Artist.Name, "")
	case 2:
		linked = locales.StatsTasteLinked(2, m.Stars[st.Linked[0]].Artist.Name, m.Stars[st.Linked[1]].Artist.Name)
	}
	// A language with one plural case leaves {second} empty for one.
	return line, strings.TrimSpace(linked)
}

// statsTaste shows the taste map of the artists a ranking holds, with the
// constellations beside it and the list of them under it.
func (s *shell) statsTaste(c *ui.Context, all *library.Ranking) {
	k := &s.lk
	t := &s.taste
	s.sectionTitle(c, locales.StatsTasteTitle())
	m := s.tasteOf(all)
	if m == nil {
		// The map builds beside the window; its room waits.
		ui.Box(c).Height(120).Margin(0, 0, 40)
		return
	}
	if len(m.Stars) < 3 {
		ui.Text(c, locales.StatsTasteFew()).FontSize(k.smallSize()).TextColor(k.muted).Margin(0, 0, 40)
		return
	}
	ui.Text(c, locales.StatsTasteMapNote()).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(760).Margin(0, 0, 12)
	t.hover = 0
	ui.Row(c).Gap(32).Wrap().AlignItems(ui.Start).Margin(0, 0, 8).Children(func() {
		ui.Column(c).Grow(2).Basis(420).MinWidth(0).Children(func() { s.tasteMap(c, m) })
		ui.Column(c).Grow(1).Basis(240).MinWidth(0).Gap(8).Children(func() { s.tasteGroups(c, m) })
	})
	s.tasteListing(c, m)
}

// tasteMap draws the map: its links, then its stars, with the tip of the
// star the pointer is on or the keys went to.
func (s *shell) tasteMap(c *ui.Context, m *taste.Map) {
	k := &s.lk
	t := &s.taste
	n := len(m.Stars)
	keys := ""
	if s.showsKeys() {
		keys = locales.StatsTasteKeys()
	}
	still := c.Preferences().ReduceMotion
	// The map reads left to right in every language, as it draws.
	plot := ui.Box(c.Key("stats-taste")).Direction(ui.LeftToRight).FillWidth().AspectRatio(float32(taste.FieldW) / taste.FieldH).
		MaxWidth(900).Radius(k.radiusSm).Background(k.surface).
		Label(locales.StatsTasteLabel(n)).Description(keys).Focusable()
	// The covers of the first stars, as far as the window shows them.
	covers := make([]*ui.Bitmap, min(n, taste.CoverStars))
	if s.inView(c, plot) {
		for i := range covers {
			if st := m.Stars[i]; len(st.Cover) > 0 {
				size := 2 * st.Radius()
				covers[i] = s.art.get(c, s.artAt(st.Cover, size), s.artPixels(size))
			}
		}
	}
	lit := func() int {
		if t.group > 0 {
			return t.group - 1
		}
		return t.hover - 1
	}
	plot.Draw(func(p *ui.Painter, r ui.Rect) { s.paintTaste(p, r, m, covers, still, lit()) })

	// The map's own keys, which go before the window's arrows.
	for _, nav := range []struct {
		key    ui.Key
		dx, dy float32
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		if plot.Shortcut(0, nav.key) {
			from := t.focus - 1
			if from < 0 {
				from = 0
			} else if to := m.Near(from, nav.dx, nav.dy); to >= 0 {
				from = to
			}
			t.focus, t.told = from+1, true
		}
	}
	if plot.Shortcut(0, ui.KeyEscape) {
		t.focus, t.group = 0, 0
	}
	if t.focus > 0 && plot.Shortcut(0, ui.KeyEnter) {
		s.openTasteStar(m, t.focus-1)
	}
	// A hit box for each star, which the pointer comes on and a click
	// opens, and the tip goes by.
	hits := make([]ui.Element, n)
	over, clicked := 0, 0
	plot.Children(func() {
		for i, st := range m.Stars {
			side := max(2*st.Radius(), 24)
			hit := ui.Box(c.Key("stats-taste-star-"+strconv.Itoa(i))).Absolute().
				LeftPercent(100*st.X/taste.FieldW).TopPercent(100*st.Y/taste.FieldH).
				Size(side, side).Translate(-side/2, -side/2)
			if st.Artist.ID != "" {
				hit.Cursor(ui.CursorPointer)
			}
			if hit.Hovered() {
				over = i + 1
			}
			if hit.Clicked() {
				clicked = i + 1
			}
			hits[i] = hit
		}
	})
	t.over = over
	switch {
	case clicked > 0:
		t.focus = clicked
		s.openTasteStar(m, clicked-1)
	case plot.Clicked() && over == 0:
		t.group = 0
	}
	switch focused := plot.Focused(); {
	case focused && !t.focused && t.focus == 0:
		t.focus, t.told = 1, true
	case !focused && t.focused && over == 0:
		t.focus = 0
	}
	t.focused = plot.Focused()
	shown := over
	if shown == 0 && t.focused {
		shown = t.focus
	}
	if shown == 0 {
		return
	}
	line, linked := tasteTip(m, shown-1)
	if t.told && t.focused {
		told := line
		if linked != "" {
			told += ". " + linked
		}
		c.Announce(told)
	}
	t.told = false
	at, self := ui.AnchorTop, ui.AnchorBottom
	switch f := m.Stars[shown-1].X / taste.FieldW; {
	case f < 0.15:
		at, self = ui.AnchorTopLeft, ui.AnchorBottomLeft
	case f > 0.85:
		at, self = ui.AnchorTopRight, ui.AnchorBottomRight
	}
	ui.Overlay(c, func() {
		ui.Box(c).AttachTo(hits[shown-1], at, self).MarginY(6).Padding(6, 10).Radius(k.radiusSm).
			Background(k.text).TextColor(k.bg).PassThrough().Column().Gap(2).Children(func() {
			ui.Text(c, line).FontSize(k.smallSize()).FontFeatures("tnum").NoWrap()
			if linked != "" {
				ui.Text(c, linked).FontSize(k.captionSize()).NoWrap()
			}
		})
	})
}

// openTasteStar opens the artist page of star i, when the artist has an
// ID.
func (s *shell) openTasteStar(m *taste.Map, i int) {
	if id := m.Stars[i].Artist.ID; id != "" {
		s.navigate(artistPath(id))
	}
}

// reveal returns how far the map has revealed itself, from 0 to 1: at
// once for a map that moves not, else over tasteReveal from the first
// time it drew, which asks for frames while it goes.
func (t *tasteState) reveal(p *ui.Painter, still bool) float32 {
	if still {
		return 1
	}
	if t.since.IsZero() {
		t.since = p.Now()
	}
	f := float32(p.Now().Sub(t.since)) / float32(tasteReveal)
	if f >= 1 {
		return 1
	}
	p.AnimationFrame()
	return f * f * (3 - 2*f)
}

// tasteGlow is the alpha of the rings around a star, which the point's
// glow is made of.
var tasteGlow = [...]float32{0.10, 0.18}

// paintTaste draws the map in r: the links, then the stars, whose names
// show for the most played that fit. A constellation lit, by a click or
// the pointer on its row, keeps its stars and links bright and dims the
// rest.
func (s *shell) paintTaste(p *ui.Painter, r ui.Rect, m *taste.Map, covers []*ui.Bitmap, still bool, lit int) {
	k := &s.lk
	t := &s.taste
	u := r.W / taste.FieldW
	shown := t.reveal(p, still)
	at := func(i int) (float32, float32) { return r.X + m.Stars[i].X*u, r.Y + m.Stars[i].Y*u }
	radius := func(i int) float32 {
		rad := m.Stars[i].Radius() * u
		if len(m.Stars[i].Cover) > 0 {
			return max(rad, 9)
		}
		return max(rad, 2.5)
	}
	dim := func(g int) float32 {
		if lit >= 0 && g != lit {
			return 0.2
		}
		return 1
	}
	p.Clip(r, k.radiusSm, func() {
		for _, l := range m.Links {
			a, b := m.Stars[l.A], m.Stars[l.B]
			ink := k.muted
			alpha := 0.12 + 0.5*float32(math.Sqrt(float64(l.Strength)))
			if a.Group == b.Group {
				ink = k.constellation(a.Group)
				alpha = max(alpha, 0.2)
			}
			alpha *= min(1, max(0, (shown-0.4)/0.6))
			if lit >= 0 && (a.Group != lit || b.Group != lit) {
				alpha *= 0.15
			}
			x0, y0 := at(l.A)
			x1, y1 := at(l.B)
			p.StrokePolyline([][2]float32{{x0, y0}, {x1, y1}}, 1, ink.Alpha(alpha))
		}
		n := float32(len(m.Stars))
		// The least played draw first, under the most played.
		for i := len(m.Stars) - 1; i >= 0; i-- {
			st := m.Stars[i]
			x, y := at(i)
			// Each star reveals in its turn, the most played first.
			grow := min(1, max(0, (shown*1.6-float32(i)/n*0.6)))
			rad := radius(i) * grow
			ink := k.constellation(st.Group)
			fade := dim(st.Group)
			if t.over == i+1 || t.focused && t.focus == i+1 {
				ink = ink.Mix(k.text, 0.3)
			}
			if i < len(covers) && len(st.Cover) > 0 {
				box := ui.Rect{X: x - rad, Y: y - rad, W: 2 * rad, H: 2 * rad}
				p.Fill(box, k.surface3, rad)
				if b := covers[i]; b != nil {
					p.Clip(box, rad, func() { p.Image(b, box, ui.Cover) })
				}
				p.Stroke(box, ink.Alpha(fade), rad, 2)
				if fade < 1 {
					p.Fill(box, k.surface.Alpha(0.7), rad)
				}
				continue
			}
			for g, a := range tasteGlow {
				ring := rad * (3 - float32(g)*1.2)
				p.Fill(ui.Rect{X: x - ring, Y: y - ring, W: 2 * ring, H: 2 * ring}, ink.Alpha(a*fade), ring)
			}
			p.Fill(ui.Rect{X: x - rad, Y: y - rad, W: 2 * rad, H: 2 * rad}, ink.Alpha(fade), rad)
		}
		if shown < 1 {
			return
		}
		size := k.captionSize()
		key := ui.Rect{W: r.W, H: r.H}
		if t.names == nil || t.namesFor != key || t.namesSize != size {
			width := func(name string) float32 {
				w, _ := p.MeasureText(0, ui.Span{Text: name, Size: size, Weight: 400})
				return w
			}
			t.names, t.namesFor, t.namesSize = m.Labelled(tasteLabels, u, u, width, size*1.3), key, size
			if t.names == nil {
				t.names = []int{}
			}
		}
		for _, i := range t.names {
			st := m.Stars[i]
			if dim(st.Group) < 1 {
				continue
			}
			x, y := at(i)
			p.Text(x+radius(i)+3, y-size*0.65, st.Artist.Name, size, k.text)
		}
	})
}

// tasteGroups lists the constellations of two or more artists, the biggest
// first: each named after its most played artist, with the three after
// that and the count. The pointer on a row lights its constellation, a
// click focuses it, and a second click clears it.
func (s *shell) tasteGroups(c *ui.Context, m *taste.Map) {
	k := &s.lk
	t := &s.taste
	ui.Text(c, locales.StatsTasteConstellations()).FontSize(k.bodySize()).FontWeight(k.leadWeight())
	shown := 0
	for g, grp := range m.Groups {
		if len(grp.Members) < 2 || shown == tasteListed {
			continue
		}
		shown++
		var more []string
		for _, i := range grp.Members[1:min(len(grp.Members), 1+tasteNames)] {
			more = append(more, m.Stars[i].Artist.Name)
		}
		title, members := tasteGroupName(m, g), locales.StatsTasteMembers(len(grp.Members))
		listed := ""
		for i, n := range more {
			if i > 0 {
				listed += ", "
			}
			listed += n
		}
		on := t.group == g+1
		row := s.buttonBase(c.Key("stats-taste-group-"+strconv.Itoa(g))).Row().AlignItems(ui.Start).Gap(10).Padding(8, 10).
			Radius(k.radiusSm).Label(title + ": " + listed + ", " + members).Cursor(ui.CursorPointer)
		if on {
			row.Background(k.surface3)
		} else if row.Hovered() {
			row.Background(k.theme.SurfaceHover)
		}
		if row.Hovered() {
			t.hover = g + 1
		}
		if row.Clicked() {
			t.group = 0
			if !on {
				t.group = g + 1
			}
		}
		row.Children(func() {
			ui.Box(c).Size(10, 10).Shrink(0).Margin(5, 0, 0).Radius(5).Background(k.constellation(g))
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(k.smallSize()).FontWeight(k.leadWeight()).SingleLine()
				ui.Text(c, listed).FontSize(k.captionSize()).TextColor(k.muted).SingleLine()
				ui.Text(c, members).FontSize(k.captionSize()).TextColor(k.muted).SingleLine()
			})
		})
	}
}

// tasteListing is Show as a list, under the map: every constellation, with
// its artists and their plays, as text for a screen reader.
func (s *shell) tasteListing(c *ui.Context, m *taste.Map) {
	k := &s.lk
	ui.Column(c).Shrink(0).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		list := ui.CollapsibleBase(c, &s.tasteList)
		trigger := s.pointerKeys(list.Trigger).AlignSelf(ui.Start).AlignItems(ui.Center).Gap(t.Space(1)).
			Padding(t.Space(1), 0).PaddingStart(t.Space(0.5)).PaddingEnd(t.Space(2)).Radius(t.Radius)
		if trigger.Hovered() {
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			disclosure(c, 90*list.Progress(), t.TextMuted)
			ui.Text(c, k.words(locales.StatsTasteShowList())).SingleLine()
		})
		list.Panel(func() {
			for g, grp := range m.Groups {
				ui.Column(c.Key("stats-taste-list-"+strconv.Itoa(g))).Gap(2).Margin(0, 0, 12).Children(func() {
					ui.Text(c, tasteGroupName(m, g)+" ("+locales.StatsTasteMembers(len(grp.Members))+")").
						FontSize(k.bodySize()).FontWeight(k.leadWeight())
					for _, i := range grp.Members {
						st := m.Stars[i]
						ui.Text(c, locales.StatsArtistPlays(st.Artist.Name, st.Plays)).FontSize(k.smallSize()).TextColor(k.muted)
					}
				})
			}
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}
