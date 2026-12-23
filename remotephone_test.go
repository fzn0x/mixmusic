package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/locales"
)

// phoneShell is a test shell whose control from a phone listens on
// 127.0.0.1 alone, turned on, with Settings › Desktop showing.
func phoneShell(t *testing.T) (*shell, *ui.Tester, string) {
	t.Helper()
	s := newTestShellOf(t, func(o *app.Options) {
		o.Remote = &app.RemoteOptions{PhoneListen: func() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }}
	})
	tt := testerOf(t, s, 1280, 6000)
	if err := s.a.Remote().SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	show(s, tt, settingsPath("desktop", ""))
	return s, tt, s.a.Remote().PhoneAddress()
}

// phonePost posts body to the page's server at base, as the page does.
func phonePost(base, path string, body any) (int, []byte) {
	data, _ := json.Marshal(body)
	res, err := http.Post(base+path, "application/json", bytes.NewReader(data))
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(res.Body)
	return res.StatusCode, out.Bytes()
}

// phoneFramesUntil runs frames until ok, failing with what shows after 5 seconds.
func phoneFramesUntil(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %s: %q", what, tt.Texts())
		}
		tt.Frame()
	}
}

// TestPhoneRemoteSettings shows control from a phone in Settings ›
// Desktop: the QR code and the address, the port, Keep phones paired,
// and no phone paired yet.
func TestPhoneRemoteSettings(t *testing.T) {
	// TODO(mygo 1.0): phoneShell reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	s, tt, base := phoneShell()
	if !strings.HasPrefix(base, "http://127.0.0.1:") {
		t.Fatalf("address %q", base)
	}
	for _, want := range []string{locales.PhoneRemoteSwitch(), locales.PhoneRemoteScan(), base, locales.PhoneRemotePort(),
		locales.PhoneRemoteKeep(), locales.PhoneRemoteNoPhones()} {
		if !tt.HasText(want) {
			t.Errorf("Settings › Desktop doesn't show %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find(locales.PhoneRemoteQRLabel(base)); !ok {
		t.Errorf("no QR code: %q", tt.Texts())
	}
	if s.remote.phone.qr == nil {
		t.Error("the QR code didn't draw")
	}
}

// TestPhoneAskAllowed pairs a phone that scanned the QR code once the
// user allows it in the dialog, and lists it.
func TestPhoneAskAllowed(t *testing.T) {
	// TODO(mygo 1.0): phoneShell reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	s, tt, base := phoneShell()
	url, _, _ := s.a.Remote().PhoneURL()
	_, secret, _ := strings.Cut(url, "#")
	done := make(chan int, 1)
	go func() {
		code, _ := phonePost(base, "/api/pair", map[string]string{"name": "Sofa phone", "secret": secret})
		done <- code
	}()
	phoneFramesUntil(t, tt, "ask", func() bool { return tt.HasText(locales.PhoneAskTitle()) })
	if !tt.HasText(locales.PhoneAskMessage("Sofa phone")) {
		t.Errorf("the ask doesn't name the phone: %q", tt.Texts())
	}
	click(t, s, tt, locales.RemoteSignInAllow())
	select {
	case code := <-done:
		if code != 200 {
			t.Fatalf("allowed, the pairing ends with %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("allowed, the phone still waits")
	}
	phoneFramesUntil(t, tt, "phone listed", func() bool { return tt.HasText("Sofa phone") && !tt.HasText(locales.PhoneAskTitle()) })
}

// TestPhoneAskRefusedByEscape refuses a phone as the dialog closes.
func TestPhoneAskRefusedByEscape(t *testing.T) {
	// TODO(mygo 1.0): phoneShell reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	s, tt, base := phoneShell()
	url, _, _ := s.a.Remote().PhoneURL()
	_, secret, _ := strings.Cut(url, "#")
	done := make(chan []byte, 1)
	go func() {
		_, body := phonePost(base, "/api/pair", map[string]string{"name": "Stranger", "secret": secret})
		done <- body
	}()
	phoneFramesUntil(t, tt, "ask", func() bool { return tt.HasText(locales.PhoneAskTitle()) })
	click(t, s, tt, locales.RemoteSignInDeny())
	select {
	case body := <-done:
		if !strings.Contains(string(body), "refused") {
			t.Errorf("refused: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refused, the phone still waits")
	}
}

// TestPhoneCodeDialog shows the code a phone that typed the address types,
// and Cancel refuses it.
func TestPhoneCodeDialog(t *testing.T) {
	// TODO(mygo 1.0): phoneShell reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
	s, tt, base := phoneShell()
	if code, body := phonePost(base, "/api/code", map[string]string{"name": "Kitchen"}); code != 200 {
		t.Fatalf("asking a code: %d %s", code, body)
	}
	code, ok := s.a.Remote().PhoneCode()
	if !ok {
		t.Fatal("no code")
	}
	shown := code.Code[:3] + " " + code.Code[3:]
	phoneFramesUntil(t, tt, "code", func() bool { return tt.HasText(shown) })
	if !tt.HasText(locales.RemoteCodeTitle("Kitchen")) {
		t.Errorf("the code's dialog doesn't name the phone: %q", tt.Texts())
	}
	click(t, s, tt, locales.ShortcutsCancel())
	phoneFramesUntil(t, tt, "code gone", func() bool { return !tt.HasText(shown) })
}
