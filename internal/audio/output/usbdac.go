package output

// MixMusic's own driver of USB DACs on Android (#1209): where Android can't
// play to a DAC bit-perfect, as before Android 14, or on a phone whose
// mixer lists no bit-perfect format for it, an Exclusive stream plays to
// the DAC itself. Java has no isochronous transfers, so Kotlin's
// internal/phoneaudio USB lists the DACs, has Android ask the user to
// allow MixMusic to use one, and opens it, and this side sends its packets
// through Linux's usbfs on the DAC's file descriptor
// (internal/audio/usbaudio/usbfs), as the DAC's descriptors tell
// (internal/audio/usbaudio).
//
// What it does apart from the phone is here, over interfaces of Android's
// USB host and of usbfs, so that tests run it on every system with a fake
// DAC: which DACs it plays to, of USB Audio Class 1 or 2, holding one
// while streams play to it, asking for it, choosing its alt setting, rate
// and samples, setting its clock, or on Class 1 its endpoint's rate, and
// (usbdac_stream.go) pacing its packets, and (usbdac_volume.go) playing the
// volume on the DAC, where it has one of its own.
//
// Where the phone has a bit-perfect format for the DAC, Android's own
// path (#1198) plays it, and the driver stays out of the way. A DAC the
// driver holds is no longer Android's: its audio, and other apps', don't
// reach it while the driver holds it, so the driver lets it go a few
// seconds after the last stream on it stops, at once when a stream asks
// for something else, and on any failure, which plays on the phone, and
// says why.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fzn0x/mixmusic/internal/audio/usbaudio"
	"github.com/fzn0x/mixmusic/internal/audio/usbaudio/usbfs"
	"github.com/fzn0x/mixmusic/internal/volume"
)

var (
	// ErrUSBAsking is why an Exclusive stream on Android doesn't play to a
	// USB DAC through MixMusic's own driver yet (#1209): Android asks the
	// user to allow MixMusic to use the DAC, and the stream plays through
	// Android meanwhile, until the user answers.
	ErrUSBAsking = errors.New("output: Android asks the user to allow MixMusic to use the USB device")
	// ErrUSBRefused is why an Exclusive stream on Android doesn't play to a
	// USB DAC through MixMusic's own driver: the user didn't allow MixMusic
	// to use it, since it was plugged in. It plays through Android.
	ErrUSBRefused = errors.New("output: the user didn't allow MixMusic to use the USB device")
	// ErrUSBImplicit is why an Exclusive stream on Android doesn't play to
	// a USB DAC through MixMusic's own driver: the DAC keeps its own clock
	// and tells its rate only by the frames of each packet it records, as
	// implicit feedback, which the driver doesn't read yet. It plays
	// through Android, and plugging the DAC in again changes nothing:
	// Android doesn't ask for it again until MixMusic restarts, or
	// Exclusive mode is turned off and on (dacHolder's never).
	ErrUSBImplicit = errors.New("output: the USB device tells its rate by implicit feedback, which MixMusic's driver doesn't read yet")
)

// usbBus is the transport of a DAC: usbfs's ioctls on its file
// descriptor, as *usbfs.Device makes them.
type usbBus interface {
	Submit(t *usbfs.Transfer) error
	Reap() (*usbfs.Transfer, error)
	Control(requestType, request uint8, value, index uint16, data []byte, timeout time.Duration) (int, error)
	SetInterface(iface, alt int) error
	Speed() (usbfs.Speed, error)
	Close() error
}

// dacInfo is a USB DAC plugged into the phone, as Android's USB host lists
// it: by its ID, as "usb:" and its product name, its path, another each
// time it's plugged in, the version of the USB Audio Class it plays by,
// whether the user allowed MixMusic to use it since, and its idVendor and
// idProduct. alias is the ID Android listed it by, as an audio device, ""
// before it did, which dacHolder remembers.
type dacInfo struct {
	id, name, path  string
	version         int
	allowed         bool
	alias           string
	vendor, product int
}

// key tells d from the DACs plugged in before: another for each time it's
// plugged in.
func (d dacInfo) key() string { return d.id + "\x00" + d.path }

// model tells d's model from others, whenever it's plugged in: its ID, its
// idVendor and idProduct, as two models may share a product name, as "USB
// Audio", and the USB Audio Class it plays by, as a DAC switched from
// Class 1 to 2 plays otherwise.
func (d dacInfo) model() string {
	return fmt.Sprintf("%s\x00%04x:%04x\x00%d", d.id, d.vendor, d.product, d.version)
}

// usbHost is Android's USB host, as the driver reaches it: internal/
// phoneaudio's USB on Android.
type usbHost interface {
	// DACs lists the DACs plugged in.
	DACs() []dacInfo
	// Allow asks the user to allow MixMusic to use the DAC of id, and
	// waits for the answer: an error that wraps ErrUSBRefused where the
	// user didn't, or errDeviceGone where it isn't plugged in.
	Allow(ctx context.Context, id string) error
	// Open opens the DAC of id, none of its interfaces claimed: an error
	// that wraps ErrUSBRefused where MixMusic isn't allowed to use it, or
	// errDeviceGone where it isn't plugged in.
	Open(id string) (dacLink, error)
	// WatchFocus calls lost, from any goroutine, each time MixMusic's
	// media session loses the audio focus, as to a call, until stop is
	// called.
	WatchFocus(lost func()) (stop func())
	// WatchIdle calls idle, from any thread, each time the driver is to let
	// a DAC go that no music plays to: as the screen goes off, MixMusic is
	// left, or, quitting, swiped away, until stop is called; playing tells
	// whether MixMusic's media session plays. idle returns once the DAC is
	// let go, or within idleWait, and reports whether it was.
	WatchIdle(idle func(playing, quit bool) bool) (stop func())
	// Level returns Android's API level: 34 for Android 14.
	Level() int
	// Boot returns how many times Android has started, 0 where it doesn't
	// tell: a DAC's path is its own until the next.
	Boot() int
	// ScreenOn reports whether the screen is on.
	ScreenOn() bool
	// MediaVolume returns Android's media volume now, and WatchMediaVolume
	// calls changed, from any goroutine, each time it may have changed,
	// until stop is called.
	MediaVolume() mediaVolume
	WatchMediaVolume(changed func()) (stop func())
}

// mediaVolume is Android's media volume (STREAM_MUSIC), which its volume
// buttons set: its step, index, of max, and its level in dB where Android
// tells it.
type mediaVolume struct {
	index, max int
	db         float64
	hasDB      bool
}

