package output

import (
	"cmp"
	"context"
	"encoding/binary"
	hexcodec "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// A fake USB DAC for MixMusic's own driver (#1209), of USB Audio Class 2 or
// 1: Android's USB host, which lists it, asks the user to allow it and
// opens it, and its usbfs bus, which answers control requests as the DAC's
// clock would, or on Class 1 its endpoint, and keeps the URBs submitted
// until the test plays them.

func init() {
	// The driver's log is a phone's: tests keep it quiet.
	dacLog = func(string, ...any) {}
}

// altSpec describes an alt setting of the fake DAC's stream: its subslot, its
// bits, the bytes of its packets, and its sync.
type altSpec struct {
	subslot, bits int
	maxPacket     int
	async         bool
	// noFeedback leaves an asynchronous alt setting's feedback endpoint
	// out, as some DACs do.
	noFeedback bool
	// interval is the data endpoint's bInterval, 1 where 0.
	interval int
	// On Class 1 alone: rates are the rates it lists, those of dacRates
	// where nil; noRateControl leaves out its endpoint's rate control; and
	// recording adds an asynchronous IN endpoint 0x82 beside the data
	// endpoint of an asynchronous alt setting with no feedback, which may
	// tell its rate by implicit feedback; unnamed leaves bSynchAddress 0
	// where it has a feedback endpoint, as some DACs do.
	rates         []uint32
	noRateControl bool
	recording     bool
	unnamed       bool
}

// dacDescriptors returns the descriptors of a DAC of USB Audio Class 2,
// as usbfs reads them: version bcdUSB, its clock source 0x10, its
// streaming interface 1, with alts after alt setting 0, each of a data
// endpoint 0x01, and a feedback endpoint 0x81 where asynchronous.
func dacDescriptors(bcdUSB uint16, alts ...altSpec) []byte {
	return dacWithCapture(bcdUSB, 0, alts...)
}

// dacWithCapture returns the descriptors dacDescriptors does, and, where
// capture isn't 0, a capture interface 2 too, whose alt setting 1 has an
// isochronous IN endpoint 0x82 of the attributes capture.
func dacWithCapture(bcdUSB uint16, capture byte, alts ...altSpec) []byte {
	dev := []byte{18, 1, byte(bcdUSB), byte(bcdUSB >> 8), 0xEF, 0x02, 0x01, 64, 0x34, 0x12, 0x78, 0x56, 0x00, 0x01, 1, 2, 3, 1}
	cs := [][]byte{
		{8, 0x24, 0x0A, 0x10, 0x03, 0x07, 0x00, 0x00},                                   // clock source, programmable, CUR and CLOCK_VALID
		{17, 0x24, 0x02, 0x01, 0x01, 0x01, 0x00, 0x10, 0x02, 0x03, 0, 0, 0, 0, 0, 0, 0}, // the host's stream
		{18, 0x24, 0x06, 0x02, 0x01, 0x0F, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},          // feature unit
		{12, 0x24, 0x03, 0x03, 0x02, 0x03, 0x00, 0x02, 0x10, 0, 0, 0},                   // headphones
	}
	csLen := 9
	for _, d := range cs {
		csLen += len(d)
	}
	members := byte(2)
	if capture != 0 {
		members = 3
	}
	body := [][]byte{
		{8, 0x0B, 0, members, 1, 0, 0x20, 0},
		{9, 4, 0, 0, 0, 1, 1, 0x20, 0},
		{9, 0x24, 0x01, 0x00, 0x02, 0x0A, byte(csLen), byte(csLen >> 8), 0},
	}
	body = append(body, cs...)
	body = append(body, []byte{9, 4, 1, 0, 0, 1, 2, 0x20, 0})
	for i, a := range alts {
		eps := byte(1)
		attrs := byte(0x09) // adaptive
		if a.async {
			eps, attrs = 2, 0x05
			if a.noFeedback {
				eps = 1
			}
		}
		interval := byte(max(a.interval, 1))
		body = append(body,
			[]byte{9, 4, 1, byte(i + 1), eps, 1, 2, 0x20, 0},
			[]byte{16, 0x24, 0x01, 0x01, 0x00, 0x01, 1, 0, 0, 0, 2, 3, 0, 0, 0, 0},
			[]byte{6, 0x24, 0x02, 1, byte(a.subslot), byte(a.bits)},
			[]byte{7, 5, 0x01, attrs, byte(a.maxPacket), byte(a.maxPacket >> 8), interval},
			[]byte{8, 0x25, 0x01, 0, 0, 0, 0, 0},
		)
		if a.async && !a.noFeedback {
			body = append(body, []byte{7, 5, 0x81, 0x11, 4, 0, 4})
		}
	}
	if capture != 0 {
		body = append(body,
			[]byte{9, 4, 2, 0, 0, 1, 2, 0x20, 0},
			[]byte{9, 4, 2, 1, 1, 1, 2, 0x20, 0},
			[]byte{16, 0x24, 0x01, 0x04, 0x00, 0x01, 1, 0, 0, 0, 2, 3, 0, 0, 0, 0},
			[]byte{6, 0x24, 0x02, 1, 2, 16},
			[]byte{7, 5, 0x82, capture, 0, 2, 1},
			[]byte{8, 0x25, 0x01, 0, 0, 0, 0, 0},
		)
	}
	total := 9
	for _, d := range body {
		total += len(d)
	}
	out := append(dev, 9, 2, byte(total), byte(total>>8), members, 1, 0, 0x80, 50)
	for _, d := range body {
		out = append(out, d...)
	}
	return out
}

// The fake DAC's alt settings: 24 bits in 4 bytes, 16 in 2, and 32 in 4,
// at high speed, every microframe.
var (
	alt24 = altSpec{subslot: 4, bits: 24, maxPacket: 1024}
	alt16 = altSpec{subslot: 2, bits: 16, maxPacket: 512}
	alt32 = altSpec{subslot: 4, bits: 32, maxPacket: 1024}
)

// v1Descriptors returns the descriptors of a DAC of USB Audio Class 1, as
// usbfs reads them: version bcdUSB, its AudioControl interface 0, and its
// streaming interface 1, with alts after alt setting 0, each listing its
// rates, of a data endpoint 0x01 that takes its rate from a request, and
// a feedback endpoint 0x81 that bSynchAddress names where asynchronous.
func v1Descriptors(bcdUSB uint16, alts ...altSpec) []byte {
	return v1WithCapture(bcdUSB, 0, alts...)
}

// v1WithCapture returns the descriptors v1Descriptors does, and, where
// capture isn't 0, a capture interface 2 too, whose alt setting 1 has an
// isochronous IN endpoint 0x82 of the attributes capture, at 48 kHz.
func v1WithCapture(bcdUSB uint16, capture byte, alts ...altSpec) []byte {
	dev := []byte{18, 1, byte(bcdUSB), byte(bcdUSB >> 8), 0, 0, 0, 64, 0x34, 0x12, 0x79, 0x56, 0x00, 0x01, 1, 2, 3, 1}
	cs := [][]byte{
		{12, 0x24, 0x02, 0x01, 0x01, 0x01, 0x00, 2, 0x03, 0x00, 0, 0}, // the host's stream
		{10, 0x24, 0x06, 0x02, 0x01, 1, 0x01, 0x02, 0x02, 0},          // feature unit
		{9, 0x24, 0x03, 0x03, 0x02, 0x03, 0x00, 0x02, 0},              // headphones
	}
	csLen := 9
	for _, d := range cs {
		csLen += len(d)
	}
	header := []byte{9, 0x24, 0x01, 0x00, 0x01, 0, 0, 1, 1}
	interfaces := byte(2)
	if capture != 0 {
		header = []byte{10, 0x24, 0x01, 0x00, 0x01, 0, 0, 2, 1, 2}
		interfaces = 3
	}
	csLen += len(header) - 9
	header[5], header[6] = byte(csLen), byte(csLen>>8)
	body := [][]byte{{9, 4, 0, 0, 0, 1, 1, 0x00, 0}, header}
	body = append(body, cs...)
	body = append(body, []byte{9, 4, 1, 0, 0, 1, 2, 0x00, 0})
	for i, a := range alts {
		eps, attrs, synch := byte(1), byte(0x09), byte(0) // adaptive
		fed := a.async && !a.noFeedback
		if a.async {
			attrs = 0x05
		}
		if fed {
			eps++
			if !a.unnamed {
				synch = 0x81
			}
		}
		if a.recording {
			eps++
		}
		rates := a.rates
		if rates == nil {
			for _, r := range dacRates {
				rates = append(rates, r.Min)
			}
		}
		format := []byte{byte(8 + 3*len(rates)), 0x24, 0x02, 1, 2, byte(a.subslot), byte(a.bits), byte(len(rates))}
		for _, r := range rates {
			format = append(format, byte(r), byte(r>>8), byte(r>>16))
		}
		control := byte(0x01)
		if a.noRateControl {
			control = 0
		}
		body = append(body,
			[]byte{9, 4, 1, byte(i + 1), eps, 1, 2, 0x00, 0},
			[]byte{7, 0x24, 0x01, 0x01, 0x01, 0x01, 0x00},
			format,
			[]byte{9, 5, 0x01, attrs, byte(a.maxPacket), byte(a.maxPacket >> 8), byte(max(a.interval, 1)), 0, synch},
			[]byte{7, 0x25, 0x01, control, 0, 0, 0},
		)
		if fed {
			body = append(body, []byte{9, 5, 0x81, 0x01, 3, 0, 1, 5, 0})
		}
		if a.recording {
			body = append(body, []byte{9, 5, 0x82, 0x05, 0xC0, 0, 1, 0, 0})
		}
	}
	if capture != 0 {
		body = append(body,
			[]byte{9, 4, 2, 0, 0, 1, 2, 0x00, 0},
			[]byte{9, 4, 2, 1, 1, 1, 2, 0x00, 0},
			[]byte{7, 0x24, 0x01, 0x04, 0x01, 0x01, 0x00},
			[]byte{11, 0x24, 0x02, 1, 2, 2, 16, 1, 0x80, 0xBB, 0x00},
			[]byte{9, 5, 0x82, capture, 0xC0, 0, 1, 0, 0},
			[]byte{7, 0x25, 0x01, 0x01, 0, 0, 0},
		)
	}
	total := 9
	for _, d := range body {
		total += len(d)
	}
	out := append(dev, 9, 2, byte(total), byte(total>>8), interfaces, 1, 0, 0x80, 50)
	for _, d := range body {
		out = append(out, d...)
	}
	return out
}

// The fake DAC's alt settings on Class 1, at full speed, each millisecond:
// 24 bits in 4 bytes and 16 in 2, whose packets hold 96 kHz and a frame
// more.
var (
	v1alt24 = altSpec{subslot: 4, bits: 24, maxPacket: 776}
	v1alt16 = altSpec{subslot: 2, bits: 16, maxPacket: 388}
)

// Two devices of USB Audio Class 1, as lsusb -v printed their descriptors
// (internal/audio/usbaudio/testdata, whose lsusbDescriptors reads them back
// into these bytes):
//
//   - prodigyCube: Audiotrak ProDigy CUBE (1852:7921), of USB 1.1, at full
//     speed: its streaming interface 3 plays, adaptive, 16 bits in 2 bytes
//     (alt setting 1) or 24 in 3 (alt setting 2), each at 8 to 96 kHz, as
//     its endpoint 0x03 is told; its interface 2 captures.
//   - xone23c: Allen&Heath Xone:23C (22f0:0008), of USB 2.0, at high
//     speed: its streaming interface 1 plays at 48 kHz alone, 24 bits in 3
//     bytes (alt setting 1), asynchronous, a packet each millisecond, its
//     feedback endpoint 0x85 named by bSynchAddress; its interface 2
//     captures, asynchronous too.
var (
	prodigyCube = fixtureBytes(`
1201100100000008521821790400010200010902ac0104010080fa090400000103000000092100010001223a00070581
031200200904010000010100030a240100015c000202030c24020103060002030000000c24020505060002030000000c
2402090101000203000000092403030506001000092403070101000b000a24060e0101010202000a2406100901010202
000824050b020e0500090402000001020000090402010101020000072401070001001a24020102021006401f00803e00
007d0044ac0080bb0000770109058209840101000007250101020200090402020101020000072401070001001a240201
02031806401f00803e00007d0044ac0080bb000077010905820946020100000725010102020009040300000102000009
0403010101020000072401090001001a24020102021006401f00803e00007d0044ac0080bb0000770109050309840101
000007250101020200090403020101020000072401090001001a24020102031806401f00803e00007d0044ac0080bb00
00770109050309460201000007250101020200090403030101020000072401090001200b2402030202100180bb000905
0309c00001000007250101020200`)
	xone23c = fixtureBytes(`
12010002ef020140f022080000020102030109022601040100c0000904000000010100000b240100013500030102030c
24020101010002030000000924030202060001000c240203020600020300000009240304010100030009040100000102
0000090401010201020000072401010101000b2402010203180180bb0009050205260104008507250101020000090585
0103000405000904010201ff000000090502050002010000090402000001020000090402010101020000072401040101
000b2402010203180180bb00090581052601040000072501010200000904020201ff0000000905810500020100000904
030002010300000724010001410006240201010006240202020009240301030102010009240302040101010009058302
000201000005250101030905040310000400000525010101`)
)

// fixtureBytes returns the bytes of h, in hex, its spaces and line ends
// left out.
func fixtureBytes(h string) []byte {
	b, err := hexcodec.DecodeString(strings.Join(strings.Fields(h), ""))
	if err != nil {
		panic(err)
	}
	return b
}

// dacRates are the fake DAC's clock's rates, as its RANGE tells them.
var dacRates = ratesOf(44100, 48000, 88200, 96000, 176400, 192000)

// ratesOf returns a RANGE of rates, each of its own.
func ratesOf(rates ...uint32) []usbaudio.Range {
	out := make([]usbaudio.Range, len(rates))
	for i, r := range rates {
		out[i] = usbaudio.Range{Min: r, Max: r}
	}
	return out
}

// submitted is a URB the fake DAC was given: its endpoint, and the bytes
// of each packet, as they were at submit.
type submitted struct {
	endpoint uint8
	packets  [][]byte
}

// fakeDAC is a DAC plugged into a phone, as Android's USB host and usbfs
// see it.
type fakeDAC struct {
	mu      sync.Mutex
	changed sync.Cond

	// What it is.
	info      dacInfo
	desc      []byte
	speed     usbfs.Speed
	speedErr  error
	qualifier bool
	ranges    []usbaudio.Range
	// dev is desc read, and iface its streaming interface that plays,
	// which alone sets an alt setting. noReadBack has a DAC of Class 1
	// stall the request that reads its rate back, as many do.
	dev        *usbaudio.Device
	iface      int
	noReadBack bool
	// refuseRate has a DAC of Class 1 stall the request that sets its rate,
	// and stallClock one of Class 2 those that read its clock's rates.
	refuseRate, stallClock bool
	// allow is what Allow answers, once allowWait, where set, closes;
	// openErr why Open fails; openFails how many times it fails first.
	allow     error
	allowWait chan struct{}
	openErr   error
	openFails int
	// answers and gates, where set, are the answer of each question in
	// turn and what it waits for, whatever its context: as a dialog still
	// shown answers once the user does.
	answers []error
	gates   []chan struct{}

	// What it does.
	rate        uint32
	alt         int
	gone        bool
	asks, opens int
	closes      int
	buses       []*fakeBus
	// controls are the control requests made, and waits how long each
	// waited for its answer at most.
	controls []usbaudio.Setup
	waits    []time.Duration
	// events are the alt settings and the rates set, in turn, as "alt 1"
	// and "rate 44100", and when each was.
	events []string
	times  []time.Time
	// flight are the URBs in flight, in the order they were submitted, and
	// done those that completed, waiting to be reaped.
	flight []flying
	done   []flying
	// sent is every URB of samples submitted, and fed every one of
	// feedback.
	sent []submitted
	fed  int
	// lossy, where set, tells which of the URBs of samples played, from 0,
	// get none of their packets through: EXDEV, as a host controller
	// writes it, the URB itself fine.
	lossy  func(n int) bool
	played int
	// focus is what the holder has told of the audio focus lost, and idle
	// what it has told to let it go as the screen goes off; level
	// Android's API level, 33 where 0.
	focus func()
	idle  func(playing, quit bool) bool
	level int
	// boot is how many times Android has started, 7 where 0, and records
	// where the driver keeps the levels it found the DAC at, which a test
	// has another holder read, as another start of MixMusic.
	boot    int
	records *keeper
	// screenOff has the phone's screen off.
	screenOff bool
	// volume is the DAC's volume of its own, of its feature unit 2, nil for
	// none (usbdac_volume_test.go).
	volume *fakeUnit
	// media is Android's media volume, at the top where its max is 0, and
	// mediaChanged what the holder has told to hear its changes.
	media        mediaVolume
	mediaChanged func()

	// drivers are the kernel's drivers of its interfaces, by number, as
	// Linux binds them: Android's on its AudioControl and streaming
	// interfaces at first, nil until then; "usbfs" on those a link
	// claimed, from the link that claimed each, claimers; none on one
	// released, but on AudioControl, whose driver binds it and each
	// interface of the DAC that none has (bindFree). driverErr is what
	// Driver fails with, where set, and claimFails how many claims fail,
	// at their last interface.
	drivers    map[int]string
	claimers   map[int]*fakeLink
	driverErr  error
	claimFails int
	// unbound are how many releases of AudioControl bind nothing, as on a
	// phone whose driver doesn't come back, and controlOnly how many bind
	// AudioControl alone; stuck the interfaces a release leaves claimed.
	unbound, controlOnly int
	stuck                map[int]bool
	// links are the links open now, and most the most open at once;
	// opened every link opened.
	links, most int
	opened      []*fakeLink
	// steps are what the driver did to the DAC, in turn, each with its
	// record as the file has it then, for the tests of their order
	// (step). killAt, where not 0, is the step, from 1, at which the
	// MixMusic that holds the DAC is killed (kill), and killed what is
	// called then.
	steps  []string
	killAt int
	killed func()
	// pauseAt, where set, is a step at which the DAC waits until pause
	// closes, having closed paused, its lock let go.
	pauseAt       string
	pause, paused chan struct{}
}

type flying struct {
	bus *fakeBus
	t   *usbfs.Transfer
}

// newFakeDAC returns a DAC of the descriptors desc, plugged in and allowed:
// of the USB Audio Class of its first function that plays, else 2, at
// high speed, or at full speed for a device of USB 1.1.
func newFakeDAC(desc []byte) *fakeDAC {
	d := &fakeDAC{info: dacInfo{id: "usb:Tiny DAC", name: "Tiny DAC", path: "/dev/bus/usb/001/002", version: 2, allowed: true},
		desc: desc, speed: usbfs.HighSpeed, qualifier: true, ranges: dacRates, iface: 1}
	d.changed.L = &d.mu
	d.records = &keeper{giveBack: nothingChanged}
	if dev, err := usbaudio.Parse(desc); err == nil {
		d.dev = dev
		d.info.vendor, d.info.product = int(dev.Vendor), int(dev.Product)
		if dev.USB < 0x0200 {
			d.speed, d.qualifier = usbfs.FullSpeed, false
		}
		for _, fn := range dev.Configs[0].Functions {
			if st := fn.Playback(); len(st) > 0 {
				d.iface, d.info.version = st[0].Interface, int(fn.Version)
				break
			}
		}
	}
	return d
}

// altNow returns the alt setting the DAC's stream is in, as its
// descriptors tell it: false in alt setting 0. Under mu.
func (d *fakeDAC) altNow() (usbaudio.Alt, bool) {
	if d.dev == nil {
		return usbaudio.Alt{}, false
	}
	for _, fn := range d.dev.Configs[0].Functions {
		for _, st := range fn.Streams {
			if st.Interface != d.iface {
				continue
			}
			for _, a := range st.Alts {
				if a.Setting == d.alt {
					return a, true
				}
			}
		}
	}
	return usbaudio.Alt{}, false
}

// holder returns a dacHolder of d's USB host.
func (d *fakeDAC) holder() *dacHolder {
	h := newDACHolder(fakeUSBHost{d})
	h.records = d.records
	return h
}

// fakeUSBHost is Android's USB host, with d plugged in, or nothing once
// it's unplugged.
type fakeUSBHost struct{ d *fakeDAC }

func (h fakeUSBHost) DACs() []dacInfo {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	if h.d.gone {
		return nil
	}
	return []dacInfo{h.d.info}
}

func (h fakeUSBHost) Allow(ctx context.Context, id string) error {
	h.d.mu.Lock()
	n := h.d.asks
	h.d.asks++
	wait, answer := h.d.allowWait, h.d.allow
	if n < len(h.d.answers) {
		answer = h.d.answers[n]
	}
	var gate chan struct{}
	if n < len(h.d.gates) {
		gate = h.d.gates[n]
	}
	h.d.mu.Unlock()
	switch {
	case gate != nil:
		<-gate
	case wait != nil:
		select {
		case <-wait:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	if answer == nil {
		h.d.info.allowed = true
	}
	return answer
}

func (h fakeUSBHost) Level() int {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	return cmp.Or(h.d.level, 33)
}

func (h fakeUSBHost) Boot() int {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	return cmp.Or(h.d.boot, 7)
}

func (h fakeUSBHost) ScreenOn() bool {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	return !h.d.screenOff
}

func (h fakeUSBHost) MediaVolume() mediaVolume {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	return h.d.media
}

func (h fakeUSBHost) WatchMediaVolume(changed func()) (stop func()) {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	h.d.mediaChanged = changed
	return func() {}
}

// setMedia sets Android's media volume to v, and tells it.
func (d *fakeDAC) setMedia(v mediaVolume) {
	d.mu.Lock()
	d.media = v
	changed := d.mediaChanged
	d.mu.Unlock()
	changed()
}

func (h fakeUSBHost) WatchFocus(lost func()) (stop func()) {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	h.d.focus = lost
	return func() {}
}

func (h fakeUSBHost) WatchIdle(idle func(playing, quit bool) bool) (stop func()) {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	h.d.idle = idle
	return func() {}
}

// goIdle has the DAC let go that no music plays to, as the screen goes
// off, or, quitting, as MixMusic is swiped away, with the media session
// playing or not, and returns what the holder answered.
func (d *fakeDAC) goIdle(playing, quit bool) bool {
	d.mu.Lock()
	idle := d.idle
	d.mu.Unlock()
	return idle(playing, quit)
}

// loseFocus has MixMusic's media session lose the audio focus.
func (d *fakeDAC) loseFocus() {
	d.mu.Lock()
	lost := d.focus
	d.mu.Unlock()
	lost()
}

func (h fakeUSBHost) Open(id string) (dacLink, error) {
	h.d.mu.Lock()
	defer h.d.mu.Unlock()
	h.d.opens++
	switch {
	case h.d.gone || id != h.d.info.id:
		return nil, fmt.Errorf("%w: no %s", errDeviceGone, id)
	case !h.d.info.allowed:
		return nil, ErrUSBRefused
	case h.d.openErr != nil:
		return nil, h.d.openErr
	case h.d.openFails > 0:
		h.d.openFails--
		return nil, errors.New("openDevice refused")
	}
	h.d.links++
	h.d.most = max(h.d.most, h.d.links)
	l := &fakeLink{d: h.d}
	h.d.opened = append(h.d.opened, l)
	h.d.step("open")
	return l, nil
}

// fakeLink is the DAC opened, by a MixMusic that is killed where dead.
type fakeLink struct {
	d            *fakeDAC
	closed, dead bool
}

func (l *fakeLink) Descriptors() ([]byte, error) {
	l.d.mu.Lock()
	defer l.d.mu.Unlock()
	if l.closed {
		return nil, usbfs.ErrClosed
	}
	if l.d.step("descriptors"); l.closed {
		return nil, usbfs.ErrClosed
	}
	return slices.Clone(l.d.desc), nil
}

func (l *fakeLink) Bus(c usbfs.Config) (usbBus, error) {
	l.d.mu.Lock()
	defer l.d.mu.Unlock()
	if l.closed {
		return nil, usbfs.ErrClosed
	}
	b := &fakeBus{d: l.d, cfg: c, link: l}
	l.d.buses = append(l.d.buses, b)
	return b, nil
}

// audio returns the DAC's AudioControl interfaces and its streaming
// interfaces, as its descriptors list them. Under mu.
func (d *fakeDAC) audio() (control, streaming []int) {
	if d.dev == nil {
		return nil, nil
	}
	for _, fn := range d.dev.Configs[0].Functions {
		control = append(control, fn.Interface)
		for _, st := range fn.Streams {
			streaming = append(streaming, st.Interface)
		}
	}
	return control, streaming
}

// bound returns the DAC's drivers, Android's on each audio interface the
// first time. Under mu.
func (d *fakeDAC) bound() map[int]string {
	if d.drivers == nil {
		d.drivers, d.claimers = map[int]string{}, map[int]*fakeLink{}
		control, streaming := d.audio()
		for _, i := range append(control, streaming...) {
			d.drivers[i] = sndUSBAudio
		}
	}
	return d.drivers
}

// bindFree has Android's driver bind each audio interface of the DAC that
// none has, as it does once AudioControl is free: those claimed stay
// without it. Under mu.
func (d *fakeDAC) bindFree() {
	control, streaming := d.audio()
	for _, i := range append(control, streaming...) {
		if d.bound()[i] == "" {
			d.drivers[i] = sndUSBAudio
		}
	}
}

// Claim claims each audio interface, AudioControl first, with force: the
// driver that had it lets it go, Android's each interface it had, as its
// sound card goes, and another link's that one.
func (l *fakeLink) Claim() error {
	d := l.d
	d.mu.Lock()
	defer d.mu.Unlock()
	if l.closed {
		return usbfs.ErrClosed
	}
	control, streaming := d.audio()
	all := append(control, streaming...)
	for n, i := range all {
		if d.step(fmt.Sprint("claim ", i)); l.closed {
			return usbfs.ErrClosed
		}
		if n == len(all)-1 && d.claimFails > 0 {
			d.claimFails--
			l.releaseAll()
			return errors.New("claimInterface refused")
		}
		if d.bound()[i] == sndUSBAudio {
			for j, driver := range d.drivers {
				if driver == sndUSBAudio {
					d.drivers[j] = ""
				}
			}
		}
		d.drivers[i], d.claimers[i] = usbfsDriver, l
	}
	return nil
}

// Release releases each interface the link claimed, the streaming ones
// first and AudioControl last, as UsbDeviceConnection's releaseInterface
// does: released, then Android's driver let bind it.
func (l *fakeLink) Release() error {
	l.d.mu.Lock()
	defer l.d.mu.Unlock()
	if l.closed {
		return usbfs.ErrClosed
	}
	l.releaseAll()
	return nil
}

// releaseAll releases the link's interfaces. Under mu.
func (l *fakeLink) releaseAll() {
	d := l.d
	control, streaming := d.audio()
	for _, i := range append(streaming, control...) {
		if d.claimers[i] != l {
			continue
		}
		if d.step(fmt.Sprint("release ", i)); l.closed {
			return
		}
		if d.stuck[i] {
			continue
		}
		delete(d.claimers, i)
		d.drivers[i] = ""
		switch {
		case !slices.Contains(control, i):
		case d.unbound > 0:
			d.unbound--
		case d.controlOnly > 0:
			d.controlOnly--
			d.drivers[i] = sndUSBAudio
		default:
			d.bindFree()
		}
	}
}

func (l *fakeLink) Driver(iface int) (string, error) {
	l.d.mu.Lock()
	defer l.d.mu.Unlock()
	switch {
	case l.closed:
		return "", usbfs.ErrClosed
	case l.d.driverErr != nil:
		return "", l.d.driverErr
	}
	if l.d.step(fmt.Sprint("driver ", iface)); l.closed {
		return "", usbfs.ErrClosed
	}
	return l.d.bound()[iface], nil
}

// Close releases what the link still claims, as Release does, and closes
// it.
func (l *fakeLink) Close() error {
	l.d.mu.Lock()
	defer l.d.mu.Unlock()
	if l.closed {
		return nil
	}
	l.releaseAll()
	// The kernel releases what is still claimed as the descriptor closes,
	// and binds nothing.
	for i, c := range l.d.claimers {
		if c == l {
			delete(l.d.claimers, i)
			l.d.drivers[i] = ""
		}
	}
	l.closed = true
	l.d.links--
	l.d.closes++
	l.d.step("close")
	if v := l.d.volume; v != nil {
		v.atClose = slices.Clone(v.levels)
	}
	return nil
}

// kill ends the MixMusic that holds the DAC, as Android kills an app: its
// links close without a word, and the kernel releases what they claimed,
// which no driver binds then.
func (d *fakeDAC) kill() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.killLocked()
}

// killLocked is kill, under mu: the URBs in flight end too, discarded.
func (d *fakeDAC) killLocked() {
	d.killAt = 0
	for i, l := range d.claimers {
		if !l.closed {
			delete(d.claimers, i)
			d.drivers[i] = ""
		}
	}
	for _, l := range d.opened {
		if !l.closed {
			l.closed, l.dead = true, true
		}
	}
	for _, b := range d.buses {
		if b.link != nil && b.link.dead {
			b.closed = true
		}
	}
	for i := 0; i < len(d.flight); {
		if b := d.flight[i].bus; b.link != nil && b.link.dead {
			d.complete(i, usbfs.ErrDiscarded, nil)
			continue
		}
		i++
	}
	d.links = 0
	d.step("killed")
	if d.killed != nil {
		d.killed()
	}
}

// driversNow returns the DAC's drivers now, by interface.
func (d *fakeDAC) driversNow() map[int]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return maps.Clone(d.bound())
}

// step logs what the driver did, s, with the DAC's record as its file has
// it: "s" where it has none, "s+record", or "s+levels" where it has the
// levels of its volume. At killAt, the MixMusic that holds the DAC is
// killed, after it. Under mu.
func (d *fakeDAC) step(s string) {
	if d.records != nil && d.records.path != "" {
		if b, err := os.ReadFile(d.records.path); err == nil {
			var list []deviceRecord
			_ = json.Unmarshal(b, &list)
			for _, r := range list {
				switch {
				case r.Device != d.info.id || r.USB == nil:
				case len(r.USB.Volumes) > 0:
					s += "+levels"
				default:
					s += "+record"
				}
			}
		}
	}
	d.steps = append(d.steps, s)
	if d.killAt > 0 && len(d.steps) >= d.killAt {
		d.killLocked()
	}
	if d.pauseAt != "" && strings.HasPrefix(s, d.pauseAt) {
		d.pauseAt = ""
		close(d.paused)
		d.mu.Unlock()
		<-d.pause
		d.mu.Lock()
	}
}

// fakeBus is usbfs's Device on the DAC's file descriptor.
type fakeBus struct {
	d      *fakeDAC
	cfg    usbfs.Config
	closed bool
	// link is the link it's of.
	link *fakeLink
}

func (b *fakeBus) Submit(t *usbfs.Transfer) error {
	d := b.d
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case b.closed:
		return usbfs.ErrClosed
	case d.gone:
		return fmt.Errorf("%w: submit: %w", usbfs.ErrGone, usbfs.ENODEV)
	case d.alt == 0:
		// The endpoint isn't in alt setting 0.
		return fmt.Errorf("usbfs: submit: %w", usbfs.ENOENT)
	case len(t.Packets) > b.cfg.Packets:
		return fmt.Errorf("usbfs: submit: %d packets, of %d", len(t.Packets), b.cfg.Packets)
	}
	total := 0
	for _, p := range t.Packets {
		total += p.Length
	}
	if total > b.cfg.Bytes || len(t.Data) < total {
		return fmt.Errorf("usbfs: submit: %d bytes, of %d", total, b.cfg.Bytes)
	}
	if a, ok := d.altNow(); ok && t.Endpoint == a.Endpoint.Address {
		most := kernelMost(a.Endpoint, d.speed)
		for _, p := range t.Packets {
			if p.Length > most {
				return fmt.Errorf("usbfs: submit: a packet of %d bytes, of %d: %w", p.Length, most, errMsgSize)
			}
		}
	}
	if t.Endpoint&0x80 == 0 {
		s := submitted{endpoint: t.Endpoint}
		at := 0
		for _, p := range t.Packets {
			s.packets = append(s.packets, slices.Clone(t.Data[at:at+p.Length]))
			at += p.Length
		}
		d.sent = append(d.sent, s)
	}
	d.flight = append(d.flight, flying{b, t})
	d.changed.Broadcast()
	return nil
}

