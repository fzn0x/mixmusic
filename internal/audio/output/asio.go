package output

// ASIO output on Windows (#928): a stream whose Options name an ASIO driver
// plays through it, as exclusive mode does through WASAPI: at the track's
// rate where the driver takes it, in the driver's own format, else on the
// default device, saying why. asio_windows.go hosts the driver, on Windows
// on x64 and on Arm unless built with -tags noasio, as it uses
// internal/audio/asio, which is under the GPL, version 3 only. What the
// host does apart from the system's calls runs on every system, so that
// tests run it: the drivers the registry lists, here, the buffers, in
// asio_ring.go, and the samples, packed a channel at a time, in
// exclusive.go.

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	// ErrASIOMissing is why a stream plays on the default device in place
	// of an ASIO driver that isn't installed, or whose file isn't there.
	ErrASIOMissing = errors.New("output: the ASIO driver isn't installed")
	// ErrASIO32Bit is why a stream plays on the default device in place of
	// an ASIO driver installed for 32-bit apps only, which MixMusic, of 64
	// bits, can't load.
	ErrASIO32Bit = errors.New("output: the ASIO driver is for 32-bit apps only")
	// ErrASIOX64 is why a stream plays on the default device in place of
	// an ASIO driver built for x64 apps only, which MixMusic for Arm, an
	// Arm64 app, can't load: its file is for x64, or for Arm64EC, whose
	// header names x64 too.
	ErrASIOX64 = errors.New("output: the ASIO driver is for x64 apps only")
	// ErrASIOUnavailable is why a stream plays on the default device in
	// place of an ASIO driver, on a build of MixMusic that plays on none:
	// built with -tags noasio.
	ErrASIOUnavailable = errors.New("output: this build plays on no ASIO driver")
	// ErrASIOOutputs is why a stream plays on the default device in place
	// of an ASIO driver that hasn't the outputs it asks for, as
	// ASIOOutputs tells.
	ErrASIOOutputs = errors.New("output: the ASIO driver hasn't the outputs asked for")
	// ErrASIOFormat is why a stream plays on the default device in place of
	// an ASIO driver whose outputs take samples MixMusic doesn't make: big
	// endian ones, or DSD.
	ErrASIOFormat = errors.New("output: the ASIO driver takes no format the stream can play")
	// ErrASIOStalled is why a stream plays on the default device in place
	// of an ASIO driver that stopped asking for samples, or never started.
	ErrASIOStalled = errors.New("output: the ASIO driver stopped playing")
	// ErrASIOHung is why a stream plays on the default device in place of
	// an ASIO driver that didn't return from a call.
	ErrASIOHung = errors.New("output: the ASIO driver stopped answering")
	// ErrASIOBusy is why a stream plays on the default device in place of
	// an ASIO driver while another stream holds one, or a driver that
	// stopped answering does: drivers play for one stream at a time.
	ErrASIOBusy = errors.New("output: another stream holds an ASIO driver")
	// ErrASIOResets is why a stream plays on the default device in place of
	// an ASIO driver that asks to start again over and over.
	ErrASIOResets = errors.New("output: the ASIO driver keeps asking to start again")
	// ErrASIOPanel is why a stream plays on the default device in place of
	// an ASIO driver whose own settings, its control panel, hold it: a
	// panel that keeps the driver's thread until it closes, as a modal
	// dialog does.
	ErrASIOPanel = errors.New("output: the ASIO driver's own settings hold it")
	// ErrASIONoPanel is why ASIOPanel shows nothing: the driver has no
	// settings of its own.
	ErrASIONoPanel = errors.New("output: the ASIO driver has no settings of its own")
)

// ASIOPanel has the ASIO driver of the ID, "asio:" and its CLSID, show its
// own settings, its control panel (#928): through the driver a stream
// plays on, else loaded for them alone, once a process, as most drivers
// load, and kept loaded while they may show, and a stream that starts
// meanwhile plays through it. It returns once the driver's controlPanel
// returned, or after asioPanelWait while it hasn't, as a modal panel's
// doesn't until it closes; closed is closed once the panel is seen
// closed. Its error says why the driver can't show them: ErrASIONoPanel
// for none, or why it can't load, as a stream's. It is
// ErrASIOUnavailable but on Windows, on x64 and on Arm, in a build with
// ASIO.
func ASIOPanel(id string) (closed <-chan struct{}, err error) { return showASIOPanel(id) }

