//go:build windows && (amd64 || arm64)

package output

// Other apps' sound on Windows (#670): the audio sessions, one for each app
// that plays on a device, of the device MixMusic plays on and of the
// default communications device. A session counts while it is active, not
// muted, and its peak meter rises above SoundThreshold, and isn't one of
// MixMusic's own processes or the system's sounds. The sessions are listed
// again each second, and read each 100 ms while one of another app is
// active, keeping the highest peak of the last 250 ms. The system tells
// when a call holds a communications stream open, through
// IAudioVolumeDuckNotification.

import (
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// OtherSoundAvailable reports true: every 64-bit Windows lists the audio
// sessions of its devices.
func OtherSoundAvailable() bool { return true }

// WatchOtherSound reads what other apps play, as o says, until stop: it
// tells o.Changed each time the reading changes. It returns once the
// reading runs, or why it can't.
func WatchOtherSound(o WatchOptions) (stop func(), err error) {
	w := &soundWatch{o: o, stop: make(chan struct{}), done: make(chan struct{}), wake: make(chan struct{}, 1)}
	w.duck = &duckNotifier{vtbl: duckMethods(), wake: w.wake}
	ready := make(chan error, 1)
	go func() {
		defer close(w.done)
		w.run(ready)
	}()
	if err := <-ready; err != nil {
		<-w.done
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() { close(w.stop) })
		<-w.done
	}, nil
}

// soundWatch is a reading of what other apps play.
type soundWatch struct {
	o          WatchOptions
	stop, done chan struct{}
	// wake has the reading look again at once, as the system tells a call
	// began or ended.
	wake chan struct{}
	duck *duckNotifier
}

// duckNotifier is the COM object the system tells of calls: its first
// word is its vtable. The system calls it from a thread of its own.
type duckNotifier struct {
	vtbl *duckVtbl
	// calls is the count of communications sessions the system told last.
	calls atomic.Int32
	wake  chan struct{}
}

type duckVtbl struct {
	iUnknownVtbl
	onVolumeDuck, onVolumeUnduck uintptr
}

// duckMethods are the vtable of every notifier. It counts no references:
// the reading keeps it while it is registered.
var duckMethods = sync.OnceValue(func() *duckVtbl {
	poke := func(n *duckNotifier) {
		select {
		case n.wake <- struct{}{}:
		default:
		}
	}
	return &duckVtbl{
		iUnknownVtbl: iUnknownVtbl{
			queryInterface: syscall.NewCallback(func(this *duckNotifier, iid *guid, out *uintptr) uintptr {
				switch *iid {
				case iidIUnknown, iidIAudioVolumeDuckNotifier:
					*out = uintptr(unsafe.Pointer(this))
					return sOK
				}
				*out = 0
				return eNoInterface
			}),
			addRef:  syscall.NewCallback(func(*duckNotifier) uintptr { return 1 }),
			release: syscall.NewCallback(func(*duckNotifier) uintptr { return 1 }),
		},
		onVolumeDuck: syscall.NewCallback(func(this *duckNotifier, _ uintptr, calls uintptr) uintptr {
			this.calls.Store(int32(uint32(calls)))
			poke(this)
			return sOK
		}),
		onVolumeUnduck: syscall.NewCallback(func(this *duckNotifier, _ uintptr) uintptr {
			this.calls.Store(0)
			poke(this)
			return sOK
		}),
	}
})

// sessionProbe is a session of another app, to read.
type sessionProbe struct {
	control *iAudioSessionControl
	meter   *iAudioMeterInformation
	volume  *iSimpleAudioVolume
	pid     uint32
}

func (p *sessionProbe) release() {
	if p.volume != nil {
		p.volume.release()
	}
	p.meter.release()
	p.control.release()
}

// read returns whether the session makes sound that counts: whether it is
// active and not muted, and its peak as heard, which is the meter's times
// the session's own volume: the meter reads the stream before the volume
// and the mute of its session (TestSessionMeter checks it).
func (p *sessionProbe) read() (active bool, peak float32) {
	if st, err := p.control.state(); err != nil || st != audioSessionStateActive {
		return false, 0
	}
	if p.volume != nil {
		if muted, err := p.volume.muted(); err == nil && muted {
			return false, 0
		}
	}
	peak, _ = p.meter.peak()
	if p.volume != nil {
		if level, err := p.volume.masterVolume(); err == nil {
			peak *= min(max(level, 0), 1)
		}
	}
	return true, peak
}

// listSessions returns the sessions of the device whose manager is m that
// are of other apps: not those of the processes in exclude, of process 0,
// or of the system's sounds, nor those whose meter can't be had.
func listSessions(m *iAudioSessionManager2, exclude map[uint32]bool) []*sessionProbe {
	all, err := m.sessions()
	if err != nil {
		return nil
	}
	defer all.release()
	n, err := all.count()
	if err != nil {
		return nil
	}
	var probes []*sessionProbe
	for i := range n {
		c, err := all.item(i)
		if err != nil {
			continue
		}
		c2, err := c.asControl2()
		c.release()
		if err != nil {
			continue
		}
		pid, err := c2.processID()
		if err != nil || pid == 0 || exclude[pid] || c2.systemSounds() {
			c2.release()
			continue
		}
		meter, err := c2.meter()
		if err != nil {
			c2.release()
			continue
		}
		vol, _ := c2.volume()
		probes = append(probes, &sessionProbe{control: c2, meter: meter, volume: vol, pid: pid})
	}
	return probes
}