// event records that the DAC was set as e, now. Under mu.
func (d *fakeDAC) event(e string) {
	d.events = append(d.events, e)
	d.times = append(d.times, time.Now())
	if d.volume != nil {
		d.volume.event(e)
	}
}

// errMsgSize is EMSGSIZE, which Linux refuses a URB with whose packets are
// larger than its endpoint's.
var errMsgSize = usbfs.Errno(90)

// kernelMost returns the bytes Linux takes in a packet of e at speed: at
// full speed its wMaxPacketSize, whole, 1,023 at most; at high speed its
// bytes, 1,024 at most, times its packets a microframe.
func kernelMost(e usbaudio.Endpoint, speed usbfs.Speed) int {
	if speed == usbfs.FullSpeed {
		return min(int(e.MaxPacket), 1023)
	}
	return min(int(e.MaxPacket&0x7ff), 1024) * (1 + int(e.MaxPacket>>11&3))
}

// complete moves the URB in flight i to done, with err, and each packet's
// Actual its Length, or, for feedback, value's length, with value in it;
// none, for a URB discarded, as alt setting 0 kills those in flight, whose
// packets the kernel gives a status too. Under mu.
func (d *fakeDAC) complete(i int, err error, value []byte) {
	f := d.flight[i]
	d.flight = slices.Delete(d.flight, i, i+1)
	at := 0
	for j := range f.t.Packets {
		p := &f.t.Packets[j]
		p.Actual, p.Status = p.Length, 0
		if f.t.Endpoint&0x80 != 0 {
			p.Actual = 0
			if value != nil && err == nil {
				p.Actual = copy(f.t.Data[at:at+p.Length], value)
			}
		}
		if err != nil {
			p.Actual = 0
			if errors.Is(err, usbfs.ErrDiscarded) {
				p.Status = usbfs.ENOENT
			}
		}
		at += p.Length
	}
	f.t.Err = err
	d.done = append(d.done, f)
	d.changed.Broadcast()
}

