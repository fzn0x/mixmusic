package main

// Control from a phone (#560), in Settings › Desktop › Remote control: the
// switch, the QR code a phone scans and the address it types, the network
// and port, whether phones stay paired, and the phones paired; and the
// dialogs of a phone that asks to pair, and of the code one types
// (internal/app's phoneremote.go, internal/phoneremote).

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/fzn0x/mixmusic/locales"
)

// phoneView is control from a phone's, in the window: the switch while it
// turns, the dialogs, the port typed, and the QR code drawn of qrFor.
type phoneView struct {
	turning  *bool
	askOpen  bool
	codeOpen bool
	codeOf   string
	port     string
	portSet  bool
	portBad  bool
	qrFor    string
	qr       *ui.SVG
	lookWas  string
	lookSent bool
}

// phoneSettings are control from a phone's rows, in the group of remote
// control.
func (s *shell) phoneSettings() {
	c := ui.Current()
	rc := s.a.Remote()
	v := &s.remote.phone
	on := rc.PhoneOn()
	if v.turning != nil {
		on = *v.turning
	}
	s.row(locales.PhoneRemoteSwitch(), locales.PhoneRemoteAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		sw := s.switchOf(&on).Label(locales.PhoneRemoteSwitch()).Disabled(v.turning != nil)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if sw.Changed() {
			s.setPhoneRemote(on)
		}
	}, "phone browser qr code mobile control remote")
	if !on || v.turning != nil {
		return
	}
	if fw := s.a.Firewall(); fw != nil {
		s.readFirewall(fw)
		if s.firewallKeepsOut() {
			s.hint(locales.PhoneRemoteFirewallHint())
		}
	}
	if problem := rc.PhoneProblem(); problem != "" {
		s.hint(problem)
	} else if url, until, ok := rc.PhoneURL(); ok {
		// A new secret once this one runs out.
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Until(until))
		s.phoneQR(url, rc.PhoneAddress())
	}
	if nets, chosen := rc.PhoneNetworks(); len(nets) > 1 {
		labels := make([]string, len(nets))
		pick := ""
		for i, n := range nets {
			labels[i] = n.Addr + " (" + n.Name + ")"
			if n.Addr == chosen {
				pick = labels[i]
			}
		}
		s.row(locales.PhoneRemoteNetwork(), locales.PhoneRemoteNetworkAbout(), func() {
			// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if s.selectOf(&pick, labels).Style(style.Width(240)).Label(locales.PhoneRemoteNetwork()).Changed() {
				addr, _, _ := strings.Cut(pick, " ")
				s.phoneSet(func() error { return rc.SetPhoneNetwork(addr) })
			}
		}, "network address wifi ethernet phone")
	}
	if !v.portSet {
		v.port, v.portSet = strconv.Itoa(rc.PhonePort()), true
	}
	s.row(locales.PhoneRemotePort(), locales.PhoneRemotePortAbout(), func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.port in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&v.port).Key("phone-port"), fieldDigits).Style(style.Width(100)).Label(locales.PhoneRemotePort())
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if in.Submitted() || in.Changed() && !in.Focused() {
			s.setPhonePort(v.port)
		}
	}, "port phone firewall")
	if v.portBad {
		s.hint(locales.PhoneRemotePortInvalid())
	}
	keep := rc.KeepPhones()
	s.row(locales.PhoneRemoteKeep(), locales.PhoneRemoteKeepAbout(), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&keep).Label(locales.PhoneRemoteKeep()).Changed() {
			s.phoneSet(func() error { return rc.SetKeepPhones(keep) })
		}
	}, "keep phones paired")
	phones := rc.Phones()
	if len(phones) == 0 {
		s.hint(locales.PhoneRemoteNoPhones())
		return
	}
	for _, p := range phones {
		s.row(p.Name, locales.RemotePaired(locales.PhoneRemoteControls(), p.Paired.Local()), func() {
			// TODO(mygo 1.0): this handler changes s.notes, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			s.button("phone-remove-"+p.ID, locales.RemoteRemove(), false).Label(locales.RemoteRemoveLabel(p.Name)).OnClick(func() {
				rc.RemovePhone(p.ID)
				s.notes = append(s.notes, notice(locales.RemoteRemoved(p.Name)))
			})
		}, "paired phone remove")
	}
}

