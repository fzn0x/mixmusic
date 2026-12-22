package usbfs

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"
)

// kernel is usbfs's ioctls on a device's file descriptor, and the memory
// that its URBs live in: file_linux.go makes them on Linux and Android,
// and tests fake them. Each returns its ioctl's errno, 0 for none.
type kernel interface {
	// alloc returns n bytes of zeroed memory off Go's heap, aligned for
	// a URB, which free unmaps.
	alloc(n int) ([]byte, error)
	free(b []byte) error
	// submit hands the URB u, in alloc's memory, to the kernel, which
	// copies an OUT URB's data now.
	submit(u *urb) Errno
	// discard has the kernel kill the URB u if it is still pending: it
	// completes then, killed, and waits to be reaped.
	discard(u *urb) Errno
	// reap returns the address of a URB that completed, and that the
	// kernel wrote the results of into it: waiting for one if wait, else
	// EAGAIN while none has.
	reap(wait bool) (uintptr, Errno)
	// control makes the control transfer c, whose data are in alloc's
	// memory, and returns the bytes that went.
	control(c *ctrlTransfer) (int, Errno)
	setInterface(s *setInterface) Errno
	claim(iface uint32) Errno
	release(iface uint32) Errno
	// speed returns the device's enum usb_device_speed.
	speed() (int, Errno)
}

// Config sizes the URBs a Device keeps.
type Config struct {
	// URBs is the most transfers in flight at once, those of every
	// endpoint together.
	URBs int
	// Packets is the most packets a transfer carries: 1 to 128, as usbfs
	// takes.
	Packets int
	// Bytes is the most bytes a transfer carries, its packets'
	// together: at most 4 MiB.
	Bytes int
}

// The limits of usbfs (drivers/usb/core/devio.c).
const (
	// maxPackets is the most packets of an isochronous URB, "arbitrary
	// limit" in proc_do_submiturb.
	maxPackets = 128
	// maxPacketBytes is the most bytes of an isochronous packet: 96
	// packets of 1,024 bytes, at USB 3.1 Gen 2.
	maxPacketBytes = 98304
	// maxURBs is the most URBs a Device keeps: Linux's own driver of USB
	// audio queues 12 at most, other drivers some 80.
	maxURBs = 256
	// maxURBBytes is the most data of a URB: usbfs allocates an
	// isochronous URB's data in one piece, with kmalloc, whose largest
	// is 4 MiB with 4 KiB pages and the default MAX_PAGE_ORDER, 10.
	maxURBBytes = 4 << 20
	// memoryLimit is usbfs_memory_mb's default, 16 MiB: the most bytes
	// usbfs gives the URBs in flight of every process together before it
	// refuses one with ENOMEM. It charges each its data, 16 bytes a
	// packet, and its struct async and struct urb, which urbCharge
	// rounds up. Config's check is an upper bound, as other processes'
	// URBs count too.
	memoryLimit = 16 << 20
	urbCharge   = 1024
)

// drainTime is how long Close waits for the URBs in flight to come back,
// before it gives up on them. The kernel kills a discarded URB at once,
// so they are back within milliseconds.
const drainTime = 2 * time.Second

// A Device is a USB device opened through usbfs, which sends isochronous
// transfers: a DAC's packets of samples and its feedback. Its methods are
// safe to call from several goroutines, though one at a time reaps.
type Device struct {
	k kernel

	// reaper holds a token while a goroutine reaps, Reap or Close:
	// usbfs hands each URB back once, to one of its reapers, and a
	// reaper must not wait for a URB another has taken.
	reaper chan struct{}
	// drain is how long Close waits for the URBs in flight.
	drain time.Duration

	// closeMu holds a Close while it runs; closeErr is what it returned.
	closeMu  sync.Mutex
	closeErr error

	mu sync.Mutex
	// closing is set once Close has begun.
	closing bool
	// dead is the error of a reap that found the descriptor closed
	// (EBADF) or not usbfs's (ENOTTY): its number may be another
	// device's by now, so the Device makes no ioctl after it.
	dead error
	// mem holds the URBs, off Go's heap, at base, a stride apart: each
	// a urb, its packets, and its data, head bytes after it. Close sets
	// it to nil once it has unmapped it.
	mem          []byte
	base         uintptr
	stride, head int
	// packets and bytes are Config's.
	packets, bytes int
	// slots are what each URB carries while in flight; free are the
	// URBs not in flight, and inFlight how many are.
	slots    []slot
	free     []int
	inFlight int
}

// slot is a URB in flight: the Transfer it carries, and its packets.
type slot struct {
	t *Transfer
	n int
}

