package player

// Another quality for the song that plays (#1619): as the user chooses one, the
// app finds the song's audio in it while the song plays on, and the engine then
// goes on with that from where the song is, playing or paused as it is, as 5.1
// and the audio tracks switch. What can't be found leaves the song as it plays,
// and a notice says so.

import (
	"context"
	"log"
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
	"github.com/fzn0x/mixmusic/locales"
)

// Qualities are what the player asks of the app as the user chooses another
// quality of the streams, when its Services have them too: without, it counts
// from the next entry.
type Qualities interface {
	// AnotherQuality returns the audio of t, which plays as plays tells, in the
	// quality the settings now ask for, once it plays at once: false when that
	// is what plays already, or t plays on as it is, and an error when it can't
	// be found.
	AnotherQuality(ctx context.Context, t media.Track, plays Source) (Source, bool, error)
}

var (
	// qualitySettles is how long a quality chosen waits for another one, as the
	// arrow keys go through them.
	qualitySettles = 700 * time.Millisecond
	// qualityLast is how much of an entry is left, at the least, for it to go on
	// in another quality: the next one is ready by then.
	qualityLast = 15 * time.Second
)

// requality is a search of the current entry's audio in the quality chosen: id
// tells it apart from those before it. What loads the entry anew, or another,
// stops it.
type requality struct {
	id     int
	cancel context.CancelFunc
}

// QualityChosen takes in the user choosing another quality of the streams: the
// current entry goes on in it once it's found, and the next one loads again in
// it.
func (p *Player) QualityChosen() { p.do(p.findQuality) }

func (p *Player) findQuality() {
	p.stopRequality()
	p.prefetched = ""
	q, ok := p.svc.(Qualities)
	cur, on := p.s.Current()
	src := p.s.Source
	if !ok || !on || !p.loaded || src == nil || src.Mode != ModeStream || src.Live {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.qualitySeq++
	id := p.qualitySeq
	p.requality = requality{id, cancel}
	plays := *src
	type found struct {
		src   Source
		other bool
	}
	await(p, func(context.Context) (found, error) {
		select {
		case <-ctx.Done():
			return found{}, ctx.Err()
		case <-time.After(qualitySettles):
		}
		src, other, err := q.AnotherQuality(ctx, cur.Track, plays)
		return found{src, other}, err
	}, func(f found, err error) {
		cancel()
		switch {
		case p.requality.id != id: // stopped
		case err != nil:
			log.Printf("mixmusic: %s goes on as it is, as its audio in the quality chosen wasn't found: %v", cur.Track.ID, err)
			p.requality = requality{}
			p.notify(Notice{Message: locales.PlayerQualityStays(cur.Track.Title)})
			p.emit(StateChange)
		case !f.other:
			p.requality = requality{}
		default:
			p.toQuality(id, f.src)
		}
	})
}

// stopRequality stops the search under way, if any: what it finds plays no
// more.
func (p *Player) stopRequality() {
	if p.requality.cancel != nil {
		p.requality.cancel()
	}
	p.requality = requality{}
}

// toQuality has the engine go on in src, the current entry's audio in the
// quality chosen, as the search id found it, from where the entry is. A
// crossfade plays out first. An entry about to end plays on as it is, as does one
// that went to a cast device since, and one that failed meanwhile is found in
// that quality as it's tried again. One that plays its 5.1 surround audio, which
// is of one quality, takes src for its stereo audio, unless src sets the 5.1
// aside, as at data saver. One that ended, with nothing
// after it, waits in src for the user to play it again.
func (p *Player) toQuality(id int, src Source) {
	if p.requality.id != id {
		return
	}
	if p.crossfading {
		p.after(fadeCheck, func() { p.toQuality(id, src) })
		return
	}
	p.requality = requality{}
	left := p.s.Duration - p.s.Position
	if !p.loaded || p.s.Source == nil || p.s.Remote || p.s.Duration > 0 && left < qualityLast {
		return
	}
	// YouTube may have told of its 5.1 audio since the search began.
	src = p.withTold(src)
	cur, _ := p.s.Current()
	was := *p.s.Source
	p.s.Source = &src
	if !p.inSurround || src.SurroundURL != was.SurroundURL {
		log.Printf("mixmusic: %s goes on in the quality chosen from %s", cur.Track.ID, p.s.Position.Round(time.Second))
		if src.SurroundURL != was.SurroundURL {
			p.stopReadying()
			p.readyURL = ""
			p.stereoOnly = false
		}
		p.knowReady(src)
		p.loadAudio(src, p.cue(p.s.Position, !p.paused), src.URL == was.URL)
		p.prefetched = "" // the engine let go of the next one, which loads again
		p.readySurround()
	}
	p.emit(StateChange)
}
