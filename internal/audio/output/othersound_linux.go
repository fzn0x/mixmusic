//go:build linux && !android && (amd64 || arm64)

package output

// Other apps' sound on Linux (#671): PulseAudio's sink inputs, the streams
// that play on its sinks, which PipeWire's PulseAudio server lists as
// well. A stream counts while it isn't corked, plays on the sink MixMusic
// plays on, and is another app's: not one of MixMusic's own, which carry
// its name (pulseApp), nor one the server's modules play, which no client
// has, nor an event's sound, such as a notification's. A stream that says
// it is a call's (media.role "phone") counts on any sink, as a call. That
// is an open stream, not a sound: an app that keeps a silent stream
// uncorked counts as well, as only recording each app's stream would tell
// how loud it plays. The reading follows the server's events on its sink
// inputs, sinks and default sink, so it reacts in a moment, and lists the
// streams again each second all the same, as the device chosen can change.

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
)

// pulseApp is the name MixMusic's clients of PulseAudio give themselves,
// which their streams carry as application.name. The reading knows
// MixMusic's own streams by it, rather than by the process's ID, which a
// sandboxed app tells as it is in its sandbox.
const pulseApp = "MixMusic"

const (
	// paInvalidIndex is PA_INVALID_INDEX: the client of a stream that a
	// module of the server plays, or a sink that isn't there.
	paInvalidIndex = ^uint32(0)

	// The events the reading follows: PA_SUBSCRIPTION_MASK_SINK,
	// PA_SUBSCRIPTION_MASK_SINK_INPUT and PA_SUBSCRIPTION_MASK_SERVER.
	paSubscriptionMaskSink      = 0x0001
	paSubscriptionMaskSinkInput = 0x0004
	paSubscriptionMaskServer    = 0x0080
)

// paSinkInputInfo is the start of pa_sink_input_info, as 64-bit systems
// lay it out: all its fields the reading reads, up to whether it is
// corked.
type paSinkInputInfo struct {
	index          uint32
	name           *byte
	ownerModule    uint32
	client         uint32
	sink           uint32
	sampleSpec     paSampleSpec
	channelMap     paChannelMap
	volume         paCVolume
	bufferUsec     uint64
	sinkUsec       uint64
	resampleMethod *byte
	driver         *byte
	mute           int32
	proplist       uintptr
	corked         int32
}

var (
	watchOnce sync.Once
	watchErr  error

	paMainloopPrepare             func(m uintptr, timeout int32) int32
	paMainloopPoll                func(m uintptr) int32
	paMainloopDispatch            func(m uintptr) int32
	paMainloopWakeup              func(m uintptr)
	paContextSetSubscribeCallback func(c uintptr, cb uintptr, userdata uintptr)
	paContextSubscribe            func(c uintptr, mask uint32, cb uintptr, userdata uintptr) uintptr
	paContextGetSinkInputInfoList func(c uintptr, cb uintptr, userdata uintptr) uintptr

	// The callbacks of the readings, made once, as callbacks are limited:
	// each finds its reading by the userdata it is given (pulseWatches).
	inputCallback, watchSinkCallback, subscribeCallback uintptr

	pulseWatches sync.Map // id → *pulseWatch
	pulseWatchID atomic.Uintptr
)

// loadPulseWatch loads what of PulseAudio's library the reading needs,
// beside its introspection.
func loadPulseWatch() error {
	watchOnce.Do(func() {
		if watchErr = loadIntrospect(); watchErr != nil {
			return
		}
		lib, err := purego.Dlopen("libpulse.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			watchErr = err
			return
		}
		purego.RegisterLibFunc(&paMainloopPrepare, lib, "pa_mainloop_prepare")
		purego.RegisterLibFunc(&paMainloopPoll, lib, "pa_mainloop_poll")
		purego.RegisterLibFunc(&paMainloopDispatch, lib, "pa_mainloop_dispatch")
		purego.RegisterLibFunc(&paMainloopWakeup, lib, "pa_mainloop_wakeup")
		purego.RegisterLibFunc(&paContextSetSubscribeCallback, lib, "pa_context_set_subscribe_callback")
		purego.RegisterLibFunc(&paContextSubscribe, lib, "pa_context_subscribe")
		purego.RegisterLibFunc(&paContextGetSinkInputInfoList, lib, "pa_context_get_sink_input_info_list")
		inputCallback = purego.NewCallback(func(c uintptr, info *paSinkInputInfo, eol int32, user uintptr) {
			if w := watchOf(user); w != nil {
				w.heardInput(info, eol)
			}
		})
		watchSinkCallback = purego.NewCallback(func(c uintptr, info *paSinkInfo, eol int32, user uintptr) {
			if w := watchOf(user); w != nil {
				w.heardSink(user&1 == 1, info, eol)
			}
		})
		subscribeCallback = purego.NewCallback(func(c uintptr, event, index uint32, user uintptr) {
			if w := watchOf(user); w != nil {
				w.dirty = true
			}
		})
	})
	return watchErr
}

