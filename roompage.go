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
	rs := s.a.Rooms()
	s.pageScroll(func() {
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
	if g, ok := rs.Guest(); ok && g.ID == id {
		s.roomPage()
		return
	}
	name := locales.RoomPageThatComputer()
	for _, f := range rs.Found() {
		if f.ID == id {
			name = f.Name
		}
	}
	k := &s.lk
	s.pageScroll(func() {
		s.pageHeader(locales.RoomPageNameRoom(name), nil, nil)
		ui.Column().Style(style.MaxWidth(720), style.Gap(16)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomPageTypeCode(name)).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
			v := &s.rooms
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.code in a *ui.Signal and pass it
				in := keyboard(ui.TextInput(&v.code).Key("room-code"), fieldLetters).Style(style.Width(160)).Label(locales.RoomPageRoomCode()).Placeholder("ABC 123").AutoFocus()
				_, ok := room.ParseCode(v.code)
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				knock := in.Submitted()
				// TODO(mygo 1.0): this handler changes knock, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				s.button("room-knock", locales.RoomPageJoin(), true).Disabled(!ok).OnClick(func() {
					knock = true
				})
				if knock && ok {
					rs.Knock(id, v.code)
					v.code = ""
				}
			})
		})
	})
}

// roomsLanding tells what rooms are, opens one, and lists those on the
// network.
func (s *shell) roomsLanding() {
	k := &s.lk
	rs := s.a.Rooms()
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomPageIntro()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	s.button("room-start", locales.RoomPageStartRoom(), true).Disabled(s.rooms.starting).OnClick(func() {
		s.startRoom()
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		v := &s.rooms
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.link in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&v.link).Key("room-link"), fieldURL).Style(style.Width(320)).Label(locales.RoomPageInviteLink()).Placeholder("mixmusic://join/…")
		_, err := room.ParseLink(v.link)
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		open := in.Submitted()
		// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-open-link", locales.RoomPageOpenLink(), false).Disabled(err != nil).OnClick(func() {
			open = true
		})
		if open && err == nil {
			if rs.OpenLink(v.link) == nil {
				v.link = ""
			}
		}
	})
	s.joinAtAddress()
	found := rs.Found()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(found) == 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageNoRooms()).
			Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
		return
	}
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomPageRoomsOnNetwork()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, f := range found {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomPageJoinHint()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	shown := room.ShowCode(h.Code)
	// TODO(mygo 1.0): .FontSize(k.size(2.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(shown).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable().Label(locales.RoomPageCodeLabel(shown))
	ui.Row().Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-copy-link", locales.RoomPageCopyLink(), true).OnClick(func() {
			copyText(h.Link)
			rs.LinkCopied()
			s.notes = append(s.notes, notice(locales.RoomPageCopiedLink()))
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
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomPageRemovedNote()).
		Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	if h.Waiting {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageWaitingGuests()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	s.roomWaiting()
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomPageGuests()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	if len(h.Guests) == 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageNoGuests()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
	}
	for _, g := range h.Guests {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			name := g.Name
			if !g.Here {
				name = locales.RoomPageAway(g.Name)
			}
			if g.Muted {
				name = locales.RoomPageMuted(name)
			}
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(style.FontSize(k.bodySize()), style.Grow(1), style.MinWidth(0))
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
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageBlocked()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		for _, g := range h.Blocked {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageActivity()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		for i := len(h.Activity) - 1; i >= 0 && i >= len(h.Activity)-20; i-- {
			act := h.Activity[i]
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	}
	if g.Problem != "" {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(g.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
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
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	st := g.State
	if !g.HasState || st.Track == nil {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
				// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(t.Title).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
				// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(roomArtists(t)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				if !st.Playing {
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(g.Note).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if len(g.Members) > 0 {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageListening(strings.Join(g.Members, ", "))).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	s.roomGuestRows(g)
	s.button("room-leave", locales.RoomPageLeaveRoom(), false).OnClick(func() {
		rs.Leave()
	})
	s.roomChat()
	q := g.Queue
	if len(q.Tracks) > q.Index+1 {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomPageNextInRoom()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		for _, t := range q.Tracks[q.Index+1 : min(len(q.Tracks), q.Index+11)] {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
