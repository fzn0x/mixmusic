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
	// and hover the one whose row the pointer is on, from 1: signals, made
	// as the map is first drawn (sigs), which the map repaints for. inFocus
	// is whether the map has the focus.
	over, focus, group, hover *ui.Signal[int]
	inFocus                   *ui.Signal[bool]
	// names holds which stars show their names, for the size they were
	// worked out at.
	names     []int
	namesFor  ui.Rect
	namesSize float32
}

// sigs makes the signals of the state, once.
func (t *tasteState) sigs() {
	if t.over == nil {
		t.over, t.focus, t.group, t.hover = ui.NewSignal(0), ui.NewSignal(0), ui.NewSignal(0), ui.NewSignal(0)
		t.inFocus = ui.NewSignal(false)
	}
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
			s.touch()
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
	if m == nil {
		// The map builds beside the window; its room waits.
		ui.Box().Style(style.Height(120), style.Margin(0, 0, 40))
		return
	}
	if len(m.Stars) < 3 {
		ui.Text(locales.StatsTasteFew()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Margin(0, 0, 40))
		return
	}
	ui.Text(locales.StatsTasteMapNote()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(760), style.Margin(0, 0, 12))
	t.sigs()
	ui.Row().Style(style.Gap(32), style.Wrap(true), style.Align(style.Start), style.Margin(0, 0, 8)).Children(func() {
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
	over, focus, group, hover, inFocus := t.over, t.focus, t.group, t.hover, t.inFocus
	n := len(m.Stars)
	keys := ""
	if s.showsKeys() {
		keys = locales.StatsTasteKeys()
	}
	// The map reads left to right in every language, as it draws.
	plot := ui.Box().Key("stats-taste").Direction(ui.LeftToRight).Style(style.Width(style.Fill), style.AspectRatio(float32(taste.FieldW)/taste.FieldH), style.MaxWidth(900), style.Radius(k.radiusSm), style.Background(k.surface)).
		Label(locales.StatsTasteLabel(n)).Description(keys).Focusable()
	s.keepsClear(plot)
	// The covers of the first stars, as far as the window shows them: they
	// follow the images as they load.
	var covers []*ui.Bitmap
	shows := plot.InView(ui.InViewOptions{})
	ui.Effect(func() {
		var cs []*ui.Bitmap
		if shows.Get() {
			cs = make([]*ui.Bitmap, min(n, taste.CoverStars))
			for i := range cs {
				if st := m.Stars[i]; len(st.Cover) > 0 {
					size := 2 * st.Radius()
					cs[i] = s.art.get(s.artAt(st.Cover, size), s.artPixels(size))
				}
			}
		}
		covers = cs
		plot.Repaint()
	})
	lit := func() int {
		if g := group.Peek(); g > 0 {
			return g - 1
		}
		return hover.Peek() - 1
	}
	plot.Draw(func(p *ui.Painter, r ui.Rect) {
		keyed := 0
		if inFocus.Peek() {
			keyed = focus.Peek()
		}
		s.paintTaste(p, r, m, covers, p.Preferences().ReduceMotion, lit(), over.Peek(), keyed)
	})
	ui.Effect(func() {
		over.Get()
		focus.Get()
		group.Get()
		hover.Get()
		inFocus.Get()
		plot.Repaint()
	})
	// told reads the star the keys went to out.
	told := func(i int) {
		line, linked := tasteTip(m, i)
		if linked != "" {
			line += ". " + linked
		}
		c.Announce(line)
	}

	// The map's own keys, which go before the window's arrows.
	for _, nav := range []struct {
		key    ui.Key
		dx, dy float32
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		plot.OnShortcut(0, nav.key, func() {
			from := focus.Peek() - 1
			if from < 0 {
				from = 0
			} else if to := m.Near(from, nav.dx, nav.dy); to >= 0 {
				from = to
			} else if television() {
				// A remote has no Tab to leave the map by.
				pressTab(nav.dx+nav.dy < 0)
				return
			}
			focus.Set(from + 1)
			told(from)
		})
	}
	plot.OnShortcut(0, ui.KeyEscape, func() {
		focus.Set(0)
		group.Set(0)
	})
	// Enter opens the star chosen, and goes on while none is.
	plot.OnKey(func(ev ui.KeyEvent) bool {
		f := focus.Peek()
		if ev.Key != ui.KeyEnter || ev.Mods != 0 || f <= 0 {
			return false
		}
		s.openTasteStar(m, f-1)
		return true
	})
	plot.OnClick(func() {
		if over.Peek() == 0 {
			group.Set(0)
		}
	})
	plot.OnFocus(func(on bool) {
		was := inFocus.Peek()
		inFocus.Set(on)
		switch {
		case on && !was && focus.Peek() == 0:
			focus.Set(1)
			told(0)
		case !on && was && over.Peek() == 0:
			focus.Set(0)
		}
	})
	// A hit box for each star, which the pointer comes on and a click
	// opens, and the tip goes by.
	hits := make([]ui.Element, n)
	plot.Children(func() {
		for i, st := range m.Stars {
			side := max(2*st.Radius(), 24)
			hit := ui.Box().Key("stats-taste-star-"+strconv.Itoa(i)).Style(style.Position(style.Absolute), style.Left(style.Percent(
				100*st.X/taste.FieldW)), style.Top(style.Percent(
				100*st.Y/taste.FieldH)), style.Width(side), style.Height(side), style.Translate(-side/2, -side/2))
			if st.Artist.ID != "" {
				hit.Style(style.Cursor(style.CursorPointer))
			}
			pointedAt(hit, func(in bool) {
				switch {
				case in:
					over.Set(i + 1)
				case over.Peek() == i+1:
					over.Set(0)
				}
			})
			hit.OnClick(func() {
				focus.Set(i + 1)
				s.openTasteStar(m, i)
			})
			hits[i] = hit
		}
	})
	// The star whose tip shows: the one the pointer is on, or the one the
	// keys went to while the map has the focus.
	shown := ui.NewMemo(func() int {
		if o := over.Get(); o > 0 {
			return o
		}
		if inFocus.Get() {
			return focus.Get()
		}
		return 0
	})
	ui.DynamicOn(shown.Get, func(at int) {
		if at == 0 {
			return
		}
		line, linked := tasteTip(m, at-1)
		place := ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: 6}
		switch f := m.Stars[at-1].X / taste.FieldW; {
		case f < 0.15:
			place.Align = style.Start
		case f > 0.85:
			place.Align = style.End
		}
		ui.AttachTo(hits[at-1], place, func(panel ui.Element) {
			panel.Style(style.Padding(6, 10), style.Radius(k.radiusSm), style.Background(k.text), style.TextColor(k.bg), style.Direction(style.Vertical), style.Gap(2)).PassThrough(true).Children(func() {
				ui.Text(line).Style(style.FontSize(k.smallSize()), style.FontFeatures("tnum"), style.NoWrap(true))
				if linked != "" {
					ui.Text(linked).Style(style.FontSize(k.captionSize()), style.NoWrap(true))
				}
			})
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
func (s *shell) paintTaste(p *ui.Painter, r ui.Rect, m *taste.Map, covers []*ui.Bitmap, still bool, lit, over, keyed int) {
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
			if over == i+1 || keyed == i+1 {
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
				return p.ShapeText(name, style.Of(style.FontSize(size), style.FontWeight(400)), 0).Width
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
			p.Text(p.ShapeText(st.Artist.Name, style.Of(style.FontSize(size)), 0), x+radius(i)+3, y-size*0.65, k.text)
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
	ui.Text(locales.StatsTasteConstellations()).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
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
		on := func() bool { return t.group.Get() == g+1 }
		row := s.buttonBase().Key("stats-taste-group-"+strconv.Itoa(g)).Style(style.Direction(style.Horizontal), style.Align(style.Start), style.Gap(10), style.Padding(8, 10), style.Radius(k.radiusSm), style.Cursor(style.CursorPointer),
			style.Background(func() style.Color {
				if on() {
					return k.surface3
				}
				return style.Transparent
			}),
			s.hoverWhile(func() bool { return !on() }, style.Background(k.theme.SurfaceHover))).Label(title + ": " + listed + ", " + members)
		pointedAt(row, func(in bool) {
			switch {
			case in:
				t.hover.Set(g + 1)
			case t.hover.Peek() == g+1:
				t.hover.Set(0)
			}
		})
		s.asToggle(row, on, func() {
			if t.group.Peek() == g+1 {
				t.group.Set(0)
			} else {
				t.group.Set(g + 1)
			}
		})
		row.Children(func() {
			ui.Box().Style(style.Width(10), style.Height(10), style.NoShrink(true), style.Radius(5), style.Background(k.constellation(g)), style.Margin(5, 0, 0))
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(title).Style(style.FontSize(k.smallSize()), style.FontWeight(style.Weight(k.leadWeight())), style.SingleLine(true))
				ui.Text(listed).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
				ui.Text(members).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		})
	}
}

// tasteListing is Show as a list, under the map: every constellation, with
// its artists and their plays, as text for a screen reader.
func (s *shell) tasteListing(m *taste.Map) {
	k := &s.lk
	ui.Column().Style(style.NoShrink(true), style.Margin(0, 0, 48)).Children(func() {
		t := &k.theme
		open := s.tasteListOpen()
		list := ui.CollapsibleBase(open)
		trigger := s.pointerKeys(list.Trigger).Style(style.AlignSelf(style.Start), style.Align(style.Center), style.Gap(t.Space(1)), style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(0.5)), style.PaddingEnd(t.Space(2)), style.Radius(t.Radius),
			s.hover(style.Background(t.SurfaceHover)))
		tellsOpen(trigger, open)
		trigger.Children(func() {
			disclosure(open.Get, t.TextMuted)
			ui.Text(k.words(locales.StatsTasteShowList())).Style(style.SingleLine(true))
		})
		list.Panel(func(panel ui.Element) {
			panel.Style(style.Padding(t.Space(1), 0), style.PaddingStart(t.Space(5.5)), style.Gap(t.Space(2)))
			for g, grp := range m.Groups {
				ui.Column().Key("stats-taste-list-"+strconv.Itoa(g)).Style(style.Gap(2), style.Margin(0, 0, 12)).Children(func() {
					ui.Text(tasteGroupName(m, g)+" ("+locales.StatsTasteMembers(len(grp.Members))+")").
						Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
					for _, i := range grp.Members {
						st := m.Stars[i]
						ui.Text(locales.StatsArtistPlays(st.Artist.Name, st.Plays)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
					}
				})
			}
		})
	})
}
