package main

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/locales"
)

// roomsTitle is the title of the rooms' page and of their settings.
func roomsTitle() string { return locales.RoomPageTitle() }

// roomPage is the page of rooms: the room this computer hosts, with its
// code, its invite link and its guests; or the one it is a guest of, with
// what plays there; or else Start a room, and the rooms on the network.
// A phone, which has no rooms yet, says so (#893).
func (s *shell) roomPage() {
	if onPhone {
		s.lost(locales.RoomPageNotOnPhones())
		return
	}
	s.pageScroll(func() {
		s.island(func() {
			s.roomsVer().Get()
			s.roomBody()
		})
	})
}

// roomBody is what the page of rooms shows: its header, and the room
// hosted, the one joined or the landing.
func (s *shell) roomBody() {
	rs := s.a.Rooms()
	s.pageHeader(roomsTitle(), nil, nil)
	ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
		if h, ok := rs.Hosted(); ok {
			s.hostedRoom(h)
			return
		}
		if g, ok := rs.Guest(); ok {
			s.guestRoom(g)
			return
		}
		s.roomsLanding()
	})
}

// roomFoundPage is the page of the room of the host id, found on the
// network: the code to type, or what the room shows once it was.
func (s *shell) roomFoundPage(id string) {
	if onPhone {
		s.lost(locales.RoomPageNotOnPhones())
		return
	}
	rs := s.a.Rooms()
	k := &s.lk
	s.pageScroll(func() {
		s.island(func() {
			s.roomsVer().Get()
			if g, ok := rs.Guest(); ok && g.ID == id {
				s.roomBody()
				return
			}
			name := locales.RoomPageThatComputer()
			for _, f := range rs.Found() {
				if f.ID == id {
					name = f.Name
				}
			}
			s.pageHeader(locales.RoomPageNameRoom(name), nil, nil)
			ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
				ui.Text(locales.RoomPageTypeCode(name)).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
				code := s.roomCodeText()
				knock := func() {
					if _, ok := room.ParseCode(code.Peek()); ok {
						rs.Knock(id, code.Peek())
						code.Set("")
					}
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					in := s.keyboard(ui.TextInput(code), fieldLetters).Placeholder("ABC 123")
					in.OnSubmit(knock)
					in.Key("room-code").Style(s.lk.wideField(160)).Label(locales.RoomPageRoomCode())
					s.focusMoved(in.Element)
					s.button("room-knock", locales.RoomPageJoin(), true).Disabled(func() bool {
						_, ok := room.ParseCode(code.Get())
						return !ok
					}).OnClick(knock)
				})
			})
		})
	})
}