func (b *fakeBus) Reap() (*usbfs.Transfer, error) {
	d := b.d
	d.mu.Lock()
	defer d.mu.Unlock()
	for {
		if i := slices.IndexFunc(d.done, func(f flying) bool { return f.bus == b }); i >= 0 {
			t := d.done[i].t
			d.done = slices.Delete(d.done, i, i+1)
			return t, nil
		}
		mine := slices.ContainsFunc(d.flight, func(f flying) bool { return f.bus == b })
		switch {
		case b.closed && !mine:
			return nil, usbfs.ErrClosed
		case d.gone && !mine:
			return nil, fmt.Errorf("%w: reap: %w", usbfs.ErrGone, usbfs.ENODEV)
		case !mine:
			return nil, usbfs.ErrIdle
		}
		d.changed.Wait()
	}
}

func (b *fakeBus) Control(requestType, request uint8, value, index uint16, data []byte, wait time.Duration) (int, error) {
	d := b.d
	d.mu.Lock()
	defer d.mu.Unlock()
	d.controls = append(d.controls, usbaudio.Setup{RequestType: requestType, Request: request, Value: value, Index: index, Length: uint16(len(data))})
	d.waits = append(d.waits, wait)
	stall := fmt.Errorf("usbfs: control: %w", usbfs.EPIPE)
	switch {
	case b.closed:
		return 0, usbfs.ErrClosed
	case d.gone:
		return 0, fmt.Errorf("%w: control: %w", usbfs.ErrGone, usbfs.ENODEV)
	case requestType == 0x80 && request == 0x06 && value == 0x0600:
		if !d.qualifier {
			return 0, stall
		}
		return copy(data, []byte{10, 6, 0x00, 0x02, 0xEF, 2, 1, 64, 1, 0}), nil
	case requestType == 0x80 && request == 0x08:
		return copy(data, []byte{1}), nil
	case requestType == 0x22 && request == 0x01 && value == 0x0100 && len(data) == 3:
		// Class 1's rate, which the data endpoint of the alt setting
		// chosen takes, none in alt setting 0, of those it lists.
		r := int(data[0]) | int(data[1])<<8 | int(data[2])<<16
		a, ok := d.altNow()
		if !ok || index != uint16(a.Endpoint.Address) || !a.RateControl || d.refuseRate ||
			!slices.ContainsFunc(a.Rates, func(x usbaudio.Range) bool { return x.Takes(r) }) {
			return 0, stall
		}
		d.rate = uint32(r)
		d.event(fmt.Sprint("rate ", r))
		return 3, nil
	case requestType == 0xA2 && request == 0x81 && value == 0x0100:
		a, ok := d.altNow()
		if !ok || index != uint16(a.Endpoint.Address) || d.noReadBack {
			return 0, stall
		}
		return copy(data, []byte{byte(d.rate), byte(d.rate >> 8), byte(d.rate >> 16)}), nil
	case d.volume != nil && index == 0x0200:
		return d.volume.control(d, requestType, request, value, data)
	case index != 0x1000, d.stallClock && requestType == 0xA1 && value == 0x0100:
		return 0, stall
	case requestType == 0xA1 && request == 0x02 && value == 0x0100:
		b := binary.LittleEndian.AppendUint16(nil, uint16(len(d.ranges)))
		for _, r := range d.ranges {
			b = binary.LittleEndian.AppendUint32(b, r.Min)
			b = binary.LittleEndian.AppendUint32(b, r.Max)
			b = binary.LittleEndian.AppendUint32(b, r.Res)
		}
		return copy(data, b), nil
	case requestType == 0x21 && request == 0x01 && value == 0x0100 && len(data) == 4:
		r := binary.LittleEndian.Uint32(data)
		if !slices.ContainsFunc(d.ranges, func(x usbaudio.Range) bool { return x.Takes(int(r)) }) {
			return 0, stall
		}
		d.rate = r
		d.event(fmt.Sprint("rate ", r))
		return 4, nil
	case requestType == 0xA1 && request == 0x01 && value == 0x0100:
		return copy(data, binary.LittleEndian.AppendUint32(nil, d.rate)), nil
	case requestType == 0xA1 && request == 0x01 && value == 0x0200:
		return copy(data, []byte{1}), nil
	}
	return 0, stall
}

