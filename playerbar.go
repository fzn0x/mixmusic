package main

import (
	"context"
	"strings"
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
	}
	bar := ui.Row().Style(style.Height(k.player), style.NoShrink(true), style.PaddingStart(16), style.PaddingEnd(end), style.Gap(gap))
	// What the parts of the bar don't get of it.
	around := 16 + end + 2*gap
	switch {
	case k.glass:
		// As far from the pane's end as the cover is from its top.
		bar.Style(style.PaddingStart((k.player-barArt)/2), style.PaddingEnd(floatEnd+4))
		around = (k.player-barArt)/2 + floatEnd + 4 + 2*gap
		s.glassBar(bar)
	case k.floating:
		shade := 0.16
		if k.dark {
			shade = 0.4
		}
		bar.Style(style.Margin(0, floatMargin, floatMargin), style.PaddingStart(9), style.PaddingEnd(floatEnd), style.Radius(k.radius),
			style.Background(func() style.Color { return s.panelFill(k.surface2) }),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -6, Color: style.RGBA(0, 0, 0, float32(shade))}))
		around = 9 + floatEnd + 2*gap
		k.outlined(bar)
	default:
		bar.Style(style.Background(func() style.Color { return s.panelFill(k.surface) }), style.BorderWidth(k.line, 0, 0, 0), style.BorderColor(k.border))
	}
	size := bar.Size()
	parts := func() float32 { return size.Get().Width - around }
	// The least of the buttons at the end: with those that come beside the
	// others, at the volume's least width, which the seek bar gives up.
	sideMin := func() float32 {
		if n := s.barExtras(); n > 0 {
			return sideLeast + 20 + 36*float32(n)
		}
		return sideLeast
	}
	// What they have of the bar without the quality's badge, which comes on top
	// of it: it takes its room from what plays and the seek bar, and none from
	// the buttons that share the rest (outputSlot).
	sideRoom := func() float32 { return max(sideMin(), parts()/(2+midGrow)) }
	badge := s.newBarBadge(func() float32 {
		if s.twoPanes {
			// What plays keeps its cover, its like and a little of its title.
			return parts() - 190 - midLeast - s.sideInTwoPanes()
		}
		return parts() - infoLeast - midLeast - sideRoom()
	})
	s.groundUnderBar(bar)
	s.heads.bar = bar
	ui.AfterFrame(headsLaidOut)
	landmark(bar, ui.RoleRegion, locales.ArrangePlayerBar())
	bar.Children(func() {
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(infoLeast), style.Gap(12)).Children(func() { s.nowPlayingInfo() })
		ui.Column().Style(style.Grow(midGrow), style.Basis(0), style.MinWidth(func() float32 {
			if s.twoPanes && s.skipsNow() {
				// Room for an episode's skip buttons, which what plays gives up.
				return 232
			}
			return midLeast
		}), style.Gap(6), style.Align(style.Center)).Children(func() {
			s.transport(!s.twoPanes)
			s.progress()
		})
		side := ui.Row().Style(style.Gap(4), style.Justify(style.End))
		if s.twoPanes {
			side.Style(style.NoShrink(true))
		} else {
			side.Style(style.Grow(1), style.Basis(0), style.MinWidth(func() float32 {
				if takes := badge.takes(); takes > 0 {
					return sideRoom() + takes
				}
				return sideMin()
			}))
		}
		s.contextMenu(side, s.arrangeMenu)
		side.Children(func() { s.playerSide(badge) })
	})
}

// barExtras is how many buttons show at the end of the player bar that only
// some songs, and some settings, bring, as a binding follows it: they fit
// the window at its least width, where the bar's other buttons fill it.
func (s *shell) barExtras() int {
	st, set := s.play.Get(), s.prefs.Get()
	n := 0
	for key, on := range map[string]bool{
		barSurround: hasSurround(st),
		barAudio:    audioTracksOf(st) != nil,
		barDevices:  s.spotifyPlaysOf(set) == settings.SpotifyPlaybackConnect,
	} {
		if on && !hides(set.PlayerBar, key) {
			n++
		}
	}
	return n
}

