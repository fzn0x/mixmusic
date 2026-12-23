package main

// Settings › Desktop › Network (#660), beside Windows Firewall, and on
// phones and tablets at the foot of Playback (#1290): Proxy,
// System, No proxy or Manual; Manual's address and its Type, its sign-in,
// the bypass list and whether the streams connect directly; Test
// connection; and the IP version. The rows of the group register from
// their features' files, at networkRows.

import (
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/internal/sysproxy"
	"github.com/fzn0x/mixmusic/locales"
)

func init() {
	addSettings("desktop", 18, (*shell).networkSettings)
	addSettings("playback", 95, (*shell).phoneNetworkSettings)
}

// networkRows are the rows of Settings › Desktop › Network.
const networkRows = "desktop › Network"

// networkSettings is the group Network, of the rows at networkRows, on
// computers: a phone's is in Playback.
func (s *shell) networkSettings() {
	if onPhone {
		return
	}
	s.networkGroup()
}

// phoneNetworkSettings is the group Network at the foot of Playback on
// phones and tablets, which have no Settings › Desktop: a proxy, the
// version of IP and DNS over HTTPS work on every system (#1290).
func (s *shell) phoneNetworkSettings() {
	if !onPhone {
		return
	}
	s.networkGroup()
}

// networkGroup is the group Network.
func (s *shell) networkGroup() {
	s.group(locales.NetworkTitle(), func() { s.settingsOf(networkRows) })
}

// windowsProxySettings is the page of Windows' settings that sets its
// proxy.
const windowsProxySettings = "ms-settings:network-proxy"

// openSystemSettings opens a page of Windows' settings, which openExternal
// doesn't: it opens web pages only. Tests replace it.
var openSystemSettings = func(s *shell, uri string) error { return s.svc.System.OpenSystemSettings(uri) }

// followsWindowsProxy tells whether MixMusic follows Windows' proxy
// settings, whose page opens. Tests replace it.
var followsWindowsProxy = func() bool { return runtime.GOOS == "windows" && sysproxy.Systems() }

// openProxySettings opens the settings of the proxy MixMusic connects
// through (#660): Windows' proxy page while MixMusic follows Windows'
// settings, else the group Network of Settings › Desktop.
func (s *shell) openProxySettings() {
	if followsWindowsProxy() {
		go func() { s.opened(openSystemSettings(s, windowsProxySettings)) }()
		return
	}
	s.find.reveal = locales.NetworkTitle()
	if onPhone {
		s.navigate(settingsPath("playback", ""))
		return
	}
	s.navigate(settingsPath("desktop", ""))
}

// proxyModes are the choices of Proxy, in the order of its segments.
var proxyModes = []string{settings.ProxySystem, settings.ProxyNone, settings.ProxyManual}

// proxyTypes name the kinds of proxy of Manual's Type list, as
// settings.ProxySchemes has their schemes.
var proxyTypes = []string{"HTTP", "HTTPS", "SOCKS4", "SOCKS4a", "SOCKS5", "SOCKS5h"}

// The keys of the drafts of the proxy's fields.
const (
	proxyAddressKey  = "proxy-address"
	proxyTypeKey     = "proxy-type"
	proxyUserKey     = "proxy-user"
	proxyPasswordKey = "proxy-password"
	proxyBypassKey   = "proxy-bypass"
)

// The two addresses a bad one's error shows.
const (
	proxyExampleHTTP  = "http://proxy.example.com:3128"
	proxyExampleSOCKS = "socks5://192.168.1.2:1080"
)

func init() { addSettings(networkRows, 10, (*shell).proxyRows) }