func (b *fakeBus) SetInterface(iface, alt int) error {
	d := b.d
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case b.closed:
		return usbfs.ErrClosed
	case d.gone:
		return fmt.Errorf("%w: set interface: %w", usbfs.ErrGone, usbfs.ENODEV)
	case iface != d.iface:
		return fmt.Errorf("usbfs: set interface: %w", usbfs.EINVAL)
	}
	d.alt = alt
	d.event(fmt.Sprint("alt ", alt))
	// usbfs kills the URBs in flight on the interface first.
	for len(d.flight) > 0 {
		d.complete(0, usbfs.ErrDiscarded, nil)
	}
	return nil
}

func (b *fakeBus) Speed() (usbfs.Speed, error) {
	b.d.mu.Lock()
	defer b.d.mu.Unlock()
	return b.d.speed, b.d.speedErr
}

func (b *fakeBus) Close() error {
	d := b.d
	d.mu.Lock()
	defer d.mu.Unlock()
	b.closed = true
	for i := 0; i < len(d.flight); {
		if d.flight[i].bus == b {
			d.complete(i, usbfs.ErrDiscarded, nil)
			continue
		}
		i++
	}
	return nil
}

// play completes the first n URBs of samples in flight, as the DAC plays
// them, and reports how many it did.
func (d *fakeDAC) play(n int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	done := 0
	for i := 0; i < len(d.flight) && done < n; {
		if d.flight[i].t.Endpoint&0x80 == 0 {
			t := d.flight[i].t
			d.complete(i, nil, nil)
			if d.lossy != nil && d.lossy(d.played) {
				for j := range t.Packets {
					t.Packets[j].Actual, t.Packets[j].Status = 0, usbfs.EXDEV
				}
			} else if d.volume != nil {
				d.volume.hear(t, d.volumeChannel())
			}
			d.played++
			done++
			continue
		}
		i++
	}
	return done
}

