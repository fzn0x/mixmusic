package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/fzn0x/mixmusic/internal/app"
	"github.com/fzn0x/mixmusic/internal/remote"
	"github.com/fzn0x/mixmusic/internal/remote/remotetest"
	"github.com/fzn0x/mixmusic/locales"
)

// untilShown advances the window until it shows text, whole, as a page's words
// may hold a computer's name before it is found, failing with what it
// showed.
func untilShown(t *testing.T, s *shell, tt *ui.Tester, text string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !tt.HasExactText(text); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %q: %q", text, tt.Texts())
		}
		drain(s)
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
	if s.router.Path() != remoteComputersPath || s.phone.tab.Peek() != 3 {
		t.Fatalf("More's remote control went to %q, tab %d", s.router.Path(), s.phone.tab.Peek())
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
		s.remoteAddrText().Set(addr)
		redraw(s)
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
		drain(s)
		tt.Frame()
	}
	if want := remotePath(found[0].ID); s.router.Path() != want {
		t.Errorf("adding the desktop went to %q, want %q", s.router.Path(), want)
	}
}

// lookCounter is a phone's Discovery that counts its looks, each once it
// ended.
type lookCounter struct {
	remote.Discovery
	mu    sync.Mutex
	looks int
}

func (d *lookCounter) Browse(ctx context.Context) ([]remote.Found, error) {
	found, err := d.Discovery.Browse(ctx)
	d.mu.Lock()
	d.looks++
	d.mu.Unlock()
	return found, err
}

func (d *lookCounter) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.looks
}

// TestPhoneRemoteComputersLookAgain finds a computer that turns remote
// control on after the computers' page looked, with nothing else to draw
// the page: it looks again every while it shows. On CI's iPhone the look of
// the page's first frame missed the computer the runner had just
// announced, and the page said "No computer found yet" until the check
// gave up, a minute later.
func TestPhoneRemoteComputersLookAgain(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	n := remotetest.New()
	desk := newRemoteShell(t, n, "Desktop")
	const every = 50 * time.Millisecond
	d := &lookCounter{Discovery: n}
	s := newRemoteShellOf(t, n, "Phone", func(o *app.Options) { o.Remote.Discovery, o.Remote.FindEvery = d, every })
	tt := testerOf(t, s, 390, 844)
	show(s, tt, morePath)
	tapOn(t, s, tt, s.lk.words(locales.RemoteTitle()))
	for deadline := time.Now().Add(5 * time.Second); d.count() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the page didn't look")
		}
	}
	if err := desk.a.Remote().SetOn(true); err != nil {
		t.Fatal(err)
	}
	// Only the frames the page asks for: no input, and no Frame. The app's
	// own look every while comes seconds after this.
	start := d.count()
	for deadline := time.Now().Add(time.Second); !tt.HasExactText("Desktop") || d.count() < start+2; {
		if time.Now().After(deadline) {
			t.Fatalf("the page looked %d times more, and shows %q", d.count()-start, tt.Texts())
		}
		time.Sleep(every / 2)
		drain(s)
		tt.Advance(every)
	}
}

// TestRemoteControlOnTabletsAndTV reaches the computers a device controls
// from the rail of a tablet's two panes, of its computer's layout and of
// the TV build's 960 by 540, as the phone's More tab does (#1288), and
// from none where a computer has them in Settings.
func TestRemoteControlOnTabletsAndTV(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h int
	}{{"two panes", 800, 1280}, {"the computer's layout", 1280, 800}, {"the TV", 960, 540}} {
		t.Run(c.name, func(t *testing.T) {
			defer func(was bool) { onPhone = was }(onPhone)
			onPhone = true
			n := remotetest.New()
			desk := newRemoteShell(t, n, "Desktop")
			if err := desk.a.Remote().SetOn(true); err != nil {
				t.Fatal(err)
			}
			s := newRemoteShell(t, n, "Tablet")
			tt := testerOf(t, s, c.w, c.h)
			show(s, tt, "/library")
			if s.phone.on {
				t.Fatalf("%dx%d is the phone's layout", c.w, c.h)
			}
			tapOn(t, s, tt, s.lk.words(locales.RemoteTitle()))
			if s.router.Path() != remoteComputersPath {
				t.Fatalf("the rail's remote control went to %q", s.router.Path())
			}
			untilShown(t, s, tt, "Desktop")
		})
	}
	t.Run("a computer", func(t *testing.T) {
		defer func(was bool) { onPhone = was }(onPhone)
		onPhone = false
		s := newRemoteShell(t, remotetest.New(), "Desktop")
		for _, n := range s.navShown() {
			if n.id == "remote" {
				t.Fatal("a computer's rail has the phones' remote control")
			}
		}
	})
}