// proxyRows choose the proxy: System, No proxy or Manual, and Manual's
// rows under it.
func (s *shell) proxyRows() {
	mode := max(slices.Index(proxyModes, s.set.Proxy), 0)
	s.row(locales.NetworkProxy(), proxyModeAbout(s.set.Proxy), func() {
		if s.segmented("proxy-mode", locales.NetworkProxy(), &mode,
			locales.NetworkProxySystem(), locales.NetworkProxyNone(), locales.NetworkProxyManual()) {
			s.set.Proxy = proxyModes[mode]
			s.save()
		}
	}, "proxy socks http https vpn system environment https_proxy internet")
	if note := s.webProxyNote(); note != "" {
		s.hint(note)
	}
	if s.set.Proxy != settings.ProxyManual {
		return
	}
	s.proxyAddressRow()
	s.row(locales.NetworkUser(), locales.NetworkUserDesc(), func() {
		in, _ := s.settingInput(proxyUserKey, s.set.ProxyUser, func(v string) {
			s.set.ProxyUser = v
			s.save()
		})
		keyboard(in, fieldCode).Placeholder(locales.NetworkOptional()).Style(style.Width(200)).Label(locales.NetworkUser())
	}, "proxy user name sign in login authentication")
	s.proxyPasswordRow()
	s.row(locales.NetworkBypass(), deviceWords(locales.NetworkBypassDesc, locales.NetworkBypassDescDevice), func() {
		in, _ := s.settingInput(proxyBypassKey, s.set.ProxyBypass, func(v string) {
			s.set.ProxyBypass = v
			s.save()
		})
		keyboard(in, fieldCode).Placeholder(settings.DefaultProxyBypass).Style(style.Width(260)).Label(locales.NetworkBypass())
	}, "proxy bypass exceptions direct local network no_proxy")
	s.row(locales.NetworkDirectStreams(), deviceWords(locales.NetworkDirectStreamsDesc, locales.NetworkDirectStreamsDescDevice), func() {
		// TODO(mygo 1.0): switchOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.switchOf(&s.set.ProxyDirectStreams).Label(locales.NetworkDirectStreams()).Changed() {
			s.save()
		}
	}, "proxy streams direct audio yt-dlp")
}

// proxyModeAbout tells what the choice of Proxy does.
func proxyModeAbout(mode string) string {
	switch mode {
	case settings.ProxyNone:
		return deviceWords(locales.NetworkProxyNoneDesc, locales.NetworkProxyNoneDescDevice)
	case settings.ProxyManual:
		return deviceWords(locales.NetworkProxyManualDesc, locales.NetworkProxyManualDescDevice)
	}
	return deviceWords(locales.NetworkProxySystemDesc, locales.NetworkProxySystemDescDevice)
}

// webProxyNote tells how the web pages, as Google's sign-in, take the
// proxy: on Windows from the next start, once the choice changed; on
// macOS, Linux and phones they keep the system's, as MyGo can't set
// theirs yet.
func (s *shell) webProxyNote() string {
	switch {
	case onPhone:
		if s.set.Proxy != settings.ProxySystem {
			return locales.NetworkWebSystemDevice()
		}
	case runtime.GOOS == "windows":
		if s.a.WebProxyChanged() {
			return locales.NetworkWebNextStart()
		}
	case s.set.Proxy != settings.ProxySystem:
		return locales.NetworkWebSystem()
	}
	return ""
}

// proxyAddressRow takes Manual's address, which a Type list writes the
// scheme of. The address is checked as it's typed: a bad one isn't saved,
// and its error shows two that are.
func (s *shell) proxyAddressRow() {
	k := &s.lk
	kind := s.networkDraft(proxyTypeKey)
	var typed *draft
	s.row(locales.NetworkAddress(), locales.NetworkAddressDesc(), func() {
		in, d := s.settingInput(proxyAddressKey, s.set.ProxyAddress, func(v string) {
			if v != "" && !strings.Contains(v, "://") && kind.text != "" {
				v = kind.text + "://" + v
			}
			u, err := settings.ParseProxyAddress(v)
			if err != nil {
				// Not saved: the field shows the address kept again.
				s.notes = append(s.notes, notice(locales.NetworkAddressInvalid(proxyExampleHTTP, proxyExampleSOCKS)))
				return
			}
			s.set.ProxyAddress = ""
			if u != nil {
				s.set.ProxyAddress = u.String()
			}
			s.save()
		})
		typed = d
		keyboard(in, fieldURL).Placeholder(proxyExampleSOCKS).Style(style.Width(260)).Label(locales.NetworkAddress())
		scheme := proxySchemeOf(d.text, kind.text)
		chosen := proxyTypes[max(slices.Index(settings.ProxySchemes, scheme), 0)]
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, proxyTypes).Style(style.Width(120)).Label(locales.NetworkType()).Changed() {
			kind.text = settings.ProxySchemes[max(slices.Index(proxyTypes, chosen), 0)]
			s.retypeProxy(d, kind.text)
		}
	}, "proxy address server host port socks http")
	if typed == nil {
		return
	}
	text := strings.TrimSpace(typed.text)
	if text != "" && !strings.Contains(text, "://") && kind.text != "" {
		text = kind.text + "://" + text
	}
	if _, err := settings.ParseProxyAddress(text); err != nil {
		msg := locales.NetworkAddressInvalid(proxyExampleHTTP, proxyExampleSOCKS)
		s.found("", msg, func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(msg).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MaxWidth(720)).Padding(0, 0, 12)
		})
	}
}