// mediaLevel is how the driver plays Android's media volume: share, its
// step's share of its steps, 1 at the top, and gain, the gain it plays
// at, Android's own level for the step where Android tells it, else the
// share on MixMusic's Natural curve, 1 at the top.
type mediaLevel struct{ share, gain float64 }

// levelOf returns how the driver plays v.
func levelOf(v mediaVolume) mediaLevel {
	switch {
	case v.max <= 0 || v.index >= v.max:
		return mediaLevel{1, 1}
	case v.index <= 0:
		return mediaLevel{0, 0}
	}
	share := float64(v.index) / float64(v.max)
	gain := volume.Gain(share)
	if v.hasDB {
		gain = min(math.Pow(10, v.db/20), 1)
	}
	return mediaLevel{share, gain}
}

// dacLink is a DAC that usbHost's Open opened, until Close closes it.
type dacLink interface {
	// Descriptors returns its descriptors, as usbfs reads them.
	Descriptors() ([]byte, error)
	// Bus opens its transport, with memory for c's URBs, which the bus's
	// Close gives back, before the link's own Close.
	Bus(c usbfs.Config) (usbBus, error)
	// Claim claims its audio interfaces, its AudioControl interface first,
	// from Android's own driver too, which no longer plays to it; where
	// one is refused, it releases those it claimed. Release releases them,
	// the streaming interfaces first and AudioControl last, which has
	// Android's driver bind each again, and leaves the link open, for
	// Driver.
	Claim() error
	Release() error
	// Driver returns the name of the kernel's driver of the interface
	// iface, as "snd-usb-audio", or "usbfs" for one an app claimed: ""
	// where none has it. It needs no claim.
	Driver(iface int) (string, error)
	// Close releases what is still claimed, as Release does, and closes
	// the link.
	Close() error
}

// sndUSBAudio is the name of Android's own driver of USB audio, Linux's,
// and usbfsDriver that of an interface an app claimed, as Driver tells
// them.
const (
	sndUSBAudio = "snd-usb-audio"
	usbfsDriver = "usbfs"
)

// mergeDACs returns the USB devices Android lists, with the DACs the
// driver plays to among them. A DAC Android lists too is one device, by
// Android's ID, as a choice of the DAC made on Android 14 saved it: one
// Android lists by the DAC's ID, or its alias, or by a name of its product
// name, as Android names it after its sound card (sameName). One Android
// doesn't list, as while the driver holds it, keeps the ID Android listed
// it by, its alias, or else the driver's. android is the ID Android lists
// it by now, "" for none.
func mergeDACs(android []usbDevice, dacs []dacInfo) []usbDevice {
	out := make([]usbDevice, len(android))
	for i, d := range android {
		d.android = d.id
		out[i] = d
	}
	for _, x := range dacs {
		free := func(d usbDevice) bool { return d.dac == nil && d.android != "" }
		i := slices.IndexFunc(out, func(d usbDevice) bool {
			return free(d) && (d.id == x.id || d.id == x.alias || sameName(d.name, x.name, true))
		})
		if i < 0 {
			i = slices.IndexFunc(out, func(d usbDevice) bool { return free(d) && sameName(d.name, x.name, false) })
		}
		if i < 0 {
			out = append(out, usbDevice{id: cmp.Or(x.alias, x.id), name: x.name})
			i = len(out) - 1
		}
		info := x
		out[i].dac = &info
		if x.name != "" {
			out[i].name = x.name
		}
	}
	return out
}

// sameName reports whether a, the name Android gives a USB audio device,
// is p, its product name: Android names it after its ALSA sound card,
// which Linux names after the product name, cut to 31 bytes, maybe after
// "USB-Audio - " where a phone lists the card's longer name. Where exact,
// the name must be that alone; else a's may hold p's among other words,
// which mergeDACs tries only where no device's name is exact: a headset
// of "USB Audio Headset" beside a DAC of "USB Audio" isn't the DAC.
func sameName(a, p string, exact bool) bool {
	a, p = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(p))
	if a == "" || p == "" {
		return false
	}
	cut := strings.TrimPrefix(a, "usb-audio - ")
	if a == p || cut == p || len(cut) >= 16 && strings.HasPrefix(p, cut) {
		return true
	}
	return !exact && strings.Contains(a, p)
}

// is reports whether the device is the one of id: by its ID, the ID
// Android lists it by, or the DAC's, or the ID Android listed it by.
func (d usbDevice) is(id string) bool {
	return id != "" && (d.id == id || d.android == id || d.dac != nil && (d.dac.id == id || d.dac.alias == id))
}

// dacGrace is how long the driver holds a DAC after the last stream on it
// stopped, for the next to take, as when a track of another rate plays
// next, or a short pause ends: then it lets it go, for Android to play to.
// The engine stops its output a second into a pause, so a paused DAC is
// let go 4 seconds in, before some phones freeze a paused app, at 8.
// askFor is how long the driver waits for the user to answer Android's
// question, after which it takes no answer for a refusal. Tests shorten
// them.
var (
	dacGrace = 3 * time.Second
	askFor   = 10 * time.Minute
)

// dacHolder is the DACs MixMusic's own driver plays to: the one it holds,
// those Android asks the user about, and those it may not play to, until
// they're plugged in again, or at all.
type dacHolder struct {
	host usbHost

	mu   sync.Mutex
	held *dacHold
	// timer lets the DAC held go once dacGrace passes with no stream on
	// it.
	timer *time.Timer
	// asking are the DACs Android asks the user about, by key, each with
	// its question; refused those the user didn't allow, and failed why
	// the driver can't play to others.
	asking  map[string]*question
	refused map[string]bool
	failed  map[string]error
	// never is why the driver can't play to each model of DAC at all,
	// whenever it's plugged in, by model, as for a DAC of implicit
	// feedback or in its configuration of Class 3: Android doesn't ask for
	// it again, and the driver doesn't claim it, until MixMusic restarts,
	// or a stream asks for something else, as with Exclusive mode turned
	// off, after which the user may have it tried again (letGo).
	never map[string]error
	// tries are how many times the driver failed to play to each DAC, by
	// key, since it was plugged in, and retry when it tries again, for why.
	tries map[string]int
	retry map[string]*dacRetry
	// aliases are the IDs Android listed the DACs by, by the driver's;
	// seen when list first listed each DAC, by key.
	aliases map[string]string
	seen    map[string]time.Time
	// media is Android's media volume, as the driver plays it, nil
	// before it's read.
	media atomic.Pointer[mediaLevel]
	// tried are the volumes of its own the driver tried on each DAC, by
	// key, since it was plugged in (dacHold's tried), floors the quietest
	// levels it uses of them (dacUnit's floor), and records where the
	// levels they were found at are kept.
	tried   map[string]map[dacUnitID]error
	floors  map[string]map[dacUnitID]usbaudio.Level
	records *keeper
}

