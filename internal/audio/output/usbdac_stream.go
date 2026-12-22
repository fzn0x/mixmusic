package output

// The stream of MixMusic's own driver of USB DACs (#1209, usbdac.go): the
// frames a phone's stream writes wait in a ring, and a goroutine of its
// own, on a thread of its own, sends them in isochronous URBs on the DAC's
// data endpoint, as many frames in each packet as usbaudio's Packets
// paces: at the rate's own, or, for an asynchronous DAC, at the rate its
// feedback endpoint asks for, which URBs of their own read. Once the ring
// is full first, or before, where the DAC's own volume is to open, every
// URB goes at once, of silence, then those of feedback: one URB at a time
// leaves gaps on the bus as each goes again, which a DAC played as silence.
// Then the goroutine refills each as it comes back, from the ring once it
// was full, with silence where it holds too few frames, as an underrun. The
// URBs carry 28 ms, 224 packets at high speed: a
// phone stalled with 256 packets in flight, or more, which may be its
// host controller's ring of 255. The ring holds 80 ms beside them, for
// pauses of Go's garbage collector and scheduler, and the phone's. A
// device that is gone ends the stream with errDeviceGone.

import (
	"cmp"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

const (
	// dataURBs is how many URBs of samples are in flight, each of urbTime
	// of packets, maxPackets of them at most together; feedbackURBs how
	// many of feedback, each of feedbackTime.
	dataURBs     = 7
	urbTime      = 4 * time.Millisecond
	maxPackets   = 255
	feedbackURBs = 2
	feedbackTime = 4 * time.Millisecond
	// dacAhead is what the ring holds, written and not sent yet.
	dacAhead = 80 * time.Millisecond
	// shortTime is a URB's packets on a DAC's last try (dacHolder's
	// lastTry): 1 ms, 8 packets at high speed.
	shortTime = time.Millisecond
	// stopWait is how long close waits for the URBs to come back once the
	// DAC's interface is in alt setting 0.
	stopWait = time.Second
)

// gapTime is the longest a URB of samples may take to come back after the
// one before, as the stream plays, before the driver logs it, with the
// screen's state before and after: some phones freeze an app with the
// screen off, whose URBs then don't go again, until the screen's turned on.
// screenEvery is how often the stream looks at the screen's state, as URBs
// come back, at most. Tests shorten them.
var (
	gapTime     = 2 * time.Second
	screenEvery = time.Second
)

// stallTime is how long Write waits for the DAC to take samples, while
// the ring is full, before the stream fails: a DAC whose URBs don't come
// back no longer plays. lossTime is how long URBs of samples may come back
// with nothing through before the stream fails: Linux tells an
// isochronous URB fine while each of its packets failed, so a URB counts
// lost where none of its packets went, or it failed as a whole, and one
// that got through counts again from there; scattered losses, which
// phones have, never end the stream. Tests shorten them.
var (
	stallTime = time.Second
	lossTime  = time.Second
)

// errDACStopped is a write's error once the stream stopped.
var errDACStopped = errors.New("output: the USB device's stream stopped")

// dacStream plays to a DAC the driver holds, as a phone's stream writes
// to it: frames of its format, which Write takes, waiting while the ring
// is full.
type dacStream struct {
	hold *dacHold
	c    dacChoice
	bus  usbBus
	// frame is the bytes of a frame.
	frame    int
	packets  *usbaudio.Packets
	feedback *usbaudio.Feedback
	// volume is the DAC's own volume the stream plays at, once the phone's
	// stream opened it, before the first Write: nil where the samples play
	// it.
	volume *dacVolume
	// data and fb are the URBs of samples and of feedback.
	data, fb []*usbfs.Transfer

	mu   sync.Mutex
	room sync.Cond
	// ring holds the frames written and not sent yet: n bytes from r.
	ring []byte
	r, n int
	// sent is the frames written that each URB of samples in flight
	// carries, and flight theirs together.
	sent   map[*usbfs.Transfer]int
	flight int
	// frames are those written so far, in all.
	frames int64
	// err is why the stream stopped, nil while it plays.
	err               error
	started, stopping bool
	// primed is set once the ring was full the first time: silence goes
	// before.
	primed bool
	done   chan struct{}
	// filled is when the ring last gave frames to a URB; lost since when
	// the URBs of samples that came back got nothing through, zero while
	// the last got something through; through since when they did, zero
	// before, and while they don't.
	filled, lost, through time.Time
	// good counts the URBs of samples that got something through.
	good int
	// What it did, which close logs: the URBs of samples sent, the
	// frames of silence sent for frames not written, the packets that
	// failed, and the range of the rates the feedback asked for.
	urbs, silence, failedPackets int
	least, most                  uint32
}

// packetsIn returns how many packets of an endpoint of period, in
// (micro)frames, carry d at speed s: 1 to 128, as usbfs takes.
func packetsIn(d time.Duration, period int, s usbaudio.Speed) int {
	n := int(int64(s.Frames()) * int64(d) / int64(time.Second) / int64(max(period, 1)))
	return min(max(n, 1), 128)
}

// playDAC starts the driver's stream on x, for a track of bits at rate,
// as x.choose picks how, and returns it, with how it plays: in URBs of
// shortTime where short. On USB Audio Class 2 the DAC's clock is set with
// its interface in alt setting 0, then its alt setting is chosen; on
// Class 1 the alt setting is chosen, then its endpoint's rate is set, as
// the endpoint is there only in it. Its URBs go once the ring is full
// first, or as start has them. The DAC's own volume is read before any of
// that (ownVolume), for the caller to open, or to leave out.
func playDAC(x *dacHold, rate, bits int, short bool) (*dacStream, Mode, error) {
	c, err := x.choose(rate, bits)
	if err != nil {
		return nil, Mode{}, err
	}
	volume, err := x.ownVolume(c)
	if errors.Is(err, errDeviceGone) {
		return nil, Mode{}, err
	}
	iface := c.stream.Interface
	if err := x.ctl.SetInterface(iface, 0); err != nil {
		return nil, Mode{}, usbErr(fmt.Errorf("output: the USB device's interface %d: %w", iface, err))
	}
	if c.fn.Version == usbaudio.V2 {
		if err := x.setClock(c); err != nil {
			return nil, Mode{}, err
		}
	}
	ep := c.alt.Endpoint
	each := urbTime
	if short {
		each = shortTime
	}
	per := min(packetsIn(each, ep.Period(), x.speed), maxPackets/dataURBs)
	most := ep.Bytes(x.speed)
	cfg := usbfs.Config{URBs: dataURBs, Packets: per, Bytes: per * most}
	fbPer, fbBytes := 0, 0
	if fb := c.alt.Feedback; fb != nil {
		fbPer, fbBytes = packetsIn(feedbackTime, fb.Period(), x.speed), fb.Bytes(x.speed)
		cfg.URBs += feedbackURBs
		cfg.Packets = max(cfg.Packets, fbPer)
		cfg.Bytes = max(cfg.Bytes, fbPer*fbBytes)
	}
	bus, err := x.link.Bus(cfg)
	if err != nil {
		return nil, Mode{}, usbErr(fmt.Errorf("output: the USB device's transport: %w", err))
	}
	if err := x.ctl.SetInterface(iface, c.alt.Setting); err != nil {
		_ = bus.Close()
		return nil, Mode{}, usbErr(fmt.Errorf("output: alt setting %d of the USB device's interface %d: %w", c.alt.Setting, iface, err))
	}
	if c.fn.Version == usbaudio.V1 {
		if err := x.setEndpointRate(c); err != nil {
			_ = x.ctl.SetInterface(iface, 0)
			_ = bus.Close()
			return nil, Mode{}, err
		}
	}
	frame := 2 * c.format.bytes()
	d := &dacStream{hold: x, c: c, bus: bus, frame: frame, packets: usbaudio.NewPackets(c.rate, c.alt, x.speed),
		ring: make([]byte, int(int64(c.rate)*int64(dacAhead)/int64(time.Second))*frame), sent: map[*usbfs.Transfer]int{},
		done: make(chan struct{}), volume: volume}
	d.room.L = &d.mu
	if volume != nil {
		volume.stream = d
	}
	for range dataURBs {
		d.data = append(d.data, &usbfs.Transfer{Endpoint: ep.Address, Packets: make([]usbfs.Packet, per), Data: make([]byte, per*most)})
	}
	if fb := c.alt.Feedback; fb != nil {
		d.feedback = usbaudio.NewFeedback(c.rate, x.speed)
		for range feedbackURBs {
			d.fb = append(d.fb, &usbfs.Transfer{Endpoint: fb.Address, Packets: make([]usbfs.Packet, fbPer), Data: make([]byte, fbPer*fbBytes)})
		}
	}
	m := Mode{Exclusive: true, Bits: c.format.bits, Float: c.format.float, Rate: c.rate, Channels: 2, USB: int(c.fn.Version)}
	if b := c.alt.Bits; b > 0 && b < m.Bits && !m.Float {
		// 20 bits in 3 bytes: what's below them doesn't play.
		m.Bits = b
	}
	dacLog("%s plays %v at %d Hz, alt setting %d of interface %d, %s, packets of %d (micro)frames, %d a URB",
		x.info.id, c.alt.Sample(), c.rate, c.alt.Setting, iface, syncName(c.alt), ep.Period(), per)
	return d, m, nil
}

// syncName names how a's endpoint keeps its rate, as the driver plays it:
// an asynchronous one with no feedback endpoint at the nominal rate, as an
// adaptive one.
func syncName(a usbaudio.Alt) string {
	switch a.Endpoint.Sync() {
	case usbaudio.Async:
		if unfed(a) {
			return "asynchronous with no feedback, at the nominal rate"
		}
		return "asynchronous"
	case usbaudio.Adaptive:
		return "adaptive"
	case usbaudio.Synchronous:
		return "synchronous"
	}
	return "of no sync"
}

// Write sends b, frames of the stream's format, after those written
// before: it waits while the ring is full, which starts the URBs the
// first time. It returns the stream's error once it stopped: one that
// wraps errDeviceGone once the DAC is unplugged.
func (d *dacStream) Write(b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for len(b) > 0 {
		for d.err == nil && d.n == len(d.ring) {
			d.primed = true
			switch {
			case !d.started:
				d.pumps()
			case time.Since(d.filled) >= stallTime:
				d.fail(fmt.Errorf("output: the USB device took no samples for %v", stallTime))
				continue
			}
			wake := time.AfterFunc(stallTime, func() {
				d.mu.Lock()
				defer d.mu.Unlock()
				d.room.Broadcast()
			})
			d.room.Wait()
			wake.Stop()
		}
		if d.err != nil {
			return d.err
		}
		at := (d.r + d.n) % len(d.ring)
		k := copy(d.ring[at:min(len(d.ring), at+len(d.ring)-d.n)], b)
		d.n += k
		d.frames += int64(k / d.frame)
		b = b[k:]
	}
	return nil
}

// start sends the stream's first URBs, of silence, before the first Write:
// silence follows them until the ring is full.
func (d *dacStream) start() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err == nil && !d.started {
		d.pumps()
	}
}

