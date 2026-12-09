package affinity

// What the profile learns from (#593): a play that counted, a full listen
// (80% or more heard), an early skip (Next or a click on another entry
// before 20 seconds and 20% of the song), a like. A repeat of the same
// within ten minutes adds nothing, and two early skips rest the song for
// 20 minutes. What isn't the user's own choice is never told to the
// profile: a failed load, a song passed over as disliked or made with AI,
// and autoplay's own moves.

import (
	"time"

	"github.com/fzn0x/mixmusic/internal/media"
)

// Play is a play of the play log, as Seed reads it: when it counted, its
// track, and how long it sounded, 0 when that wasn't known.
type Play struct {
	At    time.Time
	Track media.Track
	Heard time.Duration
}

// learns reports whether t is a song the profile learns from: not a
// podcast's episode, and one that names its song.
func learns(t media.Track) bool {
	return !t.IsEpisode() && t.ID != "" && media.SongKey(t) != "|"
}

// IsFull reports whether a play that sounded for heard of a song as long
// as length was a full listen.
func IsFull(heard, length time.Duration) bool {
	return length > 0 && float64(heard) >= FullShare*float64(length)
}

// IsEarlySkip reports whether leaving a song that sounded for heard, of a
// song as long as length, is an early skip: before 20 seconds, and before
// 20% of a song whose length is known. A song that never sounded is no
// skip, as one that failed to load.
func IsEarlySkip(heard, length time.Duration) bool {
	if heard <= 0 || heard >= EarlySkip {
		return false
	}
	return length <= 0 || float64(heard) < EarlySkipShare*float64(length)
}

// Counted learns a play of t that counted, at the time now: +1 for the
// song and for its artist, once in ten minutes.
func (p *Profile) Counted(t media.Track) {
	if !learns(t) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counted(t, p.now())
}

func (p *Profile) counted(t media.Track, at time.Time) {
	now := at.Unix()
	key := songKey(t)
	if s := p.songs[key]; s != nil && s.Counted != 0 && at.Sub(time.Unix(s.Counted, 0)) < Repeat {
		return
	}
	ak, _ := artistOf(t)
	_, known := p.artists[ak]
	p.fresh[key] = ak != "" && !known
	if len(p.fresh) > 64 {
		p.fresh = map[string]bool{key: p.fresh[key]}
	}
	s, a := p.bump(t, PlayScore, PlayScore, at)
	s.Counted, s.Played = now, now
	if a != nil {
		a.Played = now
	}
	p.plays++
	p.settle()
}

// settle trims the profile to its caps and notes the change.
func (p *Profile) settle() {
	if len(p.songs) > MaxSongs || len(p.artists) > MaxArtists || len(p.hidden) > MaxHidden {
		p.trim()
	}
	p.changed()
}

// Finished learns a full listen of t: +2.5 for the song and its artist,
// once in ten minutes, and tells the share of new artists that a song
// finished is a good sign for.
func (p *Profile) Finished(t media.Track) {
	if !learns(t) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	at := p.now()
	key := songKey(t)
	fresh, told := p.fresh[key]
	if !told {
		fresh = p.freshLocked(t)
	}
	delete(p.fresh, key)
	p.note(finish{at: at.Unix(), fresh: fresh, good: true})
	if s := p.songs[key]; s != nil && s.Full != 0 && at.Sub(time.Unix(s.Full, 0)) < Repeat {
		return
	}
	s, _ := p.bump(t, FullScore, FullScore, at)
	s.Full = at.Unix()
	p.settle()
}

// Skipped learns an early skip of t: -2.5 for the song, half of it for its
// artist, once in ten minutes. A second early skip within 20 minutes of
// one rests the song for 20 minutes.
func (p *Profile) Skipped(t media.Track) {
	if !learns(t) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	at := p.now()
	now := at.Unix()
	p.note(finish{at: now, fresh: p.freshLocked(t), good: false})
	key := songKey(t)
	if s := p.songs[key]; s != nil && s.Skipped != 0 {
		since := at.Sub(time.Unix(s.Skipped, 0))
		if since < SkipRest {
			s.Rest = now + int64(SkipRest/time.Second)
		}
		if since < Repeat {
			s.Skipped = now
			p.changed()
			return
		}
	}
	s, _ := p.bump(t, SkipScore, SkipScore/2, at)
	s.Skipped = now
	p.settle()
}

// freshLocked reports whether the artist of t is new to the profile.
func (p *Profile) freshLocked(t media.Track) bool {
	ak, _ := artistOf(t)
	_, known := p.artists[ak]
	return ak != "" && !known
}

// Liked learns that the user liked t, +5 for the song and +4 for its
// artist, or took the like back, which takes them away.
func (p *Profile) Liked(t media.Track, liked bool) {
	if !learns(t) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	song, artist := LikeSong, LikeArtist
	if !liked {
		song, artist = -song, -artist
	}
	p.bump(t, song, artist, p.now())
	p.settle()
}

// Seed learns from the play log once: each play adds as a play that
// counted does, and a full listen as one does, at the time it counted. A
// profile that was seeded learns nothing from it again. plays calls its
// argument with each play, the oldest first.
func (p *Profile) Seed(plays func(yield func(Play) bool)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.seeded {
		return
	}
	p.seeded = true
	plays(func(pl Play) bool {
		if !learns(pl.Track) {
			return true
		}
		p.counted(pl.Track, pl.At)
		length := time.Duration(pl.Track.DurationMs) * time.Millisecond
		if IsFull(pl.Heard, length) {
			key := songKey(pl.Track)
			if s := p.songs[key]; s == nil || s.Full == 0 || pl.At.Sub(time.Unix(s.Full, 0)) >= Repeat {
				s, _ := p.bump(pl.Track, FullScore, FullScore, pl.At)
				s.Full = pl.At.Unix()
			}
		}
		return true
	})
	// What it was seeded with finished long ago: nothing of it moves the
	// share of new artists.
	p.fresh = map[string]bool{}
	p.settle()
}

// note adds a song finished or skipped to those the share looks at.
func (p *Profile) note(f finish) {
	p.finished = append(p.finished, f)
	if len(p.finished) > 64 {
		p.finished = p.finished[len(p.finished)-32:]
	}
}

// Hide keeps the song t out of autoplay and the shelves, without a dislike
// on YouTube Music. It reports whether the song wasn't hidden already.
func (p *Profile) Hide(t media.Track) bool {
	if !learns(t) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := songKey(t)
	for _, h := range p.hidden {
		if h == key {
			return false
		}
	}
	p.hidden = append(p.hidden, key)
	p.settle()
	return true
}

// Unhide takes the hiding of the song t back, as Undo does.
func (p *Profile) Unhide(t media.Track) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := songKey(t)
	for i, h := range p.hidden {
		if h == key {
			p.hidden = append(p.hidden[:i:i], p.hidden[i+1:]...)
			p.changed()
			return
		}
	}
}

// Hidden reports whether the song t is hidden from suggestions.
func (p *Profile) Hidden(t media.Track) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hiddenLocked(songKey(t))
}

func (p *Profile) hiddenLocked(key string) bool {
	for _, h := range p.hidden {
		if h == key {
			return true
		}
	}
	return false
}

// BringBack lets every hidden song suggest itself again, and tells how many
// came back.
func (p *Profile) BringBack() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.hidden)
	if n > 0 {
		p.hidden = nil
		p.changed()
	}
	return n
}
