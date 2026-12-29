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
		chosen := ui.NewSignal(slices.Index(roomSongChoices, s.set.RoomSongs))
		s.segmented("room-songs", locales.RoomRulesSongsTitle(), chosen, func() {
			if at := chosen.Peek(); at >= 0 {
				s.set.RoomSongs = roomSongChoices[at]
				s.saveRoomRules()
			}
		}, locales.RoomRulesSongsAdd(), locales.RoomRulesSongsAsk(), locales.RoomRulesSongsOff())
	}, "guests songs requests queue add room")
	s.row(locales.RoomRulesControlTitle(), locales.RoomRulesControlAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.RoomGuestControl }, locales.RoomRulesControlTitle(), s.saveRoomRulesOnly).Key("room-guest-control")
	}, "guests control play pause skip room")
	s.row(locales.RoomRulesAskTitle(), locales.RoomRulesAskAbout(), func() {
		s.toggle(func(st *settings.Settings) *bool { return &st.RoomAskJoin }, locales.RoomRulesAskTitle(), s.saveRoomRulesOnly).Key("room-ask-join")
	}, "join ask let in knock guests room")
}

// saveRoomRules keeps the host's rules, and tells the guests.
func (s *shell) saveRoomRules() {
	s.save()
	s.a.Rooms().RulesChanged()
}

// saveRoomRulesOnly tells the guests of rules a switch of the settings
// kept already.
func (s *shell) saveRoomRulesOnly() { s.a.Rooms().RulesChanged() }

// roomWaiting shows the host what waits for them: computers to let in,
// and songs to accept; and the room moving to a guest, while it does.
func (s *shell) roomWaiting() {
	k := &s.lk
	rs := s.a.Rooms()
	if name, ok := rs.Moving(); ok {
		ui.Text(locales.RoomRulesMoving(name)).Style(style.FontSize(k.bodySize()))
	}
	if knocks := rs.Knocks(); len(knocks) > 0 {
		heading(ui.Text(locales.RoomRulesAskingJoin()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		for _, kn := range knocks {
			id := strconv.FormatInt(kn.ID, 10)
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				where := locales.RoomRulesKnockInternet(kn.Key)
				if kn.Local {
					where = locales.RoomRulesKnockNetwork(kn.Key)
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(kn.Name).Style(style.FontSize(k.bodySize()))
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
	if reqs := rs.Requests(); len(reqs) > 0 {
		heading(ui.Text(locales.RoomRulesSongsTitle()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
		for _, r := range reqs {
			id := strconv.FormatInt(r.ID, 10)
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				line := r.Title
				if r.Artist != "" {
					line += " · " + r.Artist
				}
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(line).Style(style.FontSize(k.bodySize()))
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
	heading(ui.Text(locales.RoomRulesWhatGuests()).Style(style.FontSize(k.subtitleSize()), style.FontWeight(style.Weight(k.leadWeight()))), headSection)
	s.roomRuleRows()
}

// acceptSong adds the song of the request id to the queue beside the main
// thread, as it may find it first, and tells why it can't.
func (s *shell) acceptSong(id int64) {
	go func() {
		err := s.a.Rooms().Accept(id)
		s.update(func() {
			if err != nil {
				s.tell(roomNotice(err))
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
					s.tell(roomNotice(err))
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
	if host, ok := rs.HostAsk(); ok {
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
	switch r.Songs {
	case room.SongsAdd:
		ui.Text(locales.RoomRulesAddSongs()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	case room.SongsAsk:
		ui.Text(locales.RoomRulesAskSongs(g.Host)).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted), style.MaxWidth(640))
	}
	if !r.Control {
		return
	}
	control := func(key, label, do string) {
		s.button(key, label, false).OnClick(func() {
			if err := rs.Control(do); err != nil {
				s.tell(roomNotice(err))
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
	m.Item(label).OnClick(func() {
		if err := s.a.Rooms().AddSong(t); err != nil {
			s.tell(roomNotice(err))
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