// roomsLanding tells what rooms are, opens one, and lists those on the
// network.
func (s *shell) roomsLanding() {
	k := &s.lk
	rs := s.a.Rooms()
	ui.Text(locales.RoomPageIntro()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	s.button("room-start", locales.RoomPageStartRoom(), true).Disabled(s.rooms.starting).OnClick(func() {
		s.startRoom()
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		link := s.roomLinkText()
		open := func() {
			if _, err := room.ParseLink(link.Peek()); err == nil {
				if rs.OpenLink(link.Peek()) == nil {
					link.Set("")
				}
			}
		}
		in := s.keyboard(ui.TextInput(link), fieldURL).Placeholder("mixmusic://join/…")
		in.OnSubmit(open)
		in.Key("room-link").Style(s.lk.wideField(320)).Label(locales.RoomPageInviteLink())
		s.button("room-open-link", locales.RoomPageOpenLink(), false).Disabled(func() bool {
			_, err := room.ParseLink(link.Get())
			return err != nil
		}).OnClick(open)
	})
	s.joinAtAddress()
	found := rs.Found()
	if len(found) == 0 {
		ui.Text(locales.RoomPageNoRooms()).
			Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		return
	}
	heading(ui.Text(locales.RoomPageRoomsOnNetwork()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
	for _, f := range found {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ui.Text(locales.RoomPageNameRoom(f.Name)).Style(style.FontSize(k.bodySize()), style.Grow(1))
			s.button("room-open-"+f.ID, locales.RoomPageJoin(), false).Label(locales.RoomPageJoinRoom(f.Name)).OnClick(func() {
				s.navigate(roomPath(f.ID))
			})
		})
	}
}

// hostedRoom shows the room this computer hosts: its code, its invite
// link, its guests with Remove and Block, those blocked with Unblock, and
// what happened in it.
func (s *shell) hostedRoom(h app.HostedRoom) {
	k := &s.lk
	rs := s.a.Rooms()
	ui.Text(locales.RoomPageJoinHint()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	shown := room.ShowCode(h.Code)
	ui.Text(shown).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable().Label(locales.RoomPageCodeLabel(shown))
	ui.Row().Style(style.Gap(8)).Children(func() {
		s.button("room-copy-link", locales.RoomPageCopyLink(), true).OnClick(func() {
			copyText(h.Link)
			rs.LinkCopied()
			s.tell(notice(locales.RoomPageCopiedLink()))
		})
		s.button("room-new-code", locales.RoomPageNewCode(), false).OnClick(func() {
			s.newRoomCode()
		})
		s.button("room-end", locales.RoomPageEndRoom(), false).OnClick(func() {
			rs.End()
		})
	})
	// Friends outside this network (rooms_anywhere.go).
	s.roomReach(h)
	ui.Text(locales.RoomPageRemovedNote()).
		Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	if h.Waiting {
		ui.Text(locales.RoomPageWaitingGuests()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	s.roomWaiting()
	heading(ui.Text(locales.RoomPageGuests()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
	if len(h.Guests) == 0 {
		ui.Text(locales.RoomPageNoGuests()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	for _, g := range h.Guests {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.When(s.crowded, style.Wrap(true))).Children(func() {
			name := g.Name
			if !g.Here {
				name = locales.RoomPageAway(g.Name)
			}
			if g.Muted {
				name = locales.RoomPageMuted(name)
			}
			ui.Text(name).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0), style.When(s.crowded, style.Basis(style.Percent(100))))
			s.button("room-remove-"+g.Key, locales.RoomPageRemove(), false).Label(locales.RoomPageRemoveGuest(g.Name)).OnClick(func() {
				rs.Remove(g.Key)
			})
			s.button("room-block-"+g.Key, locales.RoomPageBlock(), false).Label(locales.RoomPageBlockGuest(g.Name)).OnClick(func() {
				rs.Block(g.Key)
			})
			s.muteButton(g)
			s.makeHostButton(g)
		})
	}
	if len(h.Blocked) > 0 {
		heading(ui.Text(locales.RoomPageBlocked()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		for _, g := range h.Blocked {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(g.Name).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
				s.button("room-unblock-"+g.Key, locales.RoomPageUnblock(), false).Label(locales.RoomPageUnblockGuest(g.Name)).OnClick(func() {
					rs.Unblock(g.Key)
				})
			})
		}
	}
	// What plays, with the reactions, and the chat (roomchat.go).
	s.hostPlaying()
	s.roomChat()
	if len(h.Activity) > 0 {
		heading(ui.Text(locales.RoomPageActivity()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		for i := len(h.Activity) - 1; i >= 0 && i >= len(h.Activity)-20; i-- {
			act := h.Activity[i]
			ui.Text(locales.RoomPageActivityLine(roomActivityWhat(act.What), act.Name, act.Song, act.At.Local())).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}
	}
	s.hostRules()
}

// guestRoom shows the room this computer is a guest of, or knocks at: who
// hosts and what plays before it joins, then what plays, who listens, and
// Leave room.
func (s *shell) guestRoom(g app.GuestView) {
	k := &s.lk
	rs := s.a.Rooms()
	say := func(text string) {
		ui.Text(text).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	}
	if g.Problem != "" {
		s.alertText(g.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
	}
	switch g.Step {
	case app.RoomKnocking:
		say(locales.RoomPageChecking(g.Host))
		s.button("room-cancel", locales.LibraryCancel(), false).OnClick(func() {
			rs.Leave()
		})
	case app.RoomPreview:
		p := g.Preview
		say(locales.RoomPageHosts(p.Host))
		if p.Title != "" {
			line := locales.RoomPagePlays(p.Title)
			if p.Artists != "" {
				line = locales.RoomPagePlaysArtists(p.Title, p.Artists)
			}
			say(line)
		}
		say(locales.RoomPageJoinPlays(listening(p.Listeners), p.Host))
		ui.Row().Style(style.Gap(8)).Children(func() {
			s.button("room-join", locales.RoomPageJoin(), true).OnClick(func() {
				rs.Join()
			})
			s.button("room-cancel", locales.LibraryCancel(), false).OnClick(func() {
				rs.Leave()
			})
		})
	case app.RoomJoining:
		say(s.joiningLine(g.Host))
	case app.RoomIn, app.RoomAway:
		s.inRoom(g)
	case app.RoomEnded:
		s.button("room-close", locales.CopiesClose(), false).OnClick(func() {
			rs.Dismiss()
		})
	}
}

// inRoom shows what plays in the room this computer is in, who listens,
// and what comes next there.
func (s *shell) inRoom(g app.GuestView) {
	k := &s.lk
	rs := s.a.Rooms()
	title := locales.RoomPageInRoom(g.Host)
	if g.Step == app.RoomAway {
		title = locales.RoomPageStopped(g.Host)
	}
	heading(ui.Text(title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
	st := g.State
	if !g.HasState || st.Track == nil {
		ui.Text(locales.RoomPageNothingPlays()).Style(style.FontSize(k.bodySize()))
	} else {
		t := *st.Track
		ui.Row().Style(style.Gap(20), style.Align(style.Center)).Children(func() {
			var art []media.Image
			for _, img := range t.Artwork {
				art = append(art, media.Image{URL: img.URL, Width: img.Width, Height: img.Height})
			}
			s.cover("room-cover", art, 120, false)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				ui.Text(roomArtists(t)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				if !st.Playing {
					ui.Text(locales.NotchPanelPaused()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				}
				// The reactions beside the song, which rise over it
				// (roomchat.go).
				s.roomReactions()
			})
			s.roomRising()
		})
	}
	if g.Note != "" {
		ui.Text(g.Note).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if len(g.Members) > 0 {
		ui.Text(locales.RoomPageListening(strings.Join(g.Members, ", "))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	s.roomGuestRows(g)
	s.button("room-leave", locales.RoomPageLeaveRoom(), false).OnClick(func() {
		rs.Leave()
	})
	s.roomChat()
	q := g.Queue
	if len(q.Tracks) > q.Index+1 {
		heading(ui.Text(locales.RoomPageNextInRoom()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		for _, t := range q.Tracks[q.Index+1 : min(len(q.Tracks), q.Index+11)] {
			ui.Text(locales.RoomPageTitleArtists(t.Title, roomArtists(t))).Style(style.FontSize(k.smallSize()), style.MaxWidth(640))
		}
	}
}

// roomArtists names the artists of a track of the room.
func roomArtists(t remote.QueueTrack) string {
	names := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}

// roomActivities are the cases of roomPageActivityLine, by what the
// room's activity tells a guest did.
var roomActivities = map[string]string{
	room.Joined: "joined", room.Left: "left", room.Removed: "removed", room.Blocked: "blocked", room.Guessed: "guessed",
	room.Played: "played", room.Paused: "paused", room.Skipped: "skipped", room.WentBack: "back",
	room.Added: "added", room.AskedToAdd: "asked",
}

// roomActivityWhat is the case of roomPageActivityLine of what a guest
// did in the room, as the room's activity tells it: the line names the
// guest alone where it doesn't know.
func roomActivityWhat(what string) string {
	if c, ok := roomActivities[what]; ok {
		return c
	}
	return "other"
}