// sideInTwoPanes is the most the buttons at the end of the bar take in two
// panes, but the quality's badge, as a binding follows it: the lyrics, the
// queue, the sound and the mini player, those that come beside them, and the
// room of an episode's skip buttons, which what plays gives up too.
func (s *shell) sideInTwoPanes() float32 {
	room := 36 * float32(4+s.barExtras())
	if p := s.prefs.Get().Private; p.CoversPlays() || p.CoversSearches() {
		room += 36
	}
	// The cast devices found, as the network tells (followCast).
	if s.viewVer.Get(); !onPhone && s.castShown() {
		room += 36
	}
	if s.play.Get().Sleep != nil {
		// The moon with the time left, as "1:29:59".
		room += 92
	}
	if s.skipsNow() {
		room += 32
	}
	return room
}

// skipsNow is skipsShow as a binding follows it: whether an episode's skip
// buttons show.
func (s *shell) skipsNow() bool {
	s.play.Get()
	s.prefs.Get()
	return s.skipsShow()
}

// barRoom is the height the player bar takes at the window's foot, with
// the margin under it when it floats.
func (k *look) barRoom() float32 { return k.player + k.margin }

// barArt is the size of the artwork in the player bar, where the bar is not
// a short one.
const barArt = 62

func (s *shell) nowPlayingInfo() {
	k := &s.lk
	size := ui.Current().Size()
	// Made again as the queue entry that plays changes.
	ui.DynamicOn(s.curEntry.Get, func(entryNow) {
		cur, ok := s.play.Peek().Current()
		if !ok {
			ui.Text(k.words(locales.PlayerPickSomething())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			return
		}
		t := cur.Track
		// The artwork fills a short bar, but its margins.
		art := float32(barArt)
		if k.player < 80 {
			art = k.player - 16
		}
		// The full-screen player's button shows over it on hover (#605).
		s.coverWithFullPlayer(art, func() {
			btn := s.buttonBase().Key("player-art").Style(style.Width(art), style.Height(art), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.PlayerOpenNowPlaying())
			s.contextMenu(btn, func(m *ui.Menu) { s.trackMenu(m, t) })
			btn.OnClick(func() {
				s.navigate("/now-playing")
			})
			btn.Children(func() { s.cover("player-cover", t.Artwork, art, false) })
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			if t.Album != nil && t.Album.ID != "" {
				ui.Row().Style(style.MinWidth(0)).Children(func() {
					s.barHeading(t)
					link := s.buttonBase().Key("player-title").Style(style.Grow(1), style.Justify(style.Start), style.MinWidth(0), style.Cursor(style.CursorPointer)).Label(t.Title)
					link.OnClick(func() {
						s.navigate(albumPath(t.Album.ID))
					})
					link.Children(func() {
						ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true), style.MinWidth(0))
					})
				})
			} else {
				title := func() ui.Element {
					return ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.SingleLine(true))
				}
				ui.Show(s.barHeads, func() { heading(title(), headSong) }, func() { title() })
			}
			ui.Row().Style(style.Gap(6), style.MinWidth(0)).Children(func() {
				s.sourceMark(t.Source, false)
				ui.Dynamic(func() { s.downloadMarkInline("player-dl", t, false) })
				ui.Text(func() string {
					s.play.Get()
					s.prefs.Get()
					return s.artistsLine(t)
				}).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true), style.MinWidth(0))
				s.moodName()
			})
			ui.Show(func() bool {
				next, ok := s.play.Get().UpNext()
				return ok && next.Track.ID != t.ID && s.panel.Get() != "queue" && size.Get().Width >= 1100
			}, func() {
				ui.Text(func() string {
					next, ok := s.play.Get().UpNext()
					if !ok {
						return ""
					}
					return locales.PlayerUpNextLine(next.Track.Title, names(next.Track.Artists))
				}).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		})
		ui.Row().Style(style.NoShrink(true)).Children(func() {
			ui.Show(func() bool { return !hides(s.prefs.Get().PlayerBar, barLike) }, func() {
				s.likeButton("player-like", t, 18)
			})
			// Two panes leave it to the now playing sheet.
			if !s.twoPanes {
				ui.Show(func() bool { return !hides(s.prefs.Get().PlayerBar, barDislike) }, func() {
					s.dislikeButton("player-dislike", t, 18)
				})
			}
		})
	})
}

