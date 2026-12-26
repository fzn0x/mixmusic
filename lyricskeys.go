package main

import (
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/locales"
	"github.com/fzn0x/mixmusic/lyrics"
)

// The lyrics by keyboard and screen reader (#1613), wherever lyricsBody shows
// them: they are one stop of Tab, whose arrows go from line to line, Enter
// plays from the line, and Backspace goes back to the line sung, which screen
// readers read as the current one. The list keeps the focus and tells them the
// line its keys are on, as only the lines in view are made. A line's click
// stays its own: the keys choose no line (ListElement.Select), or a screen
// reader's press would choose it in place of playing from it.

// lyricsKeys is where the keys are in a list of lyrics: each list has its own,
// as the router keeps pages with lyrics, which are the same view.
type lyricsKeys struct {
	list ui.Element
	// visit is the page they are in, nil for lyrics beside the pages, and track
	// the song (lyricsTrackKey).
	visit *visit
	track string
	// last is the last row they go to: the credit's, where the lyrics have one.
	last int
	// at is the line they went to last, -1 for none yet.
	at *ui.Signal[int]
	// away is set from the key that moves them until one goes back to the line
	// sung or plays from a line, or the focus leaves the lyrics: they don't
	// follow the song meanwhile, however long a line takes to be read.
	away *ui.Signal[bool]
	// told is set once screen readers had their help and a key moved them, or
	// they took over: the list, which they have again as the song goes on from
	// a line, or the next song's, would read it out each time.
	told *ui.Signal[bool]
	// on is the line that shows the focus, -1 for none.
	on *ui.Memo[int]
	// hands is set while the lyrics made after these take the focus: from the
	// time these are made again with it, and until they have it themselves, as
	// lyrics may be made again before that, or the next song's take a while.
	hands bool
}

// here tells whether the keyboard is in the list: on it, showing its focus, or
// on a link in it. A click gives it the focus and shows none.
func (k *lyricsKeys) here() bool {
	return k.list.FocusVisible() || k.list.FocusWithin() && !k.list.Focused()
}

// visitMade is the visit of the page being made, nil beside the pages.
func (s *shell) visitMade() *visit {
	if s.cur == nil {
		return nil
	}
	return s.cur.visit
}

// visitShows tells whether what is in the page of v shows: beside the pages, or
// in the one in sight, of those that the router keeps.
func (s *shell) visitShows(v *visit) bool {
	return v == nil || s.here.visits[s.here.at] == v
}

// remakeKeys notes, as view is made again in the page of v, whether the
// keyboard is in its lyrics, whatever shows in their place.
func (view *lyricsScroll) remakeKeys(v *visit) {
	if k := view.keys; k != nil && k.visit == v && k.list.Valid() && ui.Untrack(k.here) {
		k.hands = true
	}
}

// makeKeys is the keys of ly, the lyrics of track, made anew for view in the
// page being made. They take over from the ones before while the keyboard is in
// these, where they are in the same song. Else, as for lyrics closed and opened
// again, they start over, and the lyrics follow the song.
func (s *shell) makeKeys(view *lyricsScroll, ly lyrics.Lyrics, track string) *lyricsKeys {
	was, v := view.keys, s.visitMade()
	k := &lyricsKeys{visit: v, track: track, last: len(ly.Lines)}
	if ly.Source == "" {
		k.last--
	}
	at, away := -1, false
	if was != nil && was.visit == v && was.hands {
		k.hands = true
		if was.track == track {
			at, away = min(was.at.Peek(), k.last), was.away.Peek()
		}
	}
	k.at, k.away, k.told = ui.NewSignal(at), ui.NewSignal(away), ui.NewSignal(k.hands)
	if s.visitShows(v) {
		view.dropKeys(k)
	}
	return k
}

// dropKeys puts k, nil for none, in the place of view's keys.
func (view *lyricsScroll) dropKeys(k *lyricsKeys) {
	was := view.keys
	view.keys = k
	if was != nil && was.away.Peek() && !view.keysAway() {
		// The view may not write signals as it is made.
		ui.Current().Post(func() {
			if !view.keysAway() {
				view.stopReading()
			}
		})
	}
}