// settleTime is how long after a DAC is plugged in the driver waits for
// Android 14 and later to list it as an audio device, before it plays to
// it: Android's USB host lists it first, and the phone may have a
// bit-perfect format for it, whose path wins, where the driver would ask
// the user to allow it.
var settleTime = 2 * time.Second

// retryWaits are how long the driver waits to try a DAC again after each
// failure but the last, from its first, the last try with shorter URBs:
// a start whose transfers never complete on one phone may on its next, or
// with less in flight. After the last, it plays to the DAC no more until
// it's plugged in again. Tests shorten them.
var retryWaits = []time.Duration{300 * time.Millisecond, time.Second, 2 * time.Second}

// dacRetry is why the driver doesn't play to a DAC now, which it tries
// again at at: err, which it failed for.
type dacRetry struct {
	at  time.Time
	err error
}

func (e *dacRetry) Error() string { return e.err.Error() }
func (e *dacRetry) Unwrap() error { return e.err }

// errDACClass is why the driver doesn't play a DAC in its configuration of
// USB Audio Class 3, and errDACSpeed why it plays no bus but at full or
// high speed, which no try again changes.
var (
	errDACClass = errors.New("output: MixMusic's driver doesn't play the USB device's USB Audio Class yet")
	errDACSpeed = errors.New("output: MixMusic's driver doesn't play the USB device at its speed yet")
)

// answered, where set, is called each time the answer to a question is
// taken, or passed over, for a question stopped meanwhile: tests wait on
// it.
var answered atomic.Pointer[func()]

// question is a question Android asks the user, and how to stop waiting
// for its answer: one of its own, so that the answer to a question asked
// before, and stopped, is no answer to the next.
type question struct{ cancel context.CancelFunc }

func newDACHolder(host usbHost) *dacHolder {
	h := &dacHolder{host: host, asking: map[string]*question{}, refused: map[string]bool{}, failed: map[string]error{},
		never: map[string]error{}, tried: map[string]map[dacUnitID]error{}, floors: map[string]map[dacUnitID]usbaudio.Level{}, records: records,
		tries: map[string]int{}, retry: map[string]*dacRetry{}, aliases: map[string]string{}, seen: map[string]time.Time{}}
	// From the main thread: the claim's lock may wait on a DAC's
	// requests.
	host.WatchFocus(func() { go h.focusLost() })
	host.WatchMediaVolume(func() { go h.readMedia() })
	host.WatchIdle(func(playing, quit bool) bool { return h.idleWithin(playing, quit, idleWait) })
	return h
}

// idleWait is how long the driver waits for a DAC to be let go as MixMusic
// is swiped away, on the main thread, before its process ends: what isn't
// done by then, the next start does (recoverDAC). Tests shorten it.
var idleWait = 500 * time.Millisecond

// idle lets the DAC held go that no music plays to, as the screen goes
// off, MixMusic is left, or swiped away, as a phone may freeze or end
// MixMusic then, with the DAC claimed, before dacGrace passes: at once
// where no stream plays to it; as the stream stops where it plays nothing,
// as for a second after a pause, before the engine stops its output, as a
// focus lost does; and, quitting, has that stream stop now (dacHold's
// stop). One that plays music keeps the DAC, and so does the next track in
// another format. It returns what closes once the DAC is let go, nil where
// nothing is to wait for.
func (h *dacHolder) idle(playing, quit bool) <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch x := h.held; {
	case x == nil, x.busy && playing:
		return nil
	case !x.busy:
		h.stopTimer()
		h.letGoHeld()
		return nil
	default:
		x.now = true
		if quit && x.stop != nil {
			x.stop()
		}
		return x.gone
	}
}

// idleWithin is idle, waiting for the DAC to be let go for wait at most,
// and reports whether it was, or nothing was to wait for.
func (h *dacHolder) idleWithin(playing, quit bool, wait time.Duration) bool {
	done := make(chan struct{})
	var gone <-chan struct{}
	go func() {
		defer close(done)
		gone = h.idle(playing, quit)
	}()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
		return false
	}
	if gone == nil {
		return true
	}
	select {
	case <-gone:
		return true
	case <-t.C:
		return false
	}
}

// stops has the stream that plays to x stop as MixMusic quits with stop,
// which returns at once: the stream's end lets x go (idle). The stream's
// end forgets it.
func (h *dacHolder) stops(x *dacHold, stop func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == x && x.busy {
		x.stop = stop
	}
}

// readMedia reads Android's media volume again, and returns how the
// driver plays it.
func (h *dacHolder) readMedia() mediaLevel {
	l := levelOf(h.host.MediaVolume())
	h.media.Store(&l)
	return l
}

// mediaNow returns how the driver plays Android's media volume, as read
// last.
func (h *dacHolder) mediaNow() mediaLevel {
	if l := h.media.Load(); l != nil {
		return *l
	}
	return h.readMedia()
}

// focusLost lets the DAC held go at once, or as soon as the stream on it
// stops, which the pause for the focus lost does: a call, or another
// app's music, may play on it then, and a phone may freeze a paused app
// with the DAC still claimed.
func (h *dacHolder) focusLost() {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch x := h.held; {
	case x == nil:
	case x.busy:
		x.now = true
	default:
		h.stopTimer()
		h.letGoHeld()
	}
}

