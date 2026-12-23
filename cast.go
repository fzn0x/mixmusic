package main

import (
	"context"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/player"
	"github.com/fzn0x/mixmusic/locales"
)

// roomCast is the width the cast button takes in the player bar, beside
// its gap.
const roomCast = 40

// castShown reports whether the player bar shows the cast button: while a
// cast device, or a computer with MixMusic's remote control on, is on the
// network, or the player plays on a cast device, or a room of Listen with
// friends runs or is found. A phone, a tablet or a TV casts as a computer
// does (#1303), but its button is in the now playing sheet only, not the
// player bar, and it has no rooms: they come to phones later (#893).
func (s *shell) castShown() bool {
	if len(s.svc.Player.CastDevices()) > 0 || len(s.a.Remote().Computers()) > 0 || s.roomsShown() {
		return true
	}
	_, on := s.svc.Player.CastingTo()
	return on
}

// castButton chooses where the player's tracks play: on this computer (or
// this device on a phone, a tablet or a TV), or
// on a cast device on the network, a Google Cast device, a DLNA or UPnP
// renderer or an FCast receiver, listed by its name, which tells its room,
// and its model. Choosing one moves what plays there, from where it
// was. Spotify tracks that play on Spotify Connect, or in MixMusic as a
// Spotify device, stay where they play. Below the devices, the computers
// with MixMusic's remote control on open their pages (remote.go).
func (s *shell) castButton() {
	// The cast devices found and the cast change as the network tells
	// (followCast), which makes the button again.
	s.island(func() {
		if !s.castShown() {
			return
		}
		casting, on := s.svc.Player.CastingTo()
		label := locales.CastToDevice()
		if on {
			label = locales.CastPlayingOn(casting.Name)
		}
		b := s.iconButton("cast", "cast", label, on, 18)
		s.menuOn(b, func(m *ui.Menu) {
			devices := s.svc.Player.CastDevices()
			casting, on := s.svc.Player.CastingTo()
			starting, connecting := s.svc.Player.CastStarting()
			m.Item(castHere()).Radio(!on).Disabled(connecting).OnClick(func() {
				if on {
					go s.svc.Player.StopCasting()
				}
			})
			for _, d := range devices {
				label := d.Name
				if model := app.ModelOf(d); model != "" {
					label += " · " + model
				}
				if connecting && starting.ID == d.ID {
					label += " · " + locales.CastConnecting()
				}
				m.Item(label).Radio(on && casting.ID == d.ID).Disabled(connecting).OnClick(func() {
					s.castTo(d)
				})
			}
			s.remoteItems(m)
			if !onPhone {
				s.roomItems(m)
				s.joinRoomItem(m)
			}
		})
		asksAsMenuOpens(b, func() {
			// The menu opens on what was found, and finds again beside it.
			s.svc.Player.FindCastDevices()
			s.a.Remote().Find()
			s.a.Rooms().Find()
		})
	})
}

// castTo moves what plays to the cast device d, and tells why it can't.
func (s *shell) castTo(d app.CastDevice) {
	if cur, on := s.svc.Player.CastingTo(); on && cur.ID == d.ID {
		return
	}
	go func() {
		if err := s.svc.Player.Cast(context.Background(), d.ID); err != nil {
			s.update(func() { s.tell(noticeOf(err)) })
		}
	}()
}

// followCast shows the cast devices found, or the cast, as they change, and
// tells why a cast stopped by itself.
func (s *shell) followCast() func() {
	return s.a.OnCast(func(why string) {
		s.update(func() {
			if why != "" {
				s.tell(player.Notice{Message: why, Error: true})
			}
			s.touch()
		})
	})
}

// castHere is the cast menu's first choice, where the player plays when it
// plays on no cast device: this computer, or this device on a phone, a
// tablet or a TV (#1401).
func castHere() string {
	return deviceWords(locales.CastThisComputer, locales.CastThisPhone)
}