// nowPlayingWords is what screen readers read of the track t, which plays,
// in a phone's player bar: its title, its artists, and how it plays.
func (s *shell) nowPlayingWords(t media.Track) string {
	s.play.Get()
	s.prefs.Get()
	song := t.Title
	if by := names(t.Artists); by != "" {
		song = locales.FailureTrackBy(song, by)
	}
	return locales.PlayerNowPlaying(s.playsAs(t, song))
}

// artistsLine is the line under the title of t, which plays: its
// artists, and how it plays.
func (s *shell) artistsLine(t media.Track) string { return s.playsAs(t, names(t.Artists)) }

// playsAs is line, of the track t, which plays, and after it how it plays:
// where it plays from elsewhere, at another speed, or waits.
func (s *shell) playsAs(t media.Track, line string) string {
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

// likedNow reports, as a binding follows it, whether the track of id is
// liked: the app tells of a change as the settings do (refresh), and the
// window's own like, once the library kept it, as a handler does (touch).
func (s *shell) likedNow(id string) bool {
	s.prefs.Get()
	s.viewVer.Get()
	return s.a.IsLiked(id)
}

// dislikedNow is likedNow of the dislike.
func (s *shell) dislikedNow(id string) bool {
	s.prefs.Get()
	s.viewVer.Get()
	return s.a.IsDisliked(id)
}

// likeButton likes a track, or no longer.
func (s *shell) likeButton(key string, t media.Track, size float32) {
	s.likeButtonNamed(key, locales.PlayerLike(), t, size)
}

// likeButtonNamed is likeButton under a name: of the track's, among others in
// a list.
func (s *shell) likeButtonNamed(key, name string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return // a station is no song to like (#924)
	}
	s.ratingButtonLive(key, "heart", name, locales.PlayerUnlike(), func() bool { return s.likedNow(t.ID) }, size, func() {
		s.setLiked(t, !s.a.IsLiked(t.ID))
	})
}

// dislikeButton dislikes a track, or no longer.
func (s *shell) dislikeButton(key string, t media.Track, size float32) {
	s.dislikeButtonNamed(key, locales.PlayerDislike(), t, size)
}

// dislikeButtonNamed is likeButtonNamed of the dislike.
func (s *shell) dislikeButtonNamed(key, name string, t media.Track, size float32) {
	if t.Source == media.SourceRadio {
		return
	}
	s.ratingButtonLive(key, "dislike", name, locales.PlayerUndislike(), func() bool { return s.dislikedNow(t.ID) }, size, func() {
		s.setDisliked(t, !s.a.IsDisliked(t.ID))
	})
}

// ratingButton is a 32px button of the icon name, which tells whether the
// user rates the track so: muted, in ink under the pointer, and filled
// with the accent when on. label names it, on or off, and its tip tells what
// a click does: rate the track so, or undo it.
func (s *shell) ratingButton(key, name, label, undo string, on bool, size float32, click func()) ui.Element {
	return s.ratingButtonLive(key, name, label, undo, constant(on), size, click)
}

