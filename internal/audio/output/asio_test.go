package output

import (
	"errors"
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
