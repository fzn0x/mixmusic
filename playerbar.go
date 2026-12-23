package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// playerBar shows what plays, the transport and where it is in the track,
// and the volume; the next track waits in view under the current one. It
// runs across the window's foot, or floats over it as a raised card. In
// a tablet's two panes, from 600 to 940 wide, its parts sit closer, and
// what plays gives up its room first: the buttons at the end keep theirs.
func (s *shell) playerBar() {
	k := &s.lk
	gap, end, floatEnd := float32(24), float32(24), float32(20)
	infoLeast, midLeast, sideLeast, midGrow := float32(220), float32(320), float32(220), float32(1.6)
	if s.twoPanes {
		gap, end, floatEnd, infoLeast, midLeast, sideLeast, midGrow = 12, 12, 12, 0, 200, 0, 1
		if s.skipsShow() {
			// Room for an episode's skip buttons, which what plays gives up.
			midLeast = 232
		}
	}
	// TODO(mygo 1.0): .Height(k.player) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(k.player), style.NoShrink(true), style.PaddingStart(16), style.PaddingEnd(end), style.Gap(gap))
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingEnd is an attribute now: put s.PaddingEnd(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .PaddingStart is an attribute now: put s.PaddingStart(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
		bar.Margin(0, floatMargin, floatMargin).PaddingStart(9).PaddingEnd(floatEnd).Radius(k.radius).Background(s.panelFill(k.surface2)).
			Shadow(0, 6, 20, -6, style.RGBA(0, 0, 0, float32(shade)))
	} else {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		bar.Background(s.panelFill(k.surface)).BorderWidth(1, 0, 0, 0).BorderColor(k.border)
	}
	s.groundUnderBar(bar)
	bar.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(infoLeast), style.Gap(12)).Children(func() { s.nowPlayingInfo() })
		ui.Column().Style(style.Grow(midGrow), style.Basis(0), style.MinWidth(midLeast), style.Gap(6), style.Align(style.Center)).Children(func() {
			s.transport(!s.twoPanes)
			s.progress()
		})
		side := ui.Row().Style(style.Gap(4), style.Justify(style.End))
		if s.twoPanes {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			side.Shrink(0)
		} else {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Basis is an attribute now: put s.Basis(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			side.Grow(1).Basis(0).MinWidth(sideLeast)
		}
		side.ContextMenu(s.arrangeMenu)
		side.Children(func() { s.playerSide() })
	})
}

// barRoom is the height the player bar takes at the window's foot, with
// the margin under it when it floats.
func (k *look) barRoom() float32 {
	if k.floating {
		return k.player + floatMargin
	}
	return k.player
}

func (s *shell) nowPlayingInfo() {
	c := ui.Current()
	k := &s.lk
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ok {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(k.words(locales.PlayerPickSomething())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		return
	}
	t := cur.Track
	// The artwork fills a short bar, but its margins.
	size := float32(62)
	if k.player < 80 {
		size = k.player - 16
	}
	// The full-screen player's button shows over it on hover (#605).
	s.coverWithFullPlayer(size, func() {
		// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
		art := s.buttonBase().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
		art.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
		art.OnClick(func() {
			s.navigate("/now-playing")
		})
		art.Children(func() { s.cover("player-cover", t.Artwork, size, false) })
	})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if t.Album != nil && t.Album.ID != "" {
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			link := s.buttonBase().Style(style.Justify(style.Start), style.MinWidth(0), style.Cursor(style.CursorPointer)).Label(t.Title)
			link.OnClick(func() {
				s.navigate(albumPath(t.Album.ID))
			})
			link.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
			})
		} else {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
		}
		ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
			s.sourceMark(t.Source, false)
			s.downloadMarkInline("player-dl", t, false)
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.artistsLine(t)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
			s.moodName()
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if next, ok := s.st.UpNext(); ok && next.Track.ID != t.ID && s.panel != "queue" {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			if w, _ := c.Size(); w >= 1100 {
				// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.PlayerUpNextLine(next.Track.Title, names(next.Track.Artists))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			}
		}
	})
	ui.Row().Style(style.NoShrink(true)).Children(func() {
		if !hides(s.set.PlayerBar, barLike) {
			s.likeButton("player-like", t, 18)
		}
		// Two panes leave it to the now playing sheet.
		if !s.twoPanes && !hides(s.set.PlayerBar, barDislike) {
			s.dislikeButton("player-dislike", t, 18)
		}
	})
}