// ratingButtonLive is ratingButton whose state changes.
func (s *shell) ratingButtonLive(key, name, label, undo string, on func() bool, size float32, click func()) ui.Element {
	k := &s.lk
	tip := func() string {
		if on() {
			return undo
		}
		return label
	}
	b := s.buttonBase().Key(key).Style(style.Width(32), style.Height(32), style.Radius(k.round(32)), style.Cursor(style.CursorPointer),
		style.TextColor(k.muted), s.hover(style.Background(k.hover), style.TextColor(k.text)),
		style.When(on, style.TextColor(k.accent)), s.hoverWhile(on, style.TextColor(k.accent))).Label(label).Tooltip(tip)
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			if on() {
				return solidIcons[name]
			}
			return icons[name]
		}).Style(style.FontSize(size))
	})
	return s.asToggle(b, on, click)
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
				s.tell(noticeOf(err))
			}
			// What shows the like follows the library, which tells nothing.
			s.touch()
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
				s.tell(noticeOf(err))
			}
			s.touch()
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
				s.tell(noticeOf(err))
			}
			s.touch()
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
	s.tellAction(actionToast{locales.PlayerDisliked(t.Title), locales.PlayerUndo(), func() {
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
	skips := ui.NewMemo(s.skipsNow)
	pulse := ui.NewMemo(func() bool { return pulses(s.play.Get()) })
	busy := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(pulse.Get, func(on, _ bool) {
		if !on {
			busy.Stop()
			busy.Jump(1)
			return
		}
		busy.Play([]ui.Keyframe{
			{Value: 1},
			{At: 450 * time.Millisecond, Value: 0.55, Ease: ui.EaseInOut},
			{At: 900 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
		}, ui.KeyframeOptions{Repeat: ui.RepeatForever})
	})
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(func() float32 {
		if skips.Get() {
			return 8
		}
		return 12
	})).Children(func() {
		if ends {
			shuffle := func() bool { return s.play.Get().Shuffle }
			s.asToggle(s.iconButtonLive("shuffle", is("shuffle"), is(locales.PlayerShuffle()), shuffle, 18), shuffle, func() {
				s.p.ToggleShuffle()
			})
		}
		s.roundButton("previous", "previous", locales.PlayerPrevious(), false, false).OnClick(func() {
			s.p.Previous()
		})
		ui.Show(skips, func() { s.skipRound("skip-back", false, 36) })
		main := s.roundButtonLive("toggle",
			func() string { name, _ := toggleOf(s.play.Get()); return name },
			func() string { _, label := toggleOf(s.play.Get()); return label },
			true, func() bool {
				st := s.play.Get()
				_, hasTrack := st.Current()
				return st.Loading || !hasTrack && len(st.Queue) == 0
			})
		main.Style(style.Opacity(busy.Get))
		s.noteReader(main)
		main.OnClick(func() {
			s.p.Toggle()
		})
		ui.Show(skips, func() { s.skipRound("skip-forward", true, 36) })
		s.roundButton("next", "next", locales.PlayerNext(), false, false).OnClick(func() {
			s.p.Next()
		})
		if ends {
			repeats := func() bool { return s.play.Get().Repeat != player.RepeatOff }
			s.asToggle(s.iconButtonLive("repeat",
				func() string {
					if s.play.Get().Repeat == player.RepeatOne {
						return "repeatOne"
					}
					return "repeat"
				},
				func() string {
					switch s.play.Get().Repeat {
					case player.RepeatAll:
						return locales.PlayerRepeatAll()
					case player.RepeatOne:
						return locales.PlayerRepeatOne()
					}
					return locales.PlayerRepeatOff()
				},
				repeats, 18), repeats, func() {
				s.p.CycleRepeat()
			})
		}
	})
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
// but where a key steps the bar, and on a phone or a tablet a drag the load
// came in the middle of: those seek once it sounds (holdSeek, seekFrame). Of
// the seek bars that show
// at once, as the player bar's under the now playing sheet's, or beside
// the Now playing page's, the one pressed holds the seek (s.seekBy).
func (s *shell) progress() {
	live := ui.NewMemo(func() bool { return s.play.Get().Live })
	ui.Show(live, s.liveProgress, s.seekProgress)
}

// liveProgress is the bar of a live stream, which has no seeking.
func (s *shell) liveProgress() {
	k := &s.lk
	s.seeking, s.seekBy, s.seekLoad = false, nil, ""
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		ui.Text(k.sentence(locales.PlayerLive())).Style(style.FontSize(k.captionSize()), style.TextColor(k.accent), style.Width(k.wide(44)), style.TextAlign(style.End))
		edge := ui.NewSignal(1.0)
		ui.Slider(edge, 0, 1).Key("seek").Style(style.Grow(1), style.MinWidth(0)).Label(locales.PlayerNoSeeking()).Value(locales.PlayerLive()).Disabled(true)
		ui.Box().Style(style.Width(k.wide(44)))
	})
}

// trackLength is the length of the track that plays, as a binding follows
// it.
func (s *shell) trackLength() time.Duration {
	st := s.play.Get()
	dur := st.Duration
	if dur <= 0 {
		if cur, ok := st.Current(); ok {
			dur = ms(cur.Track.DurationMs)
		}
	}
	return dur
}

// seekProgress is the bar of a track that seeks: the time played, the
// slider, and the length. The slider follows the position as the track
// plays, and the user's press; a press that ends seeks where it let go.
func (s *shell) seekProgress() {
	k := &s.lk
	b := s.seekBar()
	at, dur := b.at, b.dur
	ui.Row().Direction(ui.LeftToRight).Style(style.Gap(8), style.Width(style.Fill), style.MaxWidth(640)).Children(func() {
		s.automixCountdown()
		besideBar(ui.Text(func() string { return clock(time.Duration(at.Get() * float64(time.Second))) }).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(k.wide(44)), style.TextAlign(style.End)))
		s.holdBar(b, func() ui.Element {
			most := func() float64 { return max(dur.Get().Seconds(), 1) }
			return s.tellsPlace(s.seekSlider(at, most).Style(style.Grow(1), style.MinWidth(0)).KeepFocus().
				Label(locales.PlayerSeek()), at, most, func(at float64) string { return seekWords(at, dur.Get()) })
		})
		ui.Text(func() string { return clockLength(dur.Get()) }).Style(style.FontSize(k.captionSize()), style.TextColor(k.muted), style.FontFeatures("tnum"), style.Width(k.wide(44)))
	})
}