// watchOf returns the reading of a callback's userdata: its ID, times two,
// plus one for the query of the sink chosen.
func watchOf(user uintptr) *pulseWatch {
	if v, ok := pulseWatches.Load(user >> 1); ok {
		return v.(*pulseWatch)
	}
	return nil
}

// OtherSoundAvailable reports whether a PulseAudio server, or PipeWire's,
// answers: with ALSA alone, no one tells what other apps play.
func OtherSoundAvailable() bool { return pulseAnswers() }

var pulseAnswers = sync.OnceValue(func() bool { return loadPulseWatch() == nil && pulseServer() != "" })

// sinkInput is what the reading keeps of a stream.
type sinkInput struct {
	sink, client uint32
	corked       bool
	// app and binary are its application.name and
	// application.process.binary; role is its media.role.
	app, binary, role string
}

// heardOf returns what the streams inputs play, of those on the sink
// sink: one plays sound while it isn't corked, and isn't MixMusic's, a
// module's, an event's, or of the apps exclude names; a call's counts on
// any sink.
func heardOf(inputs []sinkInput, sink uint32, exclude []string) OtherSound {
	var o OtherSound
	for _, in := range inputs {
		if in.corked || in.client == paInvalidIndex || in.app == pulseApp || in.role == "event" || excludedApp(in, exclude) {
			continue
		}
		switch {
		case in.role == "phone":
			o.Sound, o.Call = true, true
		case in.sink == sink && sink != paInvalidIndex:
			o.Sound = true
		}
	}
	return o
}

// excludedApp reports whether the stream in is of one of the apps names
// names, by its binary or its application's name, in any case.
func excludedApp(in sinkInput, names []string) bool {
	for _, n := range names {
		if n != "" && (strings.EqualFold(in.binary, n) || strings.EqualFold(in.app, n)) {
			return true
		}
	}
	return false
}

// WatchOtherSound reads what other apps play, as o says, until stop: it
// tells o.Changed the first reading, and each time it changes. It fails
// with ErrNoOtherSound where no PulseAudio server answers.
func WatchOtherSound(o WatchOptions) (stop func(), err error) {
	if !OtherSoundAvailable() {
		return nil, ErrNoOtherSound
	}
	w := &pulseWatch{o: o, id: pulseWatchID.Add(1), t: teller{changed: o.Changed}, done: make(chan struct{})}
	pulseWatches.Store(w.id, w)
	ready := make(chan error, 1)
	go func() {
		defer close(w.done)
		defer pulseWatches.Delete(w.id)
		w.run(ready)
	}()
	if err := <-ready; err != nil {
		<-w.done
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			w.quit.Store(true)
			w.mu.Lock()
			if w.m != 0 {
				paMainloopWakeup(w.m)
			}
			w.mu.Unlock()
		})
		<-w.done
	}, nil
}

// pulseWatch is a reading of what other apps play, on a main loop of its
// own, whose callbacks run on its goroutine.
type pulseWatch struct {
	o    WatchOptions
	id   uintptr
	t    teller
	done chan struct{}
	quit atomic.Bool
	// mu guards m, which stop wakes, from the loop freeing it.
	mu sync.Mutex
	m  uintptr
	// c is the context, 0 while there is none; subscribed is set once
	// its events are followed.
	c          uintptr
	subscribed bool
	// dirty is set as an event comes, for the streams to be listed again.
	dirty bool
	// pending counts the queries of the listing that runs yet to end;
	// chosen and def are the indexes of the sink chosen and the default
	// one they heard, and inputs the streams.
	pending     int
	chosen, def uint32
	inputs      []sinkInput
	listedAt    time.Time
	exclude     []string
}

// run connects to the server and reads until quit. It tells ready once it
// reads, or why it can't.
func (w *pulseWatch) run(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := paMainloopNew()
	if m == 0 {
		ready <- ErrNoOtherSound
		return
	}
	w.mu.Lock()
	w.m = m
	w.mu.Unlock()
	defer func() {
		w.disconnect()
		w.mu.Lock()
		paMainloopFree(w.m)
		w.m = 0
		w.mu.Unlock()
	}()
	if !w.connect() {
		ready <- ErrNoOtherSound
		return
	}
	for deadline := time.Now().Add(sinkTimeout); ; {
		st := paContextGetState(w.c)
		if st == paContextReady {
			break
		}
		if st == paContextFailed || st == paContextTerminated || time.Now().After(deadline) || !w.iterate(10*time.Millisecond) {
			ready <- ErrNoOtherSound
			return
		}
	}
	ready <- nil
	var retryAt time.Time
	for !w.quit.Load() {
		now := time.Now()
		if w.c == 0 && now.After(retryAt) && !w.connect() {
			retryAt = now.Add(idleEvery)
		}
		if w.c != 0 {
			switch st := paContextGetState(w.c); {
			case st == paContextFailed || st == paContextTerminated:
				// The server went away: nothing is heard until it
				// comes back.
				w.disconnect()
				retryAt = now.Add(idleEvery)
				w.t.tell(OtherSound{})
			case st == paContextReady && !w.subscribed:
				paContextSetSubscribeCallback(w.c, subscribeCallback, w.id<<1)
				if op := paContextSubscribe(w.c, paSubscriptionMaskSink|paSubscriptionMaskSinkInput|paSubscriptionMaskServer, 0, 0); op != 0 {
					paOperationUnref(op)
				}
				w.subscribed, w.dirty = true, true
			}
		}
		if w.subscribed && w.pending == 0 && (w.dirty || now.Sub(w.listedAt) >= idleEvery) {
			w.list(now)
		}
		// The server's answers and events end the wait; a listing
		// is due each second, and a connection tried again.
		wait := idleEvery
		switch {
		case w.c == 0:
			wait = time.Until(retryAt)
		case w.subscribed:
			wait = idleEvery - time.Since(w.listedAt)
		}
		if !w.iterate(min(max(wait, time.Millisecond), idleEvery)) {
			return
		}
	}
}

