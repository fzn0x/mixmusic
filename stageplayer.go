package main

// The player of the full-screen lyrics in a wide window (#1730): the cover at
// the left, half as large again as a page's, and under it the title, the artist
// and the album, a slim line of the song that seeks, with the time played and
// the time left, and the buttons.

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

const (
	// stagePlayerH is about how high what is under the stage's cover is, for
	// the cover to leave it room.
	stagePlayerH = 210
	// stageLineLow is how thick the line of the song is, and stageLineHigh while
	// the pointer is on it.
	stageLineLow, stageLineHigh = 5, 9
	// stagePlayerW is the least the player is wide: its five buttons with room
	// between them.
	stagePlayerW = 250
)

// stageCoverSize is the size of the cover in a window w wide and h high: about
// a third of the one and three fifths of the other, with its player under it.
func stageCoverSize(w, h float32) float32 {
	return max(min(0.62*h, 0.34*w, h-stagePlayerH-48), 120)
}

// stageSideWidth is how much of a window w wide the cover and its player take:
// half of it, or less beside the covers of the queue, and in a small window,
// for the lyrics to keep their room.
func stageSideWidth(w float32, st lyricStyle) float32 {
	if st.clear && w >= stageQueueFrom {
		return 0.5 * w
	}
	return 0.42 * w
}

// stageSide is the left side of the stage: the cover, and the player under it,
// as wide.
func (s *shell) stageSide(t media.Track, w, h float32, st lyricStyle) {
	k := &s.lk
	size := stageCoverSize(w, h)
	ui.Column().Style(style.Width(stageSideWidth(w, st)), style.Height(h), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		s.stageCover(t, size, st)
		ui.Column().Style(style.Width(max(size, stagePlayerW)), style.PaddingTop(20), style.Gap(2), style.Align(style.Center)).Children(func() {
			line := func(text string, size float32, weight style.Weight, ink style.Color) {
				ui.Text(text).Style(style.FontSize(size), style.FontWeight(weight), style.TextColor(ink), style.TextAlign(style.Center), style.MaxLines(1), style.MaxWidth(style.Percent(100)))
			}
			line(t.Title, k.size(1.125), 700, stageInk)
			by := names(t.Artists)
			if t.Album != nil && t.Album.Name != "" {
				by += " · " + t.Album.Name
			}
			line(by, k.bodySize(), 400, stageDim)
			s.stageQuality(style.Center)
			wide := max(size-72, stagePlayerW)
			s.stageSeek(wide)
			s.stageTransport(t, wide, stageMutes(w, h))
		})
	})
}

// stageBadge are the colours of the quality's badge on the stage: white under the
// pointer or a finger, for the light that comes under it then.
var stageBadge = badgeInks{ink: stageDim, lit: stageInk, hover: stageInk.Alpha(0.08), press: stageInk.Alpha(0.12)}

// stageQuality is the badge of the quality of what plays, a button at the side of
// the column under the artist, unless the user hid it. Its row is as high as the
// outlines alone, and stays while the quality isn't known, so that nothing moves
// as they come: the button, high enough for a finger, reaches over the gaps.
func (s *shell) stageQuality(side style.Alignment) {
	ui.Show(s.lyricsBadge, func() {
		slot := ui.Row().Style(style.Height(s.lk.captionSize()+8), style.NoShrink(true), style.Align(style.Center), style.AlignSelf(side))
		if side == style.Start {
			// The outlines start where the lines over them do.
			slot.Style(style.MarginStart(-qualityButtonPad))
		}
		slot.Children(func() {
			ui.DynamicOn(s.qualityPlaying, func(q app.AudioQuality) {
				if marks := qualityMarks(q); len(marks) > 0 {
					s.stageRing(s.qualityButton("stage-quality", q, marks, stageBadge))
				}
			})
		})
	})
}

// lyricsBadge is whether the full-screen and the floating lyrics show the badge.
func (s *shell) lyricsBadge() bool { return s.prefs.Get().LyricsQuality }

// stageSeek is the line of the song, w wide with the times at its ends, which
// marks what the player bar's does: the parts passed over, the loop, the
// highlight. A live stream shows that it is, as there (progress).
func (s *shell) stageSeek(w float32) {
	k := &s.lk
	// The room at the slider's ends, where the theme's own has its knob.
	pad := ui.Untrack(ui.Current().Theme).Space(5) / 2
	live := ui.NewMemo(func() bool { return s.play.Get().Live })
	ui.Row().Key("stage-seek").Direction(ui.LeftToRight).Style(style.Gap(12-pad), style.Width(w), style.Height(28), style.MarginTop(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Show(live, func() {
			s.seeking, s.seekBy, s.seekLoad = false, nil, ""
			ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.TextColor(stageInk))
		}, func() {
			b := s.seekBar()
			// As wide at both ends, for the longest the track has: "-1:29:59".
			room := func() float32 { return max(0.66*k.smallSize()*float32(len("-"+clock(b.dur.Get()))), 46) }
			clockText := func(text func() string, align style.Alignment) {
				besideBar(ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(stageDim), style.FontFeatures("tnum"), style.Width(room), style.NoShrink(true), style.TextAlign(align), style.SingleLine(true)))
			}
			clockText(func() string { return clock(time.Duration(b.at.Get() * float64(time.Second))) }, style.Start)
			s.holdBar(b, func() ui.Element { return s.stageSeekLine(b, pad) })
			clockText(func() string {
				return "-" + clock(max(b.dur.Get()-time.Duration(b.at.Get()*float64(time.Second)), 0))
			}, style.End)
		})
	})
}

