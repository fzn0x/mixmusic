package output

// Handing a USB DAC back to Android (#1209, usbdac.go): MixMusic's own
// driver claims a DAC's audio interfaces from Android's own driver,
// snd-usb-audio, which binds them again as they're released, the streaming
// interfaces first and AudioControl last. Before the first claim it keeps
// on disk (restore.go) which DAC it claims, and which of its interfaces
// Android's driver has then; the levels of the DAC's own volume follow,
// once read (usbdac_volume.go). The record goes once the DAC is given back.
// A MixMusic that is killed leaves it: the kernel releases the DAC without
// binding Android's driver again.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// The descriptors read here (USB 2.0 9.4), and the class of audio
// interfaces (Audio 1.0 appendix A).
const (
	descConfig    = 0x02
	descInterface = 0x04
	classAudio    = 0x01
	subclassAC    = 0x01
)

// audioInterfaces returns the audio interfaces of the configuration config
// of the device of the descriptors raw, as usbfs reads them: its
// AudioControl interfaces, and those and its other audio interfaces,
// streaming and MIDI, which a link claims, each once, in the order of their
// descriptors. A configuration of any version of USB Audio has them.
func audioInterfaces(raw []byte, config int) (control, all []int) {
	in := false
	for len(raw) >= 2 {
		n := int(raw[0])
		if n < 2 || n > len(raw) {
			break
		}
		d := raw[:n]
		raw = raw[n:]
		switch {
		case d[1] == descConfig:
			in = n >= 6 && int(d[5]) == config
		case !in || d[1] != descInterface || n < 9 || d[5] != classAudio:
		case !slices.Contains(all, int(d[2])):
			all = append(all, int(d[2]))
			if d[6] == subclassAC {
				control = append(control, int(d[2]))
			}
		}
	}
	return control, all
}

// keepClaim keeps the record of x's DAC on disk before the driver first
// claims it: which DAC, and which of its audio interfaces Android's own
// driver has now, to have them again once it's given back. A record of the
// same DAC, as a MixMusic that was killed left it, stays as it is: it holds
// what Android had then, before that claim, and the levels the DAC's own
// volume goes back to.
func (x *dacHold) keepClaim() {
	if r, ok := x.records.record(x.info.id); ok && r.USB.same(x.usbRecord()) {
		x.had = slices.Clone(r.USB.Had)
		dacLog("%s: a MixMusic before claimed it, and left its record", x.info.id)
		return
	}
	x.had = nil
	var drivers []string
	for _, i := range x.audio {
		name, err := x.link.Driver(i)
		if err != nil {
			// As where SELinux doesn't let apps ask: AudioControl has to do.
			dacLog("%s: which driver has interface %d isn't known: %v", x.info.id, i, err)
			x.had, drivers = nil, nil
			break
		}
		drivers = append(drivers, driverName(i, name))
		if name != "" && name != usbfsDriver {
			x.had = append(x.had, i)
		}
	}
	if drivers != nil {
		dacLog("%s: before the claim, %s", x.info.id, strings.Join(drivers, ", "))
	}
	x.records.put(deviceRecord{Device: x.info.id, USB: x.usbRecord()})
}

// driverName is the interface i and the driver name has, for the log.
func driverName(i int, name string) string {
	if name == "" {
		name = "none"
	}
	return fmt.Sprintf("%d: %s", i, name)
}

// handBack releases x's DAC, the streaming interfaces first and
// AudioControl last, which has Android's own driver bind them again, closes
// it, and forgets its record, but where it holds levels of its volume that
// didn't go back. The control bus is closed first.
func (x *dacHold) handBack() {
	if err := x.link.Release(); err != nil {
		dacLog("%s wasn't released: %v", x.info.id, err)
	}
	if err := x.link.Close(); err != nil {
		dacLog("%s didn't close: %v", x.info.id, err)
	}
	if r, ok := x.records.record(x.info.id); ok && r.USB != nil && len(r.USB.Volumes) == 0 {
		x.records.drop(x.info.id)
	}
}

// volumesOf returns the volumes of its own config's DAC has, by unit, each
// as the alt settings that play see it, of so many channels: a record's
// levels are of one of them.
func volumesOf(config usbaudio.Config) map[dacUnitID][]usbaudio.Volume {
	out := map[dacUnitID][]usbaudio.Volume{}
	for _, fn := range config.Functions {
		for _, st := range fn.Playback() {
			for _, a := range st.Alts {
				for _, v := range fn.Volumes(a) {
					id := dacUnitID{v.Interface, v.Unit}
					if !slices.ContainsFunc(out[id], func(o usbaudio.Volume) bool { return len(o.Channels) == len(v.Channels) }) {
						out[id] = append(out[id], v)
					}
				}
			}
		}
	}
	return out
}

// recordVolumes has x give back the levels of the volumes its record holds
// that x hasn't read, as a MixMusic that was killed left them, though no
// stream of x's played at them: x.units gets each.
func (x *dacHold) recordVolumes(r *usbRecord) {
	if r == nil || len(r.Volumes) == 0 {
		return
	}
	vols := volumesOf(x.config)
	for _, o := range r.Volumes {
		id := dacUnitID{o.Interface, o.Unit}
		if x.units[id] != nil {
			continue
		}
		for _, v := range vols[id] {
			if len(v.Channels) == len(o.Levels) {
				x.units[id] = &dacUnit{v: v, found: slices.Clone(o.Levels)}
				break
			}
		}
	}
}
