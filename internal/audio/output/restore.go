package output

// What a stream that has its device to itself changes on the device
// (#659), which stays so after the stream ends: on macOS the device's
// nominal rate and physical format, as Audio MIDI Setup shows them, and
// on every computer the level and the mute of its own volume (#1152). The stream gives them back
// as it stops; MixMusic, as it quits (Release); and the next start, from
// the file KeepRecords names, after a run that ended first, as by a crash.

import (
	"cmp"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
)

// deviceRecord is what a device had before a stream that has it to itself
// changed it.
type deviceRecord struct {
	// Device names the device: its UID on macOS, its card on Linux, as
	// "hw:CARD=DAC".
	Device string `json:"device"`
	// Rate is its nominal rate, in Hz, and Format its stream's physical
	// format, on macOS: none where the stream kept them.
	Rate   float64         `json:"rate,omitempty"`
	Format *physicalFormat `json:"format,omitempty"`
	// Left is the level, in dB, a stream left the device's own volume at,
	// set where the stream couldn't give the device back what it had, as
	// it wasn't there: a device whose level differs from it when it's back
	// was turned since, by its user or as it got power again, and keeps
	// that level, and its mute.
	Left *float64 `json:"left,omitempty"`
	// Levels are the levels of its own volume, of each of its channels,
	// and Mute whether it was muted: none where it has no volume of its
	// own.
	Levels []channelLevel `json:"levels,omitempty"`
	Mute   bool           `json:"mute,omitempty"`
	// USB is what a USB DAC had that MixMusic's own driver plays to on
	// Android (#1209), whose Device is the driver's ID.
	USB *usbRecord `json:"usb,omitempty"`
}

// usbRecord is a USB DAC as MixMusic's own driver found it, before it
// claimed it and changed its volume: which DAC, plugged in when, the
// interfaces Android's own driver has to have again, and the levels its
// own volume goes back to.
type usbRecord struct {
	// Path is the DAC's path, another each time it's plugged in, Boot how
	// many times Android had started, as paths start again with it, and
	// Vendor and Product its idVendor and idProduct. A DAC that differs in
	// any was without power since, and has a level of its own again.
	Path    string `json:"path"`
	Boot    int    `json:"boot"`
	Vendor  int    `json:"vendor"`
	Product int    `json:"product"`
	// Config is the configuration it was in, by bConfigurationValue: one
	// in another was set again since. Control are its AudioControl
	// interfaces, and Had its audio interfaces that Android's own driver
	// had before MixMusic's first claimed them, nil where that isn't known:
	// those Android's driver has to have again, with Control, once the DAC
	// is given back (usbdac_giveback.go).
	Config  int   `json:"config,omitempty"`
	Control []int `json:"control,omitempty"`
	Had     []int `json:"had,omitempty"`
	// Released is set once a give-back released the DAC since its last
	// claim, as its levels, or Android's driver, didn't come back: where
	// the start after can't ask which driver has it, it leaves the DAC to
	// Android's, which may play on it, and its levels to the next stream.
	Released bool `json:"released,omitempty"`
	// Volumes are the levels of each volume of its own, none before the
	// driver read them, and once it gave them back.
	Volumes []usbVolumeRecord `json:"volumes,omitempty"`
}

// usbVolumeRecord is the levels a volume of a USB DAC was found at, less
// what its own knob turned it down by since, one for each of its channels,
// in steps of 1/256 dB, as the DAC has them: that of
// the feature unit Unit of the AudioControl interface Interface.
type usbVolumeRecord struct {
	Interface int              `json:"interface"`
	Unit      int              `json:"unit"`
	Levels    []usbaudio.Level `json:"levels"`
}

// same reports whether r and o are of one DAC, plugged in since before
// both, in the same configuration. A boot not known, 0, is none's.
func (r *usbRecord) same(o *usbRecord) bool {
	return r != nil && o != nil && r.Boot != 0 && r.Boot == o.Boot && r.Path == o.Path && r.Vendor == o.Vendor && r.Product == o.Product &&
		r.Config == o.Config
}

// channelLevel is the level of a channel of a device's own volume: of the
// channel's element on macOS, of the channel of the mixer's control on
// Linux.
type channelLevel struct {
	Control string  `json:"control,omitempty"`
	Channel uint32  `json:"channel"`
	DB      float64 `json:"db"`
}

// physicalFormat is the fields of an AudioStreamBasicDescription, the
// physical format of a Mac's device's stream.
type physicalFormat struct {
	Rate            float64 `json:"rate"`
	ID              uint32  `json:"id"`
	Flags           uint32  `json:"flags"`
	BytesPerPacket  uint32  `json:"bytesPerPacket"`
	FramesPerPacket uint32  `json:"framesPerPacket"`
	BytesPerFrame   uint32  `json:"bytesPerFrame"`
	Channels        uint32  `json:"channels"`
	Bits            uint32  `json:"bits"`
}

