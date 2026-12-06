package app

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/locales"
)

// newPhoneApp is a quiet app whose control from a phone listens on
// 127.0.0.1 alone, at a port the system picks, or as listen says.
func newPhoneApp(t *testing.T, listen func() (net.Listener, error)) *App {
	t.Helper()
	if listen == nil {
		listen = func() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
	}
	a := newQuietApp(t, func(o *Options) { o.Remote = &RemoteOptions{PhoneListen: listen} })
	t.Cleanup(a.closeRemote)
	return a
}

// phoneCall calls the page's server at base, as the page does.
func phoneCall(t *testing.T, base, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, base+path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(res.Body)
	return res.StatusCode, out.Bytes()
}

// TestPhonePairs turns control from a phone on, pairs a phone by the QR
// code as the window's user allows it, keeps it in remote.json only as a
// hash while phones are kept, and removes it.
func TestPhonePairs(t *testing.T) {
	a := newPhoneApp(t, nil)
	rc := a.Remote()
	if rc.PhoneOn() || rc.PhoneAddress() != "" {
		t.Fatal("control from a phone is on at first")
	}
	if err := rc.SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	url, until, ok := rc.PhoneURL()
	base := rc.PhoneAddress()
	if !ok || !strings.HasPrefix(url, base+"/#") || time.Until(until) <= time.Minute || rc.PhoneProblem() != "" {
		t.Fatalf("URL %q until %v, address %q, problem %q", url, until, base, rc.PhoneProblem())
	}
	_, secret, _ := strings.Cut(url, "#")
	type paired struct {
		code int
		body []byte
	}
	done := make(chan paired, 1)
	go func() {
		code, body := phoneCall(t, base, "POST", "/api/pair", "", map[string]string{"name": "Sofa phone", "secret": secret})
		done <- paired{code, body}
	}()
	var ask PhoneAsk
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var asking bool
		if ask, asking = rc.PhoneAsk(); asking {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no phone asks")
		}
	}
	if ask.Name != "Sofa phone" {
		t.Errorf("asks as %q", ask.Name)
	}
	rc.AnswerPhone(true)
	got := <-done
	var out struct{ Token string }
	_ = json.Unmarshal(got.body, &out)
	if got.code != 200 || out.Token == "" {
		t.Fatalf("pairing: %d %s", got.code, got.body)
	}
	if code, _ := phoneCall(t, base, "GET", "/api/state", out.Token, nil); code != 200 {
		t.Fatalf("state: %d", code)
	}
	phones := rc.Phones()
	if len(phones) != 1 || phones[0].Name != "Sofa phone" {
		t.Fatalf("phones %+v", phones)
	}
	file := filepath.Join(a.opts.DataDir, "remote.json")
	if data, _ := os.ReadFile(file); bytes.Contains(data, []byte(phones[0].Hash)) {
		t.Error("remote.json keeps a phone while phones aren't kept")
	}
	if err := rc.SetKeepPhones(true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	if !bytes.Contains(data, []byte(phones[0].Hash)) || bytes.Contains(data, []byte(out.Token)) {
		t.Errorf("kept, remote.json has %s", data)
	}
	rc.RemovePhone(phones[0].ID)
	if code, _ := phoneCall(t, base, "GET", "/api/state", out.Token, nil); code != http.StatusUnauthorized {
		t.Errorf("a phone removed: %d", code)
	}
	if data, _ := os.ReadFile(file); bytes.Contains(data, []byte(phones[0].Hash)) {
		t.Error("remote.json keeps a phone removed")
	}
	if err := rc.SetPhoneOn(false); err != nil {
		t.Fatal(err)
	}
	if code, _ := phoneCall(t, base, "GET", "/", "", nil); code != 0 {
		t.Errorf("off, the page answers %d", code)
	}
}

// TestPhoneAskRefused refuses a phone the window's user doesn't allow,
// and ends an ask as control from a phone turns off.
func TestPhoneAskRefused(t *testing.T) {
	a := newPhoneApp(t, nil)
	rc := a.Remote()
	if err := rc.SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	url, _, _ := rc.PhoneURL()
	_, secret, _ := strings.Cut(url, "#")
	done := make(chan []byte, 1)
	go func() {
		_, body := phoneCall(t, rc.PhoneAddress(), "POST", "/api/pair", "", map[string]string{"name": "Stranger", "secret": secret})
		done <- body
	}()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, asking := rc.PhoneAsk(); asking {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no phone asks")
		}
	}
	rc.AnswerPhone(false)
	if body := <-done; !strings.Contains(string(body), "refused") {
		t.Errorf("refused: %s", body)
	}
	if len(rc.Phones()) != 0 {
		t.Errorf("phones %+v", rc.Phones())
	}
}

