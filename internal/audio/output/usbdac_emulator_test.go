//go:build android && amd64

package output

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// The emulator's test of MixMusic's own driver of USB DACs (#1209): it
// plays to the DAC QEMU gives Android's emulator, a USB Audio Class 1 DAC
// at full speed, 48 kHz, 16 bits, stereo, synchronous, through readHold
// and playDAC, as a phone's stream does, then gives the DAC back to the
// kernel's driver as dacHolder's letGoHeld does. It runs as root over adb
// in CI (.github/workflows/usb-dac-emulator.yml, which builds it for
// android/amd64 with the NDK, and .github/scripts/usb-dac-drive.sh), with
// MIXMUSIC_USB_DAC set to the DAC's node, as /dev/bus/usb/001/002.
// Without it the test skips, so go test never touches a device. Apps
// can't see the DAC there, as the emulator's images have no USB host
// feature, so the test opens the node and claims the DAC's audio
// interfaces itself, as Android's UsbDeviceConnection does for the app:
// emuLink stands where output_phone.go's phoneDAC does on a phone.
//
// What it finds it logs in lines of "result: name = value", which the
// script puts in the job's summary.
const (
	// emuDriverRate and emuDriverBits are what the test plays: QEMU's
	// only rate, in 16 bits.
	emuDriverRate = 48000
	emuDriverBits = 16
	// emuDriverPlay is how long it writes to the stream, and
	// emuDriverWell how long the URBs must have got through by then.
	emuDriverPlay = 1500 * time.Millisecond
	emuDriverWell = time.Second
	// emuDriverRebind is how long it waits for the kernel's driver to
	// have each interface again, once the DAC is given back.
	emuDriverRebind = 5 * time.Second
)

// The ioctls of usbfs the test makes itself, as Android's libusbhost
// makes them for UsbDeviceConnection (include/uapi/linux/usbdevice_fs.h,
// on 64 bits).
const (
	// usbdevfsClaim is USBDEVFS_CLAIMINTERFACE, _IOR('U', 15, unsigned
	// int), and usbdevfsRelease USBDEVFS_RELEASEINTERFACE, _IOR('U', 16,
	// unsigned int).
	usbdevfsClaim   = 0x8004550f
	usbdevfsRelease = 0x80045510
	// usbdevfsIoctl is USBDEVFS_IOCTL, _IOWR('U', 18, struct
	// usbdevfs_ioctl): an ioctl for the kernel's driver of an interface,
	// usbdevfsDisconnect (USBDEVFS_DISCONNECT, _IO('U', 22)), which unbinds
	// it, or usbdevfsConnect (USBDEVFS_CONNECT, _IO('U', 23)), which has
	// the kernel's drivers bind the interface.
	usbdevfsIoctl      = 0xc0105512
	usbdevfsDisconnect = 0x5516
	usbdevfsConnect    = 0x5517
	// usbdevfsGetDriver is USBDEVFS_GETDRIVER, _IOW('U', 8, struct
	// usbdevfs_getdriver): the name of the kernel's driver of an
	// interface, or ENODATA where none has it.
	usbdevfsGetDriver = 0x41045508
)

// emuIoctl is struct usbdevfs_ioctl.
type emuIoctl struct {
	ifno, code int32
	data       uintptr
}

// emuGetDriver is struct usbdevfs_getdriver.
type emuGetDriver struct {
	iface  uint32
	driver [256]byte
}

// TestEmulatorIoctlSizes checks that the structs the ioctls pass are as
// long as the numbers of the ioctls say.
func TestEmulatorIoctlSizes(t *testing.T) {
	if s := unsafe.Sizeof(emuIoctl{}); usbdevfsIoctl>>16&0x3fff != s {
		t.Errorf("struct usbdevfs_ioctl is %d bytes, USBDEVFS_IOCTL says %d", s, usbdevfsIoctl>>16&0x3fff)
	}
	if s := unsafe.Sizeof(emuGetDriver{}); usbdevfsGetDriver>>16&0x3fff != s {
		t.Errorf("struct usbdevfs_getdriver is %d bytes, USBDEVFS_GETDRIVER says %d", s, usbdevfsGetDriver>>16&0x3fff)
	}
}