// keeper keeps the records of the devices streams changed, in its file
// while they're changed, and gives a device back what its record holds
// with giveBack, which reports whether it could: false while the device
// isn't there.
type keeper struct {
	mu       sync.Mutex
	path     string
	held     map[string]deviceRecord
	loaded   bool
	giveBack func(deviceRecord) bool
	// renew, where set, gives a USB DAC back what its record holds, in the
	// place of giveBack, and returns the record as it is then, and whether
	// it stays (recoverDAC).
	renew func(deviceRecord) (deviceRecord, bool)
	// waits, where set, is called each time a stream waits for a recovery
	// (wait): tests see it.
	waits func()
}

// giveBackDevice gives a device back what its record holds, as each
// system does (exclusive_darwin.go, exclusive_linux.go), and reports
// whether it could: false while the device isn't there. Elsewhere, no
// stream changes a device so that it stays changed, but MixMusic's own
// driver of USB DACs, on Android, which renewDevice gives back.
var giveBackDevice = nothingChanged

// renewDevice gives a USB DAC that MixMusic's own driver held back to
// Android (output_phone.go, recoverDAC), and returns its record as it is
// then, and whether it stays: elsewhere it stays as it is, for the next
// stream that takes the DAC.
var renewDevice = func(r deviceRecord) (deviceRecord, bool) { return r, true }

// nothingChanged gives nothing back, and reports whether r may go: a USB
// DAC's stays, as its driver reads it.
func nothingChanged(r deviceRecord) bool { return r.USB == nil }

// records are the devices' records, given back as each system does.
var records = &keeper{giveBack: func(r deviceRecord) bool { return giveBackDevice(r) },
	renew: func(r deviceRecord) (deviceRecord, bool) { return renewDevice(r) }}

// KeepRecords has the streams that take a device to themselves keep what
// they change on it in the file at path, as they play, and gives the
// devices the file holds back what they had, beside the caller: those a
// run that ended before its streams stopped left changed. A device that
// isn't there keeps its record, for the next start, or the next stream
// that takes it.
func KeepRecords(path string) {
	records.mu.Lock()
	records.path, records.loaded, records.held = path, false, nil
	// The records stay locked until the devices are given back: a stream
	// that takes a device waits, as a USB DAC opened twice at once would
	// have its interfaces taken from one link by the other's claim.
	go func() {
		defer records.mu.Unlock()
		records.recoverLocked()
	}()
}

// recover gives each device of the file back what it had.
func (k *keeper) recover() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.recoverLocked()
}

// wait returns once no recovery runs, which holds mu throughout.
func (k *keeper) wait() {
	if k != nil {
		if k.waits != nil {
			k.waits()
		}
		k.mu.Lock()
		defer k.mu.Unlock()
		k.load()
	}
}

// recoverLocked is recover, under mu.
func (k *keeper) recoverLocked() {
	k.load()
	changed := false
	for _, id := range slices.Sorted(maps.Keys(k.held)) {
		r := k.held[id]
		if r.USB != nil && k.renew != nil {
			switch now, stays := k.renew(r); {
			case !stays:
				delete(k.held, id)
				changed = true
			case !reflect.DeepEqual(now, r):
				k.held[id] = now
				changed = true
			}
			continue
		}
		if k.giveBack(r) {
			delete(k.held, id)
			changed = true
		}
	}
	if changed {
		k.write()
	}
}

// leftover gives the device back what its record holds, if a run before
// left it changed, before a stream takes it: the stream then reads what
// the device has as its own.
func (k *keeper) leftover(device string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if r, ok := k.held[device]; ok && k.giveBack(r) {
		delete(k.held, device)
		k.write()
	}
}

// keep keeps r, before the stream changes its device: a record the device
// has already stays, as it holds what the device had first, but for the
// level a stream before left it at, as this stream sets it now.
func (k *keeper) keep(r deviceRecord) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if old, ok := k.held[r.Device]; ok {
		if old.Left != nil {
			old.Left = nil
			k.held[r.Device] = old
			k.write()
		}
		return
	}
	if k.held == nil {
		k.held = map[string]deviceRecord{}
	}
	k.held[r.Device] = r
	k.write()
}

