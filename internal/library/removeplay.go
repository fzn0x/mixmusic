package library

// Remove from history (#662): one play out of the history and the play
// log, such as one made before a private session was on, where clearing
// the history was the only way.

import (
	"errors"
	"slices"
)

// RemovePlay takes the play p, as History returned it, out of the history
// and out of the play log, which the stats, Your year and the Plays sort
// count: the play of its track at its time alone, the other plays of the
// track staying. A play the history no longer holds, as one of the 1,000
// before, still leaves the log.
func (l *Library) RemovePlay(p Play) error {
	err := l.file.Update(func(d *Data) error {
		i := slices.IndexFunc(d.History, func(h Play) bool { return h.Track.ID == p.Track.ID && h.PlayedAt.Equal(p.PlayedAt) })
		if i >= 0 {
			d.History = slices.Delete(d.History, i, i+1)
		}
		return nil
	})
	return errors.Join(err, l.plays.removeAt(p.Track.ID, p.PlayedAt.Unix()))
}

// removeAt forgets the play of the track of id that counted at at, in Unix
// seconds, the latest if two did, and writes the log anew, whole. Nothing
// is written when the log holds none. The plays change in a copy, as
// views of them stay as they were.
func (g *playLog) removeAt(id string, at int64) error {
	g.mu.Lock()
	i := len(g.plays) - 1
	for ; i >= 0; i-- {
		if p := g.plays[i]; p.at == at && g.tracks[p.track].ID == id {
			break
		}
	}
	if i < 0 {
		g.mu.Unlock()
		return nil
	}
	g.plays = slices.Delete(slices.Clone(g.plays), i, i+1)
	g.changes++
	// The library's version moves, though the history may not hold the
	// play.
	g.rewrites++
	defer g.tell()
	v, done := g.write()
	defer done()
	g.whole = true
	return g.flush(v)
}
