package app

import (
	"net"
	"net/netip"
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
	"github.com/fzn0x/mixmusic/locales"
)

// loopbackAddrs has Addresses tell 127.0.0.1, where the tests' servers
// listen, until the test ends.
func loopbackAddrs(t *testing.T) {
	was := ownAddrs
	ownAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("127.0.0.1")} }
	t.Cleanup(func() { ownAddrs = was })
}

// TestRemoteAddAddress pairs a phone, whose network finds no computer, with
// a computer by the address its settings show (#900): the phone lists it
// by that address, pairs with it there and controls it, keeps where it
// is, and finds it there again as it starts again. A host without its
// port, or where no MixMusic answers, is refused with why.
func TestRemoteAddAddress(t *testing.T) {
	loopbackAddrs(t)
	desk := newRemoteApp(t, remotetest.New(), "Desktop")
	phone := newRemoteApp(t, remotetest.New(), "Phone")
	if err := desk.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	addrs := desk.Remote().Addresses()
	if len(addrs) != 1 {
		t.Fatalf("the desktop's addresses: %q", addrs)
	}
	addr, deskID := addrs[0], idOf(desk)
	phone.browseRemote()
	if got := phone.Remote().Computers(); len(got) != 0 {
		t.Fatalf("the phone's network found %+v", got)
	}

	if _, err := phone.Remote().AddAddress("127.0.0.1"); err == nil || !wordsAre(err, locales.RemoteErrorAddress()) {
		t.Errorf("an address without its port: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := ln.Addr().String()
	ln.Close()
	if _, err := phone.Remote().AddAddress(closed); err == nil || !wordsAre(err, locales.RemoteErrorNoAnswer(closed)) {
		t.Errorf("an address where nothing answers: %v", err)
	}

	id, err := phone.Remote().AddAddress(" " + addr + " ")
	if err != nil || id != deskID {
		t.Fatalf("AddAddress(%s) = %s, %v; want %s", addr, id, err, deskID)
	}
	if got, want := phone.Remote().Computers(), []RemoteComputer{{ID: deskID, Name: addr}}; !slices.Equal(got, want) {
		t.Fatalf("the phone lists %+v, want %+v", got, want)
	}
	// Nothing announces it: a look long after it was added keeps it.
	r := &phone.remote
	r.mu.Lock()
	fd := r.found[deskID]
	fd.seen = fd.seen.Add(-2 * castForget)
	r.found[deskID] = fd
	r.mu.Unlock()
	phone.browseRemote()
	if got := phone.Remote().Computers(); len(got) != 1 || got[0].ID != deskID {
		t.Fatalf("a look forgot the computer added: %+v", got)
	}
	phone.Remote().Pair(deskID)
	untilView(t, phone, deskID, "the code asked", func(v RemoteView) bool { return v.Step == RemoteCodeAsked })
	code, ok := desk.Remote().Code()
	if !ok || code.Name != "Phone" {
		t.Fatalf("the code shown: %+v, %v", code, ok)
	}
	phone.Remote().EnterCode(deskID, code.Code)
	untilView(t, phone, deskID, "the session", func(v RemoteView) bool { return v.Step == RemoteConnected && v.HasState })
	if got, want := phone.Remote().Computers(), []RemoteComputer{{ID: deskID, Name: "Desktop", Paired: true}}; !slices.Equal(got, want) {
		t.Errorf("paired, the phone lists %+v, want %+v", got, want)
	}
	i := slices.IndexFunc(phone.remoteKept().Computers, func(c PairedComputer) bool { return c.ID == deskID })
	if i < 0 || phone.remoteKept().Computers[i].Addr != addr {
		t.Fatalf("the phone keeps %+v", phone.remoteKept().Computers)
	}

	// As the phone starts again: nothing found, but what it keeps.
	phone.endControl(deskID)
	r.mu.Lock()
	r.found = nil
	r.mu.Unlock()
	phone.browseRemote()
	if got, want := phone.Remote().Computers(), []RemoteComputer{{ID: deskID, Name: "Desktop", Paired: true}}; !slices.Equal(got, want) {
		t.Errorf("started again, the phone lists %+v, want %+v", got, want)
	}
	untilView(t, phone, deskID, "the session again", func(v RemoteView) bool { return v.Step == RemoteConnected && v.HasState })
}

// wordsAre reports whether err says want in the windows' words.
func wordsAre(err error, want string) bool {
	said, ok := WordsOf(err)
	return ok && said == want
}

// TestRemotePortKept listens at the same port from start to start, for the
// address a phone typed to stay, and tells no address while off.
func TestRemotePortKept(t *testing.T) {
	loopbackAddrs(t)
	defer func(was string) { remoteListenHost = was }(remoteListenHost)
	remoteListenHost = "127.0.0.1"
	id, err := remote.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	a := newQuietApp(t, func(o *Options) {
		o.Remote = &RemoteOptions{Discovery: remotetest.New(), Identity: id, Name: "Desktop", Timing: fastRemote}
	})
	t.Cleanup(a.closeRemote)
	rc := a.Remote()
	if got := rc.Addresses(); len(got) != 0 {
		t.Errorf("off, the addresses are %q", got)
	}
	if err := rc.SetOn(true); err != nil {
		t.Fatal(err)
	}
	first := rc.Addresses()
	port := a.remoteKept().Port
	if port == 0 || len(first) != 1 {
		t.Fatalf("on: port %d kept, addresses %q", port, first)
	}
	if err := rc.SetOn(false); err != nil {
		t.Fatal(err)
	}
	if err := rc.SetOn(true); err != nil {
		t.Fatal(err)
	}
	if again := rc.Addresses(); !slices.Equal(again, first) || a.remoteKept().Port != port {
		t.Errorf("on again at %q, port %d; was %q, %d", again, a.remoteKept().Port, first, port)
	}
}

// TestRemotePhoneHostsNone never starts the server on a phone, which
// controls computers alone, though remote.json, brought from a computer,
// says remote control is on.
func TestRemotePhoneHostsNone(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	a := newRemoteApp(t, remotetest.New(), "Phone")
	f, err := a.remoteFile()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Update(func(v *remoteFile) error { v.On = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, phone := range []bool{false, true} {
		onPhone = phone
		if got := a.hostsAtStart(); got == phone {
			t.Errorf("on a phone %v, the server starts with MixMusic %v", phone, got)
		}
	}
}
