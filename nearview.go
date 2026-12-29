package main

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The home page and the library hold shelves of hundreds of tiles: those
// far from the view keep their room, and build nothing, so that a page
// opens and scrolls as fast however much it holds.

// nearRoom is what a part of a page that builds near the view alone keeps
// as the page is made again: whether it was near, and its height as it was
// laid out last.
type nearRoom struct {
	near bool
	h    float32
}

// nearRooms are the parts of the pages, by page and key, and how tall those
// made so far of the page at are, as guessed.
type nearRooms struct {
	of map[string]*nearRoom
	at string
	y  float32
	// rows are how tall the rows of a grid were as laid out last, by the
	// height guessed: they're alike, so that those never built keep the
	// room they'll take.
	rows map[float32]*ui.Signal[float32]
}

// rowOf is how tall the rows of a grid are, guessed until one was laid out.
func (n *nearRooms) rowOf(guess float32) *ui.Signal[float32] {
	h := n.rows[guess]
	if h == nil {
		if n.rows == nil {
			n.rows = map[float32]*ui.Signal[float32]{}
		}
		h = ui.NewSignal(guess)
		n.rows[guess] = h
	}
	return h
}

// nearBuilds has build make what slot, an element of the page being built,
// holds while slot lies within a window's height of the view. Until then,
// and once it went further, slot keeps the height it had, guess at first.
// key names it in its page. head makes what is over it, which stays however
// far slot is, and is told whether it is near: a screen reader that goes to a
// heading scrolls it into view, and it must still be there as the rest is
// built (#1600).
func (s *shell) nearBuilds(key string, slot ui.Element, guess float32, head func(near func() bool), build func()) {
	s.nearBuildsAs(key, slot, guess, nil, head, build)
}

// nearBuildsAs is nearBuilds of one of several slots as tall as each
// other, all's height, nil for none; head is nil for one without.
func (s *shell) nearBuildsAs(key string, slot ui.Element, guess float32, all *ui.Signal[float32], head func(near func() bool), build func()) {
	c, pg := ui.Current(), s.cur
	h := max(ui.Untrack(c.Size().Get).Height, 600)
	n := &s.nearRooms
	if n.at != s.pagePath {
		n.at, n.y = s.pagePath, 0
	}
	at := s.pagePath + " " + key
	room := n.of[at]
	if room == nil {
		if n.of == nil {
			n.of = map[string]*nearRoom{}
		}
		// Where it lies is told after its first frame: the first of the
		// page build at once.
		room = &nearRoom{near: n.y < 2*h}
		n.of[at] = room
	}
	n.y += guess
	if s.foundNothing() {
		// The first thing a search found shows at the top of the page, where the
		// search before may have had this far down: the focus goes to it (#1823).
		room.near = true
	}
	near := ui.NewSignal(room.near)
	in, size := slot.InView(ui.InViewOptions{Margin: style.Pad(h, 0, h, 0)}), slot.Size()
	set := func(on bool) {
		room.near = on
		near.Set(on)
	}
	ui.Watch(func() [2]bool { return [2]bool{size.Get().Height > 0, in.Get()} }, func(v, _ [2]bool) {
		switch {
		case v[1]:
			set(true)
		case v[0]:
			// The frame that lays it out may tell its size first.
			c.Post(func() {
				if slot.Valid() && !in.Peek() {
					set(false)
				}
			})
		}
	})
	ui.Watch(size.Get, func(v, _ ui.Size) {
		if near.Peek() && v.Height > 0 {
			room.h = v.Height
			if all != nil {
				all.Set(v.Height)
			}
		}
	})
	slot.Style(style.MinHeight(func() float32 {
		switch {
		case near.Get():
			return 0
		case room.h > 0:
			return room.h
		case all != nil:
			return all.Get()
		}
		return guess
	}))
	slot.Children(func() {
		if head != nil {
			head(near.Get)
		}
		ui.Show(near, func() { s.inPage(pg, build) })
	})
}

// nearShelfTiles builds, of the n art tiles of the shelf keyed key, those
// in the view, or within the pane's width of it, with tile, which is given
// each one's place: those far to either side take their room, and build
// nothing.
func (s *shell) nearShelfTiles(key string, n int, tile func(i int)) {
	st := s.shelfScroll[s.pagePath+" "+key]
	if st == nil {
		for i := range n {
			tile(i)
		}
		return
	}
	width, pg := s.lk.tileWidth(), s.cur
	near := ui.NewMemo(func() [2]int {
		x, w, step := st.X(), s.paneWidth(), width+s.lk.gap
		from := min(max(int((x-w)/step), 0), n)
		return [2]int{from, min(max(int(math.Ceil(float64((x+2*w)/step))), from), n)}
	})
	for i := range n {
		ui.Box().Style(style.Width(width), style.NoShrink(true)).Children(func() {
			ui.Show(func() bool { at := near.Get(); return i >= at[0] && i < at[1] }, func() {
				s.inPage(pg, func() { tile(i) })
			})
		})
	}
}

// tileHeight is about how tall an art tile is: the cover, its title and
// subtitle, which leave room for the source mark, and the padding of a card.
func (k *look) tileHeight() float32 {
	h := k.cover + 8 + 1.25*k.bodySize() + 2 + max(1.25*k.smallSize(), sourceMarkSize)
	if pad := k.cardPad(); pad > 0 {
		h += 2*pad + 4
	}
	return h
}

// shelfHeight is about how tall a shelf of art tiles is, its title's row
// first.
func (k *look) shelfHeight() float32 { return 1.25*k.titleSize() + 28 + k.tileHeight() + 12 }