// artistsLine is the line under the title of t, which plays: its
// artists, and how it plays, where it plays from elsewhere, at another
// speed, or waits.
func (s *shell) artistsLine(t media.Track) string {
	line := names(t.Artists)
	if src := s.st.Source; src != nil {
		switch {
		case src.Mode == player.ModeStream && src.Track.ID != t.ID:
			line = locales.PlayerViaYouTube(line)
		case src.Mode == player.ModeConnect:
			line = locales.PlayerOnSpotify(line)
		}
	}
	// While MixMusic plays it at another speed than its own, or another
	// pitch (pitch.go).
	if sp := s.heardSpeed(); sp > 0 && sp != 1 && s.st.Source != nil {
		line = locales.PlayerSpeed(line, s.barSpeed(sp))
	}
	line = s.pitchLine(line)
	// A phone's bar opens the now playing sheet as it's tapped: it names
	// the sound mood that plays in its line, with no button of its own.
	if onPhone && s.st.Mood.On() {
		line = locales.PlayerSpeed(line, moodTitle(s.st.Mood))
	}
	if s.st.Waiting {
		line = locales.PlayerWaiting(line)
	}
	return line
}

// likeButton likes a track, or no longer.
func (s *shell) likeButton(key string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return // a station is no song to like (#924)
	}
	on := s.a.IsLiked(t.ID)
	label := locales.PlayerLike()
	if on {
		label = locales.PlayerUnlike()
	}
	if s.ratingButton(key, "heart", label, on, size) {
		s.setLiked(t, !on)
	}
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(key string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return
	}
	on := s.a.IsDisliked(t.ID)
	label := locales.PlayerDislike()
	if on {
		label = locales.PlayerUndislike()
	}
	if s.ratingButton(key, "dislike", label, on, size) {
		s.setDisliked(t, !on)
	}
}

// ratingButton is a 32px button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. It reports whether it was clicked.
func (s *shell) ratingButton(key, name, label string, on bool, size float32) bool {
	k := &s.lk
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)
	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	clicked := b.Clicked()
	b.Children(func() {
		svg := icons[name]
		if on {
			svg = solidIcons[name]
		}
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(svg).Style(style.FontSize(size), style.TextColor(ink))
	})
	return clicked
}

// setLiked likes a track or no longer, beside the main thread: liking a
// Spotify track asks Spotify. Liking a disliked track takes the dislike
// back, which the player hears of at once.
func (s *shell) setLiked(t media.Track, on bool) {
	if t.Source == media.SourceRadio {
		return // a station is no song to like (#924)
	}
	// A phone's tick, as the heart fills or empties (#910).
	if on {
		tick(feelLight)
	} else {
		tick(feelSelection)
	}
	if on && s.a.IsDisliked(t.ID) {
		s.p.Disliked(t.ID, false)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetLiked(ctx, t, on)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}()
}

// restoreLiked likes a track again, as an undo does, with the time it was
// first liked at (media.Track.Added), when t has it.
func (s *shell) restoreLiked(t media.Track) {
	tick(feelLight)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.RestoreLiked(ctx, t)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	}()
}

// dislikeBeside runs the work of a dislike beside the main thread: the
// library keeps it, and YouTube Music hears of it. A test runs it at once,
// before setDisliked goes on, as a busy computer can.
var dislikeBeside = func(work func()) { go work() }

