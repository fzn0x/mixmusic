package player

// The entries after the current one, for a stream that plays them by
// itself without a gap, as a cast device's own queue does (#553). After
// each task, the player tells such a stream (Queuer) the current entry and
// those the queue moves on to by itself after it, as they changed: a queue
// edit, a shuffle, a repeat, a radio added, an entry newly passed over. The
// stream keeps its device's queue in step with them. As the device goes on
// to the next one by itself, the stream tells Ended, and the player moves
// on as at the end of any track: the stream takes the Load of that entry
// as what the device plays already, rather than loading it again.

import (
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Ahead is an entry the queue moves on to by itself after the current one,
// as a Queuer gets it: from where it starts, as an episode goes on where
// the user left it, and at the speed the settings give its kind, in no
// sound mood, as a remote output plays (mood.go).
type Ahead struct {
	UID   string
	Track media.Track
	Start time.Duration
	Speed float64
}

// Queuer is a Stream that plays the entries after the current one by
// itself, one after another.
type Queuer interface {
	// Queue tells the stream the current entry, by its UID, or "" for none,
	// and the entries the queue moves on to by itself after it, in their
	// order.
	Queue(current string, ahead []Ahead)
}

const (
	// maxQueued is how many entries after the current one a Queuer gets
	// at most: with the current one, a cast device's queue holds 100.
	maxQueued = 99
	// minQueued is how many it gets at least while the queue repeats, as
	// far as it holds entries that play: round it again.
	minQueued = 3
)

// queueTold is what the player last told its Queuer, once told is set.
type queueTold struct {
	told    bool
	current string
	ahead   []Ahead
}

// tellQueue tells the stream, when it queues, the current entry and those
// the queue moves on to by itself after it, when they changed since it
// last told it: after each task.
func (p *Player) tellQueue() {
	q, ok := p.stream.(Queuer)
	if !ok {
		return
	}
	cur, ahead := p.queued()
	if t := p.queueTold; t.told && cur == t.current && slices.EqualFunc(ahead, t.ahead, sameAhead) {
		return
	}
	p.queueTold = queueTold{told: true, current: cur, ahead: ahead}
	q.Queue(cur, ahead)
}

// retellQueue has the stream told the current entry and those after it
// after this task, though they didn't change: as it went on by itself to
// one, which the player may not have moved on to.
func (p *Player) retellQueue() { p.queueTold.told = false }

func sameAhead(a, b Ahead) bool {
	return a.UID == b.UID && a.Track.ID == b.Track.ID && a.Start == b.Start && a.Speed == b.Speed
}

// queued returns the current entry's UID, and the entries the queue moves
// on to by itself after it, up to maxQueued: past those it passes over,
// round it on repeat all, the current one again and again on repeat one.
// They stop before a music video whose song isn't known yet (song.go), or
// one whose label a move would check first, which the
// player would pass over for want of the network, which a Spotify device
// plays, or which was prepared as a live stream, which plays from its live
// edge as its turn comes, and where the sleep timer stops the music.
func (p *Player) queued() (string, []Ahead) {
	cur, ok := p.s.Current()
	if !ok {
		return "", nil
	}
	limit := maxQueued
	if sl := p.s.Sleep; sl.Ending() {
		if sl.Mode != SleepTracks || sl.Finishing {
			return cur.UID, nil
		}
		limit = min(limit, sl.Tracks-1)
	}
	st := p.svc.Settings()
	var ahead []Ahead
	add := func(it Item) {
		start := time.Duration(0)
		if it.UID != cur.UID {
			start = p.resumeAt(it.Track)
		}
		ahead = append(ahead, Ahead{UID: it.UID, Track: it.Track, Start: start, Speed: speedOf(st, it.Track, false)})
	}
	if p.s.Repeat == RepeatOne {
		for len(ahead) < min(minQueued, limit) {
			add(cur)
		}
		return cur.UID, ahead
	}
	q := p.s.Queue
	k, kept := p.kept()
	for n := 1; len(ahead) < limit; n++ {
		i := p.s.Index + n
		if i >= len(q) {
			// Round the queue, once, or until it gives minQueued.
			if p.s.Repeat != RepeatAll || n > len(q) && len(ahead) >= minQueued || n > len(q)*(minQueued+1) {
				break
			}
			i %= len(q)
		}
		it := q[i]
		if it.Skip != "" || p.hides(it.Track) || p.skippedSong(it) != nil {
			continue
		}
		t, known := p.fetched(it)
		if !known {
			return cur.UID, ahead
		}
		it.Track = t
		if !it.Chosen && p.checks(it.Track) {
			switch p.knownLabel(it.Track) {
			case LabelAI:
				continue
			case LabelUnknown:
				return cur.UID, ahead
			}
		}
		if kept && k.Offline() && !k.PlaysOffline(it.Track) {
			break
		}
		if it.Track.Source == media.SourceSpotify && !streams(it.Track, p.spotifyMode, p.here) {
			break // a Spotify device plays it
		}
		if a := p.albums; it.UID == a.uid && (a.src.Live || a.src.Mode != ModeStream) {
			break // prepared as a live stream, or for a Spotify device
		}
		add(it)
	}
	return cur.UID, ahead
}