// pumps starts pump. d.mu is held.
func (d *dacStream) pumps() {
	d.started, d.filled = true, time.Now()
	go d.pump()
}

// errDACStalled is why a stream whose volume was to open didn't play.
var errDACStalled = errors.New("output: the USB device doesn't play")

// flowing waits until as many URBs of samples got through, from now on, as
// are in flight at once, so that the DAC played those sent by now. It
// returns an error wrapping errDACStalled once the stream stopped, or none
// did for stallTime.
func (d *dacStream) flowing() error {
	from := -1
	for end := time.Now().Add(stallTime); ; time.Sleep(2 * time.Millisecond) {
		d.mu.Lock()
		good, err := d.good, d.err
		d.mu.Unlock()
		if from < 0 {
			from = good
		}
		switch {
		case err != nil:
			return fmt.Errorf("%w: %w", errDACStalled, err)
		case good >= from+dataURBs:
			return nil
		case time.Now().After(end):
			return fmt.Errorf("%w: it took no samples for %v", errDACStalled, stallTime)
		}
	}
}

// Delay returns how many frames written aren't heard yet: those in the
// ring, and those in flight.
func (d *dacStream) Delay() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.n/d.frame + d.flight
}

// written returns how many frames were written so far, and heard how many
// of them the DAC has, or were given up as their URBs failed.
func (d *dacStream) written() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.frames
}