// ASIOFailure is why a stream plays on the default device in place of an
// ASIO driver whose method failed.
type ASIOFailure struct {
	// Call is the method, as the ASIO SDK names it: "init",
	// "createBuffers", or CoCreateInstance, which loads the driver; or
	// what the host calls of Windows for the driver, as "CoInitializeEx"
	// and "CreateEvent"; or "panic" for a call that panicked, as a driver
	// that returns garbage can have it.
	Call string
	// Message is the driver's own words for why, "" for none.
	Message string
	// Err is what the method returned, nil for init, which tells only
	// that it failed.
	Err error
}

func (e *ASIOFailure) Error() string {
	why := e.Message
	if why == "" && e.Err != nil {
		why = e.Err.Error()
	}
	if why == "" {
		return fmt.Sprintf("output: ASIO: the driver's %s failed", e.Call)
	}
	return fmt.Sprintf("output: ASIO: the driver's %s failed: %s", e.Call, why)
}

func (e *ASIOFailure) Unwrap() error { return e.Err }

// ASIOOutputs is why a stream plays on the default device in place of an
// ASIO driver that hasn't the two outputs Options.FirstOutput asks for: it
// is ErrASIOOutputs.
type ASIOOutputs struct {
	// First is the first of the outputs asked for, counted from 0, and
	// Outputs those the driver has.
	First, Outputs int
}

func (e *ASIOOutputs) Error() string {
	return fmt.Sprintf("%v: outputs %d and %d of %d", ErrASIOOutputs, e.First+1, e.First+2, e.Outputs)
}

// Is reports whether target is ErrASIOOutputs.
func (e *ASIOOutputs) Is(target error) bool { return target == ErrASIOOutputs }

// ASIOPanelHeld is why a stream plays on the default device in place of
// an ASIO driver while the own settings of another, its control panel,
// hold the thread of that driver, as a modal dialog does, on which a
// stream played: drivers play for one stream at a time, and that stream
// lets its driver go once they close. It is ErrASIOPanel.
type ASIOPanelHeld struct {
	// Name is the driver's whose settings show, as the registry names
	// it: "" where it doesn't.
	Name string
}

func (e *ASIOPanelHeld) Error() string {
	return fmt.Sprintf("output: the own settings of the ASIO driver %q hold another", e.Name)
}

// Is reports whether target is ErrASIOPanel.
func (e *ASIOPanelHeld) Is(target error) bool { return target == ErrASIOPanel }

// asioPrefix starts the IDs of ASIO drivers, which Options.Device takes:
// "asio:" and the CLSID of the driver's class, as
// "asio:{232685C6-6548-49D8-846D-4141A3EF7560}".
const asioPrefix = "asio:"

// asioCLSID returns the CLSID of the driver the ID of a device names, in
// capitals, and whether it names one.
func asioCLSID(id string) (string, bool) {
	clsid, ok := strings.CutPrefix(id, asioPrefix)
	if !ok || !isCLSID(clsid) {
		return "", false
	}
	return strings.ToUpper(clsid), true
}