// watched are the devices a reading covers, by endpoint ID, with the
// session manager of each.
type watched struct {
	e *iMMDeviceEnumerator
	// managers are the managers of the devices read now, by endpoint ID.
	managers map[string]*iAudioSessionManager2
	// duckOn is the device whose manager the notifier is registered with.
	duckOn string
}

// deviceIDs returns the endpoint IDs of the device MixMusic plays on and
// of the default communications device, the first as well when it is the
// default: the device named, while it is active, else the default one.
func (w *soundWatch) deviceIDs(e *iMMDeviceEnumerator) (playing, comms string) {
	idOf := func(d *iMMDevice, err error) string {
		if err != nil {
			return ""
		}
		defer d.release()
		id, _ := d.id()
		return id
	}
	var chosen string
	if w.o.Device != nil {
		chosen = w.o.Device()
	}
	if chosen != "" {
		if d, err := e.device(chosen); err == nil {
			if st, serr := d.state(); serr == nil && st == deviceStateActive {
				playing, _ = d.id()
			}
			d.release()
		}
	}
	if playing == "" {
		playing = idOf(e.defaultRender())
	}
	if !w.o.NoCommunications {
		comms = idOf(e.renderRole(eCommunications))
	}
	return playing, comms
}

// manage has the managers be those of the devices ids, and the notifier
// registered with the communications device comms: one that left is
// released, one new made.
func (wd *watched) manage(w *soundWatch, ids []string, comms string) {
	for id, m := range wd.managers {
		if slices.Contains(ids, id) {
			continue
		}
		if wd.duckOn == id {
			m.unregisterDuck(w.duck)
			wd.duckOn = ""
		}
		m.release()
		delete(wd.managers, id)
	}
	for _, id := range ids {
		if wd.managers[id] != nil {
			continue
		}
		d, err := wd.e.device(id)
		if err != nil {
			continue
		}
		m, err := d.sessionManager()
		d.release()
		if err == nil {
			wd.managers[id] = m
		}
	}
	if wd.duckOn != comms {
		if old := wd.managers[wd.duckOn]; old != nil {
			old.unregisterDuck(w.duck)
		}
		wd.duckOn = ""
		w.duck.calls.Store(0)
		if m := wd.managers[comms]; m != nil && comms != "" && m.registerDuck(w.duck) == nil {
			wd.duckOn = comms
		}
	}
}

// close releases the managers, after the notifier is unregistered.
func (wd *watched) close(w *soundWatch) {
	if m := wd.managers[wd.duckOn]; m != nil {
		m.unregisterDuck(w.duck)
	}
	for _, m := range wd.managers {
		m.release()
	}
}

// run reads what other apps play until stop, from a thread of its own with
// COM set up. It tells ready once it reads, or why it can't.
func (w *soundWatch) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	undo, err := initCOM()
	if err != nil {
		ready <- err
		return
	}
	defer undo()
	e, err := newDeviceEnumerator()
	if err != nil {
		ready <- err
		return
	}
	defer e.release()
	ready <- nil

	wd := &watched{e: e, managers: map[string]*iAudioSessionManager2{}}
	defer wd.close(w)
	var (
		probes   []*sessionProbe
		listedAt time.Time
		hold     peakHold
		last     OtherSound
		told     bool
		started  = time.Now()
		timer    = time.NewTimer(0)
	)
	defer timer.Stop()
	defer func() {
		for _, p := range probes {
			p.release()
		}
	}()
	for {
		select {
		case <-w.stop:
			return
		case <-w.wake:
		case <-timer.C:
		}
		now := time.Now()
		if listedAt.IsZero() || now.Sub(listedAt) >= idleEvery {
			listedAt = now
			for _, p := range probes {
				p.release()
			}
			probes = w.list(wd)
		}
		var active bool
		var peak float32
		for _, p := range probes {
			if a, v := p.read(); a {
				active, peak = true, max(peak, v)
			}
		}
		if active {
			hold.add(now, peak)
		} else {
			hold.reset()
		}
		cur := OtherSound{Sound: active && hold.high(now) > SoundThreshold, Call: w.duck.calls.Load() > 0}
		// The first reading is told once the peaks of a first moment are
		// in, even when nothing plays, so that a listener knows what was
		// playing as it began to listen.
		if (cur != last || !told) && now.Sub(started) >= holdFor {
			last, told = cur, true
			if w.o.Changed != nil {
				w.o.Changed(cur)
			}
		}
		every := idleEvery
		if active {
			every = busyEvery
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(every)
	}
}

// list reads the devices again, and returns the sessions of other apps on
// them.
func (w *soundWatch) list(wd *watched) []*sessionProbe {
	playing, comms := w.deviceIDs(wd.e)
	ids := []string{}
	for _, id := range []string{playing, comms} {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	wd.manage(w, ids, comms)
	var exclude map[uint32]bool
	if w.o.Exclude != nil {
		exclude = w.o.Exclude()
	}
	var probes []*sessionProbe
	for _, id := range ids {
		if m := wd.managers[id]; m != nil {
			probes = append(probes, listSessions(m, exclude)...)
		}
	}
	return probes
}
