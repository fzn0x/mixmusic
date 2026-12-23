package main

// The room's chat (#651) on the room's page: the reactions beside the song
// that plays, which rise over it on every member's page as they come; and
// the Chat panel, its messages, each with Reply in its menu, and, on the
// host's page, Mute, Remove and Block of the guest who wrote it, as beside
// each guest. Show chat, on at first, hides both, for a member who only
// wants to listen. internal/app's roomchat.go runs them.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/locales"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// roomChatView is what the window keeps of the chat from frame to frame:
// what the user writes, the message it answers, or 0, whether the text
// field takes the focus in the next frame, and where the messages scroll.
type roomChatView struct {
	draft string
	reply int64
	focus bool
	log   ui.ScrollState
}

func init() { addSettings(roomRows, 40, (*shell).roomChatRow) }

// roomChatRow is Show chat, in Settings › Desktop › Listen with friends.
func (s *shell) roomChatRow() {
	s.row(locales.RoomSettingsShowChat(), locales.RoomSettingsShowChatDesc(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.RoomChat).Label(locales.RoomSettingsShowChat()).Changed() {
			s.save()
		}
	}, "chat messages reactions emoji room listen")
}

// showRoomChat shows the chat and its reactions, or hides them, and keeps
// it.
func (s *shell) showRoomChat(on bool) {
	s.set.RoomChat = on
	s.save()
}

// roomReactions are the reactions beside the song that plays, while the
// chat shows: each rises on every member's page.
func (s *shell) roomReactions() {
	ch := s.a.Rooms().Chat()
	if !s.set.RoomChat || !ch.On {
		return
	}
	k := &s.lk
	ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
		for i, emoji := range room.Reactions {
			label := locales.RoomChatReactWith(emoji)
			// TODO(mygo 1.0): buttonBase no longer takes a context: give the key to the element it makes with .Key
			b := s.buttonBase().Style(style.Width(36), style.Height(36), style.Radius(18), style.Cursor(style.CursorPointer)).Label(label).Tooltip(label).
				Disabled(ch.Muted || ch.Away)
			// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if b.Pressed() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.press)
			} else if b.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Background(k.hover)
			}
			s.pressMotion(b, 0.85)
			b.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.size(1.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(emoji).Style(style.FontSize(k.size(1.25)), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				if err := s.a.Rooms().React(emoji); err != nil {
					s.notes = append(s.notes, roomNotice(err))
				}
			})
		}
	})
}

// rising is how high a reaction rises over the song, in DIPs.
const rising = 110

// roomRising shows the reactions that rise now over the song that plays,
// in the element it is a child of: each from its foot, fading as it goes,
// in place while the system asks for less motion. Clicks go through.
func (s *shell) roomRising() {
	c := ui.Current()
	reactions := s.a.Rooms().Reactions()
	if !s.set.RoomChat || len(reactions) == 0 {
		return
	}
	k := &s.lk
	still := c.Preferences().ReduceMotion
	ui.Box().Key("room-rising").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range reactions {
			// TODO(mygo 1.0): .LeftPercent(float32(5 + r.ID*37%80)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			e := ui.Column().Key("room-rise-"+strconv.FormatInt(r.ID, 10)).Style(style.Position(style.Absolute), style.Bottom(0), style.Left(style.Percent(float32(5+r.ID*37%80))), style.Align(style.Center)).PassThrough(true)
			// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
			risen := ui.Local(e, "risen", func() bool { return false })
			pose := style.Transform{}
			if *risen {
				// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
				pose = style.Transform{Y: -rising, Scale: 1.2}
				if still {
					// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
					pose = style.Transform{}
				}
			} else {
				*risen = true
				// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
				c.Invalidate()
			}
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			e.AnimatePose(pose, ui.Animation{Duration: app.ReactionRises, Ease: ui.EaseOut})
			e.Children(func() {
				// TODO(mygo 1.0): .FontSize(k.size(2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Emoji).Style(style.FontSize(k.size(2)), style.SingleLine(true))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(r.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		}
	})
}

// hostPlaying shows the host what plays in its room, with the reactions
// beside it.
func (s *shell) hostPlaying() {
	k := &s.lk
	cur, ok := s.st.Current()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ok {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageNothingPlays()).Style(style.FontSize(k.bodySize()))
		return
	}
	t := cur.Track
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		s.cover("room-host-cover", t.Artwork, 64, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.ArtistNames()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			s.roomReactions()
		})
		s.roomRising()
	})
}

