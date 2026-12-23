package main

// The host's rules for the guests of its room (#734), as rows of Settings ›
// Desktop › Listen with friends and of the room's page; what waits for the
// host there, songs to accept and computers to let in; Make host; and, for
// a guest, Add to the room in a song's menu and the host's player's
// controls, as the host's rules let them.

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/room"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// roomSongChoices are what becomes of guests' songs, as the settings name
// it, in the order the row shows them.
var roomSongChoices = []string{settings.RoomSongsAdd, settings.RoomSongsAsk, settings.RoomSongsOff}

// roomRuleRows are the rows of the host's rules: Songs from guests, Guests
// can control playback, and Ask me before someone joins.
func (s *shell) roomRuleRows() {
	s.row(locales.RoomRulesSongsTitle(), locales.RoomRulesSongsAbout(), func() {
		chosen := slices.Index(roomSongChoices, s.set.RoomSongs)
		if s.segmented("room-songs", locales.RoomRulesSongsTitle(), &chosen, locales.RoomRulesSongsAdd(), locales.RoomRulesSongsAsk(), locales.RoomRulesSongsOff()) && chosen >= 0 {
			s.set.RoomSongs = roomSongChoices[chosen]
			s.saveRoomRules()
		}
	}, "guests songs requests queue add room")
	s.row(locales.RoomRulesControlTitle(), locales.RoomRulesControlAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.RoomGuestControl).Label(locales.RoomRulesControlTitle()).Changed() {
			s.saveRoomRules()
		}
	}, "guests control play pause skip room")
	s.row(locales.RoomRulesAskTitle(), locales.RoomRulesAskAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.RoomAskJoin).Label(locales.RoomRulesAskTitle()).Changed() {
			s.saveRoomRules()
		}
	}, "join ask let in knock guests room")
}

// saveRoomRules keeps the host's rules, and tells the guests.
func (s *shell) saveRoomRules() {
	s.save()
	s.a.Rooms().RulesChanged()
}

// roomWaiting shows the host what waits for them: computers to let in,
// and songs to accept; and the room moving to a guest, while it does.
func (s *shell) roomWaiting() {
	k := &s.lk
	rs := s.a.Rooms()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if name, ok := rs.Moving(); ok {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesMoving(name)).Style(style.FontSize(k.bodySize()))
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if knocks := rs.Knocks(); len(knocks) > 0 {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesAskingJoin()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		for _, kn := range knocks {
			id := strconv.FormatInt(kn.ID, 10)
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				where := locales.RoomRulesKnockInternet(kn.Key)
				if kn.Local {
					where = locales.RoomRulesKnockNetwork(kn.Key)
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(kn.Name).Style(style.FontSize(k.bodySize()))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(where).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
				s.button("room-let-in-"+id, locales.RoomRulesLetIn(), true).Label(locales.RoomRulesLetInName(kn.Name)).OnClick(func() {
					rs.LetIn(kn.ID, true)
				})
				s.button("room-turn-away-"+id, locales.RoomRulesTurnAway(), false).Label(locales.RoomRulesTurnAwayName(kn.Name)).OnClick(func() {
					rs.LetIn(kn.ID, false)
				})
			})
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if reqs := rs.Requests(); len(reqs) > 0 {
		// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesSongsTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
		for _, r := range reqs {
			id := strconv.FormatInt(r.ID, 10)
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				line := r.Title
				if r.Artist != "" {
					line += " · " + r.Artist
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line).Style(style.FontSize(k.bodySize()))
					// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.RoomRulesFrom(r.From)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
				})
				s.button("room-accept-"+id, locales.RoomRulesAccept(), true).Label(locales.RoomRulesAcceptName(r.Title)).OnClick(func() {
					s.acceptSong(r.ID)
				})
				s.button("room-decline-"+id, locales.RoomRulesDecline(), false).Label(locales.RoomRulesDeclineName(r.Title)).OnClick(func() {
					rs.Decline(r.ID)
				})
			})
		}
	}
}