// seekBar is what a bar of the track reads, and what it keeps of the press on
// it: at is where it shows the track, dur the track's length, none whether
// nothing plays and loading whether it loads; held is whether a press holds the
// bar, and gone whether the track it began on went since.
type seekBar struct {
	at            *ui.Signal[float64]
	dur           *ui.Memo[time.Duration]
	none, loading *ui.Memo[bool]
	held, gone    *ui.Signal[bool]
	h             *seekHold
}

func (s *shell) seekBar() seekBar {
	at := s.seekSig()
	dur := ui.NewMemo(s.trackLength)
	none := ui.NewMemo(func() bool { _, ok := s.play.Get().Current(); return !ok })
	loading := ui.NewMemo(func() bool { return s.play.Get().Loading })
	held, gone := ui.NewSignal(false), ui.NewSignal(false)
	h := &seekHold{}
	ui.Watch(s.pos.Get, func(v, _ time.Duration) {
		if !s.seeking {
			at.Set(v.Seconds())
		}
	})
	ui.Watch(s.curUID.Get, func(uid, _ string) {
		if h.down && h.uid != uid {
			h.gone = true
			gone.Set(true)
		}
	})
	// A bar that goes, as the sheet closed under the finger, ends the seek
	// it held without seeking, and lets go of a loop's handle where it was.
	ui.OnCleanup(func() {
		if s.seekBy == h {
			s.seekBy, s.seeking = nil, false
			s.dropLoop(false)
		}
	})
	return seekBar{at, dur, none, loading, held, gone, h}
}

// holdBar makes b's slider, and has it seek (holdSeek): in a box around it on a
// phone, which takes the finger.
func (s *shell) holdBar(b seekBar, slider func() ui.Element) {
	if !onPhone {
		s.holdSeek(slider(), ui.Element{}, b.h, b.held, b.gone, b.none, b.loading, b.dur)
		return
	}
	around := ui.Row().Style(style.Grow(1), style.MinWidth(0))
	around.Children(func() { s.holdSeek(slider(), around, b.h, b.held, b.gone, b.none, b.loading, b.dur) })
}