// isCLSID reports whether s is a CLSID as the registry writes it:
// {XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}, of hexadecimal digits.
func isCLSID(s string) bool {
	if len(s) != 38 || s[0] != '{' || s[37] != '}' {
		return false
	}
	for i := 1; i < 37; i++ {
		c := s[i]
		switch i {
		case 9, 14, 19, 24:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}

// ASIODriver is an ASIO driver installed on Windows, as ASIODrivers lists
// it: its ID, "asio:" and its CLSID, which Options.Device takes, and its
// name, as it registered it.
type ASIODriver struct {
	Device
	// Unavailable is why MixMusic can't play on the driver, nil when it
	// can: ErrASIO32Bit, ErrASIOX64 on Arm, or ErrASIOMissing for a driver
	// whose file isn't there.
	Unavailable error
}

// ASIODrivers returns the ASIO drivers installed, by name: none but on
// Windows, on x64 and on Arm, in a build with ASIO.
func ASIODrivers() ([]ASIODriver, error) { return listASIO() }

// asioEntry is a driver as the registry lists it under SOFTWARE\ASIO: its
// key, its Description and the CLSID of its class, in the 32-bit view of
// the registry for wow32, else in the 64-bit one.
type asioEntry struct {
	key, description, clsid string
	wow32                   bool
}

// asioDriverList returns the drivers of entries, each once, by name: one
// whose class names a file in the 64-bit view of the registry, as server
// tells it, plays unless usable tells why it can't; one whose class is in
// the 32-bit view only is for 32-bit apps. Entries of no valid CLSID are
// left out. The list keeps every driver, a maker's for x64 beside its own
// for Arm too, so that one chosen under an x64 build is found. A driver's
// name is its Description in the 64-bit view, else its key's.
func asioDriverList(entries []asioEntry, server func(clsid string, wow32 bool) string, usable func(file string) error) []ASIODriver {
	// The 64-bit view first, whose names win.
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b asioEntry) int {
		if a.wow32 == b.wow32 {
			return 0
		}
		if a.wow32 {
			return 1
		}
		return -1
	})
	var out []ASIODriver
	seen := map[string]bool{}
	for _, e := range entries {
		clsid := strings.ToUpper(strings.TrimSpace(e.clsid))
		if !isCLSID(clsid) || seen[clsid] {
			continue
		}
		seen[clsid] = true
		name := cmp.Or(strings.TrimSpace(e.description), strings.TrimSpace(e.key), clsid)
		d := ASIODriver{Device: Device{ID: asioPrefix + clsid, Name: name}}
		switch file := server(clsid, false); {
		case file != "":
			d.Unavailable = usable(file)
		case server(clsid, true) != "":
			d.Unavailable = ErrASIO32Bit
		default:
			d.Unavailable = ErrASIOMissing
		}
		out = append(out, d)
	}
	slices.SortStableFunc(out, func(a, b ASIODriver) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// asioFile tells why MixMusic for arch, as runtime.GOARCH names it, can't
// load the file a driver's class names, nil when it can: ErrASIOMissing
// for one that isn't there, and on arm64, ErrASIOX64 for one whose header
// names x64 and ErrASIO32Bit for one that names x86, as an Arm64 app loads
// Arm64 and Arm64X files alone. A file
// without a folder, which Windows looks for along its path, is taken to
// load, and so is one that can't be read. MixMusic for x64 loads Arm64X
// files too, whose header names Arm64: it checks only that the file is
// there.
func asioFile(file, arch string) error {
	if !filepath.IsAbs(file) {
		return nil
	}
	if _, err := os.Stat(file); err != nil {
		return ErrASIOMissing
	}
	if arch != "arm64" {
		return nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil
	}
	defer f.Close()
	if m, err := dllMachine(f); err == nil {
		switch m {
		case machineAMD64:
			return ErrASIOX64
		case machineX86:
			return ErrASIO32Bit
		}
	}
	return nil
}

// The machines a PE file's header names, as debug/pe's
// IMAGE_FILE_MACHINE_I386, IMAGE_FILE_MACHINE_AMD64 and
// IMAGE_FILE_MACHINE_ARM64.
const (
	machineX86   = 0x14c
	machineAMD64 = 0x8664
	machineARM64 = 0xaa64
)

// errNotPE is dllMachine's error for a file that isn't a PE file.
var errNotPE = errors.New("output: not a PE file")

// dllMachine returns the machine a DLL is for, as its PE header names it:
// the 16 bits after its signature, "PE\0\0", which starts where the
// 32 bits at 0x3C of its DOS header, after "MZ", tell. It reads those
// alone, where debug/pe reads every section.
func dllMachine(r io.ReaderAt) (uint16, error) {
	var mz [2]byte
	if err := readAt(r, mz[:], 0); err != nil {
		return 0, err
	}
	if string(mz[:]) != "MZ" {
		return 0, errNotPE
	}
	var at [4]byte
	if err := readAt(r, at[:], 0x3c); err != nil {
		return 0, err
	}
	var h [6]byte
	if err := readAt(r, h[:], int64(binary.LittleEndian.Uint32(at[:]))); err != nil {
		return 0, err
	}
	if string(h[:4]) != "PE\x00\x00" {
		return 0, errNotPE
	}
	return binary.LittleEndian.Uint16(h[4:]), nil
}

// readAt fills b from r at off: io.ErrUnexpectedEOF where r ends before.
func readAt(r io.ReaderAt, b []byte, off int64) error {
	n, err := r.ReadAt(b, off)
	if n == len(b) {
		return nil
	}
	if err == nil || err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return err
}
