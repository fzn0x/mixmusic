package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteCodeDialog shows the code this computer shows while another pairs
// with it, with the other's name, until the pairing ends: Cancel, or
// Escape, refuses it.
func (s *shell) remoteCodeDialog(c *ui.Context) {
	v := &s.remote
	rc := s.a.Remote()
	code, ok := rc.Code()
	s.pairingCodeDialog(c, "remote-code", code, ok, &v.codeOpen, &v.codeOf, rc.CancelCode)
}

// pairingCodeDialog shows code, which another computer or a phone (#560)
// types to pair, while ok, with the other's name: Cancel, or Escape,
// refuses it. open and of keep whether it's open, for the code of.
func (s *shell) pairingCodeDialog(c *ui.Context, key string, code app.RemoteCode, ok bool, open *bool, of *string, cancel func()) {
	if !ok {
		*open, *of = false, ""
		return
	}
	if *of != code.Code {
		*open, *of = true, code.Code
	}
	if !*open {
		return
	}
	k := &s.lk
	shown := code.Code[:3] + " " + code.Code[3:]
	message := locales.RemoteCodeMessage(code.Name, shown)
	s.dialog(c, open, dialogOptions{key: key, title: locales.RemoteCodeTitle(code.Name), width: 460, alert: true, message: message}, func() {
		ui.Text(c, locales.RemoteCodeAsks(code.Name)).FontSize(k.bodySize())
		ui.Text(c, shown).FontSize(k.size(2.5)).FontWeight(k.titleWeight()).FontFeatures("tnum").Selectable().
			Label(locales.RemoteCodeLabel(shown))
		ui.Text(c, locales.RemoteCodeExpires()).FontSize(k.smallSize()).TextColor(k.muted)
	}, func() {
		if s.dialogButton(c, key+"-cancel", locales.ShortcutsCancel(), false).AutoFocus().Clicked() {
			*open = false
		}
	})
	if !*open {
		// Cancel, or Escape.
		cancel()
	}
}
