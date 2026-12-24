package player

// Pausing at volume 0 (#1568). While the settings ask, music that plays on
// this computer pauses as the listener turns its volume down to 0, and
// plays on from there as they turn it up again.
//
// It follows the volume, not the mute, which silences music that is to
// play on. It reacts to the volume coming down to 0, not to its being
// there: music started at volume 0 plays. And only what it paused plays
// again: not music the listener paused or played meanwhile, nor another
// track. As giving way to other apps' sound, it leaves alone a cast
// device, a Spotify Connect device elsewhere and a room's shared music
// (OtherSounds.PlaysHere).
//
// The engine and Spotify tell that the music plays, or stopped, a while
// after they were asked. So what the listener does is taken from their
// Play and Pause (zeroListener), never from State.Playing.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// zeroPlaysIn is how long music played on may take until the state tells
// it plays: the volume that comes back to 0 meanwhile pauses it all the
// same.
const zeroPlaysIn = 3 * time.Second

// zeroState is what the player keeps of pausing at volume 0, on its
// goroutine.
type zeroState struct {
	// on is whether the settings ask.
	on bool
	// uid is the entry that waits, paused, for the volume to go up, or ""
	// for none.
	uid string
	// back is the entry played on last, at backAt.
	back   string
	backAt time.Time
}

// zeroSettings takes in the settings.
func (p *Player) zeroSettings(s settings.Settings) {
	p.zero.on = s.PauseAtZero
	if !p.zero.on {
		p.zeroListener()
	}
}

// zeroListener takes in the listener's Play or Pause, or their sleep timer
// running out: the volume plays nothing on.
func (p *Player) zeroListener() { p.zero.uid, p.zero.back = "", "" }

// zeroVolume takes in a volume the listener set, which was was before.
func (p *Player) zeroVolume(was float64) {
	switch {
	case p.s.Volume > 0:
		p.zeroReturn()
	case was > 0 && p.zero.on && p.zeroHere():
		p.zeroPause()
	}
}

// zeroHere reports whether the music comes out of this computer. A track
// that loads for Spotify Connect counts as elsewhere: which device takes it
// isn't known yet.
func (p *Player) zeroHere() bool {
	cur, ok := p.s.Current()
	if ok && p.s.Source == nil && cur.Track.Source == media.SourceSpotify && p.spotifyMode == settings.SpotifyPlaybackConnect {
		return false
	}
	if w, ok := p.otherWatcher(); ok {
		return w.PlaysHere(p.s)
	}
	return !p.s.Remote
}

// zeroPause pauses the music, as giving way to another app does: a track
// that loads stays paused once loaded, and one that waits for the network
// doesn't play once it's back. What is paused for another app, to play
// again after it, waits for the volume too.
func (p *Player) zeroPause() {
	cur, ok := p.s.Current()
	if !ok {
		return
	}
	z := &p.zero
	switch {
	case p.s.Loading:
		p.playAt(p.s.Index, p.s.Position, false)
	case p.s.Playing, p.s.Waiting && p.s.WillPlay, z.back == cur.UID && time.Since(z.backAt) < zeroPlaysIn:
		p.pause()
	case p.otherHolds(cur) && p.other.set.Resume:
	default:
		return
	}
	z.uid, z.back = cur.UID, ""
}

// zeroReturn plays what zeroPause paused, if it is still there: not on a
// cast device chosen meanwhile, and once another app that sounds is quiet
// (otherReturn).
func (p *Player) zeroReturn() {
	z := &p.zero
	uid := z.uid
	z.uid = ""
	if cur, ok := p.s.Current(); uid == "" || !ok || cur.UID != uid || p.s.Remote || p.otherHolds(cur) {
		return
	}
	z.back, z.backAt = uid, time.Now()
	p.play()
}

// zeroSync follows the state after each task: another track is the
// listener's.
func (p *Player) zeroSync() {
	if p.zero.uid == "" {
		return
	}
	if cur, ok := p.s.Current(); !ok || cur.UID != p.zero.uid {
		p.zero.uid = ""
	}
}
