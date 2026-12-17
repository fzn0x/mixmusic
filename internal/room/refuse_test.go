package room

import (
	"net"
	"testing"
	"time"
)

// TestRefuseReachesTheGuest turns a computer away while what it sent last
// lies unread, as a guest's ping does while the host's user declines it:
// the reason still reaches it, as the host reads on until it hangs up. A
// host that closed at once ended the connection in a reset, which on
// Windows dropped the reason, and the guest ended as of a host that
// stopped answering (TestSeatsLetInFirst, now and then on CI).
func TestRefuseReachesTheGuest(t *testing.T) {
	for range 20 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		hostDone := make(chan struct{})
		go func() {
			defer close(hostDone)
			raw, err := ln.Accept()
			if err != nil {
				return
			}
			c := &conn{raw: raw, f: newFrames(raw, 100), out: make(chan message, 1), gone: make(chan struct{})}
			defer c.close()
			var hello message
			if c.f.Receive(&hello, time.Second) != nil {
				return
			}
			// The guest's ping comes, and nothing reads it.
			time.Sleep(50 * time.Millisecond)
			c.refuse(reasonDeclined, time.Second, time.Second)
		}()
		raw, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		g := newFrames(raw, 100)
		if err := g.Send(message{Type: "hello"}, time.Second); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
		if err := g.Send(message{Type: "ping"}, time.Second); err != nil {
			t.Fatal(err)
		}
		// Past where a host closing at once had closed.
		time.Sleep(150 * time.Millisecond)
		var m message
		if err := g.Receive(&m, time.Second); err != nil || m.Type != "refused" || m.Reason != reasonDeclined {
			t.Fatalf("the guest read %+v, %v, not why it was turned away", m, err)
		}
		raw.Close()
		<-hostDone
		ln.Close()
	}
}