// setDisliked dislikes a track or no longer. The player hears of it at
// once, and moves on from the track if it plays, while the settings skip
// disliked songs; the library keeps it, and YouTube Music hears of it,
// beside the main thread. A dislike says so at once, in a toast whose undo
// takes it back, likes the track again if it was liked, and goes back to
// it where it was if it played.
func (s *shell) setDisliked(t media.Track, on bool) {
	if t.Source == media.SourceRadio {
		return
	}
	// The undo gives back the like the dislike takes, with the like's time
	// (#1249): read before the dislike goes beside the main thread, which
	// can take the like back from the library before this goes on. The
	// undo likes a copy of the track: t itself is read by the goroutine.
	liked := on && s.a.IsLiked(t.ID)
	again := t
	if liked {
		again.Added = s.svc.Collection.LikedTime(t.ID)
	}
	s.p.Disliked(t.ID, on)
	dislikeBeside(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := s.svc.Collection.SetDisliked(ctx, t, on)
		s.update(func() {
			if err != nil {
				// The library keeps what it had: the player too.
				s.p.Disliked(t.ID, !on)
				s.notes = append(s.notes, noticeOf(err))
			}
		})
	})
	if !on {
		return
	}
	back := func() {}
	if cur, ok := s.st.Current(); ok && cur.Track.ID == t.ID && s.set.SkipDisliked {
		uid, at := cur.UID, s.st.Position
		playing := s.st.Playing || s.st.Loading || s.st.Waiting && s.st.WillPlay
		back = func() { s.p.Return(uid, at, playing) }
	}
	s.actionToasts = append(s.actionToasts, actionToast{locales.PlayerDisliked(t.Title), locales.PlayerUndo(), func() {
		s.p.Disliked(t.ID, false)
		if liked {
			s.restoreLiked(again)
		} else {
			s.setDisliked(t, false)
		}
		back()
	}})
}

// transport is previous, play or pause, and next, between shuffle and
// repeat where ends is set: the bar of two panes leaves those to the now
// playing sheet. While an episode plays, its skip buttons sit inside
// previous and next (skip.go), and the buttons sit closer, so that the row
// fits a phone's sheet.
func (s *shell) transport(ends bool) {
	k := &s.lk
	_, hasTrack := s.st.Current()
	skips := s.skipsShow()
	gap := float32(12)
	if skips {
		gap = 8
	}
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(gap)).Children(func() {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if ends && s.iconButton("shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 18).Clicked() {
			s.p.ToggleShuffle()
		}
		s.roundButton("previous", "previous", locales.PlayerPrevious(), false, false).OnClick(func() {
			s.p.Previous()
		})
		if skips {
			s.skipRound("skip-back", false, 36)
		}
		name, label := toggleOf(s.st)
		main := s.roundButton("toggle", name, label, true, s.st.Loading || !hasTrack && len(s.st.Queue) == 0)
		if pulses(s.st) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
			main.Style(ui.LiveOpacity(0.55 + 0.45*main.Loop("busy", 900*time.Millisecond, ui.EaseInOut)))
		}
		main.OnClick(func() {
			s.p.Toggle()
		})
		if skips {
			s.skipRound("skip-forward", true, 36)
		}
		s.roundButton("next", "next", locales.PlayerNext(), false, false).OnClick(func() {
			s.p.Next()
		})
		rep, label := "repeat", locales.PlayerRepeatOff()
		switch s.st.Repeat {
		case player.RepeatAll:
			label = locales.PlayerRepeatAll()
		case player.RepeatOne:
			rep, label = "repeatOne", locales.PlayerRepeatOne()
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if ends && s.iconButton("repeat", rep, label, s.st.Repeat != player.RepeatOff, 18).Clicked() {
			s.p.CycleRepeat()
		}
	})
	_ = k
}

