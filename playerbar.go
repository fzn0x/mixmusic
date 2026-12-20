package main

import (
	"context"
	"time"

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
func (s *shell) playerBar(c *ui.Context) {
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
	bar := ui.Row(c).Height(k.player).Shrink(0).PaddingStart(16).PaddingEnd(end).Gap(gap)
	if k.floating {
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		bar.Margin(0, floatMargin, floatMargin).PaddingStart(9).PaddingEnd(floatEnd).Radius(k.radius).Background(s.panelFill(k.surface2)).
			Shadow(0, 6, 20, -6, ui.RGBA(0, 0, 0, float32(shade)))
	} else {
		bar.Background(s.panelFill(k.surface)).BorderWidth(1, 0, 0, 0).BorderColor(k.border)
	}
	s.groundUnderBar(c, bar)
	bar.Children(func() {
		ui.Row(c).Grow(1).Basis(0).MinWidth(infoLeast).Gap(12).Children(func() { s.nowPlayingInfo(c) })
		ui.Column(c).Grow(midGrow).Basis(0).MinWidth(midLeast).Gap(6).AlignItems(ui.Center).Children(func() {
			s.transport(c, !s.twoPanes)
			s.progress(c)
		})
		side := ui.Row(c).Gap(4).Justify(ui.End)
		if s.twoPanes {
			side.Shrink(0)
		} else {
			side.Grow(1).Basis(0).MinWidth(sideLeast)
		}
		side.ContextMenu(s.arrangeMenu)
		side.Children(func() { s.playerSide(c) })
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

func (s *shell) nowPlayingInfo(c *ui.Context) {
	k := &s.lk
	cur, ok := s.st.Current()
	if !ok {
		ui.Text(c, k.words(locales.PlayerPickSomething())).FontSize(k.smallSize()).TextColor(k.muted)
		return
	}
	t := cur.Track
	// The artwork fills a short bar, but its margins.
	size := float32(62)
	if k.player < 80 {
		size = k.player - 16
	}
	// The full-screen player's button shows over it on hover (#605).
	s.coverWithFullPlayer(c, size, func() {
		art := s.buttonBase(c.Key("player-art")).Size(size, size).Shrink(0).Label(locales.PlayerOpenNowPlaying()).Cursor(ui.CursorPointer)
		art.ContextMenu(func(m *ui.Menu) { s.trackMenu(m, t) })
		if art.Clicked() {
			s.navigate("/now-playing")
		}
		art.Children(func() { s.cover(c, "player-cover", t.Artwork, size, false) })
	})
	ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
		if t.Album != nil && t.Album.ID != "" {
			link := s.buttonBase(c.Key("player-title")).Justify(ui.Start).MinWidth(0).Label(t.Title).Cursor(ui.CursorPointer)
			if link.Clicked() {
				s.navigate(albumPath(t.Album.ID))
			}
			link.Children(func() { ui.Text(c, t.Title).FontSize(k.bodySize()).SingleLine().MinWidth(0) })
		} else {
			ui.Text(c, t.Title).FontSize(k.bodySize()).SingleLine()
		}
		ui.Row(c).Gap(6).MinWidth(0).Children(func() {
			s.sourceMark(c, t.Source, false)
			s.downloadMarkInline(c, "player-dl", t, false)
			ui.Text(c, s.artistsLine(t)).FontSize(k.smallSize()).TextColor(k.muted).SingleLine().MinWidth(0)
			s.moodName(c)
		})
		if next, ok := s.st.UpNext(); ok && next.Track.ID != t.ID && s.panel != "queue" {
			if w, _ := c.Size(); w >= 1100 {
				ui.Text(c, locales.PlayerUpNextLine(next.Track.Title, names(next.Track.Artists))).FontSize(k.captionSize()).
					TextColor(k.muted).SingleLine()
			}
		}
	})
	ui.Row(c).Shrink(0).Children(func() {
		if !hides(s.set.PlayerBar, barLike) {
			s.likeButton(c, "player-like", t, 18)
		}
		// Two panes leave it to the now playing sheet.
		if !s.twoPanes && !hides(s.set.PlayerBar, barDislike) {
			s.dislikeButton(c, "player-dislike", t, 18)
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
func (s *shell) likeButton(c *ui.Context, key string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return // a station is no song to like (#924)
	}
	on := s.a.IsLiked(t.ID)
	label := locales.PlayerLike()
	if on {
		label = locales.PlayerUnlike()
	}
	if s.ratingButton(c, key, "heart", label, on, size) {
		s.setLiked(t, !on)
	}
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(c *ui.Context, key string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return
	}
	on := s.a.IsDisliked(t.ID)
	label := locales.PlayerDislike()
	if on {
		label = locales.PlayerUndislike()
	}
	if s.ratingButton(c, key, "dislike", label, on, size) {
		s.setDisliked(t, !on)
	}
}

// ratingButton is a 32px button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. It reports whether it was clicked.
func (s *shell) ratingButton(c *ui.Context, key, name, label string, on bool, size float32) bool {
	k := &s.lk
	b := s.buttonBase(c.Key(key)).Size(32, 32).Radius(k.round(32)).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	ink := k.muted
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	if b.Hovered() {
		b.Background(k.hover)
	}
	clicked := b.Clicked()
	b.Children(func() {
		svg := icons[name]
		if on {
			svg = solidIcons[name]
		}
		ui.Icon(c, svg).FontSize(size).TextColor(ink)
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
func (s *shell) transport(c *ui.Context, ends bool) {
	k := &s.lk
	_, hasTrack := s.st.Current()
	skips := s.skipsShow()
	gap := float32(12)
	if skips {
		gap = 8
	}
	ui.Row(c).Direction(ui.LeftToRight).Gap(gap).Children(func() {
		if ends && s.iconButton(c, "shuffle", "shuffle", locales.PlayerShuffle(), s.st.Shuffle, 18).Clicked() {
			s.p.ToggleShuffle()
		}
		if s.roundButton(c, "previous", "previous", locales.PlayerPrevious(), false, false).Clicked() {
			s.p.Previous()
		}
		if skips {
			s.skipRound(c, "skip-back", false, 36)
		}
		name, label := toggleOf(s.st)
		main := s.roundButton(c, "toggle", name, label, true, s.st.Loading || !hasTrack && len(s.st.Queue) == 0)
		if pulses(s.st) {
			main.Opacity(0.55 + 0.45*main.Loop("busy", 900*time.Millisecond, ui.EaseInOut))
		}
		if main.Clicked() {
			s.p.Toggle()
		}
		if skips {
			s.skipRound(c, "skip-forward", true, 36)
		}
		if s.roundButton(c, "next", "next", locales.PlayerNext(), false, false).Clicked() {
			s.p.Next()
		}
		rep, label := "repeat", locales.PlayerRepeatOff()
		switch s.st.Repeat {
		case player.RepeatAll:
			label = locales.PlayerRepeatAll()
		case player.RepeatOne:
			rep, label = "repeatOne", locales.PlayerRepeatOne()
		}
		if ends && s.iconButton(c, "repeat", rep, label, s.st.Repeat != player.RepeatOff, 18).Clicked() {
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
func (s *shell) progress(c *ui.Context) {
	k := &s.lk
	if s.st.Live {
		s.seeking, s.seekBy, s.seekLoad = false, nil, ""
		ui.Row(c).Direction(ui.LeftToRight).Gap(8).FillWidth().MaxWidth(640).Children(func() {
			ui.Text(c, k.sentence(locales.PlayerLive())).FontSize(k.captionSize()).TextColor(k.accent).Width(44).TextAlign(ui.End)
			edge := 1.0
			ui.Slider(c.Key("seek"), &edge, 0, 1).Grow(1).MinWidth(0).Label(locales.PlayerNoSeeking()).Disabled(true)
			ui.Box(c).Width(44)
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
	ui.Row(c).Direction(ui.LeftToRight).Gap(8).FillWidth().MaxWidth(640).Children(func() {
		s.automixCountdown(c)
		ui.Text(c, clock(time.Duration(s.seekTo*float64(time.Second)))).FontSize(k.captionSize()).TextColor(k.muted).
			FontFeatures("tnum").Width(44).TextAlign(ui.End)
		seek := s.seekSlider(c, &s.seekTo, max(dur.Seconds(), 1)).Grow(1).MinWidth(0).KeepFocus().
			Label(locales.PlayerSeek())
		g := holdSeek(seek, &s.seekPin, cur.UID, !ok, s.st.Loading)
		switch {
		case s.ownSeek(g.h, g.held):
			if !g.held && (g.gone || onPhone && !g.letGo) {
				// Nor does a handle of the loop the press took move.
				s.loopDrag.grab = 0
			}
			grabbed := s.dragLoop(c, seek, g.held, dur, s.seekTo)
			if g.held {
				s.seeking = true
			} else {
				s.letGoSeek(cur, ok, grabbed || g.gone, g.letGo)
			}
		case s.seekBy == nil && ok && seek.Changed():
			// The keys' steps, on a bar no press holds.
			s.p.Seek(time.Duration(s.seekTo * float64(time.Second)))
		}
		ui.Text(c, clockLength(dur)).FontSize(k.captionSize()).TextColor(k.muted).FontFeatures("tnum").Width(44)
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
	dx, dy, pressed := sl.Dragged()
	h := ui.Local(sl, "hold", func() seekHold { return seekHold{} })
	g := seekGrip{h: h}
	switch {
	case !pressed:
		g.gone = h.down && h.uid != uid
		if h.live && onPhone {
			// Let go, the press drags or clicks; the sheet or the page
			// taking the finger ends it with neither.
			_, _, g.letGo = sl.DragEnded()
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
func (s *shell) playerSide(c *ui.Context) {
	room := s.outputRoom(c)
	room.off = hides(s.set.PlayerBar, barOutput)
	// A private session's mark (privatesession.go).
	s.privateMark(c, 18)
	if hides(s.set.PlayerBar, barComments) {
		// Hidden, the comments' button holds no room, and the moon needn't
		// give way to it (comments.go).
		room.comments, room.commentsWait = false, false
	}
	for _, key := range s.barShown() {
		s.barButton(c, key, room)
	}
}

// barButton is the button of key at the end of the player bar, which
// shows where its own conditions say.
func (s *shell) barButton(c *ui.Context, key string, room *outputSlot) {
	switch key {
	case barSurround:
		if hasSurround(s.st) {
			s.surroundButton(c)
		}
	case barAudio:
		if audioTracksOf(s.st) != nil {
			s.audioTrackButton(c)
		}
	case barLyrics:
		if s.iconButton(c, "lyrics", s.lyricsIcon(), s.lyricsTitle(), s.panelOpen(panelLyrics), 18).Clicked() {
			s.togglePanel(panelLyrics)
		}
	case barQueue:
		if s.iconButton(c, "queue", "queue", locales.PlayerQueue(), s.panelOpen(panelQueue), 18).Clicked() {
			s.togglePanel(panelQueue)
		}
	case barComments:
		s.commentsButton(c, room)
	case barCast:
		// A phone's and a tablet's button is in the now playing sheet, and
		// their bar editor lists none (#1296, #1303).
		if !onPhone {
			s.castButton(c)
		}
	case barDevices:
		if s.set.SpotifyPlays() == settings.SpotifyPlaybackConnect {
			s.devicesButton(c)
		}
	case barSpeed:
		// Two panes leave the speed to the now playing sheet, which shows
		// the sleep timer too: here the moon gives way, as in any narrow
		// bar.
		if !s.twoPanes {
			s.speedButton(c)
		}
	case barSleep:
		s.sleepButton(c, room)
	case barOutput:
		s.outputButton(c, room)
	case barVolume:
		s.volumeControl(c)
	case barMini:
		// A phone shows one window, which fills its screen: it has no mini
		// player. An iPad has, in a window of its own (#913).
		if hasMini() && s.iconButton(c, "mini", "mini", locales.PlayerMiniPlayer(), false, 18).Clicked() {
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
func (s *shell) surroundButton(c *ui.Context) {
	k := &s.lk
	on := s.set.Surround
	label := locales.PlayerSurroundOff()
	if on {
		label = locales.PlayerSurroundOn()
	}
	b := s.buttonBase(c.Key("surround")).Height(32).PaddingX(6).Radius(k.round(32)).Label(label).Tooltip(label).
		Cursor(ui.CursorPointer)
	ink := k.muted
	switch {
	case on:
		ink = k.accent
	case b.Hovered():
		ink = k.text
	}
	if b.Pressed() {
		b.Background(k.press)
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	s.pressMotion(b, 0.9)
	b.Children(func() {
		ui.Text(c, "5.1").FontSize(k.smallSize()).FontWeight(600).FontFeatures("tnum").TextColor(ink).SingleLine().Shrink(0)
	})
	if b.Clicked() {
		s.set.Surround = !on
		s.save()
	}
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
func (s *shell) volumeControl(c *ui.Context) {
	v := s.st.Volume
	if s.st.Muted {
		v = 0
	}
	box := ui.Row(c).Direction(ui.LeftToRight).Gap(4).Width(140).MinWidth(80)
	// Two panes have no room for the slider: a tablet's own buttons set
	// its volume.
	slider := !s.twoPanes
	if !slider {
		box.Width(32).MinWidth(32)
	}
	s.wheelVolume(box).Children(func() {
		name, label := muteOf(s.st)
		if s.iconButton(c, "mute", name, label, false, 18).Clicked() {
			s.p.ToggleMute()
		}
		s.volume = v
		if slider && ui.Slider(c.Key("volume"), &s.volume, 0, 1).Grow(1).MinWidth(0).KeepFocus().Label(locales.PlayerVolume()).Changed() {
			s.p.SetVolume(s.volume)
		}
	})
}

// devicesButton chooses the Spotify Connect device that plays Spotify
// tracks.
func (s *shell) devicesButton(c *ui.Context) {
	b := s.iconButton(c, "devices", "devices", locales.PlayerDevices(), false, 18)
	b.Menu(func(m *ui.Menu) {
		chosen := s.set.SpotifyDevice
		devices := fetch(s, "devices", s.svc.Player.Devices)
		if m.Item(locales.PlayerDeviceDefault()).Checked(chosen == "").Chosen() {
			s.setDevice("")
		}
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
			if m.Item(label).Checked(chosen == d.ID).Disabled(d.Restricted).Chosen() {
				s.setDevice(d.ID)
			}
		}
	})
	if b.Clicked() {
		s.forget("devices")
	}
}

func (s *shell) setDevice(id string) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyDevice = id }); err != nil {
		s.notes = append(s.notes, noticeOf(err))
	}
}
