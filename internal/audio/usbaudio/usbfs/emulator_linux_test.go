//go:build linux && (amd64 || arm64 || arm)

package usbfs

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// The emulator's test drives a USB audio DAC through this package, as
// MixMusic's driver will on Android (#1209): QEMU's usb-audio in Android's
// emulator, a USB Audio Class 1 DAC at full speed, 48 kHz, 16 bits,
// stereo, synchronous. It runs as root over adb, as
// .github/scripts/usb-dac-drive.sh runs it in CI (usb-dac-emulator.yml),
// with MIXMUSIC_USB_DAC set to the DAC's node, as /dev/bus/usb/001/002.
// Without it the test skips, so go test never touches a device. Apps
// can't see the DAC there, as the emulator's images have no USB host
// feature, so the test takes the DAC's interfaces as Android's
// UsbDeviceConnection would hand them to the app.
//
// What it finds it logs in lines of "result: name = value", which the
// script puts in the job's summary. It fails where the package can't do
// what the driver needs, not on numbers. Each subtest that claims the DAC
// gives it back in its cleanup, streaming interface first, so one that
// fails leaves the next a DAC that the kernel's driver holds.
const (
	// emuDACEnv names the DAC's node; emuHoldEnv has the test binary hold
	// the DAC until it is killed, as the kill subtest runs it, and
	// emuHolding is what it writes once the DAC plays.
	emuDACEnv  = "MIXMUSIC_USB_DAC"
	emuHoldEnv = "MIXMUSIC_USB_DAC_HOLD"
	emuHolding = "usb-dac-holding"

	// emuRate is the rate the test plays at, QEMU's only one.
	emuRate = 48000
	// emuPlayTime is how long the play subtest plays silence, and
	// emuHoldTime the most the held binary plays before it gives the DAC
	// back itself.
	emuPlayTime = 3 * time.Second
	emuHoldTime = time.Minute
	// emuURBs are the transfers in flight, of emuPackets packets each.
	emuURBs    = 8
	emuPackets = 8
	// emuRebindTime is how long a check waits for ALSA's card to come
	// back once the kernel's driver may bind the DAC again, or to go once
	// it is claimed: the bind is in the ioctl, but its files may come
	// after.
	emuRebindTime = 5 * time.Second
	// emuRounds are the giveback subtest's rounds of each order: one, as
	// every run so far answered alike.
	emuRounds = 1
)

// emuTiny is the Config of a Device that sends no transfer.
var emuTiny = Config{URBs: 1, Packets: 1, Bytes: 1}

// usbdevfsIoctl is struct usbdevfs_ioctl of
// include/uapi/linux/usbdevice_fs.h: an ioctl for the kernel's driver of
// the interface ifno, which USBDEVFS_IOCTL passes on. The package makes
// none, as Kotlin's UsbDeviceConnection detaches and reattaches drivers on
// Android: the test makes them as Android does.
type usbdevfsIoctl struct {
	ifno int32
	code int32
	data uintptr
}

const (
	// opIoctl is USBDEVFS_IOCTL: _IOWR('U', 18, struct usbdevfs_ioctl),
	// 0xc0105512 with pointers of 8 bytes and 0xc00c5512 with 4.
	opIoctl = iocRead | iocWrite | unsafe.Sizeof(usbdevfsIoctl{})<<iocSize | iocUSB | 18
	// opDisconnect is USBDEVFS_DISCONNECT, _IO('U', 22): unbind the
	// interface's kernel driver.
	opDisconnect = iocUSB | 22
	// opConnect is USBDEVFS_CONNECT, _IO('U', 23): have the kernel's
	// drivers bind the interface, where none has it.
	opConnect = iocUSB | 23
	// opGetDriver is USBDEVFS_GETDRIVER, _IOW('U', 8, struct
	// usbdevfs_getdriver), 0x41045508: the name of the kernel's driver of
	// an interface, or ENODATA where none has it. An app can make it on
	// its own node, where sysfs and /proc/asound are closed to it.
	opGetDriver = iocWrite | unsafe.Sizeof(usbdevfsGetDriver{})<<iocSize | iocUSB | 8
)

// usbdevfsGetDriver is struct usbdevfs_getdriver: an interface, and the
// name of its driver, USBDEVFS_MAXDRIVERNAME (255) letters and a NUL.
type usbdevfsGetDriver struct {
	iface  uint32
	driver [256]byte
}

// getDriver tells the kernel's driver of the interface iface of the device
// fd, as USBDEVFS_GETDRIVER answers: its name, "none" for ENODATA, or the
// errno.
func getDriver(fd, iface int) string {
	g := usbdevfsGetDriver{iface: uint32(iface)}
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), opGetDriver, uintptr(unsafe.Pointer(&g)))
	switch {
	case e == syscall.ENODATA:
		return "none"
	case e != 0:
		return fmt.Sprintf("%v (errno %d)", e, int(e))
	}
	if i := bytes.IndexByte(g.driver[:], 0); i >= 0 {
		return string(g.driver[:i])
	}
	return string(g.driver[:])
}

