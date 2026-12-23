package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// remoteCodeDialog shows the code this computer shows while another pairs
// with it, with the other's name, until the pairing ends: Cancel, or
// Escape, refuses it.
func (s *shell) remoteCodeDialog() {
	rc := s.a.Remote()
	s.pairingCodeDialog("remote-code", rc.Code, rc.CancelCode)
}

// pairingCodeDialog shows the code get tells, which another computer or a
// phone (#560) types to pair, while there is one, with the other's name:
// Cancel, or Escape, refuses it. It follows remoteVer.
func (s *shell) pairingCodeDialog(key string, get func() (app.RemoteCode, bool), cancel func()) {
	open := ui.NewSignal(false)
	// Which code shows, "" for none.
	which := ui.NewMemo(func() string {
		s.remoteVer().Get()
		code, ok := get()
		if !ok {
			return ""
		}
		return code.Name + "\x00" + code.Code
	})
	shown := ""
	ui.Watch(which.Get, func(v, _ string) {
		shown = v
		open.Set(v != "")
	})
	ui.Watch(open.Get, func(on, was bool) {
		// Cancel, or Escape.
		if !on && was && shown != "" {
			cancel()
		}
	})
	ui.DynamicOn(which.Get, func(v string) {
		code, ok := get()
		if v == "" || !ok {
			return
		}
		k := &s.lk
		text := code.Code[:3] + " " + code.Code[3:]
		message := locales.RemoteCodeMessage(code.Name, text)
		s.dialog(open, dialogOptions{key: key, title: locales.RemoteCodeTitle(code.Name), width: 460, alert: true, message: message}, func() {
			ui.Text(locales.RemoteCodeAsks(code.Name)).Style(style.FontSize(k.bodySize()))
			ui.Text(text).Style(style.FontSize(k.size(2.5)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable().
				Label(locales.RemoteCodeLabel(text))
			ui.Text(locales.RemoteCodeExpires()).Style(style.FontSize(k.smallSize()), style.TextColor(k.muted))
		}, func() {
			s.dialogButton(key+"-cancel", locales.ShortcutsCancel(), false).AutoFocus().OnClick(func() {
				s.closeDialog(open)
			})
		})
	})
}
