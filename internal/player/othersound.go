package player

// Giving way to other apps' sound (#670). While the settings ask, and the
// music plays on this computer, the app reads whether another app plays
// sound (OtherSounds). After a second of it the music pauses, with a toast
// that says why, or fades down to a share of its gain over half a second;
// once the other app has been quiet for 3 seconds, and no call holds a
// communications stream open, what the player paused plays again, with
// Play again when it goes quiet on, and what it lowered comes back up.
//
// It never fights the listener. A Pause, seek or skip of theirs, or a play
// that brings the music back, cancels the wait to play again. Music they
// start, or that plays when the reading starts, while the other app
// sounds, plays on until that sound has been quiet, so that the next one
// starts anew. A volume they set while the music is lowered is the level
// it comes back to, as the lowering is a share of the gain on top of the
// volume. A track that loads when it is asked to give way stays paused once
// loaded, as for the computer's sleep.
//
// It reacts only to music that plays on this computer: not to a cast
// device, a Spotify Connect device elsewhere, or a room's shared music,
// which the app tells (OtherSounds.PlaysHere). The reading itself, per
// system, is the app's: this file knows only Heard.

import (
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/settings"
	"github.com/fzn0x/mixmusic/locales"
)

// Heard is what other apps play, as the app's reading tells it.
type Heard struct {
	// Sound is set while another app makes sound.
	Sound bool
	// Call is set while a call holds a communications stream open: the
	// other app is not quiet then.
	Call bool
}

// OtherSounds is what Services have to give way to other apps' sound: a
// reading per system, and whether the music is heard on this computer. The
// player does nothing without them.
type OtherSounds interface {
	// WatchOtherSound starts the reading. fn is told the first reading and
	// each change, from any goroutine, and never blocks; stop ends it. An
	// error says why the system can't read.
	WatchOtherSound(fn func(Heard)) (stop func(), err error)
	// PlaysHere reports whether what st plays comes out of this computer:
	// not a cast device, a Spotify Connect device elsewhere, or the music
	// of a room that others share.
	PlaysHere(st State) bool
}

// These are the times of giving way; tests shorten them.
var (
	// otherLoudFor is how long another app sounds before the music gives
	// way, so that a notification's ding doesn't stop it.
	otherLoudFor = time.Second
	// otherQuietFor is how long it is quiet before the music comes back.
	otherQuietFor = 3 * time.Second
	// otherFade is how long the music takes to go down, and up.
	otherFade = 500 * time.Millisecond
	// otherStep is how often the fade steps the engine's volume, and
	// otherDeviceStep how often a Spotify device's.
	otherStep       = 25 * time.Millisecond
	otherDeviceStep = 250 * time.Millisecond
)

// The waits the timer of giving way has.
const (
	otherNone = iota
	otherLoud
	otherQuiet
)

// otherState is what the player keeps of giving way, on its goroutine.
type otherState struct {
	// set are the settings; on is set while they ask, on a system that
	// reads.
	set settings.OtherApps
	on  bool
	// run counts the readings started and stopped, so that a reading that
	// was stopped tells nothing; stop ends the one that runs, starting is
	// set while it starts, and failed once it couldn't, until the settings
	// change.
	run      int
	stop     func()
	starting bool
	failed   bool
	// heard is the reading last told, and told is set once the reading
	// told one.
	heard Heard
	told  bool
	// held is what the music was made to do, until it comes back.
	held *otherHold
	// ignored is set while the other app sounds over music the listener
	// wanted: the music plays on until that sound has been quiet.
	ignored bool
	// timer waits for armed, with token to tell the one that runs.
	timer *time.Timer
	armed int
	token int
	// dip is how far the music is lowered, from 0 to 1, the fade's value
	// at the last step; fade is the fade that runs.
	dip  float64
	fade otherFading
}

// otherHold is what the music was made to do.
type otherHold struct {
	// lowered is set for music that was lowered, else it was paused.
	lowered bool
	// uid is the entry that was paused. stopped is set once the state
	// showed it stopped: the engine tells it a moment after the pause.
	uid     string
	stopped bool
}

// otherFading is the fade of the music going down or up.
type otherFading struct {
	from, to float64
	at       time.Time
	gen      int
	timer    *time.Timer
	// sent is when a Spotify device was last given the volume.
	sent time.Time
}

// otherLevel is the share of its gain the music plays at while it is
// lowered.
const otherLevel = settings.OtherAppsLevel

// lowered returns the position of the volume that plays v at the share of
// its gain that giving way to another app leaves, as the lowering stands.
func (p *Player) lowered(v float64) float64 {
	if p.other.dip <= 0 {
		return v
	}
	share := 1 - p.other.dip*(1-otherLevel)
	return p.curve.Position(share * p.curve.Gain(v))
}

