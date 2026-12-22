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
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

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
// volume goes back to. It returns why the record isn't on disk, as on a
// full disk: the driver claims nothing then, as a MixMusic killed would
// leave a DAC no start gives back.
func (x *dacHold) keepClaim() error {
	if r, ok := x.records.record(x.info.id); ok && r.USB.same(x.usbRecord()) {
		x.had = slices.Clone(r.USB.Had)
		dacLog("%s: its record from a claim before stays", x.info.id)
		if !r.USB.Released {
			return nil
		}
		// Claimed again: a MixMusic killed now leaves it with no driver.
		u := *r.USB
		u.Released = false
		r.USB = &u
		if err := x.records.put(r); err != nil {
			return fmt.Errorf("output: the USB device's record wasn't kept: %w", err)
		}
		return nil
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
	if err := x.records.put(deviceRecord{Device: x.info.id, USB: x.usbRecord()}); err != nil {
		return fmt.Errorf("output: the USB device's record wasn't kept: %w", err)
	}
	return nil
}

// driverName is the interface i and the driver name has, for the log.
func driverName(i int, name string) string {
	if name == "" {
		name = "none"
	}
	return fmt.Sprintf("%d: %s", i, name)
}

// handBack releases x's DAC, the streaming interfaces first and
// AudioControl last, which has Android's own driver bind them again, and
// asks which driver has each, on the link still open: Android's driver
// tells nothing, and an app can't read the kernel's lists. Where one isn't
// Android's, it claims them all again and releases them, once. Then it
// closes the DAC, and forgets its record once Android has it back, but
// where it holds levels of its volume that didn't go back: they stay for
// the next take, or the next start. Where Android doesn't have it back,
// Settings say so (NotGivenBack), until the DAC is plugged in again or
// given back. The control bus is closed first. It returns which driver has
// each interface in the end.
func (x *dacHold) handBack() driversNow {
	if err := x.link.Release(); err != nil {
		dacLog("%s wasn't released: %v", x.info.id, err)
	}
	ifaces := expected(x.control, x.had)
	got := askDrivers(x.link, ifaces)
	dacLog("%s: after the release, %s", x.info.id, got)
	if got.err == nil && got.missing() {
		// As after a release of AudioControl first: claimed and released
		// again, AudioControl last, Android's driver binds them all.
		if err := x.link.Claim(); err != nil {
			dacLog("%s wasn't claimed again: %v", x.info.id, err)
		} else if err := x.link.Release(); err != nil {
			dacLog("%s wasn't released again: %v", x.info.id, err)
		}
		got = askDrivers(x.link, ifaces)
		dacLog("%s: released again, %s", x.info.id, got)
	}
	if err := x.link.Close(); err != nil {
		dacLog("%s didn't close: %v", x.info.id, err)
	}
	key := x.info.key()
	switch {
	case got.err != nil:
		// Not known, as where the system doesn't let apps ask: nothing
		// to say.
		dacLog("%s: whether Android has it back isn't known", x.info.id)
		clearNotBack(key)
	case got.app:
		// Another app's own driver has it: it's that app's to let go.
		dacLog("%s: another app has it", x.info.id)
		clearNotBack(key)
	case got.missing():
		dacLog("%s: Android didn't take it back: it plays to other apps once it's plugged in again", x.info.id)
		setNotBack(key, x.info.name)
	default:
		dacLog("%s: Android has it back", x.info.id)
		clearNotBack(key)
	}
	r, ok := x.records.record(x.info.id)
	switch {
	case !ok || r.USB == nil:
	case len(r.USB.Volumes) == 0 && (got.err != nil || !got.missing()):
		x.records.drop(x.info.id)
	default:
		// It stays: released, so that a start that can't ask which driver
		// has it doesn't claim it from Android's.
		u := *r.USB
		u.Released = true
		r.USB = &u
		_ = x.records.put(r)
	}
	return got
}

// recoverDAC gives a DAC back to Android that a MixMusic that was killed,
// or crashed, as it held it, left as its record r says, at the next start:
// the kernel released its interfaces then, and bound no driver, so that
// other apps don't play to it, and its own volume stayed where that
// MixMusic had it. It finds the DAC by r, still plugged in since, and
// opens it, as MixMusic may use it still, without asking; it leaves it
// alone where Android's own driver has it already, or another app's own,
// or, where it can't ask which, once a give-back released it since its last
// claim (Released). Else it claims its audio interfaces, AudioControl
// first, sets its streaming interfaces to alt setting 0, and its volume
// back to the levels r holds, then releases it, AudioControl last, and asks
// which driver has each interface, as a give-back does (handBack). It
// returns r as it is then, without the levels once they're back, marked
// released, and whether it stays: it goes once the DAC is given back, or
// is of no DAC plugged in now, and stays on an error, for the next start,
// or the next stream that takes the DAC. It opens the DAC through host,
// never through the driver's holder, whose take waits for it (keeper's
// wait): it runs under the keeper's lock.
func recoverDAC(host usbHost, r deviceRecord) (deviceRecord, bool) {
	if r.USB == nil || host == nil {
		return r, false
	}
	var d dacInfo
	found := false
	for _, x := range host.DACs() {
		if x.id == r.Device && x.path == r.USB.Path && x.vendor == r.USB.Vendor && x.product == r.USB.Product {
			d, found = x, true
			break
		}
	}
	if boot := host.Boot(); !found || r.USB.Boot == 0 || r.USB.Boot != boot {
		dacLog("%s: unplugged since a MixMusic before held it, or Android started again", r.Device)
		return r, false
	}
	if !d.allowed {
		// Android keeps the permission while the DAC stays plugged in:
		// rare, and no question is asked here.
		dacLog("%s: a MixMusic before held it, and MixMusic isn't allowed to use it now", d.id)
		return r, true
	}
	link, err := host.Open(d.id)
	switch {
	case errors.Is(err, errDeviceGone):
		return r, false
	case err != nil:
		dacLog("%s: a MixMusic before held it, and it didn't open: %v", d.id, err)
		return r, true
	}
	x, err := readHold(d, link)
	if err != nil {
		_ = link.Close()
		dacLog("%s: a MixMusic before held it, and it isn't read: %v", d.id, err)
		return r, !errors.Is(err, errDeviceGone)
	}
	x.boot, x.had, x.units = r.USB.Boot, r.USB.Had, map[dacUnitID]*dacUnit{}
	if !r.USB.same(x.usbRecord()) {
		// In another configuration since: set again, it's another DAC's.
		_ = x.ctl.Close()
		_ = link.Close()
		dacLog("%s: a MixMusic before held it in configuration %d, it's in %d", d.id, r.USB.Config, x.config.Value)
		return r, false
	}
	got := askDrivers(link, expected(x.control, x.had))
	dacLog("%s: a MixMusic before held it: %s", d.id, got)
	switch {
	case got.err == nil && got.app:
		_ = x.ctl.Close()
		_ = link.Close()
		dacLog("%s: another app has it", d.id)
		return r, true
	case got.err == nil && !got.missing(), got.err != nil && r.USB.Released:
		// Android's driver has it, or may: a give-back released it, and
		// asked, after its last claim. Its levels, where they didn't go
		// back, stay for the next stream that takes it.
		_ = x.ctl.Close()
		_ = link.Close()
		return r, len(r.USB.Volumes) > 0
	}
	if err := link.Claim(); err != nil {
		_ = x.ctl.Close()
		_ = link.Close()
		dacLog("%s wasn't claimed: %v", d.id, err)
		return r, !errors.Is(usbErr(err), errDeviceGone)
	}
	for _, i := range x.audio {
		if !slices.Contains(x.control, i) {
			if err := x.ctl.SetInterface(i, 0); err != nil {
				dacLog("%s: alt setting 0 of interface %d: %v", d.id, i, err)
			}
		}
	}
	x.recordVolumes(r.USB)
	gone, err := x.levelsBack()
	if err != nil {
		dacLog("%s: its own volume didn't go back: %v", d.id, err)
	}
	_ = x.ctl.Close()
	got = x.handBack()
	u := *r.USB
	r.USB = &u
	u.Released = true
	if err == nil {
		// Back: as the user may turn its knob since, they're no more ours.
		u.Volumes = nil
	}
	return r, !gone && (err != nil || got.err == nil && got.missing())
}

// expected returns the interfaces Android's own driver has to have once a
// DAC is given back: its AudioControl interfaces, whatever, and those it
// had before the driver first claimed them, as it may pass over a
// streaming interface it can't read. Where those aren't known, as after
// another app's claim, AudioControl has to do.
func expected(control, had []int) []int {
	out := slices.Clone(control)
	for _, i := range had {
		if !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out
}

// driversNow is which driver has each interface of a DAC, as a link asked:
// names, by interface, for the log; whether one has none, or usbfs, which
// an app claimed, as missing; app where it's usbfs; err where one couldn't
// be asked, as after an unplug, or where the system doesn't let apps ask.
type driversNow struct {
	names []string
	none  bool
	app   bool
	err   error
}

// missing reports whether Android's own driver lacks one of the
// interfaces.
func (d driversNow) missing() bool { return d.none || d.app }

func (d driversNow) String() string {
	if d.err != nil {
		return d.err.Error()
	}
	return strings.Join(d.names, ", ")
}

// askDrivers asks link which driver has each of ifaces, once: Linux binds
// a driver as it's let bind, before the release returns.
func askDrivers(link dacLink, ifaces []int) driversNow {
	var d driversNow
	for _, i := range ifaces {
		name, err := link.Driver(i)
		if err != nil {
			return driversNow{err: err}
		}
		d.names = append(d.names, driverName(i, name))
		switch name {
		case "":
			d.none = true
		case usbfsDriver:
			d.app = true
		}
	}
	return d
}

// notBack is the DAC Android didn't take back, by its key, and its name,
// which Settings say until it's plugged in again or given back, and those
// told each time it changes.
var notBack struct {
	mu        sync.Mutex
	key, name string
	watchers  map[int]func()
	next      int
}

// NotGivenBack returns the name of the USB DAC that Android didn't take
// back from MixMusic's own driver (#1209), "" for none: other apps play to
// it once it's plugged in again.
func NotGivenBack() string {
	notBack.mu.Lock()
	defer notBack.mu.Unlock()
	return notBack.name
}

// WatchGivenBack calls changed, from a goroutine of its own, each time
// NotGivenBack changes, until stop is called.
func WatchGivenBack(changed func()) (stop func()) {
	notBack.mu.Lock()
	defer notBack.mu.Unlock()
	if notBack.watchers == nil {
		notBack.watchers = map[int]func(){}
	}
	notBack.next++
	n := notBack.next
	notBack.watchers[n] = changed
	return func() {
		notBack.mu.Lock()
		defer notBack.mu.Unlock()
		delete(notBack.watchers, n)
	}
}

// setNotBack has Settings say Android didn't take back the DAC of key, of
// name.
func setNotBack(key, name string) {
	notBack.mu.Lock()
	defer notBack.mu.Unlock()
	if notBack.key == key && notBack.name == name {
		return
	}
	notBack.key, notBack.name = key, name
	tellNotBack()
}

// clearNotBack has Settings say nothing more of the DAC of key.
func clearNotBack(key string) {
	notBack.mu.Lock()
	defer notBack.mu.Unlock()
	if notBack.key == "" || notBack.key != key {
		return
	}
	notBack.key, notBack.name = "", ""
	tellNotBack()
}

// clearNotBackBut has Settings say nothing more of a DAC unplugged, of none
// of keys.
func clearNotBackBut(keys map[string]bool) {
	notBack.mu.Lock()
	defer notBack.mu.Unlock()
	if notBack.key == "" || keys[notBack.key] {
		return
	}
	notBack.key, notBack.name = "", ""
	tellNotBack()
}

// tellNotBack tells the watchers, each in a goroutine: the caller may hold
// a lock theirs wait on. Under notBack.mu.
func tellNotBack() {
	for _, w := range notBack.watchers {
		go w()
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
