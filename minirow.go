package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// The mini player's transport row (#371): shuffle, previous, play, next
// and repeat, then the like, dislike and volume buttons. The artwork gives
// up its room to it (miniRoom), so that every button fits at every size
// the window takes; its gaps grow with the room it has. Where a row has no
// room for a button, as in a window narrower than the window takes, the
// mini player's menu holds it, rather than the row running out of the
// window.

// miniOptional is a button of the transport row that can go into the mini
// player's menu, as a bit of a set.
type miniOptional uint8

const (
	miniShuffle miniOptional = 1 << iota
	miniRepeat
	miniLike
	miniDislike
	// miniSkips are an episode's skip buttons, back and forward, which
	// go into the menu last (#647).
	miniSkips
	// miniMute is the volume's button, which a strip too narrow for the
	// volume leaves to the menu (#608).
	miniMute
)

// The widths of the transport row's buttons: those that are always there,
// previous, play, next and the volume, and the others.
const (
	miniAlways  = 30 + 40 + 30 + 32
	miniToggles = 28 // shuffle and repeat
	miniRating  = 32 // like and dislike
	miniSkip    = 30 // each of an episode's skips
)

// miniRow is how the transport row lays out: the buttons it leaves out,
// the gap between the transport's buttons, and the gap after them.
type miniRow struct {
	hidden        miniOptional
	gap, groupGap float32
}

// shows reports whether the row shows the button b.
func (r miniRow) shows(b miniOptional) bool { return r.hidden&b == 0 }

// miniRowOf lays out the transport row in a width w, with the like and
// dislike buttons when rated: its gaps go from 2 and 4 to 6 and 12 as it
// has room. Where the narrowest gaps leave no room for every button,
// repeat goes first, then shuffle, the dislike and the like.
func miniRowOf(w float32, rated bool) miniRow { return miniRowWith(w, rated, false) }

// miniRowWith is miniRowOf, with an episode's skip buttons when skips is
// set, which go after the like. Without them, its row doesn't count them
// as hidden: the menu holds none.
func miniRowWith(w float32, rated, skips bool) miniRow {
	var r miniRow
	if !rated {
		r.hidden = miniLike | miniDislike
	}
	if !skips {
		r.hidden |= miniSkips
	}
	for _, b := range []miniOptional{0, miniRepeat, miniShuffle, miniDislike, miniLike, miniSkips} {
		r.hidden |= b
		need, gaps := float32(miniAlways), 2
		for _, o := range []miniOptional{miniShuffle, miniRepeat} {
			if r.shows(o) {
				need += miniToggles
				gaps++
			}
		}
		if r.shows(miniSkips) {
			need += 2 * miniSkip
			gaps += 2
		}
		for _, o := range []miniOptional{miniLike, miniDislike} {
			if r.shows(o) {
				need += miniRating
			}
		}
		// The gap after the transport counts twice: it parts two groups.
		extra := w - need - float32(gaps)*2 - 4
		if extra < 0 && b != miniSkips {
			continue
		}
		share := max(extra, 0) / float32(gaps+2)
		r.gap, r.groupGap = 2+min(share, 4), 4+min(2*share, 8)
		if !skips {
			r.hidden &^= miniSkips
		}
		return r
	}
	return r
}

// miniHiddenItems are the menu's items of the buttons the transport row
// has no room for, as the frame before laid it out, before a separator.
func (s *shell) miniHiddenItems(m *ui.Menu) {
	r := miniRow{hidden: s.mini.hidden}
	cur, ok := s.st.Current()
	hid := false
	if !r.shows(miniShuffle) {
		hid = true
		m.Item(locales.PlayerShuffle()).Checked(s.st.Shuffle).OnClick(func() {
			s.p.ToggleShuffle()
		})
	}
	if !r.shows(miniRepeat) {
		hid = true
		_, label := repeatOf(s.st.Repeat)
		m.Item(label).OnClick(func() {
			s.p.CycleRepeat()
		})
	}
	if ok && cur.Track.Source != media.SourceRadio && !r.shows(miniLike) {
		hid = true
		liked := s.a.IsLiked(cur.Track.ID)
		m.Item(locales.PlayerLike()).Checked(liked).OnClick(func() {
			s.setLiked(cur.Track, !liked)
		})
	}
	if ok && cur.Track.Source != media.SourceRadio && !r.shows(miniDislike) {
		hid = true
		disliked := s.a.IsDisliked(cur.Track.ID)
		m.Item(locales.PlayerDislike()).Checked(disliked).OnClick(func() {
			s.setDisliked(cur.Track, !disliked)
		})
	}
	if s.skipsShow() && !r.shows(miniSkips) {
		hid = true
		m.Item(s.skipLabel(false)).OnClick(func() {
			s.skip(false)
		})
		m.Item(s.skipLabel(true)).OnClick(func() {
			s.skip(true)
		})
	}
	if !r.shows(miniMute) {
		hid = true
		m.Item(locales.VolumeMute()).Checked(s.st.Muted).OnClick(func() {
			s.p.ToggleMute()
		})
	}
	if hid {
		m.Separator()
	}
}

// miniMenu is the mini player's menu, on a right click: the buttons its
// window has no room for, the panels' of a strip, then the speed of what
// plays, the pitch of songs, the sound mood, the sleep timer, the floating
// lyrics, the Video window, and the shape of the mini player.
func (s *shell) miniMenu(m *ui.Menu) {
	s.miniHiddenItems(m)
	s.miniPanelItems(m)
	s.miniVideoItems(m)
	s.speedItems(m)
	s.pitchItems(m)
	s.moodItems(m)
	s.sleepItems(m)
	s.floatingLyricsItems(m)
	s.miniShapeItems(m)
}