// emuIoctlOf makes the ioctl op on fd with arg: its errno.
func emuIoctlOf(fd int, op uintptr, arg unsafe.Pointer) syscall.Errno {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), op, uintptr(arg))
	return e
}

// emuDriverOf is the kernel's driver of the interface iface of the device
// fd: its name, "none" where none has it, or the errno.
func emuDriverOf(fd, iface int) string {
	g := emuGetDriver{iface: uint32(iface)}
	switch e := emuIoctlOf(fd, usbdevfsGetDriver, unsafe.Pointer(&g)); e {
	case 0:
	case syscall.ENODATA:
		return "none"
	default:
		return fmt.Sprintf("%v (errno %d)", e, int(e))
	}
	if i := bytes.IndexByte(g.driver[:], 0); i >= 0 {
		return string(g.driver[:i])
	}
	return string(g.driver[:])
}

// emuLink is the DAC the test opened, its audio interfaces claimed, as
// UsbDeviceConnection claims them with force: the kernel's driver
// unbound, then the interface claimed.
type emuLink struct {
	fd int
	// ifaces are its audio interfaces, streaming ones first and
	// AudioControl last, as Close gives them back.
	ifaces []int
	closed bool
}

// emuOpen opens the DAC's node and claims its audio interfaces.
func emuOpen(t *testing.T, node string) *emuLink {
	t.Helper()
	fd, err := syscall.Open(node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open %s: %v", node, err)
	}
	raw, err := readDescriptors(fd)
	if err != nil {
		syscall.Close(fd)
		t.Fatal(err)
	}
	dev, err := usbaudio.Parse(raw)
	if err != nil || len(dev.Configs) == 0 {
		syscall.Close(fd)
		t.Fatalf("the DAC's descriptors: %v", err)
	}
	l := &emuLink{fd: fd}
	for _, f := range dev.Configs[0].Functions {
		for _, s := range f.Streams {
			l.ifaces = append(l.ifaces, s.Interface)
		}
	}
	for _, f := range dev.Configs[0].Functions {
		l.ifaces = append(l.ifaces, f.Interface)
	}
	t.Cleanup(func() {
		if !l.closed {
			l.Close()
		}
	})
	for _, i := range l.ifaces {
		op := emuIoctl{ifno: int32(i), code: usbdevfsDisconnect}
		if e := emuIoctlOf(fd, usbdevfsIoctl, unsafe.Pointer(&op)); e != 0 && e != syscall.ENODATA {
			t.Fatalf("unbinding interface %d: %v", i, e)
		}
		n := uint32(i)
		if e := emuIoctlOf(fd, usbdevfsClaim, unsafe.Pointer(&n)); e != 0 {
			t.Fatalf("claiming interface %d: %v", i, e)
		}
	}
	return l
}

func (l *emuLink) Descriptors() ([]byte, error) { return readDescriptors(l.fd) }

func (l *emuLink) Bus(c usbfs.Config) (usbBus, error) {
	dev, err := usbfs.Open(l.fd, c)
	if err != nil {
		return nil, err
	}
	return dev, nil
}

// Close gives each interface back in the order of ifaces, as
// UsbDeviceConnection's releaseInterface does: released, then the kernel's
// driver let bind it. Then it closes the node.
func (l *emuLink) Close() error {
	l.closed = true
	var errs []error
	for _, i := range l.ifaces {
		n := uint32(i)
		if e := emuIoctlOf(l.fd, usbdevfsRelease, unsafe.Pointer(&n)); e != 0 {
			errs = append(errs, fmt.Errorf("releasing interface %d: %w", i, e))
			continue
		}
		op := emuIoctl{ifno: int32(i), code: usbdevfsConnect}
		if e := emuIoctlOf(l.fd, usbdevfsIoctl, unsafe.Pointer(&op)); e != 0 {
			errs = append(errs, fmt.Errorf("letting the kernel's driver bind interface %d: %w", i, e))
		}
	}
	return errors.Join(append(errs, syscall.Close(l.fd))...)
}