// feed completes the first URB of feedback in flight with value in each
// packet, and reports whether there was one.
func (d *fakeDAC) feed(value []byte) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	i := slices.IndexFunc(d.flight, func(f flying) bool { return f.t.Endpoint&0x80 != 0 })
	if i < 0 {
		return false
	}
	d.fed++
	d.complete(i, nil, value)
	return true
}

// unplug unplugs the DAC: the URBs in flight end with ErrGone.
func (d *fakeDAC) unplug() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gone = true
	for len(d.flight) > 0 {
		d.complete(0, usbfs.ErrGone, nil)
	}
}

// plugIn plugs the DAC in again, at another path, allowed or not.
func (d *fakeDAC) plugIn(path string, allowed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gone, d.alt = false, 0
	d.info.path, d.info.allowed = path, allowed
}

// playing has d play a URB of samples each millisecond, and answer the
// URBs of feedback with value, where set, until stop closes.
func (d *fakeDAC) playing(stop chan struct{}, value []byte) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(time.Millisecond):
			d.play(1)
			if value != nil {
				d.feed(value)
			}
		}
	}
}

// counts returns how many times the user was asked, and the DAC opened
// and closed.
func (d *fakeDAC) counts() (asks, opens, closes int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.asks, d.opens, d.closes
}