// TestEmulatorIoctls checks the numbers of the ioctls that the emulator's
// test makes itself against those of the header's macros.
func TestEmulatorIoctls(t *testing.T) {
	want := uintptr(0xc0105512)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 0xc00c5512
	}
	if opIoctl != want || opDisconnect != 0x5516 || opConnect != 0x5517 || opGetDriver != 0x41045508 {
		t.Errorf("USBDEVFS_IOCTL %#x, DISCONNECT %#x, CONNECT %#x, GETDRIVER %#x; want %#x, 0x5516, 0x5517, 0x41045508",
			uintptr(opIoctl), opDisconnect, opConnect, uintptr(opGetDriver), want)
	}
}

// driverIoctl makes usbfs's ioctl code on the interface iface of the
// device fd, through USBDEVFS_IOCTL, as Android's libusbhost does to
// detach and reattach a kernel driver: what it returns, and its errno.
func driverIoctl(fd, iface int, code uintptr) (int, syscall.Errno) {
	c := usbdevfsIoctl{ifno: int32(iface), code: int32(code)}
	r, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), opIoctl, uintptr(unsafe.Pointer(&c)))
	return int(r), e
}

// connected tells what USBDEVFS_CONNECT answered: the kernel's
// device_attach, 1 where a driver bound the interface and 0 where none
// did, or an errno, EBUSY where one had it already.
func connected(r int, e syscall.Errno) string {
	switch {
	case e != 0:
		return fmt.Sprintf("%v (errno %d)", e, int(e))
	case r == 1:
		return "1, bound"
	case r == 0:
		return "0, no driver"
	}
	return strconv.Itoa(r)
}

// emuResult logs a finding: a line the drive script puts in the job's
// summary, in the table of the subtest.
func emuResult(t *testing.T, name, format string, args ...any) {
	t.Helper()
	t.Logf("result: %s = %s", name, fmt.Sprintf(format, args...))
}

// emuDAC is the DAC, as its descriptors and sysfs tell it.
type emuDAC struct {
	node string
	// sys is its directory in sysfs, as /sys/bus/usb/devices/1-1: "" where
	// none has the node's bus and device numbers.
	sys     string
	product string
	config  int
	fn      usbaudio.Function
	stream  usbaudio.Stream
	alt     usbaudio.Alt
	speed   usbaudio.Speed
}

// readDAC reads the DAC at node: its descriptors, as usbfs gives them from
// the node, its speed, and the alt setting of its first stream that plays
// 16 bits in stereo at 48 kHz. With report, it logs what it found.
func readDAC(t *testing.T, node string, report bool) *emuDAC {
	t.Helper()
	log := func(name, format string, args ...any) {
		t.Helper()
		if report {
			emuResult(t, name, format, args...)
		}
	}
	raw, err := os.ReadFile(node)
	if err != nil {
		t.Fatalf("descriptors of %s: %v", node, err)
	}
	dev, err := usbaudio.Parse(raw)
	if err != nil {
		t.Fatalf("usbaudio.Parse of %d bytes: %v", len(raw), err)
	}
	dac := &emuDAC{node: node, sys: sysfsOf(node)}
	dac.product = readText(dac.sys, "product")
	log("device", "%04x:%04x, USB %x.%02x, %q, %s, %d bytes of descriptors, %d configurations",
		dev.Vendor, dev.Product, dev.USB>>8, dev.USB&0xff, dac.product, orNone(dac.sys), len(raw), len(dev.Configs))
	found := false
	for _, c := range dev.Configs {
		for _, f := range c.Functions {
			log(fmt.Sprintf("function of interface %d", f.Interface), "UAC%d, %d streams, %d feature units, configuration %d",
				int(f.Version), len(f.Streams), len(f.Features), c.Value)
			if ps := f.Playback(); !found && len(ps) > 0 {
				dac.config, dac.fn, dac.stream, found = c.Value, f, ps[0], true
			}
		}
	}
	if !found {
		t.Fatal("no function that plays")
	}
	for _, a := range dac.stream.Alts {
		e := a.Endpoint
		log(fmt.Sprintf("interface %d alt %d", dac.stream.Interface, a.Setting),
			"%v, %d channels, %d of %d bits, rates %s, endpoint 0x%02x %s, %d bytes a packet, bInterval %d, rate control %v",
			a.Sample(), a.Channels, a.Bits, 8*a.Subslot, rates(a.Rates), e.Address, syncName(e.Sync()), e.MaxPacket, e.Interval, a.RateControl)
	}
	var how string
	dac.speed, how = speedOf(t, dac)
	log("speed", "%v, from %s", Speed(dac.speed), how)
	a, ok := dac.stream.AltFor(usbaudio.Int16, 2, emuRate, nil, dac.speed)
	if !ok {
		t.Fatalf("AltFor: no alt setting of interface %d plays 16 bits in stereo at %d Hz at %v", dac.stream.Interface, emuRate, Speed(dac.speed))
	}
	dac.alt = a
	frames := usbaudio.NewPackets(emuRate, a, dac.speed).Next()
	log("AltFor 16 bits stereo 48 kHz", "alt %d at %v, %d frames (%d bytes) a packet", a.Setting, Speed(dac.speed), frames, frames*a.FrameBytes())
	return dac
}

