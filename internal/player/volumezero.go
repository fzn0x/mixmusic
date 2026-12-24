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
// The engine tells that the music plays, or stopped, a moment after it was
// asked, and Spotify up to seconds after. Until then, what was asked last
// counts, not State.Playing (zeroPlaying). And that the listener played or
// paused is taken from their Play and Pause alone (zeroListener).

import (
	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/internal/settings"
)

// zeroState is what the player keeps of pausing at volume 0, on its
// goroutine.
type zeroState struct {
	// on is whether the settings ask.
	on bool
	// uid is the entry that waits, paused, for the volume to go up, or ""
	// for none.
	uid string
	// asked is the entry last asked to play, or to pause as play says,
	// until the state tells it does: "" for none.
	asked string
	play  bool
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
func (p *Player) zeroListener() { p.zero.uid = "" }

// zeroAsked takes in the music being asked to play, or to pause.
func (p *Player) zeroAsked(play bool) {
	cur, _ := p.s.Current()
	p.zero.asked, p.zero.play = cur.UID, play
}

// zeroPlaying reports whether the current entry, of uid, plays, or is to:
// as it was asked last, where the state doesn't tell it yet.
func (p *Player) zeroPlaying(uid string) bool {
	if p.zero.asked == uid {
		return p.zero.play
	}
	return p.s.Playing || p.s.Waiting && p.s.WillPlay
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
	if g := p.passing.gate; g != nil && g.token == p.loadToken {
		return // the next track's label is checked: it is what plays then
	}
	switch {
	case p.s.Loading:
		p.playAt(p.s.Index, p.s.Position, false)
	case p.zeroPlaying(cur.UID):
		p.pause()
	case p.otherHolds(cur) && p.other.set.Resume:
	default:
		return
	}
	p.zero.uid = cur.UID
}

// zeroReturn plays what zeroPause paused, if it is still there: not on a
// cast device chosen meanwhile, and once another app that sounds is quiet
// (otherReturn).
func (p *Player) zeroReturn() {
	uid := p.zero.uid
	p.zero.uid = ""
	if cur, ok := p.s.Current(); uid == "" || !ok || cur.UID != uid || p.s.Remote || p.otherHolds(cur) {
		return
	}
	p.play()
}

// zeroSync follows the state after each task: another track is the
// listener's, and what was asked is done, or failed.
func (p *Player) zeroSync() {
	z := &p.zero
	if z.uid == "" && z.asked == "" {
		return
	}
	cur, _ := p.s.Current()
	if z.uid != cur.UID {
		z.uid = ""
	}
	if z.asked != cur.UID || z.play == p.s.Playing || p.s.Error != "" {
		z.asked = ""
	}
}