// dacHold is a DAC the driver holds: opened, its audio interfaces claimed,
// its descriptors read.
type dacHold struct {
	info dacInfo
	link dacLink
	// ctl makes its control requests: no URB goes on it.
	ctl   usbBus
	dev   *usbaudio.Device
	speed usbaudio.Speed
	// config is the configuration the DAC is in; control its AudioControl
	// interfaces, and audio those and its other audio interfaces, which the
	// link claims; had those of them Android's own driver had before the
	// driver first claimed them, nil where that isn't known
	// (usbdac_giveback.go).
	config         usbaudio.Config
	control, audio []int
	had            []int
	// ranges are the rates of each of its clock sources, by ID, as their
	// RANGE told them, once read.
	ranges map[int][]usbaudio.Range
	// busy is set while a stream plays to it; now once the audio focus
	// was lost while it did, or it played nothing as MixMusic went idle,
	// which lets it go at once as it stops. stop, where set, stops that
	// stream at once, as MixMusic quits (stops); gone closes once the DAC
	// is let go.
	busy, now bool
	stop      func()
	gone      chan struct{}
	// units are the volumes of its own read so far (usbdac_volume.go);
	// tried are those the driver tried since the DAC was plugged in, nil
	// for one that works, else why it isn't used, and floors the quietest
	// levels it found for them, which the holder keeps both;
	// records keep the levels they were found at on disk, and boot is how
	// many times Android has started. The stream's that plays to it, and
	// letGoHeld's once none does.
	units   map[dacUnitID]*dacUnit
	tried   map[dacUnitID]error
	floors  map[dacUnitID]usbaudio.Level
	records *keeper
	boot    int
	// screen reports whether the screen is on, nil where it isn't known,
	// for the log of a gap in its packets.
	screen func() bool
}

// list returns the DACs the driver plays to: those of USB Audio Class 1 or
// 2, not one of Class 3 alone. It forgets the refusals and failures of the
// DACs unplugged, which it asks about again once they're back, but not why
// it can't play a model at all (never).
func (h *dacHolder) list() []dacInfo {
	if h == nil {
		return nil
	}
	all := h.host.DACs()
	var out []dacInfo
	keys := map[string]bool{}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range all {
		keys[d.key()] = true
		if _, ok := h.seen[d.key()]; !ok {
			h.seen[d.key()] = time.Now()
		}
		if d.version == 1 || d.version == 2 {
			d.alias = h.aliases[d.id]
			out = append(out, d)
		}
	}
	for k := range h.seen {
		if !keys[k] {
			delete(h.seen, k)
		}
	}
	for k := range h.refused {
		if !keys[k] {
			delete(h.refused, k)
		}
	}
	for k := range h.failed {
		if !keys[k] {
			delete(h.failed, k)
		}
	}
	for k := range h.tries {
		if !keys[k] {
			delete(h.tries, k)
			delete(h.retry, k)
		}
	}
	for k := range h.tried {
		if !keys[k] {
			delete(h.tried, k)
			delete(h.floors, k)
		}
	}
	clearNotBackBut(keys)
	return out
}

// settling reports whether d, which Android doesn't list as an audio
// device now, may still be, on Android 14 and later: it was plugged in
// less than settleTime ago, as first or again, and the driver doesn't hold
// it, as Android lists no DAC the driver holds.
func (h *dacHolder) settling(d dacInfo) bool {
	if h.host.Level() < 34 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held != nil && h.held.info.key() == d.key() {
		return false
	}
	seen, ok := h.seen[d.key()]
	return ok && time.Since(seen) < settleTime
}

// remember keeps the ID Android lists each DAC of devices by, as
// mergeDACs merged them, for while Android lists it no more.
func (h *dacHolder) remember(devices []usbDevice) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range devices {
		if d.dac != nil && d.android != "" {
			h.aliases[d.dac.id] = d.android
		}
	}
}

// take returns d, held for a stream to play to: the DAC held already, or
// d, opened now, where the user allowed MixMusic to use it. Where the user
// hasn't yet, it has Android ask, and returns ErrUSBAsking until the user
// answers; ErrUSBRefused once the user refused; an error that wraps
// errDeviceGone where d is unplugged; a *dacRetry while it waits to try d
// again after a failure (fail); else why the driver can't play to it,
// until it's plugged in again, or, where it can't play its model at all,
// until letGo.
func (h *dacHolder) take(d dacInfo) (*dacHold, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := d.key()
	if x := h.held; x != nil {
		switch {
		case x.busy:
			return nil, ErrExclusiveBusy
		case x.info.key() == key:
			h.stopTimer()
			x.busy = true
			return x, nil
		}
		h.stopTimer()
		h.letGoHeld()
	}
	switch {
	case h.never[d.model()] != nil:
		return nil, h.never[d.model()]
	case h.refused[key]:
		return nil, ErrUSBRefused
	case h.failed[key] != nil:
		return nil, h.failed[key]
	case h.asking[key] != nil:
		return nil, ErrUSBAsking
	case !d.allowed:
		h.ask(d)
		return nil, ErrUSBAsking
	case h.retry[key] != nil && time.Now().Before(h.retry[key].at):
		return nil, h.retry[key]
	}
	// Not while a recovery at start gives a DAC back (recoverDAC): two
	// links at once take the interfaces from each other as they claim.
	h.records.wait()
	link, err := h.host.Open(d.id)
	switch {
	case errors.Is(err, ErrUSBRefused):
		// Allowed as listed, not as opened: Android asks again.
		h.ask(d)
		return nil, ErrUSBAsking
	case errors.Is(err, errDeviceGone):
		return nil, err
	case err != nil:
		return nil, h.failKey(d, fmt.Errorf("output: the USB device didn't open: %w", err))
	}
	x, err := readHold(d, link)
	if err != nil {
		_ = link.Close()
		if errors.Is(err, errDeviceGone) {
			return nil, err
		}
		return nil, h.failKey(d, err)
	}
	x.records, x.boot = h.records, h.host.Boot()
	// Read before the claim, and on disk: Android's driver plays to the
	// DAC until then, and a MixMusic killed after leaves the record.
	if err := x.keepClaim(); err != nil {
		_ = x.ctl.Close()
		_ = link.Close()
		return nil, h.failKey(d, err)
	}
	if err := link.Claim(); err != nil {
		// What it claimed, it released: Android's driver may need its
		// interfaces bound again.
		_ = x.ctl.Close()
		x.handBack()
		if err = usbErr(err); errors.Is(err, errDeviceGone) {
			return nil, err
		}
		return nil, h.failKey(d, fmt.Errorf("output: the USB device's interfaces weren't claimed: %w", err))
	}
	if h.tried[key] == nil {
		h.tried[key], h.floors[key] = map[dacUnitID]error{}, map[dacUnitID]usbaudio.Level{}
	}
	x.tried, x.floors, x.screen = h.tried[key], h.floors[key], h.host.ScreenOn
	x.busy = true
	h.held = x
	// It's the driver's again: whether Android has it back is for the
	// next give-back.
	clearNotBack(key)
	return x, nil
}