// speedOf returns the DAC's speed: usbfs's, through Device.Speed, or,
// before Linux 4.13, where it has none, sysfs's, in Mbit/s.
func speedOf(t *testing.T, dac *emuDAC) (usbaudio.Speed, string) {
	t.Helper()
	fd, err := syscall.Open(dac.node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open %s: %v", dac.node, err)
	}
	defer syscall.Close(fd)
	d, err := Open(fd, emuTiny)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	s, err := d.Speed()
	if err == nil {
		return usbaudio.Speed(s), "Device.Speed"
	}
	switch mbits := readText(dac.sys, "speed"); mbits {
	case "12":
		return usbaudio.FullSpeed, fmt.Sprintf("sysfs's %s Mbit/s, as Device.Speed: %v", mbits, err)
	case "480":
		return usbaudio.HighSpeed, fmt.Sprintf("sysfs's %s Mbit/s, as Device.Speed: %v", mbits, err)
	default:
		t.Fatalf("Device.Speed: %v, and sysfs's speed is %q", err, mbits)
	}
	return 0, ""
}

// sysfsOf returns the directory in sysfs of the USB device whose node is
// node, /dev/bus/usb/<bus>/<device>: "" for none.
func sysfsOf(node string) string {
	bus, err := strconv.Atoi(filepath.Base(filepath.Dir(node)))
	if err != nil {
		return ""
	}
	devnum, err := strconv.Atoi(filepath.Base(node))
	if err != nil {
		return ""
	}
	dirs, _ := filepath.Glob("/sys/bus/usb/devices/*")
	for _, d := range dirs {
		if readText(d, "busnum") == strconv.Itoa(bus) && readText(d, "devnum") == strconv.Itoa(devnum) {
			return d
		}
	}
	return ""
}

