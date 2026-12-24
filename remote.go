package main

// Remote control (#353), in the main window: the computers with MixMusic's
// remote control on, in the devices menu of the cast button; the page of
// each (remotepage.go); the dialog of the code this computer shows while
// another pairs with it (remotecode.go); and Settings › Desktop › Remote
// control (settings_remote.go). internal/app's remote*.go runs it.

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteView is what the window keeps of remote control from frame to
// frame.
type remoteView struct {
	// code is what the user typed of the code another computer shows.
	code string
	// seeking and seekTo are the page's seek bar while the user drags it,
	// and volume its volume; seekAt and volumeAt are when the user last
	// seeked and set the volume, which volumeHeld says they hold.
	seeking          bool
	volumeHeld       bool
	seekTo           float64
	volume           float64
	seekAt, volumeAt time.Time
	// codeOpen is whether the dialog of the code this computer shows is
	// open, for the code codeOf: closing it refuses the pairing.
	codeOpen bool
	codeOf   string
	// signInOpen is whether the dialog of the computer that asks for this
	// one's YouTube Music sign-in is open (#901): closing it refuses.
	signInOpen bool
	// turning is the switch of Settings › Remote control while it turns
	// remote control on or off.
	turning *bool
	// handing is set while what plays here moves to another computer, and
	// bringing while what plays there moves here.
	handing, bringing bool
	// add is the box of the phone's Remote control page that adds a
	// computer by its address (remotecomputers.go).
	add remoteAdd
	// phone is control from a phone's (remotephone.go).
	phone phoneView
}

// remotePath is the page of the computer id.
func remotePath(id string) string { return "/remote/" + url.PathEscape(id) }

// remoteItems lists the computers with MixMusic's remote control on in the
// devices menu, after the cast devices, by their names: choosing one opens
// its page, which pairs with it, then controls it.
func (s *shell) remoteItems(m *ui.Menu) {
	computers := s.a.Remote().Computers()
	if len(computers) == 0 {
		return
	}
	m.Separator()
	for _, rc := range computers {
		m.Item(locales.RemoteComputerItem(rc.Name)).OnClick(func() {
			s.navigate(remotePath(rc.ID))
		})
	}
}

// remoteDo sends a command to the computer id beside the main thread, after
// those given before it, and tells why it couldn't.
func (s *shell) remoteDo(id string, cmd remote.Command) {
	s.a.Remote().Ask(id, cmd, func(err error) {
		s.update(func() { s.tell(remoteNotice(err)) })
	})
}

// remotesListed names what remote control found and paired with: the
// computers and the phones.
func (s *shell) remotesListed() string {
	rc := s.a.Remote()
	var b strings.Builder
	for _, c := range rc.Computers() {
		fmt.Fprintf(&b, "%s\x00%s\x00", c.ID, c.Name)
	}
	for _, c := range rc.Paired() {
		fmt.Fprintf(&b, "\x01%s\x00%s\x00", c.ID, c.Name)
	}
	for _, p := range rc.Phones() {
		fmt.Fprintf(&b, "\x02%s\x00%s\x00", p.ID, p.Name)
	}
	return b.String()
}

// followRemote tells the window's parts that follow remote control that
// it changed (remoteChanged), and tells what it says, as a pairing that
// ended.
func (s *shell) followRemote() func() {
	return s.a.OnRemote(func(note string) {
		s.update(func() {
			s.remoteChanged()
			// The settings and the player bar show them.
			if now := s.remotesListed(); now != s.remotesWere {
				s.remotesWere = now
				s.touchFreed()
			}
			if note != "" {
				s.tell(notice(note))
			}
		})
	})
}