// emuTone is d of a quiet tone, 440 Hz at -30 dBFS, in frames of 16 bits,
// stereo, little-endian, from frame at.
func emuTone(d time.Duration, at int) []byte {
	n := int(int64(emuDriverRate) * int64(d) / int64(time.Second))
	b := make([]byte, 0, n*4)
	for i := range n {
		v := int16(math.Round(0.0316 * 32767 * math.Sin(2*math.Pi*440*float64(at+i)/emuDriverRate)))
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	return b
}

// TestEmulatorDriver plays a tone to the emulator's DAC through the
// driver, as Exclusive mode does on a phone: readHold reads it at full
// speed, playDAC plays it at 48 kHz in 16 bits, as Class 1, and the URBs
// get through, every packet, for a second. Then the stream closes and the
// DAC goes back, streaming interface first and AudioControl last, and the
// kernel's driver has each interface again.
func TestEmulatorDriver(t *testing.T) {
	node := os.Getenv("MIXMUSIC_USB_DAC")
	if node == "" {
		t.Skip("MIXMUSIC_USB_DAC names the node of a DAC to play to")
	}
	saved := dacLog
	dacLog = func(format string, args ...any) { t.Logf("usb dac: "+format, args...) }
	t.Cleanup(func() { dacLog = saved })

	link := emuOpen(t, node)
	t.Logf("result: interfaces given back in this order = %v", link.ifaces)
	x, err := readHold(dacInfo{id: "usb:emulator", name: "QEMU USB Audio", path: node, version: 1, allowed: true}, link)
	if err != nil {
		t.Fatalf("readHold: %v", err)
	}
	t.Logf("result: speed = %v", usbfs.Speed(x.speed))
	if x.speed != usbaudio.FullSpeed {
		t.Errorf("the DAC runs at %v, want full speed", usbfs.Speed(x.speed))
	}

	s, m, err := playDAC(x, emuDriverRate, emuDriverBits, false)
	if err != nil {
		x.ctl.Close()
		t.Fatalf("playDAC: %v", err)
	}
	t.Logf("result: mode = %+v", m)
	if !m.Exclusive || m.USB != 1 || m.Rate != emuDriverRate || m.Bits != emuDriverBits || m.Float || s.frame != 4 {
		t.Errorf("plays %+v in frames of %d bytes, want Class 1, %d Hz, %d bits, 4 bytes", m, s.frame, emuDriverRate, emuDriverBits)
	}

	start, at := time.Now(), 0
	var werr error
	for time.Since(start) < emuDriverPlay && werr == nil && s.frame == 4 {
		werr = s.Write(emuTone(10*time.Millisecond, at))
		at += emuDriverRate / 100
	}
	well := s.playsWell()
	s.mu.Lock()
	urbs, failed, silence, serr := s.urbs, s.failedPackets, s.silence, s.err
	s.mu.Unlock()
	t.Logf("result: written = %d frames in %v", at, time.Since(start).Round(time.Millisecond))
	t.Logf("result: URBs back = %d, packets failed %d, frames of silence %d", urbs, failed, silence)
	t.Logf("result: getting through for = %v", well.Round(time.Millisecond))
	if werr != nil || serr != nil {
		t.Errorf("the stream stopped: Write %v, stream %v", werr, serr)
	}
	if failed > 0 {
		t.Errorf("%d packets came back failed", failed)
	}
	if well < emuDriverWell {
		t.Errorf("the URBs got through for %v, want %v", well, emuDriverWell)
	}
	if err := s.close(); err != nil {
		t.Errorf("closing the stream: %v", err)
	}

	// The DAC goes back as letGoHeld lets it go.
	if err := x.ctl.Close(); err != nil {
		t.Errorf("closing the control bus: %v", err)
	}
	if err := link.Close(); err != nil {
		t.Errorf("giving the DAC back: %v", err)
	}
	fd, err := syscall.Open(node, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open %s again: %v", node, err)
	}
	defer syscall.Close(fd)
	for _, i := range link.ifaces {
		var got string
		for deadline := time.Now().Add(emuDriverRebind); ; time.Sleep(50 * time.Millisecond) {
			if got = emuDriverOf(fd, i); got == "snd-usb-audio" || time.Now().After(deadline) {
				break
			}
		}
		t.Logf("result: driver of interface %d after = %s", i, got)
		if got != "snd-usb-audio" {
			t.Errorf("interface %d has %s, want snd-usb-audio", i, got)
		}
	}
}