// toggleOf is the icon and the label of the play button, which tells
// what it does: a track that loads can't be paused, and one that waits for
// the network plays once it's back unless paused.
func toggleOf(st player.State) (name, label string) {
	switch {
	case st.Waiting && st.WillPlay:
		return "pause", locales.PlayerPauseWaiting()
	case st.Waiting:
		return "play", locales.PlayerPlayWaiting()
	case st.Loading:
		return "play", locales.PlayerLoading()
	case st.Playing:
		return "pause", locales.PlayerPause()
	}
	return "play", locales.PlayerPlay()
}

// pulses reports whether the play button pulses: while the track buffers,
// or waits for the network to play.
func pulses(st player.State) bool { return st.Buffering || st.Waiting && st.WillPlay }

// progress shows where the track is, and seeks once the user lets go. A
// live stream shows that it is, in place of a time and a length, and has
// no seeking; nor has a track that loads, as it can't be paused either,
// but on a phone or a tablet, a drag the load came in the middle of seeks
// once it sounds (holdSeek, seekFrame). Of the seek bars that show
// at once, as the player bar's under the now playing sheet's, or beside
// the Now playing page's, the one pressed holds the seek (ownSeek).
func (s *shell) progress() {
	k := &s.lk
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.st.Live {
		s.seeking, s.seekBy, s.seekLoad = false, nil, ""
		ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Width(44), style.TextAlign(style.End))
			edge := 1.0
			// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep edge in a *ui.Signal and pass it
			ui.Slider(&edge, 0, 1).Key("seek").Style(style.Grow(1), style.MinWidth(0)).Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box().Style(style.Width(44))
		})
		return
	}
	cur, ok := s.st.Current()
	dur := s.st.Duration
	if dur <= 0 && ok {
		dur = ms(cur.Track.DurationMs)
	}
	if !s.seeking {
		s.seekTo = s.st.Position.Seconds()
	}
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		s.automixCountdown()
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(time.Duration(s.seekTo*float64(time.Second)))).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44), style.TextAlign(style.End))
		seek := s.seekSlider(&s.seekTo, max(dur.Seconds(), 1)).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
			Label(locales.PlayerSeek())
		g := holdSeek(seek, &s.seekPin, cur.UID, !ok, s.st.Loading)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		switch {
		case s.ownSeek(g.h, g.held):
			if !g.held && (g.gone || onPhone && !g.letGo) {
				// Nor does a handle of the loop the press took move.
				s.loopDrag.grab = 0
			}
			grabbed := s.dragLoop(seek, g.held, dur, s.seekTo)
			if g.held {
				s.seeking = true
			} else {
				s.letGoSeek(cur, ok, grabbed || g.gone, g.letGo)
			}
		case s.seekBy == nil && ok && seek.Changed():
			// The keys' steps, on a bar no press holds.
			s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
		}
		// TODO(mygo 1.0): .FontSize(k.captionSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clockLength(dur)).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(44))
	})
}

// ownSeek reports whether the seek bar of h, which a finger or the pointer
// holds while held, holds the seek, and only then may set s.seeking and
// seek: the bars that show at once share it. A press takes it from any
// other bar, and from a seek that waited for the track to load (seekFrame);
// the bar that held it keeps it to the frame it lets go in.
func (s *shell) ownSeek(h *seekHold, held bool) bool {
	if held && s.seekBy != h {
		s.seekBy, s.seekLoad, s.seeking = h, "", false
	}
	if s.seekBy != h {
		return false
	}
	s.seekSeen = true
	return true
}

// letGoSeek ends the seek of the bar that held it, let go of in this frame:
// it seeks where the bar was let go. Nothing seeks when ended says the
// loop's handle took the release, or the track the press began on went,
// nor on a phone or a tablet when the sheet or the page took the finger,
// which went up or down from the bar at first (#1222): the bar went to
// where the finger landed, and isn't let go (letGo). Let go there while
// the track loads, the bar holds where it was let go until the track
// sounds (seekFrame): the player moves no track that loads.
func (s *shell) letGoSeek(cur player.Item, ok, ended, letGo bool) {
	s.seekBy, s.seeking = nil, false
	switch {
	case ended || !ok || onPhone && !letGo:
	case onPhone && s.st.Loading:
		s.seeking, s.seekLoad, s.seekAt = true, cur.UID, s.st.Position
	default:
		s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
	}
}