// TestPhoneCode pairs a phone that typed the address, by the code the
// window shows.
func TestPhoneCode(t *testing.T) {
	a := newPhoneApp(t, nil)
	rc := a.Remote()
	if err := rc.SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	base := rc.PhoneAddress()
	_, body := phoneCall(t, base, "POST", "/api/code", "", map[string]string{"name": "Kitchen"})
	var asked struct{ Ask string }
	_ = json.Unmarshal(body, &asked)
	code, ok := rc.PhoneCode()
	if !ok || code.Name != "Kitchen" || len(code.Code) != 6 {
		t.Fatalf("the code shown %+v, %v", code, ok)
	}
	status, body := phoneCall(t, base, "POST", "/api/pair", "", map[string]string{"name": "Kitchen", "ask": asked.Ask, "code": code.Code})
	if status != 200 || !strings.Contains(string(body), "token") {
		t.Fatalf("pairing by the code: %d %s", status, body)
	}
	if _, ok := rc.PhoneCode(); ok {
		t.Error("the code still shows")
	}
	// Cancel on the computer refuses it.
	_, body = phoneCall(t, base, "POST", "/api/code", "", map[string]string{"name": "Hall"})
	_ = json.Unmarshal(body, &asked)
	code, _ = rc.PhoneCode()
	rc.CancelPhoneCode()
	if _, body := phoneCall(t, base, "POST", "/api/pair", "", map[string]string{"name": "Hall", "ask": asked.Ask, "code": code.Code}); !strings.Contains(string(body), "canceled") {
		t.Errorf("canceled: %s", body)
	}
}

// TestPhoneProblems tells why control from a phone doesn't run: no
// private network, or a port another program has, and refuses a port out
// of range.
func TestPhoneProblems(t *testing.T) {
	busy := func() (net.Listener, error) {
		return nil, &net.OpError{Op: "listen", Net: "tcp", Err: os.NewSyscallError("bind", syscall.EADDRINUSE)}
	}
	a := newPhoneApp(t, busy)
	rc := a.Remote()
	if err := rc.SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	if got, want := rc.PhoneProblem(), locales.PhoneRemotePortBusy("8285"); got != want {
		t.Errorf("port busy: %q, want %q", got, want)
	}
	if _, _, ok := rc.PhoneURL(); ok {
		t.Error("a QR code shows while nothing listens")
	}
	for _, port := range []int{80, 1023, 65536} {
		if err := rc.SetPhonePort(port); err == nil {
			t.Errorf("port %d taken", port)
		}
	}
	if err := rc.SetPhonePort(9000); err != nil || rc.PhonePort() != 9000 {
		t.Errorf("port 9000: %v, %d", err, rc.PhonePort())
	}

	was := phoneNetworks
	t.Cleanup(func() { phoneNetworks = was })
	phoneNetworks = func() []PhoneNetwork { return nil }
	b := newQuietApp(t, nil)
	t.Cleanup(b.closeRemote)
	if err := b.Remote().SetPhoneOn(true); err != nil {
		t.Fatal(err)
	}
	if got := b.Remote().PhoneProblem(); got != locales.PhoneRemoteNoAddress() {
		t.Errorf("no network: %q", got)
	}
}

func TestPhoneNetworksChosen(t *testing.T) {
	for name, want := range map[string]bool{"Wi-Fi": false, "Ethernet 2": false, "en0": false, "wlan0": false,
		"vEthernet (WSL)": true, "VMware Network Adapter VMnet8": true, "Tailscale": true, "docker0": true, "utun3": true} {
		if virtualAdapter(name) != want {
			t.Errorf("virtualAdapter(%q) = %v", name, !want)
		}
	}
	all := []PhoneNetwork{{Addr: "192.168.1.20", Name: "Wi-Fi"}, {Addr: "172.20.0.1", Name: "vEthernet (WSL)"}}
	if got := chooseNetwork(all, ""); got != "192.168.1.20" {
		t.Errorf("first: %q", got)
	}
	if got := chooseNetwork(all, "172.20.0.1"); got != "172.20.0.1" {
		t.Errorf("kept: %q", got)
	}
	if got := chooseNetwork(all, "10.0.0.9"); got != "192.168.1.20" {
		t.Errorf("kept but gone: %q", got)
	}
}

func TestPhoneLook(t *testing.T) {
	a := newPhoneApp(t, nil)
	a.Remote().SetPhoneLook(func() map[string]string { return map[string]string{"accent": "#ff0055"} })
	look := phoneHost{a}.Look()
	if look.Computer == "" || look.Dir != "ltr" || look.Colors["accent"] != "#ff0055" {
		t.Errorf("look %+v", look)
	}
	for k, v := range look.Words {
		if v == "" {
			t.Errorf("the page's word %q is empty", k)
		}
	}
}
