package output

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestASIOCLSID(t *testing.T) {
	for _, c := range []struct {
		id, clsid string
		ok        bool
	}{
		{"asio:{232685C6-6548-49D8-846D-4141A3EF7560}", "{232685C6-6548-49D8-846D-4141A3EF7560}", true},
		{"asio:{232685c6-6548-49d8-846d-4141a3ef7560}", "{232685C6-6548-49D8-846D-4141A3EF7560}", true},
		{"{232685C6-6548-49D8-846D-4141A3EF7560}", "", false},
		{"asio:232685C6-6548-49D8-846D-4141A3EF7560", "", false},
		{"asio:{232685C6-6548-49D8-846D-4141A3EF756}", "", false},
		{"asio:{232685C6+6548-49D8-846D-4141A3EF7560}", "", false},
		{"asio:{G32685C6-6548-49D8-846D-4141A3EF7560}", "", false},
		{"", "", false},
	} {
		clsid, ok := asioCLSID(c.id)
		if clsid != c.clsid || ok != c.ok {
			t.Errorf("asioCLSID(%q) = %q, %v, want %q, %v", c.id, clsid, ok, c.clsid, c.ok)
		}
	}
}

func TestASIODriverList(t *testing.T) {
	const (
		four  = "{232685C6-6548-49D8-846D-4141A3EF7560}"
		old   = "{11111111-2222-3333-4444-555555555555}"
		gone  = "{AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE}"
		bare  = "{99999999-8888-7777-6666-555555555555}"
		dead  = "{12345678-1234-1234-1234-123456789ABC}"
		upper = "{ABCDEF01-2345-6789-ABCD-EF0123456789}"
	)
	entries := []asioEntry{
		// One driver, registered in both views: the 64-bit one's name wins.
		{key: "ASIO4ALL v2", description: "ASIO4ALL v2 (32-bit)", clsid: four, wow32: true},
		{key: "ASIO4ALL v2", description: "ASIO4ALL v2", clsid: four},
		// Its class only in the 32-bit view.
		{key: "Old Card", clsid: old, wow32: true},
		// A class whose file was deleted.
		{key: "Gone", description: "Gone Driver", clsid: gone},
		// No class at all.
		{key: "Dead", clsid: dead},
		// A file Windows finds along its path; a CLSID in small letters.
		{key: "bare", description: "", clsid: "{abcdef01-2345-6789-abcd-ef0123456789}"},
		// No CLSID, and one that isn't.
		{key: "Broken"},
		{key: "Bad", clsid: "not a clsid"},
		{key: "Bare", clsid: bare},
	}
	servers := map[string]string{
		four + "64":  `C:\Program Files (x86)\ASIO4ALL v2\asio4all64.dll`,
		four + "32":  `C:\Program Files (x86)\ASIO4ALL v2\asio4all.dll`,
		old + "32":   `C:\Windows\SysWOW64\old.dll`,
		gone + "64":  `C:\nowhere\gone.dll`,
		upper + "64": "bare.dll",
		bare + "64":  `%ProgramFiles%\Bare\bare.dll`,
	}
	server := func(clsid string, wow32 bool) string {
		if wow32 {
			return servers[clsid+"32"]
		}
		return servers[clsid+"64"]
	}
	usable := func(file string) error {
		if file == `C:\nowhere\gone.dll` {
			return ErrASIOMissing
		}
		return nil
	}
	got := asioDriverList(entries, server, usable)
	want := []ASIODriver{
		{Device: Device{ID: "asio:" + four, Name: "ASIO4ALL v2"}},
		{Device: Device{ID: "asio:" + bare, Name: "Bare"}},
		{Device: Device{ID: "asio:" + upper, Name: "bare"}},
		{Device: Device{ID: "asio:" + dead, Name: "Dead"}, Unavailable: ErrASIOMissing},
		{Device: Device{ID: "asio:" + gone, Name: "Gone Driver"}, Unavailable: ErrASIOMissing},
		{Device: Device{ID: "asio:" + old, Name: "Old Card"}, Unavailable: ErrASIO32Bit},
	}
	if !slices.Equal(got, want) {
		t.Errorf("asioDriverList =\n%v\nwant\n%v", got, want)
	}
}

// TestASIODriverListX64 lists drivers for x64 apps only, as on Arm: alone
// under its name, and left out beside one of its name that plays, as a
// maker's driver for Arm and its driver for x64, which isn't, of two
// classes, but not beside one that can't.
func TestASIODriverListX64(t *testing.T) {
	const (
		arm  = "{00000000-0000-0000-0000-00000000AA64}"
		x64  = "{00000000-0000-0000-0000-000000008664}"
		flex = "{00000000-0000-0000-0000-000000000F1E}"
		gone = "{00000000-0000-0000-0000-0000000000FF}"
		lone = "{00000000-0000-0000-0000-000000000064}"
	)
	entries := []asioEntry{
		{key: "Card USB", clsid: x64},
		{key: "Card USB", clsid: arm},
		{key: "FlexASIO", clsid: flex},
		{key: "Old", clsid: gone},
		{key: "Old", clsid: lone},
	}
	server := func(clsid string, wow32 bool) string {
		if wow32 {
			return ""
		}
		return clsid + ".dll"
	}
	usable := func(file string) error {
		switch file {
		case x64 + ".dll", flex + ".dll", lone + ".dll":
			return ErrASIOX64
		case gone + ".dll":
			return ErrASIOMissing
		}
		return nil
	}
	got := asioDriverList(entries, server, usable)
	want := []ASIODriver{
		{Device: Device{ID: "asio:" + x64, Name: "Card USB"}, Unavailable: ErrASIOX64},
		{Device: Device{ID: "asio:" + arm, Name: "Card USB"}},
		{Device: Device{ID: "asio:" + flex, Name: "FlexASIO"}, Unavailable: ErrASIOX64},
		{Device: Device{ID: "asio:" + lone, Name: "Old"}, Unavailable: ErrASIOX64},
		{Device: Device{ID: "asio:" + gone, Name: "Old"}, Unavailable: ErrASIOMissing},
	}
	if !slices.Equal(got, want) {
		t.Errorf("asioDriverList =\n%v\nwant\n%v", got, want)
	}
}