// seekFrame keeps the seek between the main window's frames: a seek let go
// of while the track loaded seeks once it sounds, unless another track
// plays, it failed, or it went back meanwhile, as Previous starts it over,
// or on, as it played without frames, the phone locked (seekStray). A
// seek whose bar the view built no more in its last pass, as the sheet
// closed under the finger, ends without seeking. The view calls it as it
// starts.
func (s *shell) seekFrame() {
	if s.seekLoad == "" {
		if s.seekBy != nil {
			if !s.seekSeen {
				s.seekBy, s.seeking = nil, false
			}
			s.seekSeen = false
		}
		return
	}
	cur, ok := s.st.Current()
	off := s.st.Position - s.seekAt
	switch {
	case !ok || cur.UID != s.seekLoad || s.st.Error != "" || s.st.Live || off < -seekStray || off > 3*seekStray:
		s.seekLoad, s.seeking = "", false
	case !s.st.Loading:
		s.seekLoad, s.seeking = "", false
		s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
	}
}

// seekStray is how far the track may go back from where it stood as a
// seek let go of while it loaded waits (seekFrame): the engine tells the
// time it opens the stream again at, less what its output holds, before
// it sounds, while Previous goes back to the start, at least restartAfter
// in. Thrice it, on, the track played on without the window's frames.
const seekStray = time.Second

// seekGrip is what a seek bar tells of the press on it in a frame
// (holdSeek): h, its own, which ownSeek knows it by; whether a finger or
// the pointer drags it (held); whether the press that ended let go of it,
// rather than the sheet or the page taking the finger (letGo); and whether
// the track it began on no longer plays (gone).
type seekGrip struct {
	h                 *seekHold
	held, letGo, gone bool
}

// holdSeek disables seek bar sl while no track plays (none) or the track
// loads, and tells of the press on it, as uid plays. A press that outlives
// the track it began on drags nothing. On a phone or a tablet, the finger
// that drags it keeps it:
//
//   - Past the slop, a finger drags the innermost Draggable along its way,
//     and a slider is none, so the now playing sheet's pages took the finger
//     from the seek bar and slid to the lyrics (#1038). As a Draggable that
//     never moves, at pin, the slider is that innermost one.
//   - It is one across, at first, so that a finger going up or down from
//     it scrolls the page, or takes the sheet down. Once the finger went
//     across, past the slop, it is one both ways, as Android's seek bars
//     hold the finger that drags them (#1222): until a finger pans, MyGo
//     weighs each move from where it went down, so a finger dragging back
//     over there, a little up or down, went to the page or the sheet, which
//     ended the drag, and the bar went back to where the track played.
//   - A drag goes on while the track loads again, as when its stream broke
//     off: disabled, the bar let go of the finger (#1222). A finger that
//     went down while the track loaded drags nothing until it sounds, as a
//     track that loads doesn't move.
//
// TVs, which onPhone covers, have no finger: their remote's arrows step
// the bar, as a computer's keys do.
func holdSeek(sl ui.Element, pin *ui.Point, uid string, none, loading bool) seekGrip {
	// TODO(mygo 1.0): Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]
	dx, dy, pressed := sl.Dragged()
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	h := ui.Local(sl, "hold", func() seekHold { return seekHold{} })
	g := seekGrip{h: h}
	switch {
	case !pressed:
		g.gone = h.down && h.uid != uid
		if h.live && onPhone {
			// Let go, the press drags or clicks; the sheet or the page
			// taking the finger ends it with neither.
			// TODO(mygo 1.0): DragEnded() is gone: use .OnDragging(func(bool) { … })
			_, _, g.letGo = sl.DragEnded()
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			g.letGo = g.letGo || sl.Clicked()
		}
		*h = seekHold{}
	case !h.down:
		h.down, h.uid = true, uid
	case h.uid != uid:
		h.gone = true
	}
	g.gone = g.gone || h.gone
	if !onPhone {
		g.held = pressed && !h.gone
		sl.Disabled(none || loading || h.gone)
		return g
	}
	if pressed && !none && !loading {
		h.live = true
	}
	g.held = pressed && h.live && !h.gone
	if g.held && !h.across {
		h.x, h.y = h.x+dx, h.y+dy
		h.across = h.x*h.x+h.y*h.y >= touchSlop*touchSlop && abs32(h.x) > abs32(h.y)
	}
	sl.Disabled(none || h.gone || loading && !g.held)
	*pin = ui.Point{}
	axis := ui.Horizontal
	if g.held && h.across {
		axis |= ui.Vertical
	}
	sl.Draggable(pin, ui.DraggableOptions{Axis: axis, Bounds: &ui.Rect{}, Rigid: true})
	return g
}