// iterate runs the main loop once, waiting up to wait for an event, and
// reports false once it can't.
func (w *pulseWatch) iterate(wait time.Duration) bool {
	if paMainloopPrepare(w.m, int32(wait/time.Microsecond)) < 0 || paMainloopPoll(w.m) < 0 {
		return false
	}
	return paMainloopDispatch(w.m) >= 0
}

// connect makes a context and has it connect, and reports whether it
// began to.
func (w *pulseWatch) connect() bool {
	c := paContextNew(paMainloopGetAPI(w.m), cstr(pulseApp))
	if c == 0 {
		return false
	}
	if paContextConnect(c, nil, paContextNoAutospawn, 0) < 0 {
		paContextUnref(c)
		return false
	}
	w.c = c
	return true
}

// disconnect lets the context go, and forgets the listing that ran on it.
func (w *pulseWatch) disconnect() {
	if w.c == 0 {
		return
	}
	paContextDisconnect(w.c)
	paContextUnref(w.c)
	w.c, w.subscribed, w.pending = 0, false, 0
}

// list asks for the sink chosen, the default one, and the streams; the
// last of their answers settles the reading.
func (w *pulseWatch) list(now time.Time) {
	w.dirty, w.listedAt = false, now
	w.chosen, w.def, w.inputs = paInvalidIndex, paInvalidIndex, w.inputs[:0]
	w.exclude = nil
	if w.o.ExcludeApps != nil {
		w.exclude = w.o.ExcludeApps()
	}
	start := func(op uintptr) {
		if op != 0 {
			w.pending++
			paOperationUnref(op)
		}
	}
	if name := w.sinkName(); name != defaultSink {
		start(paContextGetSinkInfoByName(w.c, cstr(name), watchSinkCallback, w.id<<1|1))
	}
	start(paContextGetSinkInfoByName(w.c, cstr(defaultSink), watchSinkCallback, w.id<<1))
	start(paContextGetSinkInputInfoList(w.c, inputCallback, w.id<<1))
}

// sinkName returns the name of the sink MixMusic plays on, as o.Device
// tells it: the default one for the system's default, and for a device of
// ALSA's, which MixMusic has to itself.
func (w *pulseWatch) sinkName() string {
	if w.o.Device != nil {
		if id := w.o.Device(); id != "" && !strings.HasPrefix(id, alsaPrefix) {
			return id
		}
	}
	return defaultSink
}

// heardSink keeps the index of the sink a query heard of: the one chosen,
// or the default one.
func (w *pulseWatch) heardSink(chosen bool, info *paSinkInfo, eol int32) {
	if eol != 0 {
		w.ended()
		return
	}
	if info == nil {
		return
	}
	if chosen {
		w.chosen = info.index
	} else {
		w.def = info.index
	}
}

// heardInput keeps a stream the query of the streams heard of.
func (w *pulseWatch) heardInput(info *paSinkInputInfo, eol int32) {
	if eol != 0 {
		w.ended()
		return
	}
	if info == nil {
		return
	}
	w.inputs = append(w.inputs, sinkInput{
		sink:   info.sink,
		client: info.client,
		corked: info.corked != 0,
		app:    property(info.proplist, "application.name"),
		binary: property(info.proplist, "application.process.binary"),
		role:   property(info.proplist, "media.role"),
	})
}

// ended counts a query of the listing as ended, and tells the reading once
// the last has.
func (w *pulseWatch) ended() {
	if w.pending == 0 {
		return
	}
	if w.pending--; w.pending > 0 {
		return
	}
	sink := w.chosen
	if sink == paInvalidIndex {
		sink = w.def
	}
	w.t.tell(heardOf(w.inputs, sink, w.exclude))
}

// property returns the property of the key of a stream's properties, ""
// for none.
func property(proplist uintptr, key string) string {
	if proplist == 0 {
		return ""
	}
	return cString(paProplistGets(proplist, cstr(key)))
}
