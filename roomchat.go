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

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/locales"
)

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
func (s *shell) roomChatRow(c *ui.Context) {
	s.row(c, locales.RoomSettingsShowChat(), locales.RoomSettingsShowChatDesc(), func() {
		if s.switchOf(c.Key("room-show-chat"), &s.set.RoomChat).Label(locales.RoomSettingsShowChat()).Changed() {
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
func (s *shell) roomReactions(c *ui.Context) {
	ch := s.a.Rooms().Chat()
	if !s.set.RoomChat || !ch.On {
		return
	}
	k := &s.lk
	ui.Row(c).Gap(4).Wrap().Children(func() {
		for i, emoji := range room.Reactions {
			label := locales.RoomChatReactWith(emoji)
			b := s.buttonBase(c.Key("room-react-"+strconv.Itoa(i))).Size(36, 36).Radius(18).Label(label).Tooltip(label).
				Cursor(ui.CursorPointer).Disabled(ch.Muted || ch.Away)
			if b.Pressed() {
				b.Background(k.press)
			} else if b.Hovered() {
				b.Background(k.hover)
			}
			s.pressMotion(b, 0.85)
			b.Children(func() { ui.Text(c, emoji).FontSize(k.size(1.25)).SingleLine() })
			if b.Clicked() {
				if err := s.a.Rooms().React(emoji); err != nil {
					s.notes = append(s.notes, roomNotice(err))
				}
			}
		}
	})
}

// rising is how high a reaction rises over the song, in DIPs.
const rising = 110

// roomRising shows the reactions that rise now over the song that plays,
// in the element it is a child of: each from its foot, fading as it goes,
// in place while the system asks for less motion. Clicks go through.
func (s *shell) roomRising(c *ui.Context) {
	reactions := s.a.Rooms().Reactions()
	if !s.set.RoomChat || len(reactions) == 0 {
		return
	}
	k := &s.lk
	still := c.Preferences().ReduceMotion
	ui.Box(c.Key("room-rising")).Absolute().Left(0).Right(0).Top(0).Bottom(0).PassThrough().Children(func() {
		for _, r := range reactions {
			e := ui.Column(c.Key("room-rise-" + strconv.FormatInt(r.ID, 10))).Absolute().Bottom(0).LeftPercent(float32(5 + r.ID*37%80)).
				AlignItems(ui.Center).PassThrough()
			risen := ui.Local(e, "risen", func() bool { return false })
			pose := ui.Pose{}
			if *risen {
				pose = ui.Pose{Y: -rising, Fade: 1, Scale: 1.2}
				if still {
					pose = ui.Pose{Fade: 1}
				}
			} else {
				*risen = true
				c.Invalidate()
			}
			e.AnimatePose(pose, ui.Animation{Duration: app.ReactionRises, Ease: ui.EaseOut})
			e.Children(func() {
				ui.Text(c, r.Emoji).FontSize(k.size(2)).SingleLine()
				ui.Text(c, r.Name).FontSize(k.smallSize()).TextColor(k.muted).SingleLine()
			})
		}
	})
}

// hostPlaying shows the host what plays in its room, with the reactions
// beside it.
func (s *shell) hostPlaying(c *ui.Context) {
	k := &s.lk
	cur, ok := s.st.Current()
	if !ok {
		ui.Text(c, locales.RoomPageNothingPlays()).FontSize(k.bodySize())
		return
	}
	t := cur.Track
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		s.cover(c, "room-host-cover", t.Artwork, 64, false)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, t.Title).FontSize(k.bodySize()).FontWeight(k.leadWeight())
			ui.Text(c, t.ArtistNames()).FontSize(k.smallSize()).TextColor(k.muted)
			s.roomReactions(c)
		})
		s.roomRising(c)
	})
}

