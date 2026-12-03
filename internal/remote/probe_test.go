package remote

import (
	"context"
	"net"
	"testing"
	"time"
)

// TestProbe finds the ID of the computer at an address, as discovery would
// tell it, and pairs with it there; at an address where no MixMusic
// listens, it fails.
func TestProbe(t *testing.T) {
	h := newFakeHost()
	s, addr := serve(t, h, fast)
	d := newDialer(t, "Phone", fast)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	f, err := d.Probe(ctx, addr)
	if err != nil {
		t.Fatal(err)
	}
	if want := s.Identity.Fingerprint().ID(); f.ID != want || f.Addr != addr || f.Name != addr {
		t.Errorf("Probe = %+v, want ID %s at %s", f, want, addr)
	}
	peer, err := pair(t, d, f.Addr, h, same)
	if err != nil || peer.Key.ID() != f.ID {
		t.Errorf("pairing with the computer probed: %+v, %v", peer, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			c.Close()
		}
	}()
	defer ln.Close()
	if f, err := d.Probe(ctx, ln.Addr().String()); err == nil {
		t.Errorf("a server that isn't MixMusic's was probed: %+v", f)
	}
}
