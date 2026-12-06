package player

// A source out of reach while the network answers, as the user's own
// music server (#641): a track of it that can't play for that passes over
// to the next entry that plays, at once, with one notice, rather than
// failing each in turn, as the queue does while the network is gone
// (offline.go).

import (
	"errors"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// downTellAgain is how long the player keeps from saying again that a
// source doesn't answer.
const downTellAgain = 10 * time.Minute

// SourceDown is why a track can't play while its source doesn't answer:
// the player says Message, and passes over the entries Down tells can't
// play either, as the other tracks of the source the offline cache
// doesn't hold.
type SourceDown struct {
	Message string
	Down    func(media.Track) bool
	Err     error
}

func (e *SourceDown) Error() string { return e.Message }
func (e *SourceDown) Unwrap() error { return e.Err }

// passOverDown plays, in place of the entry at i, which can't play for err, a
// SourceDown, the next entry that can, in the order the queue plays, and
// tells whether there was one. It says why once, and again only after
// downTellAgain; it passes over no more entries than the queue holds
// before one plays.
func (p *Player) passOverDown(err error, i int, autoplay bool) bool {
	var down *SourceDown
	q := p.s.Queue
	if !errors.As(err, &down) || down.Down == nil || i < 0 || i >= len(q) || p.offlineSkips >= len(q) {
		return false
	}
	for step := 1; step < len(q); step++ {
		j := i + step
		if j >= len(q) {
			if p.s.Repeat != RepeatAll {
				return false
			}
			j -= len(q)
		}
		if q[j].Skip != "" || down.Down(q[j].Track) {
			continue
		}
		if time.Since(p.toldDown) > downTellAgain {
			p.toldDown = time.Now()
			p.notify(Notice{Message: down.Message, Error: true})
		}
		p.offlineSkips++
		log.Printf("mixmusic: %v; playing %s in place of %s", down.Err, q[j].Track.ID, q[i].Track.ID)
		p.playAt(j, 0, autoplay)
		return true
	}
	return false
}