// hostRules show the host what its guests can do, at the foot of its
// room's page.
func (s *shell) hostRules() {
	k := &s.lk
	// TODO(mygo 1.0): .FontSize(k.subtitleSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .FontWeight(k.leadWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.RoomRulesWhatGuests()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight())))
	s.roomRuleRows()
}

// acceptSong adds the song of the request id to the queue beside the main
// thread, as it may find it first, and tells why it can't.
func (s *shell) acceptSong(id int64) {
	go func() {
		err := s.a.Rooms().Accept(id)
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, roomNotice(err))
			}
		})
	}()
}

// makeHostButton moves the room to the guest g, once its MixMusic can
// host it.
func (s *shell) makeHostButton(g app.RoomMember) {
	rs := s.a.Rooms()
	if !g.Here || !rs.CanHost(g.Key) {
		return
	}
	s.button("room-make-host-"+g.Key, locales.RoomRulesMakeHost(), false).Label(locales.RoomRulesMakeHostName(g.Name)).OnClick(func() {
		key := g.Key
		go func() {
			err := s.a.Rooms().MakeHost(key)
			s.update(func() {
				if err != nil {
					s.notes = append(s.notes, roomNotice(err))
				}
			})
		}()
	})
}

// roomGuestRows show a guest the host's ask that it host the room, while
// it waits, and what the host lets it do: add songs from a song's menu,
// and control the host's player.
func (s *shell) roomGuestRows(g app.GuestView) {
	k := &s.lk
	rs := s.a.Rooms()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if host, ok := rs.HostAsk(); ok {
		// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesHostAsk(host)).
			Style(style.FontSize(k.bodySize()), style.MaxWidth(640))
		ui.Row().Style(style.Gap(8)).Children(func() {
			s.button("room-host-yes", locales.RoomRulesHostYes(), true).OnClick(func() {
				rs.AnswerHost(true)
			})
			s.button("room-host-no", locales.RoomRulesDecline(), false).Label(locales.RoomRulesDontHost()).OnClick(func() {
				rs.AnswerHost(false)
			})
		})
	}
	r, ok := rs.RoomRules()
	if !ok || g.Step != app.RoomIn {
		return
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch r.Songs {
	case room.SongsAdd:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesAddSongs()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	case room.SongsAsk:
		// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RoomRulesAskSongs(g.Host)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if !r.Control {
		return
	}
	control := func(key, label, do string) {
		// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.button(key, label, false).OnClick(func() {
			if err := rs.Control(do); err != nil {
				s.notes = append(s.notes, roomNotice(err))
			}
		})
	}
	ui.Row().Style(style.Gap(8)).Children(func() {
		control("room-previous", locales.RoomRulesPrevious(), room.Previous)
		if g.HasState && g.State.Playing {
			control("room-pause", locales.RoomRulesPause(), room.Pause)
		} else {
			control("room-play", locales.RoomRulesPlay(), room.Play)
		}
		control("room-next", locales.RoomRulesNext(), room.Next)
	})
}

// roomSongItem adds t to the room this computer is in, or asks its host
// to, while the host takes songs.
func (s *shell) roomSongItem(m *ui.Menu, t media.Track) {
	r, ok := s.a.Rooms().RoomRules()
	if !ok || r.Songs == room.SongsOff {
		return
	}
	label := locales.RoomRulesAddToRoom()
	if r.Songs == room.SongsAsk {
		label = locales.RoomRulesAskToAddToRoom()
	}
	// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(label).OnClick(func() {
		if err := s.a.Rooms().AddSong(t); err != nil {
			s.notes = append(s.notes, roomNotice(err))
		}
	})
}

// joiningLine is what the guest's page says as it joins: that the host's
// user lets it in first, when they do.
func (s *shell) joiningLine(host string) string {
	if s.a.Rooms().Asking() {
		return locales.RoomRulesWaitingToJoin(host)
	}
	return locales.RoomRulesJoining(host)
}