func (d *dacStream) heard() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.frames - int64(d.n/d.frame+d.flight)
}

// pump sends the URBs, and each again as it comes back, until the stream
// stops and they're all back.
func (d *dacStream) pump() {
	defer close(d.done)
	pumpThread()
	d.mu.Lock()
	for _, t := range d.data {
		d.fill(t, true)
		d.submit(t)
	}
	for _, t := range d.fb {
		d.submitFeedback(t)
	}
	d.mu.Unlock()
	// back is when the last URB of samples came back, and looked when
	// the stream last looked at the screen, which was then.
	var back, looked time.Time
	var was string
	for {
		t, err := d.bus.Reap()
		if err != nil {
			// ErrIdle: none is in flight, once the stream stopped.
			if !errors.Is(err, usbfs.ErrIdle) && !errors.Is(err, usbfs.ErrClosed) {
				d.mu.Lock()
				d.fail(usbErr(fmt.Errorf("output: the USB device's transfers: %w", err)))
				d.mu.Unlock()
			}
			return
		}
		var gap time.Duration
		if t.Endpoint&0x80 == 0 {
			now := time.Now()
			if !back.IsZero() {
				gap = now.Sub(back)
			}
			back = now
		}
		d.mu.Lock()
		if t.Endpoint&0x80 != 0 {
			d.fed(t)
		} else {
			d.played(t)
		}
		stopping := d.stopping
		d.mu.Unlock()
		if gap > gapTime && !stopping {
			now := screenState(d.hold.screen)
			if was != "" && was != now {
				now = was + ", " + now + " now"
			}
			dacLog("%s: no URB came back for %v as it played, the screen %s", d.hold.info.id, gap.Round(time.Millisecond), now)
		}
		if t := time.Now(); t.Sub(looked) >= screenEvery {
			was, looked = screenState(d.hold.screen), t
		}
	}
}