// put keeps r in place of the record its device has. Where the file isn't
// written, as on a full or read-only disk, it returns why, and keeps the
// record the device had. A nil keeper keeps nothing, as for a DAC a test
// reads alone.
func (k *keeper) put(r deviceRecord) error {
	if k == nil {
		return nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if k.held == nil {
		k.held = map[string]deviceRecord{}
	}
	had, ok := k.held[r.Device]
	k.held[r.Device] = r
	err := k.write()
	switch {
	case err == nil:
	case ok:
		k.held[r.Device] = had
	default:
		delete(k.held, r.Device)
	}
	return err
}

// record returns the record the device has, if any: a deep copy, a USB
// DAC's lists too, which its caller may change and put.
func (k *keeper) record(device string) (deviceRecord, bool) {
	if k == nil {
		return deviceRecord{}, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	r, ok := k.held[device]
	if r.USB != nil {
		u := *r.USB
		u.Had = slices.Clone(u.Had)
		u.Control = slices.Clone(u.Control)
		u.Volumes = slices.Clone(u.Volumes)
		for i := range u.Volumes {
			u.Volumes[i].Levels = slices.Clone(u.Volumes[i].Levels)
		}
		r.USB = &u
	}
	return r, ok
}

// drop forgets the device's record, once the stream gave it back what it
// had.
func (k *keeper) drop(device string) {
	if k == nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if _, ok := k.held[device]; ok {
		delete(k.held, device)
		k.write()
	}
}

// letGo forgets the device's record as the stream that had it lets it go,
// where the stream gave it back what it had, back. Else the device wasn't
// there to take it: it keeps its record, with the level left the stream
// left it at, for when it's back.
func (k *keeper) letGo(device string, back bool, left float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	r, ok := k.held[device]
	if !ok {
		return
	}
	if back {
		delete(k.held, device)
	} else {
		r.Left = &left
		k.held[device] = r
	}
	k.write()
}

// load reads the file once. Under mu.
func (k *keeper) load() {
	if k.loaded {
		return
	}
	k.loaded = true
	if k.path == "" {
		return
	}
	b, err := os.ReadFile(k.path)
	if err != nil {
		return
	}
	var list []deviceRecord
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, r := range list {
		if r.Device == "" {
			continue
		}
		if k.held == nil {
			k.held = map[string]deviceRecord{}
		}
		k.held[r.Device] = r
	}
}

// write writes the records to the file, by device, or removes it when
// there are none, and returns why it couldn't. Under mu.
func (k *keeper) write() error {
	if k.path == "" {
		return nil
	}
	if len(k.held) == 0 {
		if err := os.Remove(k.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	list := slices.SortedFunc(maps.Values(k.held), func(a, b deviceRecord) int { return cmp.Compare(a.Device, b.Device) })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := k.path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(k.path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, k.path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// holding are what gives back each device a stream has to itself now, as
// MixMusic quits.
var holding struct {
	mu    sync.Mutex
	next  int
	backs map[int]func()
}

// hold keeps back, which gives a device a stream took back what it had,
// for Release, until the returned function forgets it.
func hold(back func()) (forget func()) {
	holding.mu.Lock()
	defer holding.mu.Unlock()
	if holding.backs == nil {
		holding.backs = map[int]func(){}
	}
	holding.next++
	n := holding.next
	holding.backs[n] = back
	return func() {
		holding.mu.Lock()
		delete(holding.backs, n)
		holding.mu.Unlock()
	}
}

// Release gives every device a stream has to itself now back the rate,
// the format and the volume it had, as MixMusic quits, whose streams
// don't stop first. The streams themselves need not stop.
func Release() {
	holding.mu.Lock()
	backs := slices.Collect(maps.Values(holding.backs))
	holding.mu.Unlock()
	for _, back := range backs {
		back()
	}
}

// keptVolume is a device's own volume a stream plays at, which the stream
// gives back as it closes, or Release as MixMusic quits, once, and then
// forgets the device's record, where the device took it back.
type keptVolume struct {
	mu     sync.Mutex
	v      *ownVolume
	device string
	forget func()
	gone   bool
}

// keepVolume keeps v, the volume of the device whose record is of device,
// for Release.
func keepVolume(v *ownVolume, device string) *keptVolume {
	k := &keptVolume{v: v, device: device}
	k.forget = hold(k.release)
	return k
}

// open sets the volume for the gain of the volume as the stream opens.
func (k *keptVolume) open(gain float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.gone {
		k.v.open(gain)
	}
}

// set sets the volume for the gain of the volume.
func (k *keptVolume) set(gain float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.gone {
		k.v.set(gain)
	}
}

// release gives the device back the volume it had, and forgets its
// record, unless the device isn't there to get it.
func (k *keptVolume) release() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.gone {
		return
	}
	k.gone = true
	k.forget()
	records.letGo(k.device, k.v.restore(), k.v.left)
}

// leftNear is how far, in dB, a device's level may be from the level its
// record says a stream left it at, as the device read it back, and still
// be that level: for a device that sets it again a little apart as it's
// back.
const leftNear = 1.5

// turned reports whether a device whose loudest channel is at db now was
// turned since a stream left it at a level it couldn't give back, as r
// holds: by its user, or by itself as it got power again. Its level then
// stays.
func (r deviceRecord) turned(db float64) bool {
	return r.Left != nil && math.Abs(db-*r.Left) > leftNear
}