// newDevice returns the Device that k's ioctls reach, with c's URBs in
// memory alloc gave.
func newDevice(k kernel, c Config) (*Device, error) {
	if c.URBs < 1 || c.URBs > maxURBs || c.Packets < 1 || c.Packets > maxPackets || c.Bytes < 1 || c.Bytes > c.Packets*maxPacketBytes ||
		c.Bytes > maxURBBytes || c.URBs > memoryLimit/(c.Bytes+16*c.Packets+urbCharge) {
		return nil, fmt.Errorf("usbfs: %d URBs of %d packets and %d bytes each", c.URBs, c.Packets, c.Bytes)
	}
	head := align(int(unsafe.Sizeof(urb{}))+c.Packets*int(unsafe.Sizeof(isoPacket{})), 16)
	stride := align(head+c.Bytes, 16)
	mem, err := k.alloc(c.URBs * stride)
	if err != nil {
		return nil, fmt.Errorf("usbfs: memory for URBs: %w", err)
	}
	base := uintptr(unsafe.Pointer(&mem[0]))
	if len(mem) < c.URBs*stride || base%unsafe.Alignof(urb{}) != 0 {
		_ = k.free(mem)
		return nil, fmt.Errorf("usbfs: memory for URBs of %d bytes at %#x", len(mem), base)
	}
	d := &Device{k: k, reaper: make(chan struct{}, 1), drain: drainTime, mem: mem, base: base, stride: stride, head: head,
		packets: c.Packets, bytes: c.Bytes, slots: make([]slot, c.URBs), free: make([]int, 0, c.URBs)}
	for i := c.URBs - 1; i >= 0; i-- {
		d.free = append(d.free, i)
	}
	return d, nil
}

// align returns n rounded up to a multiple of a, a power of 2.
func align(n, a int) int { return (n + a - 1) &^ (a - 1) }

// urbAt returns the URB i.
func (d *Device) urbAt(i int) *urb { return (*urb)(unsafe.Pointer(&d.mem[i*d.stride])) }

// packetsAt returns the first n packets of the URB i.
func (d *Device) packetsAt(i, n int) []isoPacket {
	return unsafe.Slice((*isoPacket)(unsafe.Pointer(&d.mem[i*d.stride+int(unsafe.Sizeof(urb{}))])), n)
}

// dataAt returns the first n bytes of the URB i's data.
func (d *Device) dataAt(i, n int) []byte {
	at := i*d.stride + d.head
	return d.mem[at : at+n : at+n]
}

// A Transfer is an isochronous transfer on one endpoint: the packets the
// caller sends or asks for, and, once Reap returns it, what the device
// did with each. From Submit until Reap returns it, or Close takes it
// back, it is the Device's, and the caller leaves it as it is. It is
// plain Go memory: Submit copies it into a URB, and Reap copies the URB's
// results back.
type Transfer struct {
	// Endpoint is the endpoint's address: its number, with bit 7 set for
	// an IN endpoint, as a DAC's feedback endpoint is.
	Endpoint uint8
	// Packets are the transfer's packets, one each service interval of
	// the endpoint, 2^(bInterval-1) (micro)frames: 1 to Config.Packets
	// of them.
	Packets []Packet
	// Data holds the packets' bytes, each packet's right after the
	// Length of the one before: those it sends, to an OUT endpoint; from
	// an IN one, Reap writes each packet's Actual bytes at its place. It
	// holds the Lengths of the packets together, or more.
	Data []byte
	// Err is what Reap found of the transfer as a whole: nil,
	// ErrDiscarded, ErrGone, or the Errno of the URB's status. Each
	// packet has its own Status.
	Err error

	// dev is the Device the transfer is in flight on, nil while it
	// isn't; urb is its URB there.
	dev *Device
	urb int
}

// A Packet is one isochronous packet of a Transfer.
type Packet struct {
	// Length is what the packet sends, in bytes, or the most it takes
	// from an IN endpoint: at most 98,304, as usbfs takes. The caller
	// sets it.
	Length int
	// Actual is the bytes the device took or sent, and Status the
	// packet's error, 0 for none, such as EXDEV for one that went only
	// in part or not at all, as Reap found them
	// (Documentation/driver-api/usb/error-codes.rst).
	Actual int
	Status Errno
}