// stageSeekLine is the slider of b, a line that thickens under the pointer, pad
// within its box at each end.
func (s *shell) stageSeekLine(b seekBar, pad float32) ui.Element {
	most := func() float64 { return max(b.dur.Get().Seconds(), 1) }
	sl := s.tellsPlace(ui.SliderBase(b.at, func() float64 { return 0 }, most).Key("seek").KeepFocus().
		Style(style.Height(20), style.Grow(1), style.MinWidth(0), style.Padding(0, pad)).
		Label(locales.PlayerSeek()), b.at, most, func(at float64) string { return seekWords(at, b.dur.Get()) })
	s.stageRing(sl)
	over, held := ui.NewSignal(false), ui.NewSignal(false)
	sl.OnPress(held.Set)
	s.markTip(sl, func() time.Duration { return b.dur.Get() }, pad, false, over.Set)
	thick := ui.AnimateTo(func() float32 { return b2f(over.Get() || held.Get()) }, ui.Animation{Duration: 160 * time.Millisecond})
	ui.Effect(func() {
		b.at.Get()
		b.dur.Get()
		thick.Get()
		// What the marks show: the loops, the track, the settings.
		s.loopTicks().Get()
		s.play.Get()
		s.prefs.Get()
		sl.Repaint()
	})
	return sl.Draw(func(p *ui.Painter, r ui.Rect) {
		high := stageLineLow + (stageLineHigh-stageLineLow)*thick.Peek()
		line := ui.Rect{X: r.X + pad, Y: r.Y + (r.H-high)/2, W: r.W - 2*pad, H: high}
		rest := float32(0.24)
		if s.lk.strong {
			rest = 0.5
		}
		p.Fill(line, stageInk.Alpha(rest), high/2)
		share := float32(min(max(b.at.Peek()/max(b.dur.Peek().Seconds(), 1), 0), 1))
		p.Clip(line, high/2, func() {
			p.Fill(ui.Rect{X: line.X, Y: line.Y, W: line.W * share, H: high}, stageInk.Alpha(0.9), 0)
		})
		// The marks in the stage's ink, as the theme's is for its own ground.
		k := s.lk
		k.text, k.accent, k.muted = stageInk, stageInk, stageDim
		s.marks().paint(p, &k, line, b.dur.Peek(), false)
	})
}

// stageMutes tells whether the stage of a window w wide and h high has a mute
// button: not a phone's, on its side here, which has none elsewhere to take it
// back with.
func stageMutes(w, h float32) bool {
	return !onPhone || television() || min(w, h) >= phoneWidth
}

// stageTransport are the buttons under the line, w wide: the volume at one end,
// if mute, the like at the other, and between them the previous track, play or
// pause, and the next.
func (s *shell) stageTransport(t media.Track, w float32, mutes bool) {
	gap := float32(14)
	if w < 270 {
		gap = 10
	}
	ui.Row().Key("stage-controls").Direction(ui.LeftToRight).Style(style.Width(w), style.MarginTop(10), style.Align(style.Center), style.Justify(style.SpaceBetween)).Label(locales.LyricsStageControls()).Children(func() {
		none := func() { ui.Box().Style(style.Width(36)) } // the others keep their places
		if mutes {
			mute := func() string { name, _ := muteOf(s.play.Get()); return name }
			label := func() string { _, label := muteOf(s.play.Get()); return label }
			s.wheelVolume(s.stageButton("stage-mute", mute, label, 36, 18, false)).OnClick(func() { s.p.ToggleMute() })
		} else {
			none()
		}
		ui.Row().Direction(ui.LeftToRight).Style(style.Gap(gap), style.Align(style.Center)).Children(func() {
			s.stageButton("stage-previous", is("previous"), is(locales.CmdPlayerPrevious()), 40, 20, false).OnClick(func() { s.p.Previous() })
			name := func() string { n, _ := toggleOf(s.play.Get()); return n }
			label := func() string { _, l := toggleOf(s.play.Get()); return l }
			s.stageButton("stage-toggle", name, label, 52, 22, true).OnClick(func() { s.p.Toggle() })
			s.stageButton("stage-next", is("next"), is(locales.CmdPlayerNext()), 40, 20, false).OnClick(func() { s.p.Next() })
		})
		if t.Source == media.SourceRadio {
			none() // a station is no song to like
			return
		}
		liked := func() bool { return s.likedNow(t.ID) }
		tip := func() string {
			if liked() {
				return locales.PlayerUnlike()
			}
			return locales.PlayerLike()
		}
		// Filled, in the stage's ink: a theme's accent is for its own ground.
		heart := func() *ui.SVG {
			if liked() {
				return solidIcons["heart"]
			}
			return icon("heart")
		}
		like := s.stageGlyph("stage-like", heart, is(locales.PlayerLike()), 36, 18, false).Tooltip(tip)
		s.asToggle(like, liked, func() { s.setLiked(t, !s.a.IsLiked(t.ID)) })
	})
}