// readText returns the file name of the directory dir, trimmed: "" for
// none.
func readText(dir, name string) string {
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// driver returns the kernel driver bound to the DAC's interface iface, as
// sysfs tells it: usbfs where a program claimed it, "none" for none.
func (dac *emuDAC) driver(iface int) string {
	if dac.sys == "" {
		return "?"
	}
	l, err := os.Readlink(filepath.Join(dac.sys, fmt.Sprintf("%s:%d.%d", filepath.Base(dac.sys), dac.config, iface), "driver"))
	if err != nil {
		return "none"
	}
	return filepath.Base(l)
}

// drivers returns the drivers of the DAC's AudioControl and streaming
// interfaces.
func (dac *emuDAC) drivers() string {
	return fmt.Sprintf("%d %s, %d %s", dac.fn.Interface, dac.driver(dac.fn.Interface), dac.stream.Interface, dac.driver(dac.stream.Interface))
}

// streamingFirst and controlFirst are the orders the DAC's interfaces go
// back to the kernel in.
func (dac *emuDAC) streamingFirst() []int { return []int{dac.stream.Interface, dac.fn.Interface} }
func (dac *emuDAC) controlFirst() []int   { return []int{dac.fn.Interface, dac.stream.Interface} }

// playConfig is the Config of a Device that plays: emuURBs transfers of
// emuPackets packets, as many bytes as the endpoint takes.
func (dac *emuDAC) playConfig() Config {
	return Config{URBs: emuURBs, Packets: emuPackets, Bytes: emuPackets * dac.alt.Endpoint.Bytes(dac.speed)}
}

// alsa is the DAC's ALSA card, as /proc/asound lists it: n is -1 for
// none, and pcm tells whether it has its playback PCM, pcmC<n>D0p in
// sysfs. Android's kernels leave the PCMs out of /proc/asound (no
// CONFIG_SND_VERBOSE_PROCFS): its card0/pcm0p is missing even as the
// kernel's driver plays.
type alsa struct {
	n   int
	pcm bool
}

func (c alsa) back() bool { return c.n >= 0 && c.pcm }

func (c alsa) String() string {
	switch {
	case c.n < 0:
		return "no card"
	case c.pcm:
		return fmt.Sprintf("card %d with pcmC%dD0p", c.n, c.n)
	}
	return fmt.Sprintf("card %d without pcmC%dD0p", c.n, c.n)
}

// cardLine is the first line of a card of snd-usb-audio in
// /proc/asound/cards: its number, its ID, its driver and its name, as
// " 1 [Audio          ]: USB-Audio - QEMU USB Audio".
var cardLine = regexp.MustCompile(`^\s*(\d+)\s+\[[^\]]*\]:\s+USB-Audio - (.*)$`)

// card returns the DAC's card: the USB-Audio card of its product's name,
// or the first USB-Audio card where none has it.
func (dac *emuDAC) card() alsa {
	b, _ := os.ReadFile("/proc/asound/cards")
	c := alsa{n: -1}
	for _, l := range strings.Split(string(b), "\n") {
		m := cardLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		name := strings.TrimSpace(m[2])
		if c.n < 0 || name == dac.product {
			c.n = n
		}
		if name == dac.product {
			break
		}
	}
	if c.n >= 0 {
		_, err := os.Stat(fmt.Sprintf("/sys/class/sound/pcmC%dD0p", c.n))
		c.pcm = err == nil
	}
	return c
}

// waitCard polls /proc/asound until the DAC's card is there with its
// playback PCM, or, for !back, until it is gone: emuRebindTime at most. It
// returns what it found last, and when.
func (dac *emuDAC) waitCard(back bool) (alsa, time.Duration) {
	start := time.Now()
	for {
		c := dac.card()
		if back && c.back() || !back && c.n < 0 || time.Since(start) >= emuRebindTime {
			return c, time.Since(start).Round(time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// held is the DAC opened through usbfs, with its AudioControl and
// streaming interfaces claimed, as MixMusic's driver gets it on Android.
type held struct {
	dac *emuDAC
	fd  int
	d   *Device
	// ifaces are the interfaces claimed and not released yet, detached
	// those whose kernel driver the claim unbound.
	ifaces, detached []int
	// done is set once giveBack has run.
	done bool
}

// claim opens the DAC's node, with c's URBs, and claims its AudioControl
// interface, then its streaming one, as Android's
// UsbDeviceConnection.claimInterface does with force: a claim, and where
// a kernel driver holds the interface (EBUSY), USBDEVFS_DISCONNECT and a
// claim again. On an error it gives back what it claimed.
func (dac *emuDAC) claim(t *testing.T, c Config) (*held, error) {
	t.Helper()
	fd, err := syscall.Open(dac.node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dac.node, err)
	}
	d, err := Open(fd, c)
	if err != nil {
		syscall.Close(fd)
		return nil, err
	}
	h := &held{dac: dac, fd: fd, d: d}
	for _, iface := range []int{dac.fn.Interface, dac.stream.Interface} {
		err := d.Claim(iface)
		if errors.Is(err, EBUSY) {
			drv := dac.driver(iface)
			if _, e := driverIoctl(fd, iface, opDisconnect); e != 0 {
				h.giveBack(t, dac.streamingFirst())
				return nil, fmt.Errorf("detach %s from interface %d: %w", drv, iface, e)
			}
			h.detached = append(h.detached, iface)
			err = d.Claim(iface)
		}
		if err != nil {
			h.giveBack(t, dac.streamingFirst())
			return nil, fmt.Errorf("claim interface %d: %w", iface, err)
		}
		h.ifaces = append(h.ifaces, iface)
	}
	return h, nil
}

// take claims the DAC, or fails t. Its cleanup gives the DAC back,
// streaming interface first, unless the test did.
func (dac *emuDAC) take(t *testing.T, c Config) *held {
	t.Helper()
	h, err := dac.claim(t, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !h.done {
			t.Logf("given back in cleanup: %s", h.giveBack(t, dac.streamingFirst()))
		}
	})
	return h
}

// giveBack releases the interfaces of order, each in turn, and has the
// kernel's drivers bind it again with USBDEVFS_CONNECT, as Android's
// UsbDeviceConnection.releaseInterface does; then it asks the kernel which
// driver has each interface (USBDEVFS_GETDRIVER, as an app can), and
// closes the Device and the node. It returns what each step answered.
func (h *held) giveBack(t *testing.T, order []int) string {
	t.Helper()
	h.done = true
	var steps []string
	for _, iface := range order {
		if i := slices.Index(h.ifaces, iface); i >= 0 {
			h.ifaces = slices.Delete(h.ifaces, i, i+1)
			if err := h.d.Release(iface); err != nil {
				steps = append(steps, fmt.Sprintf("release %d: %v", iface, err))
				t.Errorf("release interface %d: %v", iface, err)
			}
		}
		r, e := driverIoctl(h.fd, iface, opConnect)
		steps = append(steps, fmt.Sprintf("connect %d: %s", iface, connected(r, e)))
	}
	steps = append(steps, fmt.Sprintf("getdriver %d: %s, %d: %s",
		h.dac.fn.Interface, getDriver(h.fd, h.dac.fn.Interface), h.dac.stream.Interface, getDriver(h.fd, h.dac.stream.Interface)))
	if err := h.d.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := syscall.Close(h.fd); err != nil {
		t.Errorf("close %s: %v", h.dac.node, err)
	}
	return strings.Join(steps, "; ")
}

// emuControl makes usbaudio's control requests through d, each within a
// second.
func emuControl(d *Device) usbaudio.Control {
	return func(s usbaudio.Setup, data []byte) ([]byte, error) {
		if s.RequestType&0x80 == 0 {
			_, err := d.Control(s.RequestType, s.Request, s.Value, s.Index, data, time.Second)
			return nil, err
		}
		b := make([]byte, s.Length)
		n, err := d.Control(s.RequestType, s.Request, s.Value, s.Index, b, time.Second)
		return b[:n], err
	}
}

// playStats are what a stream of silence did.
type playStats struct {
	// transfers came back; their packets went whole, short or failed.
	transfers, whole, short, failed int
	// late are the transfers that came back more than half their own
	// length after they were due: a length after the transfer before came
	// back, or after their own submit where that was later. The first,
	// which waits for the bus to start, isn't counted: first is when it
	// came back. maxGap is the longest wait of the others.
	late          int
	first, maxGap time.Duration
	// length is a transfer's, and elapsed the time from the first submit
	// to the last transfer back.
	length, elapsed time.Duration
	// errs counts the transfers' errors and the packets' statuses.
	errs map[string]int
	// stalled is set where no transfer came back for a second and the
	// watchdog took them back; err is what stopped the stream early.
	stalled bool
	err     error
}

// play plays silence to the DAC, whose alt setting is set, for length:
// emuURBs transfers of emuPackets packets in flight, each submitted again
// as soon as it is back, the packets paced by usbaudio.Packets, as
// MixMusic's stream will play. started, if not nil, is called once the
// first transfer is back. A watchdog takes every transfer back while none
// comes back for a second, so a DAC that stops never hangs the test.
func play(d *Device, dac *emuDAC, length time.Duration, started func()) playStats {
	a := dac.alt
	pace := usbaudio.NewPackets(emuRate, a, dac.speed)
	frame := time.Millisecond
	if dac.speed == usbaudio.HighSpeed {
		frame = 125 * time.Microsecond
	}
	st := playStats{length: time.Duration(emuPackets*a.Endpoint.Period()) * frame, errs: map[string]int{}}
	trs := make([]*Transfer, emuURBs)
	for i := range trs {
		trs[i] = &Transfer{Endpoint: a.Endpoint.Address, Data: make([]byte, dac.playConfig().Bytes)}
	}

	var last atomic.Int64
	var stalled atomic.Bool
	stop := make(chan struct{})
	defer close(stop)
	last.Store(time.Now().UnixNano())
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			if time.Since(time.Unix(0, last.Load())) > time.Second {
				stalled.Store(true)
				for _, tr := range trs {
					_ = d.Discard(tr)
				}
			}
		}
	}()

	submitted := make(map[*Transfer]time.Time, len(trs))
	submit := func(tr *Transfer) bool {
		tr.Packets = tr.Packets[:0]
		for range emuPackets {
			tr.Packets = append(tr.Packets, Packet{Length: pace.Next() * a.FrameBytes()})
		}
		if err := d.Submit(tr); err != nil {
			st.err = fmt.Errorf("submit: %w", err)
			return false
		}
		submitted[tr] = time.Now()
		return true
	}
	start := time.Now()
	for _, tr := range trs {
		if !submit(tr) {
			break
		}
	}
	prev := start
	for {
		tr, err := d.Reap()
		if errors.Is(err, ErrIdle) {
			break
		}
		if err != nil {
			if st.err == nil {
				st.err = fmt.Errorf("reap: %w", err)
			}
			break
		}
		now := time.Now()
		last.Store(now.UnixNano())
		st.transfers++
		if tr.Err != nil {
			st.errs[tr.Err.Error()]++
		}
		for _, p := range tr.Packets {
			switch {
			case p.Status != 0:
				st.failed++
				st.errs[p.Status.Error()]++
			case tr.Err != nil:
				st.failed++
			case p.Actual < p.Length:
				st.short++
			default:
				st.whole++
			}
		}
		due := prev
		if s := submitted[tr]; s.After(due) {
			due = s
		}
		if st.transfers == 1 {
			st.first = now.Sub(start)
			if started != nil {
				started()
			}
		} else {
			wait := now.Sub(due)
			st.maxGap = max(st.maxGap, wait)
			if wait > st.length+st.length/2 {
				st.late++
			}
		}
		prev = now
		if !stalled.Load() && st.err == nil && now.Sub(start) < length {
			submit(tr)
		}
	}
	st.elapsed = prev.Sub(start)
	st.stalled = stalled.Load()
	return st
}

// TestEmulatorDAC drives the DAC that MIXMUSIC_USB_DAC names, in Android's
// emulator: see the comment at the top of this file.
func TestEmulatorDAC(t *testing.T) {
	node := os.Getenv(emuDACEnv)
	if node == "" {
		t.Skipf("%s isn't set: it names the node of the DAC to drive, as usb-dac-drive.sh sets it in Android's emulator", emuDACEnv)
	}
	var dac *emuDAC
	need := func(t *testing.T) {
		t.Helper()
		if dac == nil {
			t.Skip("the descriptors subtest found no alt setting to play")
		}
	}

	// The descriptors, read from the node, and the alt setting that plays.
	t.Run("descriptors", func(t *testing.T) {
		got := readDAC(t, node, true)
		emuResult(t, "as found", "%v; drivers %s", got.card(), got.drivers())
		if got.alt.Setting != 1 || got.speed != usbaudio.FullSpeed {
			t.Errorf("alt setting %d at %v; want QEMU's 1, at full speed", got.alt.Setting, Speed(got.speed))
		}
		dac = got
	})

	// Silence, for emuPlayTime, as the stream will send it.
	t.Run("play", func(t *testing.T) {
		need(t)
		h := dac.take(t, dac.playConfig())
		emuResult(t, "claimed", "interfaces %v, the kernel's driver detached from %v; %v; drivers %s", h.ifaces, h.detached, dac.card(), dac.drivers())
		if err := h.d.SetInterface(dac.stream.Interface, dac.alt.Setting); err != nil {
			t.Fatalf("SetInterface(%d, %d): %v", dac.stream.Interface, dac.alt.Setting, err)
		}
		if dac.alt.RateControl {
			do := emuControl(h.d)
			s, data := usbaudio.SetEndpointRate(dac.alt.Endpoint.Address, emuRate)
			_, setErr := do(s, data)
			b, err := do(usbaudio.EndpointRate(dac.alt.Endpoint.Address), nil)
			rate, parseErr := usbaudio.ParseRate(b)
			emuResult(t, "rate", "set %d Hz: %s; reads %d Hz: %s", emuRate, okOr(setErr), rate, okOr(errors.Join(err, parseErr)))
		}
		st := play(h.d, dac, emuPlayTime, nil)
		done := st.whole + st.short
		emuResult(t, "transfers", "%d back, of %d packets (%v) each, %d in flight; the first back after %v",
			st.transfers, emuPackets, st.length, emuURBs, st.first.Round(time.Microsecond))
		emuResult(t, "packets", "%d completed (%d of them short), %d failed", done, st.short, st.failed)
		if st.elapsed > 0 {
			emuResult(t, "packets a second", "%.1f, over %v", float64(done)/st.elapsed.Seconds(), st.elapsed.Round(time.Millisecond))
		}
		emuResult(t, "late transfers", "%d of %d, the longest wait %v", st.late, max(st.transfers-1, 0), st.maxGap.Round(time.Microsecond))
		if len(st.errs) > 0 {
			emuResult(t, "errors", "%v", st.errs)
		}
		if st.stalled {
			emuResult(t, "stalled", "no transfer came back for a second: the watchdog took them back")
		}
		if st.err != nil {
			t.Errorf("the stream stopped: %v", st.err)
		}
		if err := h.d.SetInterface(dac.stream.Interface, 0); err != nil {
			t.Errorf("SetInterface(%d, 0): %v", dac.stream.Interface, err)
		}
		steps := h.giveBack(t, dac.streamingFirst())
		c, waited := dac.waitCard(true)
		emuResult(t, "given back", "%s; %v after %v; drivers %s", steps, c, waited, dac.drivers())
		if done == 0 {
			t.Error("no packet completed")
		}
	})

	// The DAC given back to the kernel's driver, in either order, several
	// times: streaming interface first, then AudioControl, as MixMusic's
	// driver will; and AudioControl first, which is thought to leave the
	// card without its playback PCM, as snd-usb-audio binds the
	// AudioControl interface and looks for the streaming one, still
	// claimed, at once.
	t.Run("giveback", func(t *testing.T) {
		need(t)
		emuResult(t, "before", "%v; drivers %s", dac.card(), dac.drivers())
		orders := []struct {
			name  string
			order []int
		}{
			{"streaming first", dac.streamingFirst()},
			{"AudioControl first", dac.controlFirst()},
		}
		back := make([]int, len(orders))
		for round := 1; round <= emuRounds; round++ {
			for i, o := range orders {
				h := dac.take(t, emuTiny)
				gone, goneAfter := dac.waitCard(false)
				detached := h.detached
				steps := h.giveBack(t, o.order)
				c, waited := dac.waitCard(true)
				emuResult(t, fmt.Sprintf("round %d, %s", round, o.name), "claimed, detached from %v: %v after %v; given back: %s; %v after %v; drivers %s",
					detached, gone, goneAfter, steps, c, waited, dac.drivers())
				if c.back() {
					back[i]++
				}
			}
		}
		// The last round gave the AudioControl interface back first: once
		// more streaming first, for the subtests after.
		h := dac.take(t, emuTiny)
		detached := h.detached
		steps := h.giveBack(t, dac.streamingFirst())
		c, waited := dac.waitCard(true)
		emuResult(t, "restored", "detached from %v; given back: %s; %v after %v; drivers %s", detached, steps, c, waited, dac.drivers())
		for i, o := range orders {
			emuResult(t, "playback back, "+o.name, "%d of %d rounds", back[i], emuRounds)
		}
		if back[0] != emuRounds || !c.back() {
			t.Errorf("given back streaming interface first, the playback PCM came back in %d rounds of %d, and after the last: %v", back[0], emuRounds, c)
		}
	})

	// The DAC's own volume (#1492): as found, its range, whether Try moves
	// it, a level set, read back and restored; then, once the kernel's
	// driver had the DAC again, the levels it left. It only reports.
	t.Run("volume", func(t *testing.T) {
		need(t)
		vs := dac.fn.Volumes(dac.alt)
		if len(vs) == 0 {
			emuResult(t, "volumes", "none on the way to an output")
			return
		}
		h := dac.take(t, emuTiny)
		do := emuControl(h.d)
		for _, v := range vs {
			name := fmt.Sprintf("unit %d", v.Unit)
			emuResult(t, name, "UAC%d, interface %d, channels %v, mutes %v", int(v.Version), v.Interface, v.Channels, v.Mutes)
			had, hadErr := v.Levels(do)
			emuResult(t, name+" levels as found", "%s", levels(had, hadErr))
			if len(v.Mutes) > 0 {
				m, err := v.Muted(do)
				emuResult(t, name+" muted as found", "%v: %s", m, okOr(err))
			}
			r, err := v.Range(do)
			if err != nil {
				emuResult(t, name+" range", "%v", err)
				continue
			}
			emuResult(t, name+" range", "%s", levelRange(r))
			emuResult(t, name+" Try", "%s", okOr(v.Try(do, r)))
			if hadErr != nil {
				continue
			}
			want := r.At(-20)
			setErr := v.SetLevel(do, want)
			got, err := v.Levels(do)
			restoreErr := v.SetLevels(do, had)
			after, afterErr := v.Levels(do)
			emuResult(t, name+" set", "%.2f dB: %s, reads %s; restored: %s, reads %s",
				want.DB(), okOr(setErr), levels(got, err), okOr(restoreErr), levels(after, afterErr))
		}
		steps := h.giveBack(t, dac.streamingFirst())
		c, waited := dac.waitCard(true)
		emuResult(t, "given back", "%s; %v after %v; drivers %s", steps, c, waited, dac.drivers())

		// What the kernel's driver, or Android, set the DAC's volume to,
		// once it had the DAC again.
		h = dac.take(t, emuTiny)
		do = emuControl(h.d)
		for _, v := range vs {
			name := fmt.Sprintf("unit %d", v.Unit)
			l, err := v.Levels(do)
			emuResult(t, name+" levels after the kernel had it", "%s", levels(l, err))
			if len(v.Mutes) > 0 {
				m, err := v.Muted(do)
				emuResult(t, name+" muted after the kernel had it", "%v: %s", m, okOr(err))
			}
		}
		steps = h.giveBack(t, dac.streamingFirst())
		c, waited = dac.waitCard(true)
		emuResult(t, "given back again", "%s; %v after %v; drivers %s", steps, c, waited, dac.drivers())
	})

	// A program that holds the DAC killed, as an app that crashes: the
	// kernel closes its node and releases the interfaces, but no driver is
	// thought to bind them again by itself. The DAC is given back after.
	t.Run("kill", func(t *testing.T) {
		need(t)
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-test.run=^TestEmulatorDACHold$", "-test.v")
		cmd.Env = append(os.Environ(), emuHoldEnv+"=1")
		out := newWatch(emuHolding)
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		exited := make(chan error, 1)
		go func() { exited <- cmd.Wait() }()
		ended, givenBack := false, false
		t.Cleanup(func() {
			if !ended {
				_ = cmd.Process.Kill()
				<-exited
			}
			if givenBack {
				return
			}
			h, err := dac.claim(t, emuTiny)
			if err != nil {
				t.Errorf("give the DAC back: %v", err)
				return
			}
			t.Logf("given back in cleanup: %s", h.giveBack(t, dac.streamingFirst()))
		})
		select {
		case <-out.seen:
		case err := <-exited:
			ended = true
			t.Fatalf("the held binary ended before it played: %v\n%s", err, out)
		case <-time.After(30 * time.Second):
			t.Fatalf("the held binary didn't play within 30 s:\n%s", out)
		}
		emuResult(t, "held by a child", "pid %d, playing; %v; drivers %s", cmd.Process.Pid, dac.card(), dac.drivers())
		if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		err = <-exited
		ended = true
		emuResult(t, "child", "%v", err)
		c, waited := dac.waitCard(true)
		emuResult(t, "after the kill", "%v after %v; drivers %s", c, waited, dac.drivers())

		givenBack = true
		h := dac.take(t, emuTiny)
		detached := h.detached
		steps := h.giveBack(t, dac.streamingFirst())
		c, waited = dac.waitCard(true)
		emuResult(t, "given back", "detached from %v; %s; %v after %v; drivers %s", detached, steps, c, waited, dac.drivers())
		if !c.back() {
			t.Errorf("given back after the kill: %v", c)
		}

		// The child set its volume to about -20 dB before it played: what
		// the DAC holds now, after the kill and the kernel's driver, and
		// then 0 dB again.
		if vs := dac.fn.Volumes(dac.alt); len(vs) > 0 {
			h := dac.take(t, emuTiny)
			do := emuControl(h.d)
			for _, v := range vs {
				name := fmt.Sprintf("unit %d", v.Unit)
				l, err := v.Levels(do)
				emuResult(t, name+" levels after the kill", "%s", levels(l, err))
				if r, err := v.Range(do); err == nil {
					emuResult(t, name+" back to 0 dB", "%s", okOr(v.SetLevel(do, r.At(0))))
				}
			}
			steps := h.giveBack(t, dac.streamingFirst())
			c, waited := dac.waitCard(true)
			emuResult(t, "given back again", "%s; %v after %v; drivers %s", steps, c, waited, dac.drivers())
		}
	})
}

// TestEmulatorDACHold is the program the kill subtest of TestEmulatorDAC
// kills: it claims the DAC, plays silence and writes emuHolding once a
// transfer is back, until it is killed, or for emuHoldTime at most, after
// which it gives the DAC back itself.
func TestEmulatorDACHold(t *testing.T) {
	node := os.Getenv(emuDACEnv)
	if node == "" || os.Getenv(emuHoldEnv) != "1" {
		t.Skipf("the kill subtest of TestEmulatorDAC runs it, with %s and %s set", emuDACEnv, emuHoldEnv)
	}
	dac := readDAC(t, node, false)
	h := dac.take(t, dac.playConfig())
	// About -20 dB, which the kill subtest reads back after the kill.
	do := emuControl(h.d)
	for _, v := range dac.fn.Volumes(dac.alt) {
		if r, err := v.Range(do); err == nil {
			t.Logf("unit %d set to %.2f dB: %s", v.Unit, r.At(-20).DB(), okOr(v.SetLevel(do, r.At(-20))))
		}
	}
	if err := h.d.SetInterface(dac.stream.Interface, dac.alt.Setting); err != nil {
		t.Fatal(err)
	}
	st := play(h.d, dac, emuHoldTime, func() { fmt.Println(emuHolding) })
	t.Logf("not killed: %d packets completed, %d failed, %v", st.whole+st.short, st.failed, st.err)
	if err := h.d.SetInterface(dac.stream.Interface, 0); err != nil {
		t.Error(err)
	}
}

// watch keeps what a program writes, and tells when it has written word.
type watch struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	word []byte
	seen chan struct{}
	once sync.Once
}

