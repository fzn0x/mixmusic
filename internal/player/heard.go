package player

// How long each play sounded (#544): the minutes of Stats are the time
// each play's audio really sounded, not the listed lengths of the tracks
// counted. The time the current entry sounded adds up on the clock as its
// position moves on, in steps of at most heardStep: a pause, the computer
// asleep, or a stall adds nothing, and a seek adds only the moment it
// took. At another speed, the clock's time counts. A crossfade's overlap
// counts once, for the track faded into, which is current from its start.
// The same holds on a cast device and on a Spotify device, whose times
// come as the engine's do, and on the computer playback moved to, from
// where it took over. The play counts as before, by its position; the app
// hears the time so far as it counts, and the whole time as the entry
// stops being current, ends the queue, or MixMusic quits (Flush).

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// heardStep is the most a step of the time heard adds: the engine, a cast
// device and a Spotify device tell the time every second or less while
// they play.
const heardStep = 8 * time.Second

// heardFlushWait is how long Flush waits for the play it tells of to be
// recorded, which happens beside the player.
const heardFlushWait = 2 * time.Second

// Hearing is what the player tells the app of how long each play sounded,
// when its Services have it too: without, RecordPlay counts the plays
// alone.
type Hearing interface {
	// RecordPlayHeard counts a play of track, as RecordPlay does, which
	// sounded for heard so far.
	RecordPlayHeard(track media.Track, heard time.Duration)
	// Heard tells that the play of track counted last sounded for heard in
	// all.
	Heard(track media.Track, heard time.Duration)
}

// Lengths is what the player tells the app of a track whose list gave no
// length, once its stream tells it, when its Services have it too.
type Lengths interface {
	// Length tells that the stream of track lasts length.
	Length(track media.Track, length time.Duration)
}

// heardState is what the player keeps of the time the current entry
// sounded.
type heardState struct {
	// uid is the entry the time is of, and time the time.
	uid  string
	time time.Duration
	// at is the clock's time of the last step, zero while the entry
	// doesn't sound, and pos its position then.
	at  time.Time
	pos time.Duration
	// counted is set once the entry's play counted, as track; recorded is
	// closed once the app recorded it, and told is the time it heard of
	// last.
	counted  bool
	track    media.Track
	recorded chan struct{}
	told     time.Duration
	// length is the entry's length as far as known, userLeft is set once
	// the user leaves it by Next or a click on another entry, and tasted
	// once the app was told whether it was heard in full or skipped
	// (taste.go).
	length   time.Duration
	userLeft bool
	tasted   bool
}

// hear adds the time the current entry sounded since the last step, as
// its position moved on, and starts the time of an entry that became
// current.
func (p *Player) hear() {
	p.heardEntry()
	h := &p.sounding
	if h.uid == "" {
		return
	}
	now := p.clock()
	sounds := p.s.Playing && !p.s.Loading && !p.s.Buffering && !p.s.Waiting
	if sounds && !h.at.IsZero() && p.s.Position != h.pos {
		if step := now.Sub(h.at); step > 0 {
			h.time += min(step, heardStep)
		}
	}
	if cur, ok := p.s.Current(); ok {
		h.length = p.lengthOf(cur)
	}
	h.at, h.pos = time.Time{}, p.s.Position
	if sounds {
		h.at = now
	}
}

// heardEntry tells the app the time of the entry that stopped being
// current, if it counted, and starts the time of the current one.
func (p *Player) heardEntry() {
	uid, track := "", media.Track{}
	if cur, ok := p.s.Current(); ok {
		uid, track = cur.UID, cur.Track
	}
	if uid == p.sounding.uid {
		if !p.sounding.counted {
			p.sounding.track = track // a music video that became its song
		}
		return
	}
	p.tellHeard()
	p.tellTaste()
	p.sounding = heardState{uid: uid, track: track}
}

// countHeard counts the current entry's play of track, with the time it
// sounded so far.
func (p *Player) countHeard(track media.Track) {
	h := &p.sounding
	done := make(chan struct{})
	// A play counted has sounded, if for less than a step: as on the
	// computer playback moved to, partway into the track.
	heard := max(h.time, time.Millisecond)
	h.counted, h.track, h.recorded, h.told = true, track, done, heard
	if hs, ok := p.svc.(Hearing); ok {
		go func() {
			defer close(done)
			hs.RecordPlayHeard(track, heard)
		}()
		return
	}
	go func() {
		defer close(done)
		p.svc.RecordPlay(track)
	}()
}

// tellHeard tells the app the time the current entry's play sounded, once
// it counted, if it sounded longer than the app heard of: after the play
// is recorded.
func (p *Player) tellHeard() {
	h := &p.sounding
	hs, ok := p.svc.(Hearing)
	if !ok || !h.counted || h.time <= h.told {
		return
	}
	track, heard, recorded := h.track, h.time, h.recorded
	h.told = heard
	go func() {
		<-recorded
		hs.Heard(track, heard)
	}()
}

// flushHeard tells the app the time of the current entry's play as the
// player last published it, as MixMusic quits or the system suspends it:
// it doesn't wait on the player's goroutine.
func (p *Player) flushHeard() {
	p.mu.Lock()
	h := p.snapHeard
	p.mu.Unlock()
	hs, ok := p.svc.(Hearing)
	if !ok || !h.counted || h.time <= h.told {
		return
	}
	select {
	case <-h.recorded:
		hs.Heard(h.track, h.time)
	case <-time.After(heardFlushWait):
	}
}