// holdSeek disables seek bar sl while no track plays (none) or the track
// loads, but with the keyboard's focus on it (offAsItLoads), and takes in the
// press on it: h keeps what it tells of the press,
// held and gone follow it for the bar's look. A press that outlives the
// track it began on drags nothing. On a phone or a tablet, the finger that
// drags it keeps it:
//
//   - Past the slop, a finger drags the innermost element that drags along
//     its way (DragAxis): the slider across, before the now playing sheet's
//     pages do, and the sheet down (#1038).
//   - Over a page that scrolls, MyGo gives it to the slider for good only
//     past 16 DIPs across, and twice as far as down, so one that went across
//     and comes back before that, a little down, or goes at a slope, went to
//     the page (#1222, fingerKeeps). Once it went across, the box around the
//     slider, which has the finger's other moves then, drags down: it takes
//     the finger there from the slider, and drives the bar as it does.
//   - A drag goes on while the track loads again, as when its stream broke
//     off: disabled, the bar let go of the finger (#1222). A finger that
//     went down while the track loaded drags nothing until it sounds, as a
//     track that loads doesn't move.
//   - A press that the sheet or the page took the finger from, which went
//     up or down from the bar, ends with a cancel, and seeks nothing: the
//     bar went to where the finger landed, and isn't let go (#1222).
//
// TVs, which onPhone covers, have no finger: their remote's arrows step
// the bar, as a computer's keys do.
func (s *shell) holdSeek(sl, around ui.Element, h *seekHold, held, gone *ui.Signal[bool], none, loading *ui.Memo[bool], dur *ui.Memo[time.Duration]) {
	c := ui.Current()
	at := s.seekSig()
	remoteLeaves(sl, false)
	off := offAsItLoads(sl, loading.Get)
	sl.Disabled(func() bool {
		if onPhone {
			return none.Get() || gone.Get() || off() && !held.Get()
		}
		return none.Get() || off() || gone.Get()
	})
	// end ends the press, let go of or not.
	end := func(letGo bool) {
		if around.Valid() {
			around.DragAxis(style.Horizontal)
		}
		ended := h.gone
		letGo = letGo && h.live
		*h = seekHold{}
		held.Set(false)
		gone.Set(false)
		if s.seekBy != h {
			return
		}
		grabbed := false
		if ended || onPhone && !letGo {
			// Nor does a handle of the loop the press took move.
			s.dropLoop(false)
		} else {
			grabbed = s.dropLoop(true)
		}
		cur, ok := s.st.Current()
		s.letGoSeek(cur, ok, grabbed || ended, letGo)
	}
	// passed has the other of the slider and the box around it take the
	// finger that one of them lost, as it does at once, or ends the press.
	passed := func() {
		h.passing = true
		c.Post(func() {
			if h.down && h.passing {
				end(false)
			}
		})
	}
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if h.passing {
				h.passing = false
				return
			}
			// A press takes the seek from any other bar, and from a seek
			// that waited for the track to load (seekFrame).
			if s.seekBy != h {
				s.seekBy, s.seekLoad = h, ""
			}
			*h = seekHold{down: true, uid: s.curUID.Peek(), live: true, from: ev.Window}
			gone.Set(false)
			held.Set(true)
			s.grabLoop(sl, ev.X, dur.Peek())
			s.seeking = true
		case ui.PointerMove:
			if x, y := ev.Window.X-h.from.X, ev.Window.Y-h.from.Y; h.down && !h.across && around.Valid() &&
				x*x+y*y >= touchSlop*touchSlop && abs32(x) > abs32(y) {
				h.across = true
				around.DragAxis(style.Vertical)
			}
		case ui.PointerRelease, ui.PointerCancel:
			switch {
			case !h.down:
			case h.across && ev.Kind == ui.PointerCancel:
				passed()
			default:
				end(ev.Kind == ui.PointerRelease)
			}
		}
	})
	if around.Valid() {
		around.DragAxis(style.Horizontal).OnPointer(func(ev ui.PointerEvent) {
			switch {
			case !h.across:
			case ev.Kind == ui.PointerPress:
				h.passing = false
			case ev.Kind == ui.PointerMove:
				// Where the slider has its value: half its knob in from
				// each side.
				pad := c.Theme().Space(5) / 2
				frac := (ev.X - pad) / max(sl.LayoutBounds().W-2*pad, 1)
				at.Set(float64(min(max(frac, 0), 1)) * max(dur.Peek().Seconds(), 1))
				s.moveLoop(at.Peek())
			case ev.Kind == ui.PointerCancel:
				passed()
			case ev.Kind == ui.PointerRelease:
				end(true)
			}
		})
	}
	staysAsTaken(sl, at, slide{most: func() float64 { return max(dur.Peek().Seconds(), 1) }, pad: ui.Untrack(c.Theme).Space(5) / 2}, false)
	sl.OnChange(func() {
		switch {
		case h.down:
			// The slider moves with the press; so does a handle of the loop
			// it took.
			s.moveLoop(at.Peek())
		case s.seekBy == nil && !none.Peek():
			// The keys' steps, on a bar no press holds.
			s.stepSeek()
		}
	})
}

// stepSeek seeks where a key stepped a seek bar, or once the track that loads
// sounds.
func (s *shell) stepSeek() {
	cur, ok := s.st.Current()
	s.letGoSeek(cur, ok, false, true)
}