func newWatch(word string) *watch { return &watch{word: []byte(word), seen: make(chan struct{})} }

func (w *watch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if bytes.Contains(w.buf.Bytes(), w.word) {
		w.once.Do(func() { close(w.seen) })
	}
	return len(p), nil
}

func (w *watch) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// okOr returns "ok", or err's text.
func okOr(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

// orNone returns s, or "none" for "".
func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// rates returns a V1 alt setting's rates, in Hz.
func rates(rs []usbaudio.Range) string {
	var out []string
	for _, r := range rs {
		if r.Min == r.Max || r.Res == 0 {
			out = append(out, strconv.Itoa(int(r.Min)))
			continue
		}
		out = append(out, fmt.Sprintf("%d to %d in steps of %d", r.Min, r.Max, r.Res))
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// syncName returns the name of an endpoint's sync type.
func syncName(s usbaudio.Sync) string {
	switch s {
	case usbaudio.Async:
		return "asynchronous"
	case usbaudio.Adaptive:
		return "adaptive"
	case usbaudio.Synchronous:
		return "synchronous"
	}
	return "of no sync"
}

// levels returns a volume's levels, in dB, or err.
func levels(ls []usbaudio.Level, err error) string {
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, l := range ls {
		if l == usbaudio.Silence {
			out = append(out, "silence")
			continue
		}
		out = append(out, fmt.Sprintf("%.2f dB", l.DB()))
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// levelRange returns a volume's range, in dB.
func levelRange(r usbaudio.LevelRange) string {
	var out []string
	for _, s := range r {
		out = append(out, fmt.Sprintf("%.2f to %.2f dB in steps of %.2f dB", s.Min.DB(), s.Max.DB(), float64(s.Res)/256))
	}
	return strings.Join(out, ", ")
}
