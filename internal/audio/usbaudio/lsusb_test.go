package usbaudio

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The fixtures in testdata are published outputs of lsusb -v, each
// naming its source in its header, which lsusbDescriptors turns back into
// the bytes lsusb read:
//
//   - khadas-tone2-pro.txt: a UAC2 DAC, high speed, asynchronous, with a
//     feedback endpoint; alt settings of 32 and 24 bits in 4 bytes, and
//     of raw data for DSD. https://gist.github.com/hyphop/cecacbd60e91882c55f99587a5767167
//   - msi-usb-audio.txt: a UAC2 device, high speed, adaptive, alt settings
//     of 16 bits in 2 bytes, 24 in 3 and 32 in 4, for 2 to 8 channels.
//     Attachment 288305 of https://bugzilla.kernel.org/show_bug.cgi?id=206873
//   - prodigy-cube.txt: a UAC1 device, full speed, adaptive, six rates
//     listed. https://gist.github.com/puleglot/70feddb6d21ada90c17bd19282700246
//   - xone-23c.txt: a UAC1 device, high speed, asynchronous, its feedback
//     endpoint named by bSynchAddress. https://gist.github.com/pierregermain/60884fd2f78262a2e7abad6a1492d6a7

// lsusbField is a line of lsusb -v that tells a field of a descriptor: its
// name, as bLength or tSamFreq[ 0], and the first word of its value.
// lsusb prints MIDI's baSourcePin with a capital, BaSourcePin.
var lsusbField = regexp.MustCompile(`^((?:[a-z][A-Za-z0-9]*|BaSourcePin)(?:\(\s*\d+\)|\[\s*\d+\])?|MaxPower)\s+(\S+)`)

// lsusbDescriptors returns the descriptors of the device whose lsusb -v
// is text, of the file name: its device descriptor, then each configuration's. lsusb prints
// each field of a descriptor in turn, and its name tells its size, as USB
// names fields: b a byte, w and id two, bcd two of binary-coded decimal,
// t three; bm as many as the hex digits of its value tell. Lines that
// explain a field, which start with a capital, are skipped. It checks that
// each descriptor is as long as its bLength.
func lsusbDescriptors(t testing.TB, name, text string) []byte {
	t.Helper()
	var out, cur []byte
	length, at := 0, 0
	end := func() {
		if cur != nil && len(cur) != length {
			t.Fatalf("%s:%d: a descriptor of %d bytes, not its bLength %d", name, at, len(cur), length)
		}
		out = append(out, cur...)
		cur = nil
	}
	started := false
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Device Descriptor:"):
			started = true
			continue
		case !started || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, "Device Qualifier"), strings.HasPrefix(line, "Device Status"),
			strings.HasPrefix(line, "Binary Object Store"), strings.HasPrefix(line, "Bus "):
			end()
			return out
		case strings.HasPrefix(line, "** UNRECOGNIZED:"):
			end()
			b, err := hex.DecodeString(strings.ReplaceAll(strings.TrimPrefix(line, "** UNRECOGNIZED:"), " ", ""))
			if err != nil {
				t.Fatalf("%s:%d: %v", name, i+1, err)
			}
			out = append(out, b...)
			continue
		}
		m := lsusbField.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		field, value := m[1], m[2]
		if field == "bLength" {
			end()
			cur, at = []byte{}, i+1
		}
		if cur == nil {
			t.Fatalf("%s:%d: %s outside a descriptor", name, i+1, field)
		}
		b, err := lsusbValue(field, value)
		if err != nil {
			t.Fatalf("%s:%d: %v", name, i+1, err)
		}
		cur = append(cur, b...)
		if field == "bLength" {
			length = int(b[0])
		}
	}
	end()
	return out
}

// lsusbValue returns the bytes of the field name whose value lsusb prints
// as value.
func lsusbValue(name, value string) ([]byte, error) {
	name = strings.Replace(name, "Ba", "ba", 1)
	size := 0
	switch {
	case name == "MaxPower":
		// In units of 2 mA, as USB 2.0 has it.
		ma, err := strconv.Atoi(strings.TrimSuffix(value, "mA"))
		return []byte{byte(ma / 2)}, err
	case strings.HasPrefix(name, "bcd"):
		major, minor, ok := strings.Cut(value, ".")
		hi, err1 := strconv.ParseUint(major, 16, 8)
		lo, err2 := strconv.ParseUint(minor, 16, 8)
		if !ok || err1 != nil || err2 != nil {
			return nil, &strconv.NumError{Func: "bcd", Num: value, Err: strconv.ErrSyntax}
		}
		return []byte{byte(lo), byte(hi)}, nil
	case strings.HasPrefix(name, "bm"):
		size = 1
		if h, ok := strings.CutPrefix(value, "0x"); ok {
			size = len(h) / 2
		}
	case strings.HasPrefix(name, "b"), strings.HasPrefix(name, "i") && !strings.HasPrefix(name, "id"):
		size = 1
	case strings.HasPrefix(name, "w"), strings.HasPrefix(name, "id"):
		size = 2
	case strings.HasPrefix(name, "t"):
		size = 3
	default:
		return nil, &strconv.NumError{Func: name, Num: value, Err: strconv.ErrSyntax}
	}
	v, err := strconv.ParseUint(value, 0, 8*size)
	if err != nil {
		return nil, err
	}
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(v >> (8 * i))
	}
	return b, nil
}

// fixture returns the descriptors of the device whose lsusb -v is the
// file name in testdata.
func fixture(t testing.TB, name string) []byte {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return lsusbDescriptors(t, name, string(text))
}

var fixtures = []string{"khadas-tone2-pro.txt", "msi-usb-audio.txt", "prodigy-cube.txt", "xone-23c.txt"}

// TestFixtures checks that the bytes lsusbDescriptors makes of each
// fixture are whole: a device descriptor of 18 bytes, then
// configurations whose wTotalLength each adds up to the end.
func TestFixtures(t *testing.T) {
	for _, name := range fixtures {
		b := fixture(t, name)
		if len(b) < 18 || b[0] != 18 || b[1] != typeDevice {
			t.Fatalf("%s: no device descriptor first: % x", name, b[:min(len(b), 18)])
		}
		configs := 0
		for c := b[18:]; len(c) > 0; configs++ {
			if len(c) < 9 || c[1] != typeConfig {
				t.Fatalf("%s: no configuration where one starts", name)
			}
			total := int(le16(c[2:]))
			if total > len(c) {
				t.Fatalf("%s: wTotalLength %d, of %d bytes left", name, total, len(c))
			}
			n := 0
			for _, d := range split(c[:total]) {
				n += len(d)
			}
			if n != total {
				t.Fatalf("%s: descriptors of %d bytes, of wTotalLength %d", name, n, total)
			}
			c = c[total:]
		}
		if want := int(b[17]); configs != want {
			t.Errorf("%s: %d configurations, bNumConfigurations %d", name, configs, want)
		}
	}
}