// Submit hands t to the kernel, in a URB of the Device's, to go at the
// next service interval free (ISO_ASAP). It returns ErrFull while each URB is
// in flight, ErrClosed once Close has begun, and an error that wraps
// ErrGone once the device is gone.
func (d *Device) Submit(t *Transfer) error {
	n := len(t.Packets)
	if n < 1 || n > d.packets {
		return fmt.Errorf("usbfs: submit: %d packets, of 1 to %d", n, d.packets)
	}
	total := 0
	for _, p := range t.Packets {
		if p.Length < 0 || p.Length > maxPacketBytes {
			return fmt.Errorf("usbfs: submit: a packet of %d bytes", p.Length)
		}
		total += p.Length
	}
	if total > d.bytes || len(t.Data) < total {
		return fmt.Errorf("usbfs: submit: packets of %d bytes, with %d bytes of data, of at most %d", total, len(t.Data), d.bytes)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.dead != nil:
		return d.dead
	case d.closing:
		return ErrClosed
	case t.dev != nil:
		return errors.New("usbfs: submit: a transfer in flight already")
	case len(d.free) == 0:
		return ErrFull
	}
	i := d.free[len(d.free)-1]
	u := d.urbAt(i)
	*u = urb{typ: urbTypeISO, endpoint: t.Endpoint, flags: urbISOASAP, buffer: d.base + uintptr(i*d.stride+d.head),
		bufferLength: int32(total), numberOfPackets: int32(n)}
	ps := d.packetsAt(i, n)
	for j, p := range t.Packets {
		ps[j] = isoPacket{length: uint32(p.Length)}
	}
	if t.Endpoint&0x80 == 0 {
		copy(d.dataAt(i, total), t.Data)
	}
	if e := d.k.submit(u); e != 0 {
		return fail("submit", e)
	}
	d.free = d.free[:len(d.free)-1]
	d.slots[i] = slot{t, n}
	t.dev, t.urb, t.Err = d, i, nil
	d.inFlight++
	return nil
}

// Reap waits for a transfer to complete and returns it, with what the
// device did: its Err, each packet's Actual and Status, and, from an IN
// endpoint, its Data. A signal that interrupts the wait (EINTR), as Go's
// runtime sends to preempt a goroutine, has it wait again. It returns
// ErrIdle at once while no transfer is in flight, and ErrBusy while
// another goroutine reaps. Once Close has begun, it returns what is left
// as before, then ErrClosed; while Close itself reaps, ErrClosed waits
// until Close has returned, so that the transfers Close took back are as
// it left them. Once the device is gone, the error wraps ErrGone: the
// kernel may not have handed back every transfer yet, and those stay the
// Device's until a later Reap or Close takes them back.
func (d *Device) Reap() (*Transfer, error) { return d.reap(true) }

// TryReap returns a transfer that has completed, as Reap does, or nil
// and no error while none has, or while Close reaps: it never waits, and
// returns ErrClosed once Close has returned.
func (d *Device) TryReap() (*Transfer, error) { return d.reap(false) }

func (d *Device) reap(wait bool) (*Transfer, error) {
	select {
	case d.reaper <- struct{}{}:
	default:
		d.mu.Lock()
		closing := d.closing
		d.mu.Unlock()
		switch {
		case closing && !wait:
			// Close reaps: nothing for TryReap yet, which doesn't wait.
			return nil, nil
		case closing:
			// Close holds the token, or waits for it, to reap what is
			// left into the caller's transfers: wait until it has
			// returned.
			d.closeMu.Lock()
			d.closeMu.Unlock()
			return nil, ErrClosed
		}
		return nil, ErrBusy
	}
	defer func() { <-d.reaper }()
	// Only the holder of the token reaps, so a URB counted in flight
	// here is still the kernel's to hand back: a wait for it ends.
	d.mu.Lock()
	n, closing, dead := d.inFlight, d.closing, d.dead
	d.mu.Unlock()
	switch {
	case dead != nil:
		return nil, dead
	case n == 0 && closing:
		return nil, ErrClosed
	case n == 0:
		return nil, ErrIdle
	}
	for {
		addr, e := d.k.reap(wait)
		switch {
		case e == 0:
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.done(addr)
		case e == EINTR:
			continue
		case e == EAGAIN && !wait:
			return nil, nil
		}
		return nil, d.reapFailed(e)
	}
}

// reapFailed returns the error of a reap that returned e, and keeps it in
// d.dead if e tells that the descriptor is closed, or isn't usbfs's.
func (d *Device) reapFailed(e Errno) error {
	err := fail("reap", e)
	if e == EBADF || e == ENOTTY {
		d.mu.Lock()
		d.dead = err
		d.mu.Unlock()
	}
	return err
}

// done returns the Transfer of the URB at addr, which the kernel reaped,
// with the URB's results copied into it, and frees the URB. d.mu is
// held.
func (d *Device) done(addr uintptr) (*Transfer, error) {
	if addr < d.base || addr-d.base >= uintptr(len(d.mem)) || (addr-d.base)%uintptr(d.stride) != 0 ||
		d.slots[(addr-d.base)/uintptr(d.stride)].t == nil {
		return nil, fmt.Errorf("usbfs: reap: a URB at %#x, not one in flight here", addr)
	}
	i := int((addr - d.base) / uintptr(d.stride))
	s := d.slots[i]
	t, u := s.t, d.urbAt(i)
	in := u.endpoint&0x80 != 0
	data := d.dataAt(i, d.bytes)
	at := 0
	for j, p := range d.packetsAt(i, s.n) {
		actual := min(int(p.actualLength), int(p.length))
		if j < len(t.Packets) {
			t.Packets[j] = Packet{Length: int(p.length), Actual: actual, Status: Errno(-int32(p.status))}
		}
		if in && at < len(t.Data) {
			copy(t.Data[at:], data[at:at+actual])
		}
		at += int(p.length)
	}
	t.Err = statusError(u.status)
	t.dev = nil
	d.slots[i] = slot{}
	d.free = append(d.free, i)
	d.inFlight--
	return t, nil
}

