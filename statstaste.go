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

	"github.com/egoist/mygo/style"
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
func (k *look) constellation(g int) style.Color {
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
func (s *shell) statsTaste(all *library.Ranking) {
	k := &s.lk
	t := &s.taste
	s.sectionTitle(locales.StatsTasteTitle())
	m := s.tasteOf(all)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if m == nil {
		// The map builds beside the window; its room waits.
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Box().Style(style.Height(120)).Margin(0, 0, 40)
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(m.Stars) < 3 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		ui.Text(locales.StatsTasteFew()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted)).Margin(0, 0, 40)
		return
	}
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Text(locales.StatsTasteMapNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(760)).Margin(0, 0, 12)
	t.hover = 0
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Row().Style(style.Gap(32), style.Wrap(true), style.Align(style.Start)).Margin(0, 0, 8).Children(func() {
		ui.Column().Style(style.Grow(2), style.Basis(420), style.MinWidth(0)).Children(func() { s.tasteMap(m) })
		ui.Column().Style(style.Grow(1), style.Basis(240), style.MinWidth(0), style.Gap(8)).Children(func() { s.tasteGroups(m) })
	})
	s.tasteListing(m)
}

// tasteMap draws the map: its links, then its stars, with the tip of the
// star the pointer is on or the keys went to.
func (s *shell) tasteMap(m *taste.Map) {
	c := ui.Current()
	k := &s.lk
	t := &s.taste
	n := len(m.Stars)
	keys := ""
	if s.showsKeys() {
		keys = locales.StatsTasteKeys()
	}
	still := c.Preferences().ReduceMotion
	// The map reads left to right in every language, as it draws.
	// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(k.surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	plot := ui.Box().Key("stats-taste").Direction(ui.LeftToRight).Style(style.Width(style.Fill), style.AspectRatio(float32(taste.FieldW)/taste.FieldH), style.MaxWidth(900), style.Radius(k.radiusSm), style.Background(k.surface)).
		Label(locales.StatsTasteLabel(n)).Description(keys).Focusable()
	// The covers of the first stars, as far as the window shows them.
	covers := make([]*ui.Bitmap, min(n, taste.CoverStars))
	if s.inView(plot) {
		for i := range covers {
			if st := m.Stars[i]; len(st.Cover) > 0 {
				size := 2 * st.Radius()
				covers[i] = s.art.get(s.artAt(st.Cover, size), s.artPixels(size))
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
		// TODO(mygo 1.0): an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)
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
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, st := range m.Stars {
			side := max(2*st.Radius(), 24)
			// TODO(mygo 1.0): .LeftPercent(100 * st.X / taste.FieldW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TopPercent(100 * st.Y / taste.FieldH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Size(side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			hit := ui.Box().Key("stats-taste-star-"+strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(style.Percent(
				100*st.X/taste.FieldW)), style.Top(style.Percent(
				100*st.Y/taste.FieldH)), style.Width(side), style.Height(side)).Translate(-side/2, -side/2)
			if st.Artist.ID != "" {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				hit.Cursor(style.CursorPointer)
			}
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if hit.Hovered() {
				over = i + 1
			}
			// TODO(mygo 1.0): this handler changes clicked, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			hit.OnClick(func() {
				clicked = i + 1
			})
			hits[i] = hit
		}
	})
	t.over = over
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
	at, self := style.AnchorTop, style.AnchorBottom
	switch f := m.Stars[shown-1].X / taste.FieldW; {
	case f < 0.15:
		at, self = style.AnchorTopLeft, style.AnchorBottomLeft
	case f > 0.85:
		at, self = style.AnchorTopRight, style.AnchorBottomRight
	}
	ui.Overlay(func() {
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(k.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
		ui.Box().AttachTo(hits[shown-1], at, self).Style(style.Margin(6, 0, 6, 0), style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg), style.Direction(style.Vertical), style.Gap(2)).PassThrough(true).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(line).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if linked != "" {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(linked).Style(style.FontSize(k.captionSize()), style.NoWrap(true))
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
				p.Border(box, ink.Alpha(fade), 2, rad)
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
				// TODO(mygo 1.0): MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height
				w, _ := p.MeasureText(0, ui.Span{Text: name, Style: style.Of(style.FontSize(size), style.FontWeight(400))})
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
func (s *shell) tasteGroups(m *taste.Map) {
	k := &s.lk
	t := &s.taste
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.StatsTasteConstellations()).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
	shown := 0
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := s.buttonBase().Style(style.Direction(style.Horizontal), style.Align(style.Start), style.Gap(10), style.Padding(8, 10), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer)).Label(title + ": " + listed + ", " + members)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if on {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(k.surface3)
		} else if row.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Background(k.theme.SurfaceHover)
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if row.Hovered() {
			t.hover = g + 1
		}
		// TODO(mygo 1.0): this handler changes t.group, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			t.group = 0
			if !on {
				t.group = g + 1
			}
		})
		row.Children(func() {
			// TODO(mygo 1.0): .Background(k.constellation(g)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
			ui.Box().Style(style.Width(10), style.Height(10), style.NoShrink(true), style.Radius(5), style.Background(k.constellation(g))).Margin(5, 0, 0)
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(listed).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(members).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		})
	}
}

// tasteListing is Show as a list, under the map: every constellation, with
// its artists and their plays, as text for a screen reader.
func (s *shell) tasteListing(m *taste.Map) {
	k := &s.lk
	// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
	ui.Column().Style(style.NoShrink(true)).Margin(0, 0, 48).Children(func() {
		t := &k.theme
		// TODO(mygo 1.0): ui.CollapsibleBase takes a signal in 1.0, not a pointer: keep s.tasteList in a *ui.Signal and pass it
		list := ui.CollapsibleBase(&s.tasteList)
		// TODO(mygo 1.0): .Gap(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(t.Space(1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingStart(t.Space(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingStart(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PaddingEnd(t.Space(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PaddingEnd(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Radius(t.Radius) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		trigger := s.pointerKeys(list.Trigger).Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)), style.Radius(t.Radius))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if trigger.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			trigger.Background(t.SurfaceHover)
		}
		trigger.Children(func() {
			// TODO(mygo 1.0): .Progress is not in 1.0: see docs/ui/migration.md
			disclosure(90*list.Progress(), t.TextMuted)
			ui.Text(k.words(locales.StatsTasteShowList())).Style(style.SingleLine(true))
		})
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		list.Panel(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for g, grp := range m.Groups {
				// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
				ui.Column().Key("stats-taste-list-"+strconv.Itoa(g)).Style(style.Gap(2)).Margin(0, 0, 12).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tasteGroupName(m, g)+" ("+locales.StatsTasteMembers(len(grp.Members))+")").
						Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
					for _, i := range grp.Members {
						st := m.Stars[i]
						// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.StatsArtistPlays(st.Artist.Name, st.Plays)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					}
				})
			}
		}).Padding(t.Space(1), 0).PaddingStart(t.Space(5.5)).Gap(t.Space(2))
	})
}