// ask has Android ask the user to allow MixMusic to use d, and keeps the
// answer: a refusal, until d is plugged in again. Its caller holds mu.
func (h *dacHolder) ask(d dacInfo) {
	key := d.key()
	ctx, cancel := context.WithTimeout(context.Background(), askFor)
	q := &question{cancel}
	h.asking[key] = q
	dacLog("asks the user to allow MixMusic to use %s", d.id)
	go func() {
		defer func() {
			if f := answered.Load(); f != nil {
				(*f)()
			}
		}()
		err := h.host.Allow(ctx, d.id)
		answered := ctx.Err() == nil
		cancel()
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.asking[key] != q {
			return // stopped meanwhile
		}
		delete(h.asking, key)
		switch {
		case err == nil:
			dacLog("the user allowed MixMusic to use %s", d.id)
		case errors.Is(err, ErrUSBRefused), !answered:
			// No answer in askFor is none: the stream plays on, through
			// Android, until the DAC is plugged in again.
			dacLog("the user didn't allow MixMusic to use %s: %v", d.id, err)
			h.refused[key] = true
		case errors.Is(err, errDeviceGone):
			dacLog("%s was unplugged as Android asked: %v", d.id, err)
		default:
			// Android couldn't ask: the stream says why, until the DAC is
			// plugged in again.
			dacLog("couldn't ask to use %s: %v", d.id, err)
			h.failed[key] = fmt.Errorf("output: Android didn't ask to allow MixMusic to use the USB device: %w", err)
		}
	}()
}

// state reports whether a stream that waits for d may take it now, nil,
// or why it may not: ErrUSBAsking while Android asks, ErrUSBRefused once
// the user refused, or why the driver can't play to it.
func (h *dacHolder) state(d dacInfo) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := d.key()
	switch {
	case h.held != nil && h.held.info.key() == key:
		return nil
	case h.never[d.model()] != nil:
		return h.never[d.model()]
	case h.refused[key]:
		return ErrUSBRefused
	case h.failed[key] != nil:
		return h.failed[key]
	case h.asking[key] != nil, !d.allowed:
		return ErrUSBAsking
	case h.retry[key] != nil && time.Now().Before(h.retry[key].at):
		return h.retry[key]
	}
	return nil
}

// fail lets x go at once, as a stream failed to play to it for err:
// Android may play to the DAC again meanwhile, and a stream that plays
// through Android would play to it silent while the driver held it. It
// returns why the driver doesn't play to the DAC now: a *dacRetry, or err
// itself once it failed for the last time, or for good.
func (h *dacHolder) fail(x *dacHold, err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == x {
		h.stopTimer()
		h.letGoHeld()
	}
	return h.failKey(x.info, err)
}

// failKey records that the driver failed to play to the DAC d for err,
// and returns why it doesn't now: a *dacRetry, to try it again after the
// next of retryWaits, or err once it failed after them all, or for good,
// as for no format it plays, until it's plugged in again. Where no plug-in
// changes it, as for implicit feedback or a configuration of Class 3, it
// keeps err for d's model, until letGo. Its caller holds mu.
func (h *dacHolder) failKey(d dacInfo, err error) error {
	key := d.key()
	n := h.tries[key]
	h.tries[key] = n + 1
	switch {
	case errors.Is(err, ErrUSBImplicit), errors.Is(err, errDACClass):
		dacLog("plays to %s no more: %v", d.id, err)
		delete(h.retry, key)
		h.never[d.model()] = err
		return err
	case n >= len(retryWaits), errors.Is(err, ErrExclusiveFormat), errors.Is(err, errDACSpeed):
		dacLog("plays to %s no more until it's plugged in again: %v", d.id, err)
		delete(h.retry, key)
		h.failed[key] = err
		return err
	}
	dacLog("tries %s again in %v: %v", d.id, retryWaits[n], err)
	h.retry[key] = &dacRetry{at: time.Now().Add(retryWaits[n]), err: err}
	return h.retry[key]
}

// provenTime is how long a stream plays to a DAC with its URBs through
// before the driver forgets the DAC's failures: a glitch hours apart is a
// first again, not the last try. Tests shorten it.
var provenTime = 10 * time.Second

// proven forgets the failures of x's DAC, as a stream played to it well
// for provenTime.
func (h *dacHolder) proven(x *dacHold) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.tries, x.info.key())
	delete(h.retry, x.info.key())
}

// lastTry reports whether the next try of d is the last, with shorter
// URBs.
func (h *dacHolder) lastTry(d dacInfo) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.tries[d.key()] >= len(retryWaits)
}

// retryAt returns when the driver tries d again, or the zero time where
// it doesn't wait to.
func (h *dacHolder) retryAt(d dacInfo) time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.retry[d.key()]; r != nil {
		return r.at
	}
	return time.Time{}
}

// give gives back x, which a stream played to and stopped: the driver
// holds it on for dacGrace, for the next stream.
func (h *dacHolder) give(x *dacHold) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held != x {
		return
	}
	x.busy, x.stop = false, nil
	// A stream played to it and stopped: the next failure is a first.
	delete(h.tries, x.info.key())
	delete(h.retry, x.info.key())
	h.stopTimer()
	if x.now {
		h.letGoHeld()
		return
	}
	h.timer = time.AfterFunc(dacGrace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.held == x && !x.busy {
			h.letGoHeld()
		}
	})
}

// drop lets x go at once, as its DAC is gone or failed.
func (h *dacHolder) drop(x *dacHold) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == x {
		h.stopTimer()
		h.letGoHeld()
	}
}

// letGo lets the DAC held go, unless a stream plays to it, stops waiting
// for answers, and forgets the refusals and failures, and why it can't
// play a model at all: a stream asks for something else, as with Exclusive
// mode off, and one that asks for the DAC afterwards asks for it again, and
// tries it again. Turning Exclusive mode off and on so is how the user has
// a DAC tried again that MixMusic's driver gave up on for its model.
func (h *dacHolder) letGo() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, q := range h.asking {
		q.cancel()
		delete(h.asking, k)
	}
	clear(h.refused)
	clear(h.failed)
	clear(h.never)
	clear(h.tries)
	clear(h.retry)
	clear(h.tried)
	clear(h.floors)
	if h.held != nil && !h.held.busy {
		h.stopTimer()
		h.letGoHeld()
	}
}

func (h *dacHolder) stopTimer() {
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
}

// letGoHeld gives the DAC held back the levels of its own volume, which
// Android leaves as they are, releases its streaming interfaces first and
// AudioControl last, for Android's own driver to take them again, and
// closes it. Its caller holds mu.
func (h *dacHolder) letGoHeld() {
	x := h.held
	h.held = nil
	if err := x.volumesBack(); err != nil {
		dacLog("%s: its own volume didn't go back: %v", x.info.id, err)
	}
	if err := x.ctl.Close(); err != nil {
		dacLog("%s: %v", x.info.id, err)
	}
	x.handBack()
	dacLog("let %s go", x.info.id)
	close(x.gone)
}

