package library

// Reading the play log for what is chosen of it (#593): the taste profile
// is seeded from it once, and Not played lately counts each song's plays
// by month. Both read a view of the log, which no play that counts
// meanwhile alters.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// LoggedPlay is a play of the log: when it counted, its track, and how
// long it sounded, 0 where that wasn't known (#544).
type LoggedPlay struct {
	At    time.Time
	Track media.Track
	Heard time.Duration
}

// EachPlay hands each play of the log to fn, the oldest first, until fn
// returns false. Plays of podcasts' episodes are left out. fn may take
// long, and may call the library.
func (l *Library) EachPlay(fn func(p LoggedPlay) bool) {
	v := l.plays.view()
	for _, p := range v.plays {
		t := v.tracks[p.track]
		if t.IsEpisode() {
			continue
		}
		if !fn(LoggedPlay{At: time.Unix(p.at, 0), Track: t.Track, Heard: time.Duration(p.heardMs) * time.Millisecond}) {
			return
		}
	}
}

// SongMonths is how often a song played lately and before: its plays of
// the last 30 days, and those of the months before.
type SongMonths struct {
	// Track is the song, as it last played.
	Track media.Track
	// Recent counts its plays of the last 30 days, Before those of the
	// time before.
	Recent, Before int
}

// lately is how long Recent reaches back.
const lately = 30 * 24 * time.Hour

// PlaysByMonth counts the plays of each song, as media.SongKey names it,
// in the 30 days before now and before them. A song never played isn't
// there.
func (l *Library) PlaysByMonth(now time.Time) map[string]SongMonths {
	out := map[string]SongMonths{}
	from := now.Add(-lately)
	l.EachPlay(func(p LoggedPlay) bool {
		key := media.SongKey(p.Track)
		m := out[key]
		m.Track = p.Track
		if p.At.After(from) {
			m.Recent++
		} else {
			m.Before++
		}
		out[key] = m
		return true
	})
	return out
}