// letGoSeek ends the seek of the bar that held it, let go of: it seeks
// where the bar was let go. Nothing seeks when ended says the loop's handle
// took the release, or the track the press began on went, nor on a phone or
// a tablet when the sheet or the page took the finger, which went up or
// down from the bar at first (#1222): the bar went to where the finger
// landed, and goes back to where the track is (letGo): a paused one tells no
// new position that would bring it there. Nor does a mouse's press seek that the
// track, loading again, cut off. Let go there while the track loads,
// or stepped by a key, the bar holds where it was let go until the track sounds
// (seekFrame): the player moves no track that loads.
func (s *shell) letGoSeek(cur player.Item, ok, ended, letGo bool) {
	s.seekBy, s.seeking = nil, false
	switch {
	case ended || !ok || (onPhone || s.st.Loading) && !letGo:
		s.seekSig().Set(s.pos.Peek().Seconds())
	case s.st.Loading:
		s.seeking, s.seekLoad, s.seekAt = true, cur.UID, s.st.Position
	default:
		s.p.Seek(time.Duration(s.seekSig().Peek() * float64(time.Second)))
	}
}

// seekFrame keeps the seek as the player changes: a seek let go of while
// the track loaded seeks once it sounds, unless another track plays, it
// failed, or it went back meanwhile, as Previous starts it over, or on, as
// it played without frames, the phone locked (seekStray). The view calls it
// as it starts, and the player changes.
func (s *shell) seekFrame() {
	if s.seekLoad == "" {
		return
	}
	cur, ok := s.st.Current()
	off := s.st.Position - s.seekAt
	switch {
	case !ok || cur.UID != s.seekLoad || s.st.Error != "" || s.st.Live || off < -seekStray || off > 3*seekStray:
		s.seekLoad, s.seeking = "", false
		// Which may be where the bar thinks it is already, as one that failed at
		// its start: it tells no new position.
		s.seekSig().Set(s.st.Position.Seconds())
	case !s.st.Loading:
		s.seekLoad, s.seeking = "", false
		s.p.Seek(time.Duration(s.seekSig().Peek() * float64(time.Second)))
	}
}

// seekStray is how far the track may go back from where it stood as a
// seek let go of while it loaded waits (seekFrame): the engine tells the
// time it opens the stream again at, less what its output holds, before
// it sounds, while Previous goes back to the start, at least restartAfter
// in. Thrice it, on, the track played on without the window's frames.
const seekStray = time.Second

// seekHold is what a seek bar keeps of the press on it (holdSeek): whether
// one went down, and on the track of uid; whether that track went since;
// whether the bar took presses as it went down; and on a phone or a tablet
// where it went down, whether it went across since, and whether it passes
// between the slider and the box around it.
type seekHold struct {
	down            bool
	uid             string
	gone, live      bool
	from            ui.Point
	across, passing bool
}

// touchSlop is how far a finger moves, in DIPs, before MyGo pans or drags
// what is under it, rather than press it: its own touchSlop.
const touchSlop = 8

// playerSide is the buttons at the end of the player bar, in the order the
// user put them in (barShown), but for the private session's mark, which
// stays first. badge is the room of the quality's. The device button's room is measured first, whichever
// buttons it sits among (outputRoom). Right-clicking them offers to
// arrange them (windowedit.go).
func (s *shell) playerSide(badge *barBadge) {
	// Made again as the arrangement of the buttons changes, not as the
	// settings are told of anything else.
	ui.DynamicOn(func() string {
		set := s.prefs.Get()
		key := strings.Join(s.barShown(), ",")
		if hides(set.PlayerBar, barOutput) {
			key += "|no-output"
		}
		if hides(set.PlayerBar, barComments) || s.hidesComments() {
			key += "|no-comments"
		}
		return key
	}, func(string) {
		room := s.outputRoom()
		room.badge = badge
		room.off = hides(s.set.PlayerBar, barOutput)
		// A private session's mark (privatesession.go).
		s.privateMark(18)
		if hides(s.set.PlayerBar, barComments) || s.hidesComments() {
			// Hidden, the comments' button holds no room, and the moon needn't
			// give way to it (comments.go).
			room.comments, room.commentsWait = false, false
		}
		for _, key := range s.barShown() {
			s.barButton(key, room)
		}
	})
}