// proxySchemeOf is the scheme of the address typed, or else the one of
// the Type list, or else http's.
func proxySchemeOf(address, chosen string) string {
	if scheme, _, ok := strings.Cut(strings.TrimSpace(address), "://"); ok {
		return strings.ToLower(scheme)
	}
	if chosen != "" {
		return chosen
	}
	return "http"
}

// retypeProxy writes scheme in place of the address's own, in the draft
// d, and saves the address when it's one.
func (s *shell) retypeProxy(d *draft, scheme string) {
	rest := strings.TrimSpace(d.text)
	if _, after, ok := strings.Cut(rest, "://"); ok {
		rest = after
	}
	if rest == "" {
		return
	}
	d.text = scheme + "://" + rest
	if u, err := settings.ParseProxyAddress(d.text); err == nil && u != nil {
		s.set.ProxyAddress = u.String()
		s.save()
	}
}

// networkDraft is the draft of a field of the proxy, by its key.
func (s *shell) networkDraft(key string) *draft {
	d := s.drafts[key]
	if d == nil {
		d = &draft{}
		s.drafts[key] = d
	}
	return d
}

// proxyPasswordRow takes the password of the proxy's sign-in, which the
// credential store keeps, never settings.json: typed, it's kept as the
// user presses Enter or leaves the field, and the field empties. Its note
// and toast name the store as the other sign-ins do (#1400).
func (s *shell) proxyPasswordRow() {
	kept := s.a.ProxyPasswordKept()
	s.row(locales.NetworkPassword(), locales.NetworkPasswordDesc(secretWhere()), func() {
		d := s.networkDraft(proxyPasswordKey)
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.text in a *ui.Signal and pass it
		in := keyboard(ui.TextInput(&d.text).Key(proxyPasswordKey), fieldCode).Password(true).Style(style.Width(200)).Label(locales.NetworkPassword())
		if kept {
			in.Placeholder(locales.NetworkPasswordKept())
		} else {
			in.Placeholder(locales.NetworkOptional())
		}
		focused := in.Focused()
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if (in.Submitted() || d.focused && !focused) && d.text != "" {
			if err := s.a.SetProxyPassword(d.text); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			} else {
				s.notes = append(s.notes, notice(locales.NetworkPasswordSaved(secretWhere())))
			}
			// The password stays no longer than this.
			d.text = ""
		}
		d.focused = focused
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if kept && s.button("proxy-password-remove", locales.ComputerSettingsRemove(), false).Label(locales.NetworkPasswordRemove()).Clicked() {
			if err := s.a.ClearProxyPassword(); err != nil {
				s.notes = append(s.notes, noticeOf(err))
			}
		}
	}, "proxy password sign in login authentication credential")
}

func init() { addSettings(networkRows, 20, (*shell).proxyTestRow) }

// proxyTestRow is Test connection, which asks YouTube Music the way
// MixMusic's requests go, and tells what happened.
func (s *shell) proxyTestRow() {
	ck, tested, running := s.a.ProxyTest()
	about := locales.NetworkTestDesc(app.ProxyTestSeconds)
	if tested && !running {
		about = proxyTestSaid(ck)
	}
	s.row(locales.NetworkTest(), about, func() {
		label := locales.NetworkTestButton()
		if running {
			label = locales.NetworkTesting()
		}
		s.button("proxy-test", label, false).Label(locales.NetworkTest()).Disabled(running).OnClick(func() {
			s.a.TestProxy()
		})
	}, "proxy test connection check internet youtube")
}