// seekHold is what a seek bar keeps of the press on it (holdSeek): whether
// one went down, and on the track of uid; whether that track went since;
// on a phone or a tablet, whether the bar took presses since it went down,
// and how far the finger went until it went across.
type seekHold struct {
	down       bool
	uid        string
	gone, live bool
	x, y       float32
	across     bool
}

// touchSlop is how far a finger moves, in DIPs, before MyGo pans or drags
// what is under it, rather than press it: its own touchSlop.
const touchSlop = 8

// playerSide is the buttons at the end of the player bar, in the order the
// user put them in (barShown), but for the private session's mark, which
// stays first. The device button's room is measured first, whichever
// buttons it sits among (outputRoom). Right-clicking them offers to
// arrange them (windowedit.go).
func (s *shell) playerSide() {
	room := s.outputRoom()
	room.off = hides(s.set.PlayerBar, barOutput)
	// A private session's mark (privatesession.go).
	s.privateMark(18)
	if hides(s.set.PlayerBar, barComments) {
		// Hidden, the comments' button holds no room, and the moon needn't
		// give way to it (comments.go).
		room.comments, room.commentsWait = false, false
	}
	for _, key := range s.barShown() {
		s.barButton(key, room)
	}
}

// barButton is the button of key at the end of the player bar, which
// shows where its own conditions say.
func (s *shell) barButton(key string, room *outputSlot) {
	switch key {
	case barSurround:
		if hasSurround(s.st) {
			s.surroundButton()
		}
	case barAudio:
		if audioTracksOf(s.st) != nil {
			s.audioTrackButton()
		}
	case barLyrics:
		s.iconButton("lyrics", s.lyricsIcon(), s.lyricsTitle(), s.panelOpen(panelLyrics), 18).OnClick(func() {
			s.togglePanel(panelLyrics)
		})
	case barQueue:
		s.iconButton("queue", "queue", locales.PlayerQueue(), s.panelOpen(panelQueue), 18).OnClick(func() {
			s.togglePanel(panelQueue)
		})
	case barComments:
		s.commentsButton(room)
	case barCast:
		// A phone's and a tablet's button is in the now playing sheet, and
		// their bar editor lists none (#1296, #1303).
		if !onPhone {
			s.castButton()
		}
	case barDevices:
		if s.set.SpotifyPlays() == settings.SpotifyPlaybackConnect {
			s.devicesButton()
		}
	case barSpeed:
		// Two panes leave the speed to the now playing sheet, which shows
		// the sleep timer too: here the moon gives way, as in any narrow
		// bar.
		if !s.twoPanes {
			s.speedButton()
		}
	case barSleep:
		s.sleepButton(room)
	case barOutput:
		s.outputButton(room)
	case barVolume:
		s.volumeControl()
	case barMini:
		// A phone shows one window, which fills its screen: it has no mini
		// player. An iPad has, in a window of its own (#913).
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if hasMini() && s.iconButton("mini", "mini", locales.PlayerMiniPlayer(), false, 18).Clicked() {
			s.showMini()
		}
	}
}

