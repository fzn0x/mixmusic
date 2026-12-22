package output

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
)

// MixMusic's own driver of USB DACs (#1209) on DACs of USB Audio Class 1:
// the fake's (usbdac_fake_test.go), and two real devices' descriptors.

// TestV1Fakes reads the fake DACs of Class 1 as the driver does: a function
// of Class 1 whose stream plays, each alt setting with the rates it lists
// and its endpoint's rate control, and its feedback endpoint where
// asynchronous; and the fake as the USB host lists it.
func TestV1Fakes(t *testing.T) {
	async := v1alt24
	async.async = true
	fixed := v1alt16
	fixed.rates, fixed.noRateControl = []uint32{48000}, true
	for _, c := range []struct {
		name  string
		desc  []byte
		iface int
		speed usbfs.Speed
		alts  int
		// feedback is the alt setting, from 0, that has a feedback
		// endpoint, -1 for none; control and rates its first's rate
		// control and rates.
		feedback int
		control  bool
		rates    int
	}{
		{"the fake", v1Descriptors(0x0110, v1alt24, async, fixed), 1, usbfs.FullSpeed, 3, 1, true, len(dacRates)},
		{"ProDigy CUBE", prodigyCube, 3, usbfs.FullSpeed, 3, -1, true, 6},
		{"Xone:23C", xone23c, 1, usbfs.HighSpeed, 1, 0, true, 1},
	} {
		d := newFakeDAC(c.desc)
		if d.dev == nil || d.info.version != 1 || d.iface != c.iface || d.speed != c.speed {
			t.Fatalf("%s: read %v, of Class %d, interface %d, at %v; want Class 1, interface %d, at %v", c.name, d.dev != nil,
				d.info.version, d.iface, d.speed, c.iface, c.speed)
		}
		var st usbaudio.Stream
		for _, s := range d.dev.Configs[0].Functions[0].Playback() {
			if s.Interface == c.iface {
				st = s
			}
		}
		if len(st.Alts) != c.alts {
			t.Fatalf("%s: %d alt settings, want %d", c.name, len(st.Alts), c.alts)
		}
		a := st.Alts[0]
		if a.Sample() == usbaudio.NoSample || len(a.Rates) != c.rates || a.RateControl != c.control || a.Endpoint.In() {
			t.Errorf("%s: alt setting %d of %v, rates %v, rate control %v", c.name, a.Setting, a.Sample(), a.Rates, a.RateControl)
		}
		for i, a := range st.Alts {
			fb := a.Feedback
			if (fb != nil) != (i == c.feedback) || fb != nil && (fb.Bytes(usbaudio.Speed(c.speed)) != 3 || !fb.In()) {
				t.Errorf("%s: alt setting %d's feedback %+v, want one of 3 bytes %v", c.name, a.Setting, fb, i == c.feedback)
			}
		}
	}
	d := newFakeDAC(v1Descriptors(0x0110, fixed))
	a := d.dev.Configs[0].Functions[0].Playback()[0].Alts[0]
	if a.RateControl || len(a.Rates) != 1 || a.Rates[0].Min != 48000 {
		t.Errorf("an alt setting of 48 kHz alone, no rate control: rates %v, control %v", a.Rates, a.RateControl)
	}
}