// now returns the DAC as the USB host lists it now.
func (d *fakeDAC) now() dacInfo {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.info
}

// feedbackIn returns how many URBs of feedback are in flight, and how many
// came back and aren't reaped yet. Under mu.
func (d *fakeDAC) feedbackIn() (flight, done int) {
	for _, f := range d.flight {
		if f.t.Endpoint&0x80 != 0 {
			flight++
		}
	}
	for _, f := range d.done {
		if f.t.Endpoint&0x80 != 0 {
			done++
		}
	}
	return flight, done
}

// waitDAC waits until ok holds of d, under its lock, for 5 s at most.
func waitDAC(t *testing.T, d *fakeDAC, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	d.mu.Lock()
	defer d.mu.Unlock()
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("waited for %s", what)
		}
		d.mu.Unlock()
		time.Sleep(time.Millisecond)
		d.mu.Lock()
	}
}

// fastClock has the DAC's clock settle at once, for the test, and a DAC of
// Class 1 in its alt setting.
func fastClock(t *testing.T) {
	t.Helper()
	was, alt := clockSettle, altSettle
	clockSettle, altSettle = 0, 0
	t.Cleanup(func() { clockSettle, altSettle = was, alt })
}

var errNotAllowed = errors.Join(ErrUSBRefused, errors.New("USB_REFUSED"))

