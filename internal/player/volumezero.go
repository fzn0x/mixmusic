package player

// Pausing at volume 0 (#1568). While the settings ask, music that plays on
// this computer pauses as the listener turns its volume down to 0, and
// plays on from there as they turn it up again.
//
// It follows the volume, not the mute, which silences music that is to
// play on. It reacts to the volume coming down to 0, not to its being
// there: music started at volume 0 plays. And only what it paused plays
// again: not music the listener paused, nor another track they chose
// meanwhile. As giving way to other apps' sound, it leaves alone a cast
// device, a Spotify Connect device elsewhere and a room's shared music
// (OtherSounds.PlaysHere).

import "github.com/fzn0x/mixmusic/internal/settings"

// zeroState is what the player keeps of pausing at volume 0, on its
// goroutine.
type zeroState struct {
	// on is whether the settings ask.
	on bool
	// uid is the entry that was paused, or "" for none. stopped is set once
	// the state showed it stopped: the engine tells it a moment after the
	// pause.
	uid     string
	stopped bool
}

// zeroSettings takes in the settings.
func (p *Player) zeroSettings(s settings.Settings) {
	p.zero.on = s.PauseAtZero
	if !p.zero.on {
		p.zero.uid = ""
	}
}

// zeroVolume takes in a volume the listener set, which was was before.
func (p *Player) zeroVolume(was float64) {
	switch {
	case p.s.Volume > 0:
		p.zeroReturn()
	case was > 0 && p.zero.on && p.zeroHere():
		p.zeroPause()
	}
}

// zeroHere reports whether the music comes out of this computer.
func (p *Player) zeroHere() bool {
	if w, ok := p.otherWatcher(); ok {
		return w.PlaysHere(p.s)
	}
	return !p.s.Remote
}

// zeroPause pauses the music, as giving way to another app does: a track
// that loads stays paused once loaded, and one that waits for the network
// doesn't play once it's back.
func (p *Player) zeroPause() {
	cur, ok := p.s.Current()
	if !ok || !(p.s.Playing || p.s.Loading || p.s.Waiting && p.s.WillPlay) {
		return
	}
	if p.s.Loading {
		p.playAt(p.s.Index, p.s.Position, false)
	} else {
		p.pause()
	}
	p.zero = zeroState{on: true, uid: cur.UID}
}

// zeroReturn plays what zeroPause paused, if it is still there.
func (p *Player) zeroReturn() {
	uid := p.zero.uid
	p.zero.uid = ""
	if cur, ok := p.s.Current(); uid == "" || !ok || cur.UID != uid || !p.zeroHere() {
		return
	}
	if p.s.Loading {
		p.playAt(p.s.Index, p.s.Position, true)
	} else {
		p.play()
	}
}

// zeroSync follows the state after each task: once the listener plays what
// zeroPause paused, or chose another track, it is theirs.
func (p *Player) zeroSync() {
	z := &p.zero
	if z.uid == "" {
		return
	}
	playing := p.s.Playing || p.s.Waiting && p.s.WillPlay
	z.stopped = z.stopped || !playing
	if cur, ok := p.s.Current(); !ok || cur.UID != z.uid || z.stopped && playing {
		z.uid = ""
	}
}