// Discard takes t back from the kernel if it is still in flight: usbfs
// kills its URB, and Reap returns it with ErrDiscarded, or as it went if
// it completed first. A transfer not in flight is left as it is.
func (d *Device) Discard(t *Transfer) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case t.dev != d:
		return nil
	case d.dead != nil:
		return d.dead
	}
	// EINVAL: the URB completed already, and waits to be reaped.
	if e := d.k.discard(d.urbAt(t.urb)); e != 0 && e != EINVAL {
		return fail("discard", e)
	}
	return nil
}

// Close takes back every transfer in flight, waits until each is back,
// and unmaps their memory. The kernel kills a discarded URB at once, so a
// goroutine that waits in Reap gets its transfer back, and ErrClosed
// after. If a URB is still not back after a while, Close leaves their
// memory mapped, as the kernel would write there at reap, and returns an
// error; a later Close, while the descriptor is still open, tries again,
// and unmaps it once each is back. Close leaves the file descriptor open:
// its owner closes it, after Close. Once a reap finds it closed, or not
// usbfs's (EBADF, ENOTTY), the Device makes no ioctl on its number, which
// may be another device's by then: Close returns that error at once, with
// the memory left mapped, and so does each call after.
func (d *Device) Close() error {
	d.closeMu.Lock()
	defer d.closeMu.Unlock()
	d.mu.Lock()
	if d.mem == nil {
		d.mu.Unlock()
		return d.closeErr
	}
	d.closing = true
	if d.dead != nil {
		d.closeErr = d.deadErr()
		d.mu.Unlock()
		return d.closeErr
	}
	var pending []*urb
	for i, s := range d.slots {
		if s.t != nil {
			pending = append(pending, d.urbAt(i))
		}
	}
	d.mu.Unlock()
	// Nothing submits now, so no URB in pending is used again. A discard
	// fails for one that completed already, or once the device is gone,
	// whose URBs the kernel kills itself: the drain reaps them all.
	for _, u := range pending {
		_ = d.k.discard(u)
	}
	d.closeErr = d.drainAndFree()
	return d.closeErr
}

// drainAndFree reaps the URBs in flight, as the reaper's token comes
// free, until none is left, then unmaps their memory: within d.drain,
// waiting for the token included.
func (d *Device) drainAndFree() error {
	deadline := time.Now().Add(d.drain)
	timer := time.NewTimer(d.drain)
	defer timer.Stop()
	select {
	case d.reaper <- struct{}{}:
	case <-timer.C:
		return d.stuck()
	}
	defer func() { <-d.reaper }()
	for {
		d.mu.Lock()
		if d.dead != nil {
			// A reaper found the descriptor closed while Close waited.
			err := d.deadErr()
			d.mu.Unlock()
			return err
		}
		if d.inFlight == 0 {
			err := d.k.free(d.mem)
			d.mem, d.slots, d.free = nil, nil, nil
			d.mu.Unlock()
			if err != nil {
				return fmt.Errorf("usbfs: close: %w", err)
			}
			return nil
		}
		d.mu.Unlock()
		addr, e := d.k.reap(false)
		switch {
		case e == 0:
			d.mu.Lock()
			d.done(addr)
			d.mu.Unlock()
			continue
		case e == EINTR:
			continue
		case e != EAGAIN && e != ENODEV:
			// As EBADF, once the descriptor's owner closed it first:
			// waiting won't bring the URBs back.
			err := d.reapFailed(e)
			return fmt.Errorf("%w; %w", d.stuck(), err)
		case time.Now().After(deadline):
			return d.stuck()
		}
		// EAGAIN: a URB isn't back yet. ENODEV: the device is gone, and
		// the kernel is still killing its URBs.
		time.Sleep(time.Millisecond)
	}
}

// deadErr returns Close's error once d.dead is set. d.mu is held.
func (d *Device) deadErr() error {
	return fmt.Errorf("usbfs: close: %d URBs not back, whose memory stays mapped: %w", d.inFlight, d.dead)
}

// stuck returns Close's error when URBs didn't come back.
func (d *Device) stuck() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return fmt.Errorf("usbfs: close: %d URBs not back, whose memory stays mapped", d.inFlight)
}