// barButton is the button of key at the end of the player bar, which
// shows where its own conditions say.
func (s *shell) barButton(key string, room *outputSlot) {
	switch key {
	case barQuality:
		s.barQualityButton(room.badge)
	case barSurround:
		ui.Show(func() bool { return hasSurround(s.play.Get()) }, s.surroundButton)
	case barAudio:
		ui.Show(func() bool { return audioTracksOf(s.play.Get()) != nil }, s.audioTrackButton)
	case barLyrics:
		open := func() bool { return s.panelOpen(panelLyrics) }
		s.asToggle(s.iconButtonLive("lyrics", s.lyricsIcon, s.lyricsTitle, open, 18), open, func() {
			s.togglePanel(panelLyrics)
		})
	case barQueue:
		open := func() bool { return s.panelOpen(panelQueue) }
		s.asToggle(s.iconButtonLive("queue", is("queue"), is(locales.PlayerQueue()), open, 18), open, func() {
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
		ui.Show(func() bool { return s.spotifyPlaysOf(s.prefs.Get()) == settings.SpotifyPlaybackConnect }, s.devicesButton)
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
		if hasMini() {
			s.iconButton("mini", "mini", locales.PlayerMiniPlayer(), false, 18).OnClick(func() {
				s.showMini()
			})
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
// over a dot when on, of the layout's shape and press, as iconButton.
func (s *shell) surroundButton() {
	k := &s.lk
	on := func() bool { return s.prefs.Get().Surround }
	tip := func() string {
		if on() {
			return locales.PlayerSurroundOn()
		}
		return locales.PlayerSurroundOff()
	}
	b := s.buttonBase().Key("surround").Style(k.oneLine(32), style.Padding(0, 6, 0, 6), style.Cursor(style.CursorPointer),
		style.TextColor(k.muted), s.hover(style.Background(k.hover), style.TextColor(k.text)), style.Pressed(style.Background(k.press)),
		style.When(on, style.TextColor(k.accent)), s.hoverWhile(on, style.TextColor(k.accent)), s.pressLook(0.9, 0)).Label(locales.TrackInfoSurround()).Tooltip(tip)
	b.Children(func() {
		ui.Text("5.1").Style(style.FontSize(k.smallSize()), style.FontWeight(600), style.FontFeatures("tnum"), style.SingleLine(true), style.NoShrink(true))
		s.onDot(on)
	})
	s.asToggle(b, on, func() {
		s.set.Surround = !s.set.Surround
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
	if s.panel.Peek() == p {
		p = ""
	}
	s.showPanel(p)
}

// showPanel shows the side panel p, "" for none, as the next start does.
func (s *shell) showPanel(p string) {
	s.panel.Set(p)
	s.set.Panel = p
	if p == "" {
		s.set.Panel = "none"
	}
	s.save()
}

// volumeControl mutes, and sets the volume, as the wheel over it does. Its
// slider gives up room to the buttons beside it, as the speed's, where the
// player bar lacks it.
func (s *shell) volumeControl() {
	// The slider shows the player's volume, and sets it as the user moves it.
	vol := ui.NewSignal(0.0)
	ui.Watch(func() float64 {
		st := s.play.Get()
		if st.Muted {
			return 0
		}
		return st.Volume
	}, func(v, _ float64) { vol.Set(v) })
	box := ui.Row().Direction(ui.LeftToRight).Style(style.Gap(4), style.Width(140), style.MinWidth(80))
	// Two panes have no room for the slider: a tablet's own buttons set
	// its volume.
	slider := !s.twoPanes
	if !slider {
		box.Style(style.Width(32), style.MinWidth(32))
	}
	s.wheelVolume(box).Children(func() {
		s.muteToggle(s.iconButtonLive("mute", s.playerMuteIcon, is(locales.VolumeMute()), never, 18))
		if slider {
			s.slider(vol, 0, 1, style.Grow(1)).Key("volume").Style(style.Grow(1), style.MinWidth(0)).KeepFocus().Label(locales.PlayerVolume()).Value(func() string { return percentOf(vol.Get()) }).OnChange(func() {
				s.p.SetVolume(vol.Peek())
			})
		}
	})
}

// devicesButton chooses the Spotify Connect device that plays Spotify
// tracks.
func (s *shell) devicesButton() {
	b := s.iconButton("devices", "devices", locales.PlayerDevices(), false, 18)
	s.menuOn(b, func(m *ui.Menu) {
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
	asksAsMenuOpens(b, func() { s.refetch("devices") })
}

func (s *shell) setDevice(id string) {
	if _, err := s.svc.Preferences.Update(func(st *settings.Settings) { st.SpotifyDevice = id }); err != nil {
		s.tell(noticeOf(err))
	}
}