// dacLog logs what the driver does, in MixMusic's log, which Settings ›
// About saves: tests silence it.
var dacLog = func(format string, args ...any) { log.Printf("usb dac: "+format, args...) }

// controlTimeout is how long a control request to a DAC waits.
const controlTimeout = time.Second

// control makes the control request s on bus: with data, its data to the
// device, or else, for a request from it, room for s.Length bytes, which
// it returns as the device answered.
func control(bus usbBus, s usbaudio.Setup, data []byte) ([]byte, error) {
	return controlWithin(bus, s, data, controlTimeout)
}

// controlWithin makes the control request s on bus, as control does,
// waiting for its answer for wait at most.
func controlWithin(bus usbBus, s usbaudio.Setup, data []byte, wait time.Duration) ([]byte, error) {
	if data == nil {
		data = make([]byte, s.Length)
	}
	n, err := bus.Control(s.RequestType, s.Request, s.Value, s.Index, data, wait)
	if err != nil {
		return nil, err
	}
	return data[:n], nil
}

// usbErr returns err, wrapping errDeviceGone too where usbfs says the
// device is gone.
func usbErr(err error) error {
	if errors.Is(err, usbfs.ErrGone) && !errors.Is(err, errDeviceGone) {
		return fmt.Errorf("%w: %w", errDeviceGone, err)
	}
	return err
}

// readHold reads the DAC d that link opened: its descriptors, the
// configuration it's in, and its speed, over a bus of its own for control
// requests.
func readHold(d dacInfo, link dacLink) (*dacHold, error) {
	raw, err := link.Descriptors()
	if err != nil {
		return nil, usbErr(fmt.Errorf("output: the USB device's descriptors: %w", err))
	}
	dev, err := usbaudio.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("output: the USB device's descriptors: %w", err)
	}
	ctl, err := link.Bus(usbfs.Config{URBs: 1, Packets: 1, Bytes: 1})
	if err != nil {
		return nil, usbErr(fmt.Errorf("output: the USB device's transport: %w", err))
	}
	x := &dacHold{info: d, link: link, ctl: ctl, dev: dev, ranges: map[int][]usbaudio.Range{}, units: map[dacUnitID]*dacUnit{},
		gone: make(chan struct{})}
	if x.speed, err = busSpeed(ctl, dev); err != nil {
		_ = ctl.Close()
		return nil, usbErr(err)
	}
	x.config = activeConfig(ctl, dev)
	x.control, x.audio = audioInterfaces(raw, x.config.Value)
	dacLog("opened %s, %04x:%04x, at %v, in configuration %d", d.id, dev.Vendor, dev.Product, usbfs.Speed(x.speed),
		x.config.Value)
	return x, nil
}

// The standard requests read here (USB 2.0 9.4): GET_DESCRIPTOR of the
// device qualifier, and GET_CONFIGURATION.
const (
	getFromDevice    = 0x80
	getDescriptor    = 0x06
	deviceQualifier  = 0x06
	getConfiguration = 0x08
)

// busSpeed returns the speed d runs at, as usbfs tells it. Linux before
// 4.13, as on some phones of Android 8 and 9, doesn't: there a device of
// USB 1.1 runs at full speed, and one of USB 2.0 or 3 at high speed where
// it answers GET_DESCRIPTOR of its device qualifier, which a device of
// full speed alone stalls (USB 2.0 9.6.2), as those phones' ports run at
// high speed, not super speed, which a device of USB 3 tells all the same.
func busSpeed(bus usbBus, d *usbaudio.Device) (usbaudio.Speed, error) {
	s, err := bus.Speed()
	switch {
	case err == nil:
		return usbaudio.Speed(s), nil
	case !errors.Is(err, errors.ErrUnsupported):
		return 0, fmt.Errorf("output: the USB device's speed: %w", err)
	case d.USB < 0x0200:
		return usbaudio.FullSpeed, nil
	}
	q, err := control(bus, usbaudio.Setup{RequestType: getFromDevice, Request: getDescriptor, Value: deviceQualifier << 8, Length: 10}, nil)
	switch {
	case err == nil && len(q) >= 2 && q[1] == deviceQualifier:
		return usbaudio.HighSpeed, nil
	case errors.Is(err, usbfs.EPIPE):
		return usbaudio.FullSpeed, nil
	case err != nil:
		return 0, fmt.Errorf("output: the USB device's speed: %w", err)
	}
	return 0, fmt.Errorf("output: the USB device's speed: a device qualifier of % x", q)
}

// activeConfig returns the configuration of d the DAC is in, as
// GET_CONFIGURATION answers, or its first where it doesn't answer.
func activeConfig(bus usbBus, d *usbaudio.Device) usbaudio.Config {
	b, err := control(bus, usbaudio.Setup{RequestType: getFromDevice, Request: getConfiguration, Length: 1}, nil)
	if err == nil && len(b) == 1 {
		for _, c := range d.Configs {
			if c.Value == int(b[0]) {
				return c
			}
		}
	}
	return d.Configs[0]
}

// sampleOf returns the samples of usbaudio that f is, or NoSample.
func sampleOf(f sampleFormat) usbaudio.Sample {
	switch f {
	case int16Samples:
		return usbaudio.Int16
	case packed24Samples:
		return usbaudio.Packed24
	case int24Samples:
		return usbaudio.Int24
	case int32Samples:
		return usbaudio.Int32
	case float32Samples:
		return usbaudio.Float32
	}
	return usbaudio.NoSample
}

// dacChoice is how the driver plays to a DAC: the stream and alt setting
// of its function fn, in samples of format, at rate; on USB Audio Class 2,
// of the clock source src, which the clock selector sel, where a request
// sets one, picks at pin, from 1. On Class 1 there are none: the alt
// setting's endpoint takes the rate.
type dacChoice struct {
	fn       usbaudio.Function
	stream   usbaudio.Stream
	alt      usbaudio.Alt
	format   sampleFormat
	rate     int
	src, sel int
	pin      int
}