// keysAway tells whether a key went to another line than the lyrics' own.
func (view *lyricsScroll) keysAway() bool { return view.keys != nil && view.keys.away.Peek() }

// lyricsKeysIn is what the keys of a lyrics view act on.
type lyricsKeysIn struct {
	ly     lyrics.Lyrics
	synced bool
	shift  time.Duration
	// active is the line sung now, -1 before the first.
	active func() int
	// holds tells whether Find in the lyrics holds them, which then follow no
	// song, and found is the line it found, -1 for none.
	holds func() bool
	found func() int
}

// lyricsKeys gives list, the lines of view, the keys k.
func (s *shell) lyricsKeys(view *lyricsScroll, k *lyricsKeys, list *ui.ListElement[lyricLine, int], in lyricsKeysIn) {
	c := ui.Current()
	k.list = list.Element
	el := s.pointerKeys(list.Focusable().FocusRing(false))
	list.Label(locales.EpisodeLyrics())
	if in.synced && !onPhone {
		el.Description(func() string {
			if k.told.Get() {
				return ""
			}
			return locales.LyricsKeys()
		})
	}
	// home is the line the keys are on until one moves them, as the lyrics show
	// it: the line found, or sung, or, in plain lyrics, the one they left. It is
	// -1 before the first.
	home := func() int {
		if in.holds() {
			if line := in.found(); line >= 0 {
				return line
			}
		}
		if in.synced {
			return in.active()
		}
		return k.at.Get()
	}
	k.on = ui.NewMemo(func() int {
		switch {
		case !el.FocusVisible():
			return -1
		case k.away.Get():
			return max(k.at.Get(), 0)
		}
		return max(home(), 0)
	})
	// back has the lyrics follow the song again at once, or hold the line found.
	back := func() {
		k.away.Set(false)
		view.stopReading()
		holds := ui.Untrack(in.holds)
		if !in.synced && !holds {
			return
		}
		if !holds {
			view.scrolled = ui.Untrack(in.active)
		}
		line := max(ui.Untrack(home), 0)
		c.Post(func() { list.ScrollTo(line, mygostyle.Center, lyricsGlide) })
	}
	// left has them start over next time, as the keyboard is no longer there.
	left := func() {
		// Screen readers would find the line where they were, and read it by
		// itself once the song comes to it.
		list.ActiveDescendant(ui.Element{})
		k.told.Set(false)
		if in.synced {
			k.at.Set(-1)
		} else if ui.Untrack(in.holds) {
			k.at.Set(ui.Untrack(home))
		}
		switch {
		case !k.away.Peek():
		case ui.Untrack(el.Focused):
			// To a press in them, which they stay under, as after a scroll.
			k.away.Set(false)
			view.read()
		default:
			back()
		}
	}
	if k.hands {
		c.Post(func() {
			if !el.Valid() {
				return // made again already: the ones after take it
			}
			resting := view.rest.Valid() && view.rest.Focused()
			if !el.Focused() && !resting && (c.Root().FocusWithin() || c.FocusInOverlay()) {
				// The user went elsewhere meanwhile, as to another page.
				k.hands = false
				left()
				return
			}
			// After view.rest, which takes it before the next layout where the
			// whole window is made again.
			list.AutoFocus(ui.FocusOptions{PreventScroll: true})
			if k.away.Peek() || !in.synced {
				list.ScrollTo(max(k.at.Peek(), 0), mygostyle.Center)
			}
		})
	}
	ui.Watch(el.Focused, func(on, _ bool) {
		if !on || !k.hands {
			return
		}
		// Once it settled: made again, the window gives it to view.rest too.
		c.Post(func() {
			if !el.Valid() {
				return
			}
			k.hands = false
			if !k.here() {
				left()
			}
		})
	})
	ui.Watch(el.FocusVisible, func(on, _ bool) {
		if !on {
			return
		}
		view.keys = k
		// The line they are on may be out of sight, as the user scrolled.
		line := ui.Untrack(k.on.Get)
		if first, end := list.Visible(); line <= first || line >= end-1 {
			if !k.away.Peek() {
				view.stopReading()
			}
			list.ScrollTo(line, mygostyle.Center)
		}
	})
	ui.Watch(k.here, func(on, was bool) {
		if was && !on && !k.hands {
			left()
		}
	})
	// The same as the song goes on from the line that Enter played, or
	// Backspace went back to, which screen readers are still on.
	type followed struct{ follows, there bool }
	ui.Watch(func() followed {
		at := k.at.Get()
		return followed{in.synced && !k.away.Get() && at >= 0, at == max(in.active(), 0)}
	}, func(now, was followed) {
		if now.follows && was.follows && !now.there {
			list.ActiveDescendant(ui.Element{})
			k.at.Set(-1)
		}
	})
	el.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || !ui.Untrack(el.FocusVisible) {
			return false
		}
		from := k.at.Peek()
		if !k.away.Peek() {
			from = ui.Untrack(home)
		}
		holds := ui.Untrack(in.holds)
		first, end := list.Visible()
		page := max(end-first-1, 1)
		to := from
		switch ev.Key {
		case ui.KeyDown:
			to++
		case ui.KeyUp:
			to--
		case ui.KeyPageDown:
			to += page
		case ui.KeyPageUp:
			to -= page
		case ui.KeyHome:
			to = 0
		case ui.KeyEnd:
			to = k.last
		case ui.KeyEnter:
			if !in.synced || from < 0 || from >= len(in.ly.Lines) {
				return false
			}
			if !ev.Repeat && !s.st.Loading {
				s.seekLine(in.ly.Lines[from], in.shift)
				// Beside a line found, which the lyrics hold, they stay here.
				k.at.Set(from)
				k.away.Set(holds)
				if !holds {
					view.stopReading()
				}
			}
			return true
		case ui.KeyBackspace:
			if !in.synced {
				return false
			}
			to = max(ui.Untrack(in.active), 0)
			if !holds {
				k.at.Set(to)
				back()
				return true
			}
		default:
			return false
		}
		if past := to < 0 || to > k.last; past && television() && (from <= 0 && to < 0 || from == k.last) {
			// A remote's arrows leave the lyrics past their ends (tvremote.go).
			return false
		}
		to = min(max(to, 0), k.last)
		k.told.Set(true)
		k.at.Set(to)
		k.away.Set(true)
		view.reading.Set(true)
		if glides(from, to, false) {
			list.ScrollTo(to, mygostyle.Center, lyricsGlide)
		} else {
			list.ScrollTo(to, mygostyle.Center)
		}
		return true
	})
}

// lyricsKeysRow has row, line i of the list of k, show the focus while the keys
// are on it, and tells screen readers so, and whether it is the line sung, if
// the lyrics follow the song.
func (s *shell) lyricsKeysRow(k *lyricsKeys, row ui.Element, i int, stage bool, sung func() bool) {
	ink, width, radius := s.lk.accent, s.lk.theme.FocusRingWidth, s.lk.radiusSm
	if stage {
		ink = stageInk
	}
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if ui.Untrack(k.on.Get) == i {
			p.Border(ui.Rect{X: r.X + 8, Y: r.Y + 1, W: r.W - 16, H: r.H - 2}, ink, width, radius)
		}
	})
	ui.Effect(func() {
		// Not as the song goes on to the line: they would read each over it.
		if k.on.Get() == i && k.at.Get() == i {
			k.list.ActiveDescendant(row)
		}
		row.Repaint()
	})
	if sung == nil {
		return
	}
	if onPhone {
		// A phone's screen readers know no current item: a selected one.
		row.AccessSelected(sung)
	}
	ui.Effect(func() {
		if sung() {
			row.Current(ui.CurrentItem)
		} else {
			row.Current(ui.CurrentNone)
		}
	})
}
