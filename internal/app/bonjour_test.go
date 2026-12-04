package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/phonenet"
	"github.com/fzn0x/mixmusic/internal/remote"
)

// fakeBonjour answers Browse with its instances, and keeps what it was asked.
type fakeBonjour struct {
	insts   []phonenet.Instance
	err     error
	service string
	wait    time.Duration
}

func (f *fakeBonjour) Browse(_ context.Context, service string, wait time.Duration) ([]phonenet.Instance, error) {
	f.service, f.wait = service, wait
	return f.insts, f.err
}

// withBonjour has the app browse with b, as on iOS, until the test ends.
func withBonjour(t *testing.T, b phonenet.Bonjour, err error) {
	t.Helper()
	was, wasNew := browsesBonjour, newBonjour
	browsesBonjour = true
	newBonjour = func() (phonenet.Bonjour, error) { return b, err }
	t.Cleanup(func() { browsesBonjour, newBonjour = was, wasNew })
}

// TestBonjourFindsTheComputers: on iOS, remote control finds the computers
// by the system's Bonjour (#982): those of this protocol's version, at the
// address Bonjour resolved, their TXT keys in any case. It announces
// nothing.
func TestBonjourFindsTheComputers(t *testing.T) {
	f := &fakeBonjour{insts: []phonenet.Instance{
		{Name: "MixMusic abc", Host: "192.168.1.20", Port: 52341, Text: map[string]string{"id": "abc", "name": "Desk", "v": "1"}},
		{Name: "MixMusic def", Host: "fe80::1", Port: 52342, Text: map[string]string{"ID": "def", "Name": "Laptop", "V": "1"}},
		{Name: "MixMusic old", Host: "192.168.1.21", Port: 52343, Text: map[string]string{"id": "old", "name": "Old", "v": "0"}},
		{Name: "not MixMusic", Host: "192.168.1.22", Port: 80, Text: map[string]string{"name": "Printer"}},
	}}
	withBonjour(t, f, nil)
	// remoteOptions reads the app's options alone.
	d := (&App{}).remoteOptions().Discovery
	if _, ok := d.(bonjourDiscovery); !ok {
		t.Fatalf("on iOS, remote control finds the computers by %T", d)
	}
	got, err := d.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []remote.Found{{ID: "abc", Name: "Desk", Addr: "192.168.1.20:52341"}, {ID: "def", Name: "Laptop", Addr: "[fe80::1]:52342"}}
	if !slices.Equal(got, want) {
		t.Errorf("Bonjour found %+v, want %+v", got, want)
	}
	if f.service != "_mixmusic._tcp" || f.wait != bonjourWait {
		t.Errorf("Bonjour browsed %q for %v", f.service, f.wait)
	}
	if _, err := d.Announce(remote.Announcement{ID: "abc", Port: 1}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Bonjour's Announce: %v", err)
	}
}

// TestBonjourFails: a Bonjour iOS can't make, or a browse that fails, finds
// nothing, and says why.
func TestBonjourFails(t *testing.T) {
	withBonjour(t, nil, errors.ErrUnsupported)
	if found, err := (bonjourDiscovery{}).Browse(context.Background()); !errors.Is(err, errors.ErrUnsupported) || found != nil {
		t.Errorf("without Bonjour: %v, %v", found, err)
	}
	broken := errors.New("NWError -65555")
	withBonjour(t, &fakeBonjour{err: broken}, nil)
	if found, err := (bonjourDiscovery{}).Browse(context.Background()); !errors.Is(err, broken) || found != nil {
		t.Errorf("a browse that fails: %v, %v", found, err)
	}
}

// TestComputersBrowseMDNS: elsewhere, remote control finds the computers by
// Go's own mDNS, as before.
func TestComputersBrowseMDNS(t *testing.T) {
	was := browsesBonjour
	browsesBonjour = false
	t.Cleanup(func() { browsesBonjour = was })
	if d := (&App{}).remoteOptions().Discovery; d != (remote.MDNS{}) {
		t.Errorf("remote control finds the computers by %T", d)
	}
}
