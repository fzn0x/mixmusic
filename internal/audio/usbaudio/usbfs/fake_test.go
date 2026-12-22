package usbfs

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// fakeKernel is usbfs as the tests need it. Like the kernel, it reads a
// URB, its packets and an OUT URB's data at submit, keeps the URB's
// address, and writes the URB's results into it at reap, which hands the
// address back. Its memory is Go's, which the tests may read: the
// Device's code is the same.
type fakeKernel struct {
	mu   sync.Mutex
	cond *sync.Cond
	// regions are what alloc gave and free hasn't taken back, freed what
	// free took back, in bytes.
	regions [][]byte
	freed   int
	// pending are the URBs submitted that haven't completed; completed
	// those that wait to be reaped.
	pending, completed []*fakeURB
	// submitErr is what submit returns, eintr the EINTRs reap returns
	// before it reaps, gone whether the device is unplugged: ioctls
	// return ENODEV, reap once nothing is left to reap.
	submitErr Errno
	eintr     int
	gone      bool
	// deaf has discard kill nothing, as a URB that never came back.
	deaf bool
	// reapErr is what reap returns, if not 0.
	reapErr Errno
	// controls are the control transfers made, with the data sent, and
	// answer is the data control answers a request from the device with;
	// calls are the other ioctls, speed what speed returns and callErr
	// what they return.
	controls []fakeControl
	answer   []byte
	calls    []string
	speedOf  int
	callErr  Errno
	// reaps counts reap's calls, waiters those waiting in it.
	reaps, waiters int
}

// fakeURB is a URB the fake kernel holds: what it read at submit, and
// what it writes at reap.
type fakeURB struct {
	u    *urb
	addr uintptr
	// lengths and sent are the packets and an OUT URB's data, as submit
	// read them.
	lengths []int
	sent    []byte
	// status, actual, statuses and data are its results: data the bytes
	// an IN URB's packets bring, each packet's at its place.
	status   Errno
	actual   []int
	statuses []Errno
	data     []byte
}

func newFake() *fakeKernel {
	f := &fakeKernel{}
	f.cond = sync.NewCond(&f.mu)
	return f
}

// open returns a Device on f with c's URBs.
func (f *fakeKernel) open(t *testing.T, c Config) *Device {
	t.Helper()
	d, err := newDevice(f, c)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f *fakeKernel) alloc(n int) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Words, so that the bytes are aligned for a URB, as mmap's pages
	// are.
	w := make([]uint64, (n+7)/8)
	b := unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), n)
	f.regions = append(f.regions, b)
	return b, nil
}

func (f *fakeKernel) free(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.regions {
		if &r[0] == &b[0] && len(r) == len(b) {
			f.regions = append(f.regions[:i], f.regions[i+1:]...)
			f.freed += len(b)
			return nil
		}
	}
	return errors.New("fake: free of memory alloc didn't give")
}

// bytesAt returns the n bytes at addr, in alloc's memory, or nil.
func (f *fakeKernel) bytesAt(addr uintptr, n int) []byte {
	for _, r := range f.regions {
		base := uintptr(unsafe.Pointer(&r[0]))
		if addr >= base && addr-base+uintptr(n) <= uintptr(len(r)) {
			return r[addr-base:][:n]
		}
	}
	return nil
}

// packets returns the packets that follow the URB u.
func packets(u *urb) []isoPacket {
	return unsafe.Slice((*isoPacket)(unsafe.Add(unsafe.Pointer(u), unsafe.Sizeof(urb{}))), int(u.numberOfPackets))
}

func (f *fakeKernel) submit(u *urb) Errno {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone {
		return ENODEV
	}
	if f.submitErr != 0 {
		return f.submitErr
	}
	addr := uintptr(unsafe.Pointer(u))
	if f.bytesAt(addr, int(unsafe.Sizeof(urb{}))) == nil {
		return EFAULT
	}
	fu := &fakeURB{u: u, addr: addr}
	total := 0
	for _, p := range packets(u) {
		fu.lengths = append(fu.lengths, int(p.length))
		total += int(p.length)
	}
	if u.endpoint&0x80 == 0 {
		b := f.bytesAt(u.buffer, total)
		if b == nil {
			return EFAULT
		}
		fu.sent = append([]byte(nil), b...)
	}
	fu.actual = append([]int(nil), fu.lengths...)
	fu.statuses = make([]Errno, len(fu.lengths))
	f.pending = append(f.pending, fu)
	return 0
}