// dacKind is a kind of DAC the fake is: of USB Audio Class 2 at high speed,
// or of Class 1 at full speed, each with alt settings of 24 bits in 4
// bytes and 16 in 2, which hold 96 kHz. per is the packets of a
// millisecond: 8 at high speed, 1 at full speed. withCapture makes its
// descriptors with a capture interface of an endpoint of the attributes
// capture.
type dacKind struct {
	name         string
	version      int
	per          int
	alt24, alt16 altSpec
	descriptors  func(alts ...altSpec) []byte
	withCapture  func(capture byte, alts ...altSpec) []byte
}

var dacKinds = []dacKind{
	{name: "Class 2", version: 2, per: 8, alt24: alt24, alt16: alt16,
		descriptors: func(alts ...altSpec) []byte { return dacDescriptors(0x0200, alts...) },
		withCapture: func(capture byte, alts ...altSpec) []byte { return dacWithCapture(0x0200, capture, alts...) }},
	{name: "Class 1", version: 1, per: 1, alt24: v1alt24, alt16: v1alt16,
		descriptors: func(alts ...altSpec) []byte { return v1Descriptors(0x0110, alts...) },
		withCapture: func(capture byte, alts ...altSpec) []byte { return v1WithCapture(0x0110, capture, alts...) }},
}

// newDAC returns a fake DAC of k, of the alt settings alts.
func (k dacKind) newDAC(alts ...altSpec) *fakeDAC { return newFakeDAC(k.descriptors(alts...)) }

// eachKind runs test, as a subtest, for a fake DAC of each kind: what the
// driver does, it does for each USB Audio Class it plays.
func eachKind(t *testing.T, test func(t *testing.T, k dacKind)) {
	t.Helper()
	for _, k := range dacKinds {
		t.Run(k.name, func(t *testing.T) { test(t, k) })
	}
}
