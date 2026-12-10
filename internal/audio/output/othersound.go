package output

// What other apps play (#670): whether any app but MixMusic is making
// sound on the computer, so that the music can give way to it. Each system
// reads it its own way, behind WatchOtherSound: Windows reads the audio
// sessions of the devices (othersound_windows.go), with their peaks. macOS
// and Linux (#671) read which apps hold a sound stream open, as neither
// tells another app's level without recording it: Core Audio's processes
// (othersound_darwin.go) and PulseAudio's streams, which PipeWire serves
// as well (othersound_linux.go).

import (
	"errors"
	"time"
)

// ErrNoOtherSound is why WatchOtherSound fails where the system's way of
// telling that other apps play sound isn't built, or doesn't answer
// (OtherSoundAvailable).
var ErrNoOtherSound = errors.New("output: this system can't tell whether other apps play sound")

// The constants of the reading, which tests shorten.
const (
	// SoundThreshold is the peak, of full scale, from which a session
	// makes sound: 0.015, about -36.5 dBFS, as quiet as a noise floor
	// that a silent stream never rises above.
	SoundThreshold = 0.015
)

var (
	// idleEvery is how often the sessions are listed while none of
	// another app is active: at least once a second.
	idleEvery = time.Second
	// busyEvery is how often the active sessions' peaks are read: a
	// session's meter holds the peak of its last device period only, about
	// 10 ms, so one read in a hundred milliseconds would hear little.
	busyEvery = 100 * time.Millisecond
	// holdFor is how long the highest peak read is kept: a reading is as
	// loud as the loudest read of the last 250 ms.
	holdFor = 250 * time.Millisecond
)

// OtherSound is what other apps play, as WatchOtherSound reads it.
type OtherSound struct {
	// Sound is set while another app makes sound: a session of it is
	// active, isn't muted, and its peak was above SoundThreshold within
	// holdFor.
	Sound bool
	// Call is set while a call holds a communications stream open, which
	// the system tells: the music doesn't come back while it does.
	Call bool
}

// WatchOptions are those of WatchOtherSound.
type WatchOptions struct {
	// Device returns the ID of the device MixMusic plays on, as Devices
	// tells it, "" for the system's default, or is nil for it: it is called
	// at each listing. The reading covers that device, and the default
	// communications device, so that a call on a headset counts while the
	// music plays on speakers. It follows both as they change.
	Device func() string
	// Exclude returns the IDs of the processes that are MixMusic's own,
	// whose sound never counts: it is called at each listing of the
	// sessions, so that the processes MixMusic starts, and ends, count
	// as they are. Process 0 and the system sounds never count. Linux
	// leaves it out: a sandboxed app tells the sound server the ID it has
	// in its sandbox, which another app's can match.
	Exclude func() map[uint32]bool
	// ExcludeApps returns the names of the apps whose sound never counts
	// where the system tells streams by app rather than by process: on
	// Linux, a stream's application.process.binary or application.name,
	// in any case. It is called at each listing, as Exclude is. MixMusic's
	// own streams never count.
	ExcludeApps func() []string
	// Changed is told the first reading, a moment after the reading
	// starts, and then each time it changes, from a goroutine of the
	// reading's; it must not block.
	Changed func(OtherSound)
	// NoCommunications leaves out the default communications device, for
	// tests that play on one device alone.
	NoCommunications bool
}

// teller tells o.Changed the first reading, and then each one that
// changes.
type teller struct {
	changed func(OtherSound)
	last    OtherSound
	told    bool
}

// tell tells cur, unless it was the last one told.
func (t *teller) tell(cur OtherSound) {
	if t.told && cur == t.last {
		return
	}
	t.last, t.told = cur, true
	if t.changed != nil {
		t.changed(cur)
	}
}

// peakHold keeps the peaks read within a time, and tells the highest.
type peakHold struct {
	at   []time.Time
	peak []float32
}

// add keeps the peak read at now, and forgets those older than holdFor.
func (h *peakHold) add(now time.Time, peak float32) {
	h.at, h.peak = append(h.at, now), append(h.peak, peak)
	h.drop(now)
}

// drop forgets the peaks read more than holdFor before now.
func (h *peakHold) drop(now time.Time) {
	n := 0
	for n < len(h.at) && now.Sub(h.at[n]) > holdFor {
		n++
	}
	h.at, h.peak = h.at[n:], h.peak[n:]
}

// high returns the highest peak kept, as of now.
func (h *peakHold) high(now time.Time) float32 {
	h.drop(now)
	var high float32
	for _, p := range h.peak {
		high = max(high, p)
	}
	return high
}

// reset forgets every peak.
func (h *peakHold) reset() { h.at, h.peak = h.at[:0], h.peak[:0] }
