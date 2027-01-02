package player

// Keeping an album's dynamics (#923): under Even loudness, a song of an
// album played in order comes to the level from its album's loudness,
// where its source tells it, as a file on this computer does, so that the
// album comes to the level as a whole and a quiet song stays quiet within
// it. A song plays within its album while the one before or after it in
// the queue is of the same album and comes next to it there, as Keep
// albums gapless (#601) tells; one alone, a shuffle's, or the radio's,
// takes its own.

// withinAlbum reports whether the entry of uid plays within its album, as
// the settings keep albums' dynamics: the entry before it or after it, as
// the queue plays, is of its album and comes next to it there, and none
// of them is the radio's.
func (p *Player) withinAlbum(uid string) bool {
	if !p.svc.Settings().LoudnessAlbums {
		return false
	}
	i := p.indexOf(uid)
	if i < 0 {
		return false
	}
	q := p.s.Queue
	it := q[i]
	if it.Radio || it.Suggested {
		return false
	}
	joins := func(a, b Item) bool {
		return !a.Radio && !b.Radio && !a.Suggested && !b.Suggested && sameAlbum(a.Track, b.Track) && follows(a.Track, b.Track)
	}
	return i > 0 && joins(q[i-1], it) || i+1 < len(q) && joins(it, q[i+1])
}