// roomChat is the Chat panel of the room this computer hosts or is in: its
// messages, the latest at the foot, and a text field to write in, or why
// it can't; or Show chat, while the chat is hidden.
func (s *shell) roomChat() {
	k := &s.lk
	rs := s.a.Rooms()
	ch := rs.Chat()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !ch.On {
		if !ch.Hosts && ch.Host != "" {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomChatHostOld(ch.Host)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		}
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if !s.set.RoomChat {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomChatHidden()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
			s.button("room-chat-show", locales.RoomChatShow(), false).OnClick(func() {
				s.showRoomChat(true)
			})
		})
		return
	}
	v := &s.rooms.chat
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomChatTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Grow(1), style.MinWidth(0))
		s.button("room-chat-hide", locales.RoomChatHide(), false).OnClick(func() {
			s.showRoomChat(false)
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(ch.Lines) == 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomChatEmpty()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	} else {
		// The messages follow the latest, unless the user scrolled up.
		if v.log.Y >= v.log.MaxY {
			v.log.Y = math.MaxFloat32
		}
		ui.ScrollView().Key("room-chat-log").TrackScroll(&v.log).Style(style.MaxHeight(360), style.MaxWidth(720), style.Gap(12)).Children(func() {
			for _, l := range ch.Lines {
				s.roomChatLine(l, ch)
			}
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if ch.Muted {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomChatMutedYou(ch.Host)).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
		return
	}
	if v.reply != 0 {
		s.roomChatReplying(ch)
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MaxWidth(720)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.draft in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&v.draft).Key("room-chat-input"), fieldName).MaxLength(room.MaxChat).
			Label(locales.RoomChatMessage()).Placeholder(locales.RoomChatMessage()).Style(style.Grow(1), style.MinWidth(0)).Disabled(ch.Away)
		if v.focus {
			v.focus = false
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			in.Focus()
		}
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		send := in.Submitted()
		// TODO(mygo 1.0): this handler changes send, v.focus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-chat-send", locales.RoomChatSend(), true).Disabled(ch.Away || strings.TrimSpace(v.draft) == "").OnClick(func() {
			send, v.focus = true, true
		})
		if send && !ch.Away && strings.TrimSpace(v.draft) != "" {
			if err := rs.Say(v.draft, v.reply); err != nil {
				s.notes = append(s.notes, roomNotice(err))
				return
			}
			v.draft, v.reply = "", 0
			v.log.Y = math.MaxFloat32
		}
	})
}

// roomChatReplying shows the start of the message the user answers, above
// the text field, with cancel; or nothing, once the message is gone.
func (s *shell) roomChatReplying(ch app.RoomChat) {
	k := &s.lk
	v := &s.rooms.chat
	for _, l := range ch.Lines {
		if l.ID != v.reply {
			continue
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MaxWidth(720)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomChatReplying(l.Name, quoteStart(l.Text))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1), style.Grow(1), style.MinWidth(0))
			// TODO(mygo 1.0): this handler changes v.reply, v.focus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("room-chat-unreply", locales.LibraryCancel(), false).OnClick(func() {
				v.reply, v.focus = 0, true
			})
		})
		return
	}
	v.reply = 0
}

// quoteStart is the start of a message a reply shows, at most a line's.
func quoteStart(text string) string {
	if r := []rune(text); len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return text
}

// roomChatLine shows a message of the chat: who wrote it and when, the
// start of the message it answers, and what it says, with its menu.
func (s *shell) roomChatLine(l app.RoomChatLine, ch app.RoomChat) {
	k := &s.lk
	id := strconv.FormatInt(l.ID, 10)
	who := "other"
	switch {
	case l.Mine:
		who = "you"
	case l.Host:
		who = "host"
	}
	menu := func(m *ui.Menu) { s.roomChatMenu(m, l, ch) }
	ui.Row().Key("room-chat-"+id).Style(style.Gap(8), style.Align(style.Start)).ContextMenu(menu).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomChatFrom(who, l.Name, chatTime(l.At))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if q := l.Reply; q != nil {
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.RoomChatInReply(q.Name, quoteStart(q.Text))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(l.Text).Style(style.FontSize(k.bodySize())).Selectable()
		})
		s.rowMenu(s.iconButton("room-chat-more-"+id, "more", locales.RoomChatMore(l.Name), false, 18), "room-chat-more-"+id, menu)
	})
}

// chatTime is when a message was written, in this computer's time zone:
// now, for one of no time.
func chatTime(at time.Time) time.Time {
	if at.IsZero() {
		return time.Now()
	}
	return at.Local()
}

// roomChatMenu is the menu of a message: Reply; and, on the host's page,
// of a guest's message, Mute or Unmute, and Remove and Block while that
// guest is in the room.
func (s *shell) roomChatMenu(m *ui.Menu, l app.RoomChatLine, ch app.RoomChat) {
	rs := s.a.Rooms()
	v := &s.rooms.chat
	// TODO(mygo 1.0): this handler changes v.reply, v.focus, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.RoomChatReply()).Disabled(ch.Muted).OnClick(func() {
		v.reply, v.focus = l.ID, true
	})
	if !ch.Hosts || l.Key == "" {
		return
	}
	m.Separator()
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if l.Muted {
		m.Item(locales.RoomChatUnmute(l.Name)).OnClick(func() {
			rs.Unmute(l.Key)
		})
	} else if m.Item(locales.RoomChatMute(l.Name)).Chosen() {
		rs.Mute(l.Key)
	}
	h, _ := rs.Hosted()
	for _, g := range h.Guests {
		if g.Key != l.Key {
			continue
		}
		m.Item(locales.RoomPageRemoveGuest(g.Name)).OnClick(func() {
			rs.Remove(g.Key)
		})
		m.Item(locales.RoomPageBlockGuest(g.Name)).Danger().OnClick(func() {
			rs.Block(g.Key)
		})
	}
}

// muteButton mutes the guest g in the chat, or unmutes it, beside its
// Remove and Block on the host's page.
func (s *shell) muteButton(g app.RoomMember) {
	rs := s.a.Rooms()
	if g.Muted {
		s.button("room-unmute-"+g.Key, locales.RoomPageUnmute(), false).Label(locales.RoomChatUnmute(g.Name)).OnClick(func() {
			rs.Unmute(g.Key)
		})
		return
	}
	s.button("room-mute-"+g.Key, locales.RoomPageMute(), false).Label(locales.RoomChatMute(g.Name)).OnClick(func() {
		rs.Mute(g.Key)
	})
}