// choose returns how the driver plays a track of bits at rate to x: as
// output's choose has it on computers, at the first of exclusiveRates the
// DAC takes, in the first of formatsFor(bits) it takes at it, in stereo,
// in the lowest alt setting of the first stream that plays it, as
// usbaudio's AltFor finds it: of USB Audio Class 2, at a rate of its
// clock's, which its RANGE tells, read once; of Class 1, at one of the
// rates the alt setting lists. At a rate, among the alt settings that hold
// the track's bits (holdsTrack), one that keeps the DAC's own rate, by its
// feedback or as the DAC follows the host, wins in any format over an
// asynchronous one with no feedback endpoint, which AltFor takes last,
// played at the nominal rate (unfed), as 24 bits in 3 bytes with feedback
// over 24 in 4 without; then so among those that don't, as 16 bits for a
// track of 24, which the nominal rate's few clicks don't outweigh.
// Where the DAC takes none, it returns ErrUSBImplicit for a DAC whose alt
// settings tell their rate by implicit feedback, which AltFor never takes
// (toldImplicitly), else ErrExclusiveFormat; and an error where it is in
// its configuration of Class 3.
func (x *dacHold) choose(rate, bits int) (dacChoice, error) {
	if x.speed != usbaudio.FullSpeed && x.speed != usbaudio.HighSpeed {
		return dacChoice{}, fmt.Errorf("%w: it runs at %v", errDACSpeed, usbfs.Speed(x.speed))
	}
	var fns []usbaudio.Function
	for _, fn := range x.config.Functions {
		if len(fn.Playback()) > 0 {
			fns = append(fns, fn)
		}
	}
	switch {
	case len(fns) == 0 && x.config.Class3:
		return dacChoice{}, fmt.Errorf("%w: it is in its configuration of Class 3", errDACClass)
	case len(fns) == 0:
		return dacChoice{}, ErrExclusiveFormat
	}
	// playable is a stream of fn that may play a rate: on Class 2, by the
	// clock source src, of the rates clock, which the selector sel picks
	// at pin.
	type playable struct {
		fn            usbaudio.Function
		st            usbaudio.Stream
		clock         []usbaudio.Range
		src, sel, pin int
	}
	formats := formatsFor(bits)
	for _, r := range exclusiveRates(rate) {
		var at []playable
		for _, fn := range fns {
			for _, st := range fn.Playback() {
				p := playable{fn: fn, st: fitPackets(st, x.speed)}
				if fn.Version == usbaudio.V2 {
					if p.src, p.sel, p.pin = x.sourceFor(fn, st, r); p.src == 0 {
						continue
					}
					p.clock = x.ranges[p.src]
				}
				at = append(at, p)
			}
		}
		for _, holding := range []bool{true, false} {
			for _, nominal := range []bool{false, true} {
				for _, f := range formats {
					for _, p := range at {
						a, ok := p.st.AltFor(sampleOf(f), 2, r, p.clock, x.speed)
						if ok && holdsTrack(f, a, bits) == holding && (nominal || !unfed(a)) {
							return dacChoice{fn: p.fn, stream: p.st, alt: a, format: f, rate: r, src: p.src, sel: p.sel, pin: p.pin}, nil
						}
					}
				}
			}
		}
	}
	if toldImplicitly(fns) {
		return dacChoice{}, ErrUSBImplicit
	}
	return dacChoice{}, ErrExclusiveFormat
}

// toldImplicitly reports whether each alt setting of fns that plays stereo
// in samples the driver packs tells its rate by implicit feedback, as no
// other could play then, whatever the rate: where another is there, the
// driver failed to play it for another reason, as a clock that didn't
// answer, which a replug may change.
func toldImplicitly(fns []usbaudio.Function) bool {
	implicit := false
	for _, fn := range fns {
		for _, st := range fn.Playback() {
			for _, a := range st.Alts {
				switch {
				case a.Channels != 2 || a.Sample() == usbaudio.NoSample:
				case !a.Implicit:
					return false
				default:
					implicit = true
				}
			}
		}
	}
	return implicit
}

// holdsBits reports whether samples of f hold a track's of bits, 0 for
// floats or none known, as Track info tells it: integers hold integers of
// as many bits or fewer, and floats hold integers of 24 bits or fewer, and
// floats.
func holdsBits(f sampleFormat, bits int) bool {
	if f.float {
		return bits <= 24
	}
	return bits > 0 && bits <= f.bits
}

// holdsTrack reports whether the alt setting a, in samples of f, holds a
// track's of bits: f does, and a's bits do, where it tells them, as one of
// 16 bits in 4 bytes, which plays in f of 24 bits in 4, doesn't hold a
// track of 24, and Track info says it rounds it.
func holdsTrack(f sampleFormat, a usbaudio.Alt, bits int) bool {
	return holdsBits(f, bits) && (f.float || a.Bits == 0 || a.Bits >= bits)
}

// unfed reports whether a plays asynchronously with no feedback endpoint:
// at the nominal rate, as Linux plays it, as nothing tells the DAC's own,
// so that it may click now and then as the two drift apart.
func unfed(a usbaudio.Alt) bool {
	return a.Endpoint.Sync() == usbaudio.Async && a.Feedback == nil
}

// fullSpeedMost is the most bytes a packet of an isochronous endpoint
// holds at full speed (USB 2.0 5.6.3): Linux cuts a wMaxPacketSize larger
// to it as it reads the descriptors, and refuses a URB whose packets are
// larger.
const fullSpeedMost = 1023

// fitPackets returns st with no alt setting's packets larger than a packet
// holds at speed: 1,023 bytes at full speed, where a descriptor may say
// more. A format whose frames need more at a rate then doesn't play at it,
// as 24 bits in 4 bytes at 176.4 kHz in stereo, 1,416 bytes a millisecond.
func fitPackets(st usbaudio.Stream, speed usbaudio.Speed) usbaudio.Stream {
	if speed != usbaudio.FullSpeed {
		return st
	}
	alts := slices.Clone(st.Alts)
	for i := range alts {
		if e := &alts[i].Endpoint; e.Bytes(speed) > fullSpeedMost {
			e.MaxPacket = fullSpeedMost
		}
	}
	st.Alts = alts
	return st
}

