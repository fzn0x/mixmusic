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
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// roomChatView is what the window keeps of the chat from frame to frame:
// what the user writes, the message it answers, or 0, whether the text
// field takes the focus as the chat is made again, and where the messages
// scroll. The window shows the field again as the room tells of a change:
// typing is whether it has the focus, and keep that it had as it went.
type roomChatView struct {
	draft *ui.Signal[string]
	reply int64
	// wantFocus asks the field made next for the focus, as a reply, or a
	// message sent, does.
	wantFocus, typing, keep bool
	log                     *ui.ScrollState
	// rise is when each reaction was first shown, by its ID, for the
	// rising to go on as the page is made again.
	rise map[int64]time.Time
}

// text is the signal of what the user writes.
func (v *roomChatView) text() *ui.Signal[string] {
	if v.draft == nil {
		v.draft = ui.NewSignal("")
	}
	return v.draft
}

// scroll is the state of the messages' scroller.
func (v *roomChatView) scroll() *ui.ScrollState {
	if v.log == nil {
		v.log = ui.NewScrollState()
	}
	return v.log
}

func init() { addSettings(roomRows, 40, (*shell).roomChatRow) }

// roomChatRow is Show chat, in Settings › Desktop › Listen with friends.
func (s *shell) roomChatRow() {
	s.row(locales.RoomSettingsShowChat(), locales.RoomSettingsShowChatDesc(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.RoomChat }, locales.RoomSettingsShowChat()).Key("room-show-chat")
	}, "chat messages reactions emoji room listen")
}

// showRoomChat shows the chat and its reactions, or hides them, and keeps
// it.
func (s *shell) showRoomChat(on bool) {
	s.set.RoomChat = on
	s.save()
	s.touch()
}

// roomReactions are the reactions beside the song that plays, while the
// chat shows: each rises on every member's page.
func (s *shell) roomReactions() {
	ch := s.a.Rooms().Chat()
	if !s.set.RoomChat || !ch.On {
		return
	}
	k := &s.lk
	across := k.tall(36, k.size(1.25))
	ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
		for i, emoji := range room.Reactions {
			label := locales.RoomChatReactWith(emoji)
			b := s.buttonBase().Key("room-react-"+strconv.Itoa(i)).Style(style.Width(across), style.Height(across), style.Radius(across/2), style.Cursor(style.CursorPointer),
				style.Pressed(style.Background(k.press)), s.hover(style.Background(k.hover)), s.pressLook(0.85, 0)).Label(label).Tooltip(label).
				Disabled(ch.Muted || ch.Away)
			b.Children(func() {
				ui.Text(emoji).Style(style.FontSize(k.size(1.25)), style.SingleLine(true))
			})
			b.OnClick(func() {
				if err := s.a.Rooms().React(emoji); err != nil {
					s.tell(roomNotice(err))
				}
			})
		}
	})
}

// rising is how high a reaction rises over the song, in DIPs.
const rising = 110

// roomRising shows the reactions that rise now over the song that plays,
// in the element it is a child of: each from its foot, fading as it goes,
// in place while the system asks for less motion. Clicks go through. A
// reaction that rises as the page is made again goes on from where it was.
func (s *shell) roomRising() {
	c := ui.Current()
	reactions := s.a.Rooms().Reactions()
	v := &s.rooms.chat
	if v.rise == nil {
		v.rise = map[int64]time.Time{}
	}
	live := map[int64]bool{}
	for _, r := range reactions {
		live[r.ID] = true
	}
	for id := range v.rise {
		if !live[id] {
			delete(v.rise, id)
		}
	}
	if !s.set.RoomChat || len(reactions) == 0 {
		return
	}
	k := &s.lk
	still := func() bool { return c.Preferences().ReduceMotion }
	ui.Box().Key("room-rising").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).PassThrough(true).Children(func() {
		for _, r := range reactions {
			now := c.Now()
			at, seen := v.rise[r.ID]
			if !seen {
				at = now
				v.rise[r.ID] = at
			}
			left := app.ReactionRises - now.Sub(at)
			if left <= 0 {
				continue
			}
			// How far it rose already, as it was shown before.
			done := float32(1 - float64(left)/float64(app.ReactionRises))
			risen := ui.NewSignal(false)
			target := func(to, from float32) func() float32 {
				return func() float32 {
					switch {
					case still():
						return 0
					case risen.Get():
						return to
					}
					return from
				}
			}
			e := ui.Column().Key("room-rise-"+strconv.FormatInt(r.ID, 10)).Style(style.Position(style.Absolute), style.Bottom(0), style.Left(style.Percent(float32(5+r.ID*37%80))), style.Align(style.Center),
				style.Y(target(-rising, -rising*done)),
				style.Scale(func() float32 {
					switch {
					case still():
						return 1
					case risen.Get():
						return 1.2
					}
					return 1 + 0.2*done
				}),
				style.Opacity(func() float32 {
					switch {
					case still():
						return 1
					case risen.Get():
						return 0
					}
					return 1 - done
				}),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: left, Ease: ui.EaseOut}, Pose: true, Opacity: true})).PassThrough(true)
			// It starts to rise once it showed.
			c.Post(func() { risen.Set(true) })
			e.Children(func() {
				ui.Text(r.Emoji).Style(style.FontSize(k.size(2)), style.SingleLine(true))
				ui.Text(r.Name).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.SingleLine(true))
			})
		}
	})
}