// phoneQR shows the QR code of url, which a phone's camera scans, and the
// address a phone types.
func (s *shell) phoneQR(url, address string) {
	k := &s.lk
	v := &s.remote.phone
	if v.qrFor != url {
		v.qrFor, v.qr = url, qrSVG(url)
	}
	ui.Row().Key("phone-qr").Style(style.Gap(18), style.Align(style.Center), style.Padding(8, 0)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.qr != nil {
			// The code stays dark on light, as cameras read it, in any theme.
			// TODO(mygo 1.0): .Radius(k.radiusSm) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(184), style.Height(184), style.Padding(8), style.Radius(k.radiusSm), style.Background(style.RGBA(255, 255, 255, 1)), style.NoShrink(true)).Children(func() {
				ui.Image(v.qr).Style(style.Width(168), style.Height(168)).Label(locales.PhoneRemoteQRLabel(address))
			})
		}
		ui.Column().Style(style.Gap(8), style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): .FontSize(k.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PhoneRemoteScan()).Style(style.FontSize(k.bodySize()), style.TextColor(k.muted))
			// TODO(mygo 1.0): .FontSize(k.size(1.2)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .FontWeight(k.titleWeight()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(address).Style(style.FontSize(k.size(1.2)), style.FontWeight(style.Weight(k.titleWeight())), style.FontFeatures("tnum")).Selectable()
		})
	})
}

// qrSVG is the QR code of text, black on white with its quiet zone of 4
// modules, as an SVG, which stays sharp at any size; nil where it doesn't
// encode.
func qrSVG(text string) *ui.SVG {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil
	}
	n := code.Size + 8
	var path strings.Builder
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="%s"/></svg>`, n, n, n, n, path.String())
	img, err := ui.ParseSVG([]byte(svg))
	if err != nil {
		return nil
	}
	return img
}

// setPhoneRemote turns control from a phone on or off beside the main
// thread: listening may take the system's firewall a moment.
func (s *shell) setPhoneRemote(on bool) {
	v := &s.remote.phone
	v.turning = &on
	go func() {
		err := s.a.Remote().SetPhoneOn(on)
		s.update(func() {
			v.turning = nil
			s.firewall.reread()
			if err != nil {
				s.notes = append(s.notes, remoteNotice(err))
			}
		})
	}()
}

// setPhonePort keeps the port typed, from 1024 to 65535, and starts the
// server again there.
func (s *shell) setPhonePort(typed string) {
	v := &s.remote.phone
	port, err := strconv.Atoi(strings.TrimSpace(typed))
	if err != nil || port < 1024 || port > 65535 {
		v.portBad = true
		return
	}
	v.portBad = false
	if port == s.a.Remote().PhonePort() {
		return
	}
	s.phoneSet(func() error { return s.a.Remote().SetPhonePort(port) })
}

// phoneSet runs a change of control from a phone beside the main thread,
// which may start its server again.
func (s *shell) phoneSet(change func() error) {
	go func() {
		err := change()
		s.update(func() {
			if err != nil {
				s.notes = append(s.notes, remoteNotice(err))
			}
		})
	}()
}

// phoneDialogs ask the user whether a phone may control this computer,
// and show the code one types; and give the page the window's colors as
// they change.
func (s *shell) phoneDialogs() {
	s.phonePageLook()
	s.phoneAskDialog()
	v := &s.remote.phone
	code, ok := s.a.Remote().PhoneCode()
	s.pairingCodeDialog("phone-code", code, ok, &v.codeOpen, &v.codeOf, s.a.Remote().CancelPhoneCode)
}

// phoneAskDialog asks the user whether the phone that scanned the QR code
// may control this computer: Allow lets it, and Don't allow, Escape or
// closing refuses it.
func (s *shell) phoneAskDialog() {
	v := &s.remote.phone
	rc := s.a.Remote()
	ask, ok := rc.PhoneAsk()
	if !ok {
		v.askOpen = false
		return
	}
	v.askOpen = true
	answered := false
	message := locales.PhoneAskMessage(ask.Name)
	s.dialog(&v.askOpen, dialogOptions{key: "phone-ask", title: locales.PhoneAskTitle(), width: 460, alert: true, message: message}, func() {
		// TODO(mygo 1.0): .FontSize(s.lk.bodySize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(message).Style(style.FontSize(s.lk.bodySize()))
	}, func() {
		// TODO(mygo 1.0): this handler changes v.askOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("phone-ask-deny", locales.RemoteSignInDeny(), false).AutoFocus().OnClick(func() {
			v.askOpen = false
		})
		// TODO(mygo 1.0): this handler changes answered, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		s.dialogButton("phone-ask-allow", locales.RemoteSignInAllow(), true).OnClick(func() {
			answered = true
			v.askOpen = false
			rc.AnswerPhone(true)
		})
	})
	if !v.askOpen && !answered {
		rc.AnswerPhone(false)
	}
}

// phonePageLook gives the page the window's colors, by the names of
// page/app.css's variables, as they change.
func (s *shell) phonePageLook() {
	k := &s.lk
	hex := func(col style.Color) string { return fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B) }
	colors := map[string]string{"bg": hex(k.bg), "raised": hex(k.raised), "text": hex(k.text), "muted": hex(k.muted),
		"accent": hex(k.accent), "on-accent": hex(k.accentText), "border": hex(k.border)}
	key := fmt.Sprint(colors)
	v := &s.remote.phone
	if v.lookSent && key == v.lookWas {
		return
	}
	v.lookWas, v.lookSent = key, true
	s.a.Remote().SetPhoneLook(func() map[string]string { return colors })
}