// screenState names the screen's state, as on reports it, for the log.
func screenState(on func() bool) string {
	switch {
	case on == nil:
		return "not known"
	case on():
		return "on"
	}
	return "off"
}

// played takes back the URB of samples t, which came back, and sends it
// again with the next frames. d.mu is held.
func (d *dacStream) played(t *usbfs.Transfer) {
	d.flight -= d.sent[t]
	delete(d.sent, t)
	d.urbs++
	through := false
	var status usbfs.Errno
	for _, p := range t.Packets {
		switch {
		case p.Status == 0:
			through = true
		case !d.stopping:
			// Not those the close killed, in alt setting 0: the stream
			// stopped, nothing failed.
			d.failedPackets++
			status = p.Status
		}
	}
	switch err := t.Err; {
	case errors.Is(err, usbfs.ErrGone):
		d.fail(usbErr(fmt.Errorf("output: the USB device's transfer: %w", err)))
	case errors.Is(err, usbfs.ErrDiscarded):
		if !d.stopping {
			d.fail(fmt.Errorf("output: the USB device's transfer: %w", err))
		}
	case err == nil && through:
		d.good++
		d.lost = time.Time{}
		if d.through.IsZero() {
			d.through = time.Now()
		}
	case d.lost.IsZero():
		d.lost, d.through = time.Now(), time.Time{}
	case time.Since(d.lost) >= lossTime:
		why := cmp.Or(err, error(status))
		d.fail(fmt.Errorf("output: nothing reached the USB device for %v: %w", lossTime, why))
	}
	if d.err == nil {
		d.fill(t, false)
		d.submit(t)
	}
}

// playsWell returns how long the URBs of samples have got through, each,
// 0 while the last didn't.
func (d *dacStream) playsWell() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.through.IsZero() {
		return 0
	}
	return time.Since(d.through)
}