// hostPlaying shows the host what plays in its room, with the reactions
// beside it.
func (s *shell) hostPlaying() {
	pg := s.cur
	ui.DynamicOn(s.curEntry.Get, func(entryNow) { s.inPage(pg, s.hostSong) })
}

// hostSong is the song that plays, or that none does, as it is now.
func (s *shell) hostSong() {
	k := &s.lk
	cur, ok := s.st.Current()
	if !ok {
		ui.Text(locales.RoomPageNothingPlays()).Style(style.FontSize(k.bodySize()))
		return
	}
	t := cur.Track
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		s.cover("room-host-cover", t.Artwork, 64, false)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(t.Title).Style(style.FontSize(k.bodySize()), style.FontWeight(style.Weight(k.leadWeight())))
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
	if !ch.On {
		if !ch.Hosts && ch.Host != "" {
			ui.Text(locales.RoomChatHostOld(ch.Host)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		}
		return
	}
	if !s.set.RoomChat {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(locales.RoomChatHidden()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.Grow(1), style.MinWidth(0))
			s.button("room-chat-show", locales.RoomChatShow(), false).OnClick(func() {
				s.showRoomChat(true)
			})
		})
		return
	}
	v := &s.rooms.chat
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		heading(ui.Text(locales.RoomChatTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())), style.Grow(1), style.MinWidth(0)), headSection)
		s.button("room-chat-hide", locales.RoomChatHide(), false).OnClick(func() {
			s.showRoomChat(false)
		})
	})
	if len(ch.Lines) == 0 {
		ui.Text(locales.RoomChatEmpty()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	} else {
		// The messages follow the latest, unless the user scrolled up.
		sc := v.scroll()
		atEnd := sc.Y() >= sc.MaxY()
		log := ui.ScrollView().Key("room-chat-log").TrackScroll(sc).Style(style.MaxHeight(360), style.MaxWidth(720), style.Gap(12))
		s.keysScroll(log, sc)
		s.readsInner(log)
		log.Children(func() {
			for _, l := range ch.Lines {
				s.roomChatLine(l, ch)
			}
		})
		if atEnd {
			ui.Current().Post(func() { sc.ScrollTo(0, math.MaxFloat32) })
		}
	}
	if ch.Muted {
		ui.Text(locales.RoomChatMutedYou(ch.Host)).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
		return
	}
	if v.reply != 0 {
		s.roomChatReplying(ch)
	}
	draft := v.text()
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.MaxWidth(720)).Children(func() {
		send := func() {
			if ch.Away || strings.TrimSpace(draft.Peek()) == "" {
				return
			}
			if err := rs.Say(draft.Peek(), v.reply); err != nil {
				s.tell(roomNotice(err))
				return
			}
			draft.Set("")
			v.reply, v.wantFocus = 0, true
			v.scroll().ScrollTo(0, math.MaxFloat32)
			s.touch()
		}
		in := s.keyboard(ui.TextInput(draft), fieldName).MaxLength(room.MaxChat).Placeholder(locales.RoomChatMessage())
		in.OnSubmit(send)
		in.OnFocus(func(on bool) { v.typing = on })
		in.Key("room-chat-input").Label(locales.RoomChatMessage()).Style(style.Grow(1), style.MinWidth(0)).Disabled(ch.Away)
		// The field the page made again takes the focus the last one had.
		if v.wantFocus || v.keep {
			v.wantFocus, v.keep = false, false
			s.focusMoved(in.Element)
		}
		ui.OnCleanup(func() { v.keep = v.typing })
		s.button("room-chat-send", locales.RoomChatSend(), true).Disabled(func() bool { return ch.Away || strings.TrimSpace(draft.Get()) == "" }).OnClick(send)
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
			ui.Text(locales.RoomChatReplying(l.Name, quoteStart(l.Text))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1), style.Grow(1), style.MinWidth(0))
			s.button("room-chat-unreply", locales.LibraryCancel(), false).OnClick(func() {
				v.reply, v.wantFocus = 0, true
				s.touch()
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
	s.contextMenu(ui.Row().Key("room-chat-"+id).Style(style.Gap(8), style.Align(style.Start)), menu).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(locales.RoomChatFrom(who, l.Name, chatTime(l.At))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
			if q := l.Reply; q != nil {
				ui.Text(locales.RoomChatInReply(q.Name, quoteStart(q.Text))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxLines(1))
			}
			ui.Text(l.Text).Style(style.FontSize(k.bodySize())).Selectable()
		})
		s.menuOn(s.iconButton("room-chat-more-"+id, "more", locales.RoomChatMore(l.Name), false, 18), menu)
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
	m.Item(locales.RoomChatReply()).Disabled(ch.Muted).OnClick(func() {
		v.reply, v.wantFocus = l.ID, true
		s.touch()
	})
	if !ch.Hosts || l.Key == "" {
		return
	}
	m.Separator()
	if l.Muted {
		m.Item(locales.RoomChatUnmute(l.Name)).OnClick(func() {
			rs.Unmute(l.Key)
		})
	} else {
		m.Item(locales.RoomChatMute(l.Name)).OnClick(func() {
			rs.Mute(l.Key)
		})
	}
	h, _ := rs.Hosted()
	for _, g := range h.Guests {
		if g.Key != l.Key {
			continue
		}
		m.Item(locales.RoomPageRemoveGuest(g.Name)).OnClick(func() {
			rs.Remove(g.Key)
		})
		block := locales.RoomPageBlockGuest(g.Name)
		s.menuWords(m.Item(block).OnClick(func() {
			rs.Block(g.Key)
		}), block, "", "", true)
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