// finish completes the pending URBs, with the results set sets, or as
// they went if set is nil, so that reap returns them in order.
func (f *fakeKernel) finish(set func(*fakeURB)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, fu := range f.pending {
		if set != nil {
			set(fu)
		}
		f.completed = append(f.completed, fu)
	}
	f.pending = nil
	f.cond.Broadcast()
}

// finishOne completes the first pending URB as it went, and leaves the
// others pending.
func (f *fakeKernel) finishOne() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.completed = append(f.completed, f.pending[0])
	f.pending = f.pending[1:]
	f.cond.Broadcast()
}

func (f *fakeKernel) discard(u *urb) Errno {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone {
		return ENODEV
	}
	addr := uintptr(unsafe.Pointer(u))
	for i, fu := range f.pending {
		if fu.addr != addr {
			continue
		}
		if !f.deaf {
			// usb_kill_urb: killed, nothing sent.
			fu.status, fu.actual = ENOENT, make([]int, len(fu.lengths))
			f.pending = append(f.pending[:i], f.pending[i+1:]...)
			f.completed = append(f.completed, fu)
			f.cond.Broadcast()
		}
		return 0
	}
	return EINVAL
}

// unplug has the device go: its pending URBs complete with ESHUTDOWN, as
// usbfs kills them, and ioctls return ENODEV.
func (f *fakeKernel) unplug() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gone = true
	for _, fu := range f.pending {
		fu.status, fu.actual = ESHUTDOWN, make([]int, len(fu.lengths))
		f.completed = append(f.completed, fu)
	}
	f.pending = nil
	f.cond.Broadcast()
}

func (f *fakeKernel) reap(wait bool) (uintptr, Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reaps++
	if f.reapErr != 0 {
		return 0, f.reapErr
	}
	if f.eintr > 0 {
		f.eintr--
		return 0, EINTR
	}
	for len(f.completed) == 0 {
		if f.gone {
			return 0, ENODEV
		}
		if !wait {
			return 0, EAGAIN
		}
		f.waiters++
		f.cond.Wait()
		f.waiters--
	}
	fu := f.completed[0]
	f.completed = f.completed[1:]
	// processcompl: the IN data first, then the status, the length and
	// the packets' results. The kernel copies an IN URB's whole buffer,
	// zeroed where a packet brought less than its length; the fake copies
	// each packet's actual bytes, which is all Reap reads.
	u, ps := fu.u, packets(fu.u)
	at, total := 0, 0
	for i := range ps {
		if u.endpoint&0x80 != 0 && fu.actual[i] > 0 {
			copy(f.bytesAt(u.buffer+uintptr(at), fu.actual[i]), fu.data[at:])
		}
		ps[i].actualLength = uint32(fu.actual[i])
		ps[i].status = uint32(-int32(fu.statuses[i]))
		at += fu.lengths[i]
		total += fu.actual[i]
	}
	u.status = -int32(fu.status)
	u.actualLength = int32(total)
	return fu.addr, 0
}

// until polls cond until it holds, failing t if it doesn't within a few
// seconds.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(end) {
			t.Fatalf("no %s after 5 s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// state reads f under its lock.
func (f *fakeKernel) state(read func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	read()
}

// fakeControl is a control transfer as the fake kernel got it.
type fakeControl struct {
	c    ctrlTransfer
	sent []byte
}

func (f *fakeKernel) control(c *ctrlTransfer) (int, Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.callErr != 0 {
		return 0, f.callErr
	}
	b := f.bytesAt(c.data, int(c.length))
	if b == nil {
		return 0, EFAULT
	}
	fc := fakeControl{c: *c}
	n := len(b)
	if c.requestType&0x80 != 0 {
		n = copy(b, f.answer)
	} else {
		fc.sent = append([]byte(nil), b...)
	}
	f.controls = append(f.controls, fc)
	return n, 0
}

func (f *fakeKernel) setInterface(s *setInterface) Errno {
	return f.call(fmt.Sprintf("set interface %d alt %d", s.iface, s.alt))
}

func (f *fakeKernel) claim(iface uint32) Errno { return f.call(fmt.Sprintf("claim %d", iface)) }

func (f *fakeKernel) release(iface uint32) Errno { return f.call(fmt.Sprintf("release %d", iface)) }

func (f *fakeKernel) speed() (int, Errno) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.speedOf, f.callErr
}

func (f *fakeKernel) call(what string) Errno {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, what)
	return f.callErr
}