// peHeader is the start of a PE file for machine: a DOS header whose
// e_lfanew, at 0x3C, points at 0x80, and there the signature and the
// machine.
func peHeader(machine uint16) []byte {
	b := make([]byte, 0x80+6)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x84:], machine)
	return b
}

func TestDLLMachine(t *testing.T) {
	far := make([]byte, 0x1000+6)
	copy(far, peHeader(machineARM64)[:0x40])
	binary.LittleEndian.PutUint32(far[0x3c:], 0x1000)
	copy(far[0x1000:], "PE\x00\x00\x64\xaa")
	for _, c := range []struct {
		name    string
		b       []byte
		machine uint16
		err     error
	}{
		{"Arm64", peHeader(machineARM64), 0xaa64, nil},
		{"x64", peHeader(machineAMD64), 0x8664, nil},
		{"x86", peHeader(0x14c), 0x14c, nil},
		{"a header further on", far, 0xaa64, nil},
		{"empty", nil, 0, io.ErrUnexpectedEOF},
		{"no e_lfanew", peHeader(machineAMD64)[:0x3e], 0, io.ErrUnexpectedEOF},
		{"no machine", peHeader(machineAMD64)[:0x85], 0, io.ErrUnexpectedEOF},
		{"e_lfanew past the end", append(peHeader(machineAMD64)[:0x3c], 0xff, 0xff, 0, 0), 0, io.ErrUnexpectedEOF},
		{"not MZ", append([]byte("ZM"), peHeader(machineAMD64)[2:]...), 0, errNotPE},
		{"not PE", append(peHeader(machineAMD64)[:0x80], "NE\x00\x00\x64\x86"...), 0, errNotPE},
	} {
		m, err := dllMachine(bytes.NewReader(c.b))
		if m != c.machine || !errors.Is(err, c.err) {
			t.Errorf("%s: dllMachine = %#x, %v, want %#x, %v", c.name, m, err, c.machine, c.err)
		}
	}
}

// TestASIOFile checks why MixMusic for x64 and for Arm can't load files of
// each machine: on Arm, an x64 file is for x64 apps only; one that isn't a
// PE file, or is cut short, is left for Windows to tell.
func TestASIOFile(t *testing.T) {
	dir := t.TempDir()
	file := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	arm := file("arm.dll", peHeader(machineARM64))
	x64 := file("x64.dll", peHeader(machineAMD64))
	x86 := file("x86.dll", peHeader(0x14c))
	short := file("short.dll", peHeader(machineAMD64)[:0x40])
	text := file("text.dll", []byte("not a DLL"))
	missing := filepath.Join(dir, "missing.dll")
	for _, c := range []struct {
		file       string
		arm, amd64 error
	}{
		{arm, nil, nil},
		{x64, ErrASIOX64, nil},
		{x86, ErrASIO32Bit, nil},
		{short, nil, nil},
		{text, nil, nil},
		{missing, ErrASIOMissing, ErrASIOMissing},
		{"bare.dll", nil, nil},
	} {
		if got := asioFile(c.file, "arm64"); got != c.arm {
			t.Errorf("asioFile(%s, arm64) = %v, want %v", filepath.Base(c.file), got, c.arm)
		}
		if got := asioFile(c.file, "amd64"); got != c.amd64 {
			t.Errorf("asioFile(%s, amd64) = %v, want %v", filepath.Base(c.file), got, c.amd64)
		}
	}
}

func TestASIOFailure(t *testing.T) {
	why := errors.New("asio: the hardware doesn't work (ASE_HWMalfunction)")
	for _, c := range []struct {
		e    ASIOFailure
		want string
	}{
		{ASIOFailure{Call: "init", Message: "No device found"}, "output: ASIO: the driver's init failed: No device found"},
		{ASIOFailure{Call: "start", Err: why}, "output: ASIO: the driver's start failed: " + why.Error()},
		{ASIOFailure{Call: "start", Err: why, Message: "USB busy"}, "output: ASIO: the driver's start failed: USB busy"},
		{ASIOFailure{Call: "init"}, "output: ASIO: the driver's init failed"},
	} {
		if got := c.e.Error(); got != c.want {
			t.Errorf("Error() = %q, want %q", got, c.want)
		}
	}
	var err error = &ASIOFailure{Call: "start", Err: why}
	if !errors.Is(err, why) {
		t.Error("an ASIOFailure doesn't wrap its Err")
	}
}