// roomChat is the Chat panel of the room this computer hosts or is in: its
// messages, the latest at the foot, and a text field to write in, or why
// it can't; or Show chat, while the chat is hidden.
func (s *shell) roomChat(c *ui.Context) {
	k := &s.lk
	rs := s.a.Rooms()
	ch := rs.Chat()
	if !ch.On {
		if !ch.Hosts && ch.Host != "" {
			ui.Text(c, locales.RoomChatHostOld(ch.Host)).FontSize(k.smallSize()).TextColor(k.muted).MaxWidth(640)
		}
		return
	}
	if !s.set.RoomChat {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.RoomChatHidden()).FontSize(k.smallSize()).TextColor(k.muted).Grow(1).MinWidth(0)
			if s.button(c, "room-chat-show", locales.RoomChatShow(), false).Clicked() {
				s.showRoomChat(true)
			}
		})
		return
	}
	v := &s.rooms.chat
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.RoomChatTitle()).FontSize(k.subtitleSize()).FontWeight(k.leadWeight()).Grow(1).MinWidth(0)
		if s.button(c, "room-chat-hide", locales.RoomChatHide(), false).Clicked() {
			s.showRoomChat(false)
		}
	})
	if len(ch.Lines) == 0 {
		ui.Text(c, locales.RoomChatEmpty()).FontSize(k.smallSize()).TextColor(k.muted)
	} else {
		// The messages follow the latest, unless the user scrolled up.
		if v.log.Y >= v.log.MaxY {
			v.log.Y = math.MaxFloat32
		}
		ui.Scroll(c.Key("room-chat-log")).TrackScroll(&v.log).MaxHeight(360).MaxWidth(720).Gap(12).Children(func() {
			for _, l := range ch.Lines {
				s.roomChatLine(c, l, ch)
			}
		})
	}
	if ch.Muted {
		ui.Text(c, locales.RoomChatMutedYou(ch.Host)).FontSize(k.bodySize()).TextColor(k.danger).MaxWidth(640)
		return
	}
	if v.reply != 0 {
		s.roomChatReplying(c, ch)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).MaxWidth(720).Children(func() {
		in := keyboard(ui.TextInput(c.Key("room-chat-input"), &v.draft), fieldName).MaxLength(room.MaxChat).
			Label(locales.RoomChatMessage()).Placeholder(locales.RoomChatMessage()).Grow(1).MinWidth(0).Disabled(ch.Away)
		if v.focus {
			v.focus = false
			in.Focus()
		}
		send := in.Submitted()
		if s.button(c, "room-chat-send", locales.RoomChatSend(), true).Disabled(ch.Away || strings.TrimSpace(v.draft) == "").Clicked() {
			send, v.focus = true, true
		}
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
func (s *shell) roomChatReplying(c *ui.Context, ch app.RoomChat) {
	k := &s.lk
	v := &s.rooms.chat
	for _, l := range ch.Lines {
		if l.ID != v.reply {
			continue
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).MaxWidth(720).Children(func() {
			ui.Text(c, locales.RoomChatReplying(l.Name, quoteStart(l.Text))).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(1).Grow(1).MinWidth(0)
			if s.button(c, "room-chat-unreply", locales.LibraryCancel(), false).Clicked() {
				v.reply, v.focus = 0, true
			}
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
func (s *shell) roomChatLine(c *ui.Context, l app.RoomChatLine, ch app.RoomChat) {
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
	ui.Row(c.Key("room-chat-" + id)).Gap(8).AlignItems(ui.Start).ContextMenu(menu).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, locales.RoomChatFrom(who, l.Name, chatTime(l.At))).FontSize(k.smallSize()).TextColor(k.muted)
			if q := l.Reply; q != nil {
				ui.Text(c, locales.RoomChatInReply(q.Name, quoteStart(q.Text))).FontSize(k.smallSize()).TextColor(k.muted).MaxLines(1)
			}
			ui.Text(c, l.Text).FontSize(k.bodySize()).Selectable()
		})
		s.rowMenu(c, s.iconButton(c, "room-chat-more-"+id, "more", locales.RoomChatMore(l.Name), false, 18), "room-chat-more-"+id, menu)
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
	if m.Item(locales.RoomChatReply()).Disabled(ch.Muted).Chosen() {
		v.reply, v.focus = l.ID, true
	}
	if !ch.Hosts || l.Key == "" {
		return
	}
	m.Separator()
	if l.Muted {
		if m.Item(locales.RoomChatUnmute(l.Name)).Chosen() {
			rs.Unmute(l.Key)
		}
	} else if m.Item(locales.RoomChatMute(l.Name)).Chosen() {
		rs.Mute(l.Key)
	}
	h, _ := rs.Hosted()
	for _, g := range h.Guests {
		if g.Key != l.Key {
			continue
		}
		if m.Item(locales.RoomPageRemoveGuest(g.Name)).Chosen() {
			rs.Remove(g.Key)
		}
		if m.Item(locales.RoomPageBlockGuest(g.Name)).Danger().Chosen() {
			rs.Block(g.Key)
		}
	}
}

// muteButton mutes the guest g in the chat, or unmutes it, beside its
// Remove and Block on the host's page.
func (s *shell) muteButton(c *ui.Context, g app.RoomMember) {
	rs := s.a.Rooms()
	if g.Muted {
		if s.button(c, "room-unmute-"+g.Key, locales.RoomPageUnmute(), false).Label(locales.RoomChatUnmute(g.Name)).Clicked() {
			rs.Unmute(g.Key)
		}
		return
	}
	if s.button(c, "room-mute-"+g.Key, locales.RoomPageMute(), false).Label(locales.RoomChatMute(g.Name)).Clicked() {
		rs.Mute(g.Key)
	}
}
