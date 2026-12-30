package main

// Friends anywhere (#562), in the main window: the switch of the room page
// that lets friends outside this network join, with what MixMusic set up
// for them, or why they can't reach the room, and the suggestion that the
// host let in each friend who joins; the room's https link, for chat apps
// that don't open mixmusic:// links; joining a room at an address, with
// its code; and Join a room… in the devices menu.
// internal/app's roomreach.go and roomfar.go run them.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// roomReach shows, on the page of the room this computer hosts, whether
// friends outside this network may join, and how they reach it.
func (s *shell) roomReach(h app.HostedRoom) {
	k := &s.lk
	rs := s.a.Rooms()
	reach, ok := rs.Reach()
	if !ok {
		return
	}
	ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(locales.RoomReachTitle()).Style(style.FontSize(k.bodySize()))
			ui.Text(locales.RoomReachDesc()).
				Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		s.toggle(func(st *settings.Settings) *bool { return &st.RoomAnywhere }, locales.RoomReachTitle(), func() {
			rs.SetAnywhere(s.set.RoomAnywhere)
			// Turned on, it suggests Ask me before someone joins (suggestAskJoin).
			s.rooms.suggestAsk = s.set.RoomAnywhere && !s.set.RoomAskJoin
		}).Key("room-anywhere")
	})
	if !reach.On {
		return
	}
	s.suggestAskJoin()
	note := func(text string) {
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if reach.Asking {
		note(locales.RoomReachAsking())
	}
	for _, d := range reach.Done {
		ui.Text(d).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	}
	if reach.Problem != "" {
		s.alertText(reach.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
	}
	if reach.Moved {
		s.alertText(locales.RoomReachMoved()).
			Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
	}
	ui.Row().Style(style.Gap(8)).Children(func() {
		label := locales.RoomReachCopyWebLink()
		if reach.Moved {
			label = locales.RoomReachCopyNewWebLink()
		}
		s.button("room-copy-web-link", label, reach.Moved).OnClick(func() {
			if in, err := room.ParseLink(h.Link); err == nil {
				copyText(in.WebLink())
				rs.LinkCopied()
				s.tell(notice(locales.RoomReachCopied()))
			}
		})
	})
	note(locales.RoomReachTestNote())
}

// suggestAskJoin suggests, once the user let friends outside this network
// join, that they turn on Ask me before someone joins, as anyone the link
// reaches may knock: they turn it on, or not, and the suggestion goes. It
// goes too once the rule is on, from the foot of the page or Settings.
func (s *shell) suggestAskJoin() {
	v := &s.rooms
	if s.set.RoomAskJoin {
		v.suggestAsk = false
	}
	if !v.suggestAsk {
		return
	}
	k := &s.lk
	ui.Text(locales.RoomReachSuggestAsk()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	ui.Row().Style(style.Gap(8)).Children(func() {
		s.button("room-suggest-ask", locales.RoomReachSuggestAskYes(), false).Label(locales.RoomReachSuggestAskLabel()).OnClick(func() {
			s.set.RoomAskJoin = true
			s.saveRoomRules()
			v.suggestAsk = false
			s.touch()
		})
		s.button("room-suggest-ask-no", locales.RoomReachSuggestAskNo(), false).OnClick(func() {
			v.suggestAsk = false
			s.touch()
		})
	})
}

// joinAtAddress joins a room at an address, as a VPN's or a router's, with
// its code, on the rooms' page.
func (s *shell) joinAtAddress() {
	k := &s.lk
	ui.Text(locales.RoomReachAddressIntro()).
		Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		addr, addrCode := s.roomAddrText(), s.roomAddrCodeText()
		ok := func(peek bool) bool {
			a, c := addr.Get, addrCode.Get
			if peek {
				a, c = addr.Peek, addrCode.Peek
			}
			_, codeOK := room.ParseCode(c())
			_, addrOK := room.InviteAddr(a(), 0)
			return codeOK && addrOK
		}
		knock := func() {
			if ok(true) {
				s.a.Rooms().KnockAt(addr.Peek(), addrCode.Peek())
				addrCode.Set("")
			}
		}
		at := s.keyboard(ui.TextInput(addr), fieldURL).Placeholder("203.0.113.7:41234")
		at.Key("room-at-addr").Style(s.lk.wideField(220)).Label(locales.RoomReachAddressLabel())
		in := s.keyboard(ui.TextInput(addrCode), fieldLetters).Placeholder("ABC 123")
		in.OnSubmit(knock)
		in.Key("room-at-code").Style(s.lk.wideField(120)).Label(locales.RoomReachCodeLabel())
		s.button("room-knock-at", locales.RoomReachJoinButton(), false).Label(locales.RoomReachJoinAtAddress()).Disabled(func() bool { return !ok(false) }).OnClick(knock)
	})
}

// joinRoomItem offers Join a room… in the devices menu, which opens the
// rooms' page, unless this computer hosts a room or is in one.
func (s *shell) joinRoomItem(m *ui.Menu) {
	rs := s.a.Rooms()
	if _, hosts := rs.Hosted(); hosts {
		return
	}
	if g, ok := rs.Guest(); ok && g.Step != app.RoomEnded {
		return
	}
	if !s.roomsShown() {
		m.Separator()
	}
	m.Item(locales.RoomReachJoinMenu()).OnClick(func() {
		s.navigate(roomsPath)
	})
}
