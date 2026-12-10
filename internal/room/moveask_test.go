package room

import "testing"

// TestMoveAsksWaitToBeTaken keeps what the host asks as the room moves
// until the guest takes it, once, as a guest that watches the session only
// once it joined takes it: the ask to host the room, unless the host took
// it back, and the ask to reach the room it moves to.
func TestMoveAsksWaitToBeTaken(t *testing.T) {
	r := newTestRoom(t)
	ana, bo := newGuest(t, "Ana"), newGuest(t, "Bo")
	sa, sb := r.join(ana), r.join(bo)
	cha, chb := events(sa), events(sb)
	key := ana.Identity.Fingerprint()
	// Asked to host, and taken back before Ana took the ask.
	if err := r.server.MakeHost(key, nil); err != nil {
		t.Fatal(err)
	}
	next(t, cha, HostAsked)
	r.server.stopMove(ErrLeft)
	next(t, cha, Unhosted)
	if asks := sa.TakeMoveAsks(); len(asks) != 0 {
		t.Fatalf("took %+v, taken back", asks)
	}
	// Asked again: Ana takes the ask once, and opens a room, which Bo is
	// asked to reach.
	hostAsApp(t, ana, sa)
	if err := r.server.MakeHost(key, nil); err != nil {
		t.Fatal(err)
	}
	next(t, cha, HostAsked)
	if asks := sa.TakeMoveAsks(); len(asks) != 1 || asks[0].Kind != HostAsked || len(asks[0].Seats.Guests) != 2 {
		t.Fatalf("took %+v", asks)
	}
	if asks := sa.TakeMoveAsks(); len(asks) != 0 {
		t.Fatalf("took %+v again", asks)
	}
	e := next(t, chb, Reach)
	if asks := sb.TakeMoveAsks(); len(asks) != 1 || asks[0].Kind != Reach || asks[0].Key != key || asks[0].Addr != e.Addr {
		t.Fatalf("Bo took %+v", asks)
	}
	if asks := sb.TakeMoveAsks(); len(asks) != 0 {
		t.Fatalf("Bo took %+v again", asks)
	}
}
