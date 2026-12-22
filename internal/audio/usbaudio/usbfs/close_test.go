package usbfs

import (
	"errors"
	"testing"
	"time"
)

// mapped returns the bytes of memory f gave that is still mapped.
func (f *fakeKernel) mapped() (n int) {
	f.state(func() {
		for _, r := range f.regions {
			n += len(r)
		}
	})
	return n
}

// TestCloseDrains closes a Device whose three transfers are in flight,
// with no goroutine reaping: Close discards them, reaps them, and unmaps
// their memory.
func TestCloseDrains(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	trs := []*Transfer{out(0, 1), out(0, 2), out(0, 3)}
	for _, tr := range trs {
		if err := d.Submit(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if n := f.mapped(); n != 0 {
		t.Errorf("%d bytes still mapped after Close", n)
	}
	for _, tr := range trs {
		if !errors.Is(tr.Err, ErrDiscarded) {
			t.Errorf("transfer after Close: %v; want ErrDiscarded", tr.Err)
		}
	}
	if err := d.Submit(trs[0]); !errors.Is(err, ErrClosed) {
		t.Errorf("Submit after Close: %v; want ErrClosed", err)
	}
	if _, err := d.Reap(); !errors.Is(err, ErrClosed) {
		t.Errorf("Reap after Close: %v; want ErrClosed", err)
	}
	if _, err := d.TryReap(); !errors.Is(err, ErrClosed) {
		t.Errorf("TryReap after Close: %v; want ErrClosed", err)
	}
	if err := d.Discard(trs[0]); err != nil {
		t.Errorf("Discard after Close: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
	f.state(func() {
		if len(f.pending)+len(f.completed) != 0 {
			t.Errorf("%d URBs left with the kernel", len(f.pending)+len(f.completed))
		}
	})
}

// TestCloseWakesReaper closes a Device while a goroutine waits in Reap,
// as the stream's will: the discards wake it with its transfers, and it
// gets ErrClosed once Close has taken the rest.
func TestCloseWakesReaper(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	for range 2 {
		if err := d.Submit(out(0, 4)); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		tr  *Transfer
		err error
	}
	results := make(chan result, 4)
	go func() {
		for {
			tr, err := d.Reap()
			results <- result{tr, err}
			if err != nil {
				return
			}
		}
	}()
	until(t, "reaper waiting", func() (w bool) { f.state(func() { w = f.waiters == 1 }); return })
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case r := <-results:
			if r.err == nil {
				if !errors.Is(r.tr.Err, ErrDiscarded) {
					t.Errorf("transfer reaped as Close ran: %v; want ErrDiscarded", r.tr.Err)
				}
				continue
			}
			if !errors.Is(r.err, ErrClosed) {
				t.Errorf("reaper's last Reap: %v; want ErrClosed", r.err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("reaper still waiting 5 s after Close")
		}
		break
	}
	if n := f.mapped(); n != 0 {
		t.Errorf("%d bytes still mapped after Close", n)
	}
}

// TestReapWaitsForClose has a goroutine call Reap while Close drains a
// URB the kernel is slow to hand back: Close reaps it into the goroutine's
// transfer, so Reap's ErrClosed waits until Close has returned, and the
// transfer is as Close left it.
func TestReapWaitsForClose(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = 30 * time.Second
	tr := out(0, 4)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.deaf = true })
	closed := make(chan error, 1)
	go func() { closed <- d.Close() }()
	reaps := func() (n int) { f.state(func() { n = f.reaps }); return }
	until(t, "Close draining", func() bool { return reaps() >= 1 })
	type result struct {
		err   error
		final bool
	}
	started, reaped := make(chan struct{}), make(chan result, 1)
	go func() {
		close(started)
		_, err := d.Reap()
		reaped <- result{err, tr.dev == nil}
	}()
	<-started
	// Close polls the kernel each millisecond: twenty polls later, Reap
	// has long been called.
	n := reaps()
	until(t, "Close polling", func() bool { return reaps() >= n+20 })
	select {
	case r := <-reaped:
		t.Fatalf("Reap returned %v while Close still drained its transfer", r.err)
	default:
	}
	// TryReap doesn't wait for Close: nothing for it yet.
	tried := make(chan error, 1)
	go func() {
		got, err := d.TryReap()
		if got != nil {
			err = errors.New("a transfer Close drains")
		}
		tried <- err
	}()
	select {
	case err := <-tried:
		if err != nil {
			t.Errorf("TryReap while Close drains: %v; want nil, nil", err)
		}
	case <-time.After(time.Second):
		t.Error("TryReap waited for Close")
	}
	f.finish(nil)
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close still draining 5 s after the URB came back")
	}
	select {
	case r := <-reaped:
		if !errors.Is(r.err, ErrClosed) || !r.final || tr.Err != nil {
			t.Errorf("Reap during Close: %v, transfer back %v, %v; want ErrClosed once Close took it back, sent", r.err, r.final, tr.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Reap still waiting 5 s after Close returned")
	}
}

// TestCloseStuck has a URB that never comes back: Close gives up, and
// leaves the memory mapped, where the kernel would still write the URB's
// results at reap.
func TestCloseStuck(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = 20 * time.Millisecond
	tr := out(0, 4)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.deaf = true })
	if err := d.Close(); err == nil {
		t.Fatal("Close of a URB that never came back went")
	}
	if f.mapped() == 0 {
		t.Fatal("Close unmapped the memory of a URB in flight")
	}
	if err := d.Submit(out(0, 1)); !errors.Is(err, ErrClosed) {
		t.Errorf("Submit after Close: %v; want ErrClosed", err)
	}
	// It comes back after all: Reap reads it from memory still there,
	// and a second Close unmaps it.
	f.finish(nil)
	reaped(t, d, tr)
	if err := d.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if n := f.mapped(); n != 0 {
		t.Errorf("%d bytes still mapped after the second Close", n)
	}
}

// TestCloseStuckReaper has a goroutine wait in Reap for a URB that never
// comes back: Close can't take the reaper's token, gives up, and leaves
// the memory to it.
func TestCloseStuckReaper(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = 20 * time.Millisecond
	tr := out(0, 4)
	if err := d.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.deaf = true })
	reapedTr := make(chan *Transfer, 1)
	go func() {
		got, _ := d.Reap()
		reapedTr <- got
	}()
	until(t, "reaper waiting", func() (w bool) { f.state(func() { w = f.waiters == 1 }); return })
	if err := d.Close(); err == nil {
		t.Fatal("Close went while a reaper waited for a URB that never came back")
	}
	if f.mapped() == 0 {
		t.Fatal("Close unmapped the memory a reaper waits on")
	}
	f.finish(nil)
	select {
	case got := <-reapedTr:
		if got != tr {
			t.Errorf("reaper got %p; want %p", got, tr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reaper still waiting")
	}
	if err := d.Close(); err != nil || f.mapped() != 0 {
		t.Errorf("second Close: %v, %d bytes still mapped", err, f.mapped())
	}
}

// TestCloseOneDeadline has Close wait for the reaper's token most of its
// drain time: the drain after it gets what is left of the same deadline,
// not one of its own, so Close gives up after its drain time, not nearly
// twice that.
func TestCloseOneDeadline(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = time.Second
	for range 2 {
		if err := d.Submit(out(0, 4)); err != nil {
			t.Fatal(err)
		}
	}
	f.state(func() { f.deaf = true })
	reaped := make(chan *Transfer, 1)
	go func() {
		got, _ := d.Reap()
		reaped <- got
	}()
	until(t, "reaper waiting", func() (w bool) { f.state(func() { w = f.waiters == 1 }); return })
	start := time.Now()
	closed := make(chan error, 1)
	go func() { closed <- d.Close() }()
	// Three quarters of the drain time on, one URB comes back: the reaper
	// returns it, and gives Close the token. The other never comes back.
	// The test sleeps for the time to pass, not for a state.
	time.Sleep(750 * time.Millisecond)
	f.finishOne()
	select {
	case err := <-closed:
		if err == nil {
			t.Error("Close went with a URB that never came back")
		}
		if took := time.Since(start); took > 1400*time.Millisecond {
			t.Errorf("Close gave up after %v; want about its drain time, 1 s", took)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close still waiting 5 s on")
	}
	if got := <-reaped; got == nil {
		t.Error("the reaper got no transfer")
	}
}

// TestCloseBadDescriptor has the descriptor closed under the Device, as
// if its owner closed it before Close: reap answers EBADF, which waiting
// won't change, so Close returns at once, and leaves the memory mapped.
func TestCloseBadDescriptor(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = 30 * time.Second
	if err := d.Submit(out(0, 4)); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.reapErr = EBADF })
	if err := d.Close(); !errors.Is(err, EBADF) {
		t.Errorf("Close on a closed descriptor: %v; want EBADF, at once", err)
	}
	if f.mapped() == 0 {
		t.Error("Close unmapped the memory of a URB in flight")
	}
	// The DAC is plugged in again, and its new descriptor takes the old
	// one's number, whose URBs went with the old file: another Device's
	// URB completes there. The first Device makes no ioctl on it, which
	// would take that URB.
	f.state(func() { f.reapErr, f.pending, f.completed = 0, nil, nil })
	other := f.open(t, small)
	tr := out(0, 1)
	if err := other.Submit(tr); err != nil {
		t.Fatal(err)
	}
	f.finish(nil)
	var reaps int
	f.state(func() { reaps = f.reaps })
	d.drain = 50 * time.Millisecond
	if err := d.Close(); !errors.Is(err, EBADF) {
		t.Errorf("second Close on a closed descriptor: %v; want EBADF", err)
	}
	if _, err := d.TryReap(); !errors.Is(err, EBADF) {
		t.Errorf("TryReap on a closed descriptor: %v; want EBADF", err)
	}
	if err := d.Submit(out(0, 1)); !errors.Is(err, EBADF) {
		t.Errorf("Submit on a closed descriptor: %v; want EBADF", err)
	}
	f.state(func() {
		if f.reaps != reaps {
			t.Errorf("%d reaps after the descriptor closed; want none", f.reaps-reaps)
		}
	})
	if got, err := other.TryReap(); got != tr || err != nil {
		t.Errorf("the other Device's TryReap() = %p, %v; want its transfer %p", got, err, tr)
	}
}

// TestCloseGone closes a Device unplugged while a URB was in flight,
// before the kernel killed it: Close reaps it once the kernel has, and
// then unmaps.
func TestCloseGone(t *testing.T) {
	f := newFake()
	d := f.open(t, small)
	d.drain = 30 * time.Second
	if err := d.Submit(out(0, 4)); err != nil {
		t.Fatal(err)
	}
	f.state(func() { f.gone = true })
	closed := make(chan error, 1)
	go func() { closed <- d.Close() }()
	until(t, "Close reaping", func() (r bool) { f.state(func() { r = f.reaps >= 2 }); return })
	f.unplug()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close still draining 5 s after the kernel killed the URB")
	}
	if n := f.mapped(); n != 0 {
		t.Errorf("%d bytes still mapped after Close", n)
	}
}