// sourceFor returns the clock source of fn the stream st plays at rate
// by, 0 for none: the source of the clock its terminal names, or, for a
// clock selector a request sets, the first source of its pins whose rates
// have rate, with the selector and the pin, from 1; for one no request
// sets, the source of its pin now.
func (x *dacHold) sourceFor(fn usbaudio.Function, st usbaudio.Stream, rate int) (src, sel, pin int) {
	if len(st.Alts) == 0 {
		return 0, 0, 0
	}
	id := fn.ClockOf(st.Alts[0])
	c, ok := fn.Clock(id)
	switch {
	case !ok:
		return 0, 0, 0
	case c.Kind == usbaudio.ClockSource:
		x.readRanges(fn, id)
		return id, 0, 0
	case c.Kind != usbaudio.ClockSelector:
		return 0, 0, 0
	case !c.Selects():
		b, err := control(x.ctl, usbaudio.SelectorPin(fn.Interface, id), nil)
		if err != nil || len(b) != 1 || int(b[0]) < 1 || int(b[0]) > len(c.Sources) {
			return 0, 0, 0
		}
		s := c.Sources[b[0]-1]
		if sc, ok := fn.Clock(s); !ok || sc.Kind != usbaudio.ClockSource {
			return 0, 0, 0
		}
		x.readRanges(fn, s)
		return s, 0, 0
	}
	for i, s := range c.Sources {
		if sc, ok := fn.Clock(s); !ok || sc.Kind != usbaudio.ClockSource {
			continue
		}
		x.readRanges(fn, s)
		if slices.ContainsFunc(x.ranges[s], func(r usbaudio.Range) bool { return r.Takes(rate) }) {
			return s, id, i + 1
		}
	}
	return 0, 0, 0
}

// readRanges reads the rates of fn's clock source src, as its RANGE
// answers, once: its length first, then the whole of it, as Linux asks it;
// or its rate now, where it answers no RANGE.
func (x *dacHold) readRanges(fn usbaudio.Function, src int) {
	if _, ok := x.ranges[src]; ok {
		return
	}
	ranges, err := func() ([]usbaudio.Range, error) {
		head, err := control(x.ctl, usbaudio.ClockRanges(fn.Interface, src, 2), nil)
		if err != nil {
			return nil, err
		}
		n, err := usbaudio.RangesLength(head)
		if err != nil {
			return nil, err
		}
		all, err := control(x.ctl, usbaudio.ClockRanges(fn.Interface, src, n), nil)
		if err != nil {
			return nil, err
		}
		return usbaudio.ParseRanges(all)
	}()
	if err != nil {
		dacLog("%s: clock %d's RANGE: %v", x.info.id, src, err)
		ranges = nil
		if b, err := control(x.ctl, usbaudio.ClockRate(fn.Interface, src), nil); err == nil {
			if r, err := usbaudio.ParseRate(b); err == nil && r > 0 {
				ranges = []usbaudio.Range{{Min: uint32(r), Max: uint32(r)}}
			}
		}
	}
	dacLog("%s: clock %d plays at %v", x.info.id, src, ranges)
	x.ranges[src] = ranges
}

// clockSettle is how long a DAC's clock takes to settle at a rate set, in
// alt setting 0, before its stream starts; clockTries how many times its
// CLOCK_VALID is read, clockSettle apart, until the clock tells it valid.
// Tests shorten it.
var (
	clockSettle = 40 * time.Millisecond
	clockTries  = 5
)

// setClock sets the DAC's clock for c, with the stream's interface in alt
// setting 0: the selector's pin, and the source's rate, where a request
// sets it. It reads the rate back, which a DAC may tell wrong, and logs
// it where it differs, as Linux does; once the clock settled, it waits
// for it to tell it valid, where it tells it.
func (x *dacHold) setClock(c dacChoice) error {
	iface := c.fn.Interface
	if c.sel != 0 {
		s, data := usbaudio.SetSelectorPin(iface, c.sel, c.pin)
		if _, err := control(x.ctl, s, data); err != nil {
			return usbErr(fmt.Errorf("output: the USB device's clock selector: %w", err))
		}
	}
	src, _ := c.fn.Clock(c.src)
	if src.SetsRate() {
		s, data := usbaudio.SetClockRate(iface, c.src, c.rate)
		if _, err := control(x.ctl, s, data); err != nil {
			return usbErr(fmt.Errorf("output: the USB device's clock at %d Hz: %w", c.rate, err))
		}
	}
	if b, err := control(x.ctl, usbaudio.ClockRate(iface, c.src), nil); err == nil {
		if r, err := usbaudio.ParseRate(b); err == nil && r != c.rate {
			dacLog("%s: clock %d reads %d Hz back, set to %d", x.info.id, c.src, r, c.rate)
		}
	}
	for try := 1; ; try++ {
		time.Sleep(clockSettle)
		if !src.TellsValid() {
			return nil
		}
		b, err := control(x.ctl, usbaudio.ClockValid(iface, c.src), nil)
		if err != nil {
			return usbErr(fmt.Errorf("output: the USB device's clock: %w", err))
		}
		if ok, err := usbaudio.ParseValid(b); err == nil && ok {
			return nil
		}
		if try >= clockTries {
			return fmt.Errorf("output: the USB device's clock isn't valid at %d Hz", c.rate)
		}
	}
}

// altSettle is how long a DAC of USB Audio Class 1 has in its streaming
// alt setting before its rate is set, which cheap dongles need, as Linux's
// quirks have it for some: 50 ms. rateReadTimeout is how long the driver
// waits for such a DAC to tell the rate set back, which many can't: a DAC
// answers in a few milliseconds, and one that never does would hold the
// stream's start for controlTimeout. Tests shorten altSettle.
var altSettle = 50 * time.Millisecond

const rateReadTimeout = 200 * time.Millisecond

// setEndpointRate sets the rate of c on a DAC of USB Audio Class 1, whose
// data endpoint takes it, where it does (RateControl): with its alt setting
// chosen, after altSettle, as the endpoint is there only then. It reads
// the rate back, and logs it where it differs, as a DAC may tell it wrong,
// or where the DAC can't tell it, as many can't: neither fails.
func (x *dacHold) setEndpointRate(c dacChoice) error {
	time.Sleep(altSettle)
	if !c.alt.RateControl {
		return nil
	}
	ep := c.alt.Endpoint.Address
	s, data := usbaudio.SetEndpointRate(ep, c.rate)
	if _, err := control(x.ctl, s, data); err != nil {
		return usbErr(fmt.Errorf("output: the USB device's rate of %d Hz: %w", c.rate, err))
	}
	b, err := controlWithin(x.ctl, usbaudio.EndpointRate(ep), nil, rateReadTimeout)
	r := 0
	if err == nil {
		r, err = usbaudio.ParseRate(b)
	}
	switch {
	case err != nil:
		dacLog("%s: endpoint %#x doesn't tell its rate back: %v", x.info.id, ep, err)
	case r != c.rate:
		dacLog("%s: endpoint %#x reads %d Hz back, set to %d", x.info.id, ep, r, c.rate)
	}
	return nil
}
