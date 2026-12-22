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
	"slices"
	"sync"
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
}

// giveBackDevice gives a device back what its record holds, as each
// system does (exclusive_darwin.go, exclusive_linux.go), and reports
// whether it could: false while the device isn't there. Elsewhere, no
// stream changes a device so that it stays changed.
var giveBackDevice = func(deviceRecord) bool { return true }

// records are the devices' records, given back as each system does.
var records = &keeper{giveBack: func(r deviceRecord) bool { return giveBackDevice(r) }}

// KeepRecords has the streams that take a device to themselves keep what
// they change on it in the file at path, as they play, and gives the
// devices the file holds back what they had, beside the caller: those a
// run that ended before its streams stopped left changed. A device that
// isn't there keeps its record, for the next start, or the next stream
// that takes it.
func KeepRecords(path string) {
	records.mu.Lock()
	records.path, records.loaded, records.held = path, false, nil
	records.mu.Unlock()
	go records.recover()
}

// recover gives each device of the file back what it had.
func (k *keeper) recover() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	changed := false
	for _, id := range slices.Sorted(maps.Keys(k.held)) {
		if k.giveBack(k.held[id]) {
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
// has already stays, as it holds what the device had first.
func (k *keeper) keep(r deviceRecord) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if _, ok := k.held[r.Device]; ok {
		return
	}
	if k.held == nil {
		k.held = map[string]deviceRecord{}
	}
	k.held[r.Device] = r
	k.write()
}

// drop forgets the device's record, once the stream gave it back what it
// had.
func (k *keeper) drop(device string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if _, ok := k.held[device]; ok {
		delete(k.held, device)
		k.write()
	}
}

// letGo forgets the device's record as the stream that had it lets it go,
// once the device has back what the record holds: one that isn't there
// keeps its record, with the level left the stream left it at.
func (k *keeper) letGo(device string, left float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	r, ok := k.held[device]
	if !ok {
		return
	}
	if k.giveBack(r) {
		delete(k.held, device)
	} else {
		r.Left = &left
		k.held[device] = r
	}
	k.write()
}

// leave notes, in the device's record, the level left a stream left it
// at, as the stream couldn't give it back what it had: it wasn't there.
func (k *keeper) leave(device string, left float64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load()
	if r, ok := k.held[device]; ok {
		r.Left = &left
		k.held[device] = r
		k.write()
	}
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
// there are none. Under mu.
func (k *keeper) write() {
	if k.path == "" {
		return
	}
	if len(k.held) == 0 {
		os.Remove(k.path)
		return
	}
	list := slices.SortedFunc(maps.Values(k.held), func(a, b deviceRecord) int { return cmp.Compare(a.Device, b.Device) })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp := k.path + ".tmp"
	if os.MkdirAll(filepath.Dir(k.path), 0o755) != nil || os.WriteFile(tmp, b, 0o600) != nil {
		return
	}
	if os.Rename(tmp, k.path) != nil {
		os.Remove(tmp)
	}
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
// forgets the device's record.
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
	k.v.restore()
	records.letGo(k.device, k.v.left)
}

// leftNear is how far, in dB, a device's level may be from the level its
// record says a stream left it at, and still be that level: more than a
// step of most devices' volumes, which round a level to their steps.
const leftNear = 1.5

// turned reports whether a device whose loudest channel is at db now was
// turned since a stream left it at a level it couldn't give back, as r
// holds: by its user, or by itself as it got power again. Its level then
// stays.
func (r deviceRecord) turned(db float64) bool {
	return r.Left != nil && math.Abs(db-*r.Left) > leftNear
}
