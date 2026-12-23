package main

// Settings › Desktop › Listen with friends (#561): starting a room, or
// opening the one this computer is in, the user's name in rooms, and
// whether a guest plays at the host's volume.

import (
	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

func init() { addSettings("desktop", 16, (*shell).roomSettings) }

// roomSettings start a room or open the one this computer is in, and keep
// the user's name in rooms and whether a guest follows the host's volume.
func (s *shell) roomSettings() {
	rs := s.a.Rooms()
	s.group(roomsTitle(), func() {
		_, hosts := rs.Hosted()
		guest, isGuest := rs.Guest()
		switch {
		case hosts:
			s.row(locales.RoomSettingsYourRoomOpen(), locales.RoomSettingsJoinIt(), func() {
				s.button("room-settings-open", locales.DesktopSettingsOpen(), false).Label(locales.RoomSettingsOpenYourRoom()).OnClick(func() {
					s.navigate(roomsPath)
				})
			}, "listen with friends room party together")
		case isGuest && guest.Step != app.RoomEnded:
			s.row(locales.RoomPageInRoom(guest.Host), locales.RoomSettingsHearPlays(guest.Host), func() {
				s.button("room-settings-open", locales.DesktopSettingsOpen(), false).Label(locales.RoomSettingsOpenTheRoom()).OnClick(func() {
					s.navigate(roomsPath)
				})
			}, "listen with friends room party together")
		default:
			s.row(locales.RoomSettingsStartRoom(), locales.RoomSettingsStartDesc(), func() {
				s.button("room-settings-start", locales.RoomPageStartRoom(), false).Disabled(s.rooms.starting).OnClick(func() {
					s.startRoom()
				})
			}, "listen with friends room party together host")
		}
		// Join a room…, and the rows of friends outside this network
		// (settings_roomsanywhere.go).
		s.settingsOf(roomRows)
		s.row(locales.RoomSettingsYourName(), locales.RoomSettingsNameDesc(), func() {
			in, _ := s.settingInput("room-name", s.set.RoomName, func(name string) {
				s.set.RoomName = name
				s.save()
			})
			in.Placeholder(rs.Name()).Width(220).Label(locales.RoomSettingsYourName())
		}, "name guest room")
		// What the guests of the user's room can do (roomrules.go).
		s.roomRuleRows()
		s.row(locales.RoomSettingsFollowVolume(), locales.RoomSettingsFollowDesc(), func() {
			// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.switchOf(&s.set.RoomFollowVolume).Label(locales.RoomSettingsFollowVolume()).Changed() {
				s.save()
			}
		}, "volume guest room host")
	})
}