// otherSettings takes in the settings: whether the system can read what other
// apps play is the services' to say, by having OtherSounds.
func (p *Player) otherSettings(s settings.Settings) {
	o := &p.other
	if s.OtherApps != o.set {
		o.failed = false
	}
	o.set, o.on = s.OtherApps, s.OtherApps.Pause
}

// otherWatcher is the services' reading, if they have one.
func (p *Player) otherWatcher() (OtherSounds, bool) {
	w, ok := p.svc.(OtherSounds)
	return w, ok
}

// otherWanted reports whether the reading runs: the settings ask, music
// plays on this computer, or what the player made give way waits to come
// back.
func (p *Player) otherWanted() bool {
	w, ok := p.otherWatcher()
	if !ok || !p.other.on || p.s.Remote || !w.PlaysHere(p.s) {
		return false
	}
	return p.s.Playing || p.s.Loading || p.s.Waiting && p.s.WillPlay || p.other.held != nil
}

// otherSync follows the state after each task: it starts and stops the
// reading as the music plays and the settings ask, and takes in the
// listener playing what the player paused.
func (p *Player) otherSync() {
	o := &p.other
	if !o.on && o.stop == nil && !o.starting && o.held == nil {
		return
	}
	if h := o.held; h != nil && !h.lowered {
		playing := p.s.Playing || p.s.Waiting && p.s.WillPlay
		h.stopped = h.stopped || !playing
		if cur, ok := p.s.Current(); !ok || cur.UID != h.uid || h.stopped && playing {
			// The listener played, or chose another track: it is theirs.
			o.held = nil
			o.ignored = o.heard.Sound
			p.otherPlan()
		}
	}
	switch want := p.otherWanted(); {
	case want && o.stop == nil && !o.starting && !o.failed:
		p.otherStart()
	case !want && (o.stop != nil || o.starting):
		p.otherStopped()
	}
}

// otherStart starts the reading, beside the player's goroutine.
func (p *Player) otherStart() {
	o := &p.other
	w, _ := p.otherWatcher()
	o.run++
	run := o.run
	o.starting = true
	go func() {
		stop, err := w.WatchOtherSound(func(h Heard) { p.do(func() { p.otherHeard(run, h) }) })
		p.do(func() {
			if err != nil {
				if run == o.run {
					o.starting, o.failed = false, true
					log.Printf("mixmusic: giving way to other apps' sound: %v", err)
				}
				return
			}
			if run != o.run {
				go stop()
				return
			}
			o.starting, o.stop = false, stop
		})
	}()
}

// otherStopped ends the reading, and what it made the music do: music that
// was lowered comes back up, music that was paused stays so.
func (p *Player) otherStopped() {
	o := &p.other
	o.run++
	if o.stop != nil {
		go o.stop()
	}
	o.stop, o.starting = nil, false
	o.heard, o.told, o.ignored = Heard{}, false, false
	p.otherDisarm()
	if h := o.held; h != nil {
		o.held = nil
		if h.lowered {
			p.otherDip(0)
		}
	}
}

// otherHeard takes in a reading of the run. The first one tells what
// played as the music began: another app's sound then is one the music
// plays over, until it has been quiet.
func (p *Player) otherHeard(run int, h Heard) {
	o := &p.other
	if run != o.run {
		return
	}
	if !o.told {
		o.told = true
		o.ignored = h.Sound && o.held == nil
	}
	o.heard = h
	p.otherPlan()
}

// otherPlan arms the wait the reading and the state call for: of the sound
// to last, before the music gives way, or of the quiet to last, before it
// comes back. A call holds the quiet off.
func (p *Player) otherPlan() {
	o := &p.other
	quiet := !o.heard.Sound && !o.heard.Call
	away := o.held != nil || o.ignored
	want := otherNone
	switch {
	case away && quiet:
		want = otherQuiet
	case !away && o.heard.Sound:
		want = otherLoud
	}
	if want == o.armed {
		return
	}
	p.otherDisarm()
	switch want {
	case otherLoud:
		p.otherArm(want, otherLoudFor)
	case otherQuiet:
		p.otherArm(want, otherQuietFor)
	}
}

func (p *Player) otherArm(kind int, d time.Duration) {
	o := &p.other
	o.token++
	token := o.token
	o.armed = kind
	o.timer = p.after(d, func() {
		if token != o.token {
			return
		}
		o.armed, o.timer = otherNone, nil
		p.otherFired(kind)
	})
}