// hasSurround reports whether the track that plays has 5.1 surround audio
// beside its stereo audio.
func hasSurround(st player.State) bool {
	src := st.Source
	return src != nil && src.Mode == player.ModeStream && src.SurroundURL != ""
}

// surroundButton turns 5.1 surround on and off, as the setting of Settings
// › Playback does, for a track that has some: a 32px button of "5.1", in
// muted ink, which turns to ink over a tint on hover, and to the accent
// when on, of the layout's shape and press, as iconButton.
func (s *shell) surroundButton() {
	k := &s.lk
	on := s.set.Surround
	label := locales.PlayerSurroundOff()
	if on {
		label = locales.PlayerSurroundOn()
	}
	// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
	// TODO(mygo 1.0): .Radius(k.round(32)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := s.buttonBase().Style(style.Height(32), style.Padding(0, 6, 0, 6), style.Radius(k.round(32)), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label)

	ink := k.muted
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Pressed() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.press)
	} else if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(ink) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("5.1").Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(ink), style.SingleLine(true), style.NoShrink(true))
	})
	// TODO(mygo 1.0): this handler changes s.set.Surround, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		s.set.Surround = !on
		s.save()
	})
}

// togglePanel shows the side panel p, or none where it shows: in the
// phone's layout and in two panes, the now playing sheet at its page
// (tablet.go).
func (s *shell) togglePanel(p string) {
	if s.sheetPanels() {
		s.toggleSheetPage(p)
		return
	}
	if s.panel == p {
		p = ""
	}
	s.showPanel(p)
}

// showPanel shows the side panel p, "" for none, as the next start does.
func (s *shell) showPanel(p string) {
	s.panel, s.set.Panel = p, p
	if p == "" {
		s.set.Panel = "none"
	}
	s.save()
}

// volumeControl mutes, and sets the volume, as the wheel over it does. Its
// slider gives up room to the buttons beside it, as the speed's, where the
// player bar lacks it.
func (s *shell) volumeControl() {
	v := s.st.Volume
	if s.st.Muted {
		v = 0
	}
	box := ui.Row().Direction(ui.LeftToRight).Style(style.Gap(4), style.Width(140), style.MinWidth(80))
	// Two panes have no room for the slider: a tablet's own buttons set
	// its volume.
	slider := !s.twoPanes
	if !slider {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		box.Width(32).MinWidth(32)
	}
	s.wheelVolume(box).Children(func() {
		name, label := muteOf(s.st)
		s.iconButton("mute", name, label, false, 18).OnClick(func() {
			s.p.ToggleMute()
		})
		s.volume = v
		// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep s.volume in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if slider && ui.Slider(&s.volume, 0, 1).Key("volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.p.SetVolume(s.volume)
		}
	})
}

// devicesButton chooses the Spotify Connect device that plays Spotify
// tracks.
func (s *shell) devicesButton() {
	b := s.iconButton("devices", "devices", locales.PlayerDevices(), false, 18)
	b.Menu(func(m *ui.Menu) {
		chosen := s.set.SpotifyDevice
		devices := fetch(s, "devices", s.svc.Player.Devices)
		m.Item(locales.PlayerDeviceDefault()).Checked(chosen == "").OnClick(func() {
			s.setDevice("")
		})
		switch {
		case !devices.done:
			m.Item(locales.PlayerLooking()).Disabled(true)
		case devices.err != nil:
			m.Item(errorText(devices.err)).Disabled(true)
		case len(devices.value) == 0:
			m.Item(locales.PlayerNoDevices()).Disabled(true)
		}
		for _, d := range devices.value {
			label := d.Name
			if d.Active {
				label = locales.PlayerDeviceActive(label)
			}
			m.Item(label).Checked(chosen == d.ID).Disabled(d.Restricted).OnClick(func() {
				s.setDevice(d.ID)
			})
		}
	})
	b.OnClick(func() {
		s.forget("devices")
	})
}

func (s *shell) setDevice(id string) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyDevice = id }); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}
