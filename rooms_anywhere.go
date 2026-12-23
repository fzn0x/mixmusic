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
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomReachTitle()).Style(style.FontSize(k.bodySize()))
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RoomReachDesc()).
				Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		})
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.RoomAnywhere).Label(locales.RoomReachTitle()).Changed() {
			s.save()
			rs.SetAnywhere(s.set.RoomAnywhere)
			// Turned on, it suggests Ask me before someone joins (suggestAskJoin).
			s.rooms.suggestAsk = s.set.RoomAnywhere && !s.set.RoomAskJoin
		}
	})
	if !reach.On {
		return
	}
	s.suggestAskJoin()
	note := func(text string) {
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if reach.Asking {
		note(locales.RoomReachAsking())
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, d := range reach.Done {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(d).Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if reach.Problem != "" {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(reach.Problem).Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if reach.Moved {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomReachMoved()).
			Style(style.FontSize(k.bodySize()), style.TextColor(k.danger), style.MaxWidth(640))
	}
	ui.Row().Style(style.Gap(8)).Children(func() {
		label := locales.RoomReachCopyWebLink()
		if reach.Moved {
			label = locales.RoomReachCopyNewWebLink()
		}
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-copy-web-link", label, reach.Moved).OnClick(func() {
			if in, err := room.ParseLink(h.Link); err == nil {
				copyText(in.WebLink())
				rs.LinkCopied()
				s.notes = append(s.notes, notice(locales.RoomReachCopied()))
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
	// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomReachSuggestAsk()).
		Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
	ui.Row().Style(style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this handler changes s.set.RoomAskJoin, v.suggestAsk, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-suggest-ask", locales.RoomReachSuggestAskYes(), false).Label(locales.RoomReachSuggestAskLabel()).OnClick(func() {
			s.set.RoomAskJoin = true
			s.saveRoomRules()
			v.suggestAsk = false
		})
		s.button("room-suggest-ask-no", locales.RoomReachSuggestAskNo(), false).OnClick(func() {
			v.suggestAsk = false
		})
	})
}

// joinAtAddress joins a room at an address, as a VPN's or a router's, with
// its code, on the rooms' page.
func (s *shell) joinAtAddress() {
	k := &s.lk
	v := &s.rooms
	// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomReachAddressIntro()).
		Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.addr in a *ui.Signal and pass it
		keyboard(ui.TextInput(&v.addr).Key("room-at-addr"), fieldURL).Style(style.Width(220)).Label(locales.RoomReachAddressLabel()).Placeholder("203.0.113.7:41234")
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.addrCode in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&v.addrCode).Key("room-at-code"), fieldLetters).Style(style.Width(120)).Label(locales.RoomReachCodeLabel()).Placeholder("ABC 123")
		_, codeOK := room.ParseCode(v.addrCode)
		_, addrOK := room.InviteAddr(v.addr, 0)
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		knock := in.Submitted()
		// TODO(mygo 1.0): this handler changes knock, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button("room-knock-at", locales.RoomReachJoinButton(), false).Label(locales.RoomReachJoinAtAddress()).Disabled(!codeOK || !addrOK).OnClick(func() {
			knock = true
		})
		if knock && codeOK && addrOK {
			s.a.Rooms().KnockAt(v.addr, v.addrCode)
			v.addrCode = ""
		}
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