func (p *Player) otherDisarm() {
	o := &p.other
	if o.timer != nil {
		o.timer.Stop()
		o.timer = nil
	}
	o.token++
	o.armed = otherNone
}

// otherFired takes in a wait ending: the sound lasted, or the quiet did.
func (p *Player) otherFired(kind int) {
	o := &p.other
	switch {
	case kind == otherLoud && o.heard.Sound && o.held == nil && !o.ignored:
		p.otherGiveWay()
	case kind == otherQuiet && !o.heard.Sound && !o.heard.Call:
		p.otherReturn()
	}
}

// otherGiveWay pauses the music, as the computer's sleep does: a track
// that loads stays paused once loaded, and one that waits for the network
// doesn't play once it's back. Or it lowers it, as the settings say.
func (p *Player) otherGiveWay() { p.otherGiveWayAs(p.other.set.Action) }

// otherGiveWayAs gives way as action says.
func (p *Player) otherGiveWayAs(action settings.OtherAppsAction) {
	o := &p.other
	if !p.otherWanted() || !(p.s.Playing || p.s.Loading || p.s.Waiting && p.s.WillPlay) {
		return
	}
	if action == settings.OtherAppsLower {
		o.held = &otherHold{lowered: true}
		p.otherDip(1)
		return
	}
	switch {
	case p.s.Waiting:
		p.s.WillPlay = false
		p.emit(StateChange)
	case p.s.Loading:
		p.playAt(p.s.Index, p.s.Position, false)
	case p.s.Playing:
		p.pause()
	}
	cur, _ := p.s.Current()
	o.held = &otherHold{uid: cur.UID}
	p.notify(Notice{Message: locales.OtherAppsPausedToast()})
}

// otherReturn brings the music back after the quiet: up again if it was
// lowered; played again if it was paused, with Play again when it goes
// quiet on, and still the track that was paused.
func (p *Player) otherReturn() {
	o := &p.other
	h := o.held
	o.held, o.ignored = nil, false
	switch {
	case h == nil:
	case h.lowered:
		p.otherDip(0)
	case o.set.Resume:
		if cur, ok := p.s.Current(); !ok || cur.UID != h.uid || p.s.Playing || cur.UID == p.zero.uid {
			break // or it waits for the volume too, now 0 (zeroPause)
		}
		if p.s.Loading {
			p.playAt(p.s.Index, p.s.Position, true)
		} else {
			p.play()
		}
	}
}

// otherHolds reports whether cur is paused for another app.
func (p *Player) otherHolds(cur Item) bool {
	h := p.other.held
	return h != nil && !h.lowered && h.uid == cur.UID
}

// otherUser takes in the listener's Pause, seek or skip: the music they
// stopped, or moved, doesn't play again by itself.
func (p *Player) otherUser() {
	o := &p.other
	if h := o.held; h != nil && !h.lowered {
		o.held = nil
		o.ignored = o.heard.Sound
		p.otherPlan()
	}
}

// otherDip fades the music to dip, 1 for lowered and 0 for as it was, over
// otherFade from where it is.
func (p *Player) otherDip(to float64) {
	f := &p.other.fade
	f.gen++
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.from, f.to, f.at, f.sent = p.other.dip, to, time.Now(), time.Time{}
	p.otherStepDip(f.gen)
}

// otherStepDip takes a step of the fade: the engine's volume at each, a
// Spotify device's at most each otherDeviceStep, and at the last.
func (p *Player) otherStepDip(gen int) {
	o := &p.other
	f := &o.fade
	if gen != f.gen {
		return
	}
	frac := 1.0
	if otherFade > 0 {
		frac = min(float64(time.Since(f.at))/float64(otherFade), 1)
	}
	o.dip = f.from + (f.to-f.from)*frac
	p.setStreamVolume()
	if now := time.Now(); frac >= 1 || now.Sub(f.sent) >= otherDeviceStep {
		f.sent = now
		p.connect.setVolume(p.heardVolume())
	}
	if frac < 1 {
		f.timer = p.after(otherStep, func() { p.otherStepDip(gen) })
	}
}

// otherVolumeFailed takes in a Spotify device that wouldn't take a lower
// volume: its music pauses instead, to play again as any that gave way.
func (p *Player) otherVolumeFailed() {
	o := &p.other
	if o.held == nil || !o.held.lowered || !p.onDevice() {
		return
	}
	o.fade.gen++
	o.dip = 0
	p.connect.setVolume(p.heardVolume())
	o.held = nil
	o.armed = otherNone
	p.otherGiveWayAs(settings.OtherAppsPause)
}