// fed reads the rate an asynchronous DAC asks for from the URB of
// feedback t, which came back, has the packets after it follow it, and
// sends t again. d.mu is held.
func (d *dacStream) fed(t *usbfs.Transfer) {
	switch {
	case errors.Is(t.Err, usbfs.ErrGone):
		d.fail(usbErr(fmt.Errorf("output: the USB device's feedback: %w", t.Err)))
	case t.Err == nil:
		at := 0
		for _, p := range t.Packets {
			if p.Status == 0 && p.Actual >= 3 && at+p.Actual <= len(t.Data) {
				if v, ok := d.feedback.Read(t.Data[at : at+p.Actual]); ok {
					if d.most == 0 {
						dacLog("%s asks for %.4f frames a (micro)frame, at %d Hz", d.hold.info.id, float64(v)/65536, d.c.rate)
					}
					d.packets.Follow(v)
					if d.least == 0 || v < d.least {
						d.least = v
					}
					d.most = max(d.most, v)
				}
			}
			at += p.Length
		}
	}
	if d.err == nil {
		d.submitFeedback(t)
	}
}

// fill fills the packets of the URB of samples t with the frames the ring
// holds, as many as Packets paces for each, and silence where it holds too
// few, or for all of them where silent, as the URBs start, and until the
// ring was full once: it's there for the pauses of what fills it. d.mu is
// held.
func (d *dacStream) fill(t *usbfs.Transfer, silent bool) {
	silent = silent || !d.primed
	at, real := 0, 0
	for j := range t.Packets {
		bytes := d.packets.Next() * d.frame
		have := min(bytes, d.n)
		if silent {
			have = 0
		}
		for k := 0; k < have; {
			c := copy(t.Data[at+k:at+have], d.ring[d.r:])
			d.r = (d.r + c) % len(d.ring)
			k += c
		}
		d.n -= have
		clear(t.Data[at+have : at+bytes])
		if !silent {
			d.silence += (bytes - have) / d.frame
		}
		real += have / d.frame
		t.Packets[j] = usbfs.Packet{Length: bytes}
		at += bytes
	}
	d.sent[t] = real
	d.flight += real
	d.filled = time.Now()
	d.room.Broadcast()
}

// submit sends the URB of samples t: the stream fails where it can't.
// d.mu is held.
func (d *dacStream) submit(t *usbfs.Transfer) {
	if err := d.bus.Submit(t); err != nil {
		d.flight -= d.sent[t]
		delete(d.sent, t)
		d.fail(usbErr(fmt.Errorf("output: the USB device's transfer: %w", err)))
	}
}

// submitFeedback sends the URB of feedback t again. d.mu is held.
func (d *dacStream) submitFeedback(t *usbfs.Transfer) {
	for j := range t.Packets {
		t.Packets[j] = usbfs.Packet{Length: len(t.Data) / len(t.Packets)}
	}
	if err := d.bus.Submit(t); err != nil {
		d.fail(usbErr(fmt.Errorf("output: the USB device's feedback: %w", err)))
	}
}

// fail stops the stream for err, unless it stopped already: Write returns
// err from now on, and no URB goes again. d.mu is held.
func (d *dacStream) fail(err error) {
	if d.err == nil {
		d.err = err
		if !d.stopping {
			dacLog("%s stopped: %v", d.hold.info.id, err)
		}
	}
	d.room.Broadcast()
}

// close stops the stream: its volume stays where it is, and the DAC's
// interface goes to alt setting 0, which kills the URBs in flight, and once they're back the bus closes.
// It returns an error where they didn't come back, whose DAC is held no
// more.
func (d *dacStream) close() error {
	if d.volume != nil {
		d.volume.close()
	}
	d.mu.Lock()
	d.stopping = true
	d.fail(errDACStopped)
	started := d.started
	d.mu.Unlock()
	if err := d.hold.ctl.SetInterface(d.c.stream.Interface, 0); err != nil && !errors.Is(err, usbfs.ErrGone) {
		dacLog("%s: alt setting 0: %v", d.hold.info.id, err)
	}
	if started {
		select {
		case <-d.done:
		case <-time.After(stopWait):
		}
	}
	err := d.bus.Close()
	if started {
		select {
		case <-d.done:
		case <-time.After(stopWait):
			err = errors.Join(err, errors.New("output: the USB device's transfers didn't come back"))
		}
	}
	d.mu.Lock()
	dacLog("%s: %d URBs sent, %d frames of silence, %d packets failed, feedback from %.4f to %.4f frames a (micro)frame",
		d.hold.info.id, d.urbs, d.silence, d.failedPackets, float64(d.least)/65536, float64(d.most)/65536)
	d.mu.Unlock()
	return err
}
