package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
	"github.com/fzn0x/mixmusic/locales"
)

// untilShown advances the window until it shows text, failing with what it
// showed.
func untilShown(t *testing.T, s *shell, tt *ui.Tester, text string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !tt.HasText(text); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q: %q", text, tt.Texts())
		}
		s.drain()
		tt.Frame()
	}
}

// TestPhoneRemoteComputers opens the computers a phone controls from its
// More tab (#900): those with remote control on, found on the network,
// each opening its page, which pairs with it.
func TestPhoneRemoteComputers(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	n := remotetest.New()
	desk := newRemoteShell(t, n, "Desktop")
	if err := desk.a.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	s := newRemoteShell(t, n, "Phone")
	tt := testerOf(t, s, 390, 844)
	show(s, tt, morePath)
	tapOn(t, s, tt, s.lk.words(locales.RemoteTitle()))
	if s.router.Path() != remoteComputersPath || s.phone.tab != 3 {
		t.Fatalf("More's remote control went to %q, tab %d", s.router.Path(), s.phone.tab)
	}
	found, err := n.Browse(context.Background())
	if err != nil || len(found) < 1 {
		t.Fatalf("the network: %+v, %v", found, err)
	}
	untilShown(t, s, tt, "Desktop")
	tapOn(t, s, tt, "Desktop")
	if want := remotePath(found[0].ID); s.router.Path() != want {
		t.Errorf("the desktop's row went to %q, want %q", s.router.Path(), want)
	}
}

// TestPhoneRemoteByAddress adds a computer the phone's network doesn't find
// by the address its settings show, and opens its page; a host without its
// port says what to type.
func TestPhoneRemoteByAddress(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	deskNet := remotetest.New()
	desk := newRemoteShell(t, deskNet, "Desktop")
	if err := desk.a.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	found, err := deskNet.Browse(context.Background())
	if err != nil || len(found) != 1 {
		t.Fatalf("the desktop's network: %+v, %v", found, err)
	}
	s := newRemoteShell(t, remotetest.New(), "Phone")
	tt := testerOf(t, s, 390, 844)
	show(s, tt, remoteComputersPath)
	if !tt.HasText(locales.RemotePhoneNone()) {
		t.Fatalf("the phone's network found a computer: %q", tt.Texts())
	}
	// As typed in the box, then added with its button.
	add := func(addr string) {
		t.Helper()
		s.remote.add.addr = addr
		tt.Frame()
		if err := tt.Click(locales.RemotePhoneAdd()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	add("127.0.0.1")
	untilShown(t, s, tt, locales.RemoteErrorAddress())
	add(found[0].Addr)
	for deadline := time.Now().Add(10 * time.Second); s.router.Path() == remoteComputersPath; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("adding %s stayed on %q: %q", found[0].Addr, s.router.Path(), tt.Texts())
		}
		s.drain()
		tt.Frame()
	}
	if want := remotePath(found[0].ID); s.router.Path() != want {
		t.Errorf("adding the desktop went to %q, want %q", s.router.Path(), want)
	}
}