// proxyTestSaid tells what Test connection found: connected, and how fast;
// no answer from the proxy; the sign-in refused; another HTTP status; or
// time ran out.
func proxyTestSaid(ck sysproxy.Check) string {
	ms := int(ck.Took.Milliseconds())
	switch f := ck.Failure; {
	case ck.AtProxy && f.SignIn:
		return sentenceStart(locales.ErrorProxySignIn(f.Proxy)) + "."
	case ck.AtProxy && f.Status != 0:
		return sentenceStart(locales.ErrorProxyStatus(f.Proxy, strconv.Itoa(f.Status))) + "."
	case ck.AtProxy:
		return sentenceStart(locales.ErrorProxyNoAnswer(f.Proxy)) + "."
	case ck.TimedOut:
		return locales.NetworkTestTimedOut()
	case ck.Err != nil:
		return locales.NetworkTestFailed(errorText(ck.Err))
	case ck.Status != 204:
		return locales.NetworkTestStatus(strconv.Itoa(ck.Status))
	case ck.Proxy != "":
		return locales.NetworkTestThrough(ck.Proxy, ms)
	}
	return locales.NetworkTestDirect(ms)
}

func init() { addSettings(networkRows, 30, (*shell).ipVersionRow) }

// ipVersions are the choices of IP version, in the order of its segments.
var ipVersions = []string{settings.IPAutomatic, settings.IPv4Only, settings.IPv6Only}

// ipVersionRow chooses the version of IP MixMusic connects over.
func (s *shell) ipVersionRow() {
	v := max(slices.Index(ipVersions, s.set.IPVersion), 0)
	s.row(locales.NetworkIPVersion(), deviceWords(locales.NetworkIPVersionDesc, locales.NetworkIPVersionDescDevice), func() {
		if s.segmented("ip-version", locales.NetworkIPVersion(), &v,
			locales.NetworkIPAutomatic(), locales.NetworkIPv4Only(), locales.NetworkIPv6Only()) {
			s.set.IPVersion = ipVersions[v]
			s.save()
		}
	}, "ip version ipv4 ipv6 network internet broken")
}

func init() { addSettings(networkRows, 40, (*shell).dohRows) }

// dohNames are the names of the choices of DNS over HTTPS, in the order of
// settings.DoHChoices: the resolvers' own names are not translated.
func dohNames() []string {
	return []string{locales.CacheSettingsSizeOff(), "Cloudflare", "Google", "Quad9", "AdGuard", locales.CacheSettingsSizeCustom()}
}

// dohExample is the address a bad resolver's error shows.
const dohExample = "https://dns.example.com/dns-query"

const dohAddressKey = "doh-address"

// dohRows choose the DNS-over-HTTPS resolver (#661): Off, one of four, or
// Custom, whose address a field under it takes, checked as it's typed.
func (s *shell) dohRows() {
	names := dohNames()
	chosen := names[max(slices.Index(settings.DoHChoices, s.set.DoH), 0)]
	s.row(locales.NetworkDoH(), deviceWords(locales.NetworkDoHDesc, locales.NetworkDoHDescDevice), func() {
		// TODO(mygo 1.0): selectOf no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.selectOf(&chosen, names).Style(style.Width(160)).Label(locales.NetworkDoH()).Changed() {
			s.set.DoH = settings.DoHChoices[max(slices.Index(names, chosen), 0)]
			s.save()
		}
	}, "doh dns over https resolver cloudflare google quad9 adguard 1.1.1.1 8.8.8.8 privacy blocked filter")
	if s.set.DoH != settings.DoHCustom {
		return
	}
	var typed *draft
	s.row(locales.NetworkAddress(), locales.NetworkDoHAddressDesc(), func() {
		in, d := s.settingInput(dohAddressKey, s.set.DoHAddress, func(v string) {
			u, err := settings.ParseDoHAddress(v)
			if err != nil {
				// Not saved: the field shows the address kept again.
				s.notes = append(s.notes, notice(locales.NetworkDoHAddressInvalid(dohExample)))
				return
			}
			s.set.DoHAddress = ""
			if u != nil {
				s.set.DoHAddress = u.String()
			}
			s.save()
		})
		typed = d
		keyboard(in, fieldURL).Placeholder(dohExample).Style(style.Width(300)).Label(locales.NetworkAddress())
	}, "doh dns over https resolver address custom url dns-query")
	if typed == nil {
		return
	}
	if _, err := settings.ParseDoHAddress(typed.text); err != nil {
		k := &s.lk
		msg := locales.NetworkDoHAddressInvalid(dohExample)
		s.found("", msg, func() {
			// TODO(mygo 1.0): .FontSize(k.smallSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(k.danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
			ui.Text(msg).Style(style.FontSize(k.smallSize()), style.TextColor(k.danger), style.MaxWidth(720)).Padding(0, 0, 12)
		})
	}
}
