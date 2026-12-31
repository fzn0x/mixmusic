// Package wordlight tells how a word of synced lyrics looks at a moment of
// its song (#1476): how far its light swept through it, how high each of
// its letters rises as the light reaches it, and how a held note grows and
// glows. It is a port of the timing of Braccato, by Better Lyrics, under
// the MIT license of LICENSE.braccato.
//
// All of it is worked out from the song's time alone: a seek, a pause or a
// frame that came late needs nothing of its own. The package knows no
// window and no text: a word is its start, its end and how many letters it
// has, and a letter where it lies in the word.
package wordlight

import (
	_ "embed"
	"math"
	"time"
)

// BraccatoLicense is the license of what this package ports, whose copies
// must reproduce it.
//
//go:embed LICENSE.braccato
var BraccatoLicense string

const (
	// Feather is how wide the soft edge of the light is, in widths of the
	// word.
	Feather = 0.1
	// Done is where the edge's front (Front) is once the whole word is lit.
	Done = 1 + Feather

	// rise is how long a letter takes to rise, at least, and fall how much
	// longer it takes to come down: a wave of 0.9 s, its top at 0.4 of it.
	rise = 360 * time.Millisecond
	fall = 1.5

	// held is how long a word lasts, at least, to be a held note, and
	// heldLetter how long each of its letters does: a long word sung at the
	// usual speed isn't held.
	held       = 1500 * time.Millisecond
	heldLetter = 200 * time.Millisecond
	// glowIn is how long the glow of a held note takes to come, and glowOut
	// how long it takes to go, against the word's length.
	glowIn  = 200 * time.Millisecond
	glowOut = 1.2
)

// How far the letters go: Rise is how high one rises, Rest how high it stays
// once lit, both in ems, and Grow how much bigger one of a held note gets.
const (
	Rise = 0.05
	Rest = 0.02
	Grow = 0.09
)

// Word is a word sung from Start to End, of Letters letters.
type Word struct {
	Start, End time.Duration
	Letters    int
}

// Letter is where a letter lies in its word, from its start to its end, in
// widths of the word: from 0 to 1 for a word that moves whole, as one of a
// script whose letters join.
type Letter struct{ From, To float64 }

// Front is how far the front of the light's soft edge swept through the
// word at a moment of the song, in widths of the word, from 0 to Done. The
// light is whole Feather behind it: the edge enters the word as it starts,
// and leaves it a tenth of its length after its end.
func (w Word) Front(at time.Duration) float64 {
	switch d := w.End - w.Start; {
	case at < w.Start:
		return 0
	case d <= 0:
		return Done
	default:
		return min(float64(at-w.Start)/float64(d), Done)
	}
}

// Lit is when the whole word is lit.
func (w Word) Lit() time.Duration { return w.at(Done) }

// at is when the front of the light is at front, in widths of the word.
func (w Word) at(front float64) time.Duration {
	return w.Start + time.Duration(front*float64(max(w.End-w.Start, 0)))
}

// Held tells whether the word is a held note.
func (w Word) Held() bool {
	d := w.End - w.Start
	return d > held && d >= time.Duration(max(w.Letters, 1))*heldLetter
}

// Pose is how a letter shows. Up is how far it came up to where it stays,
// from 0 to 1, and Crest how far past that the wave has it, 0 before the
// wave and after, and 1 at its top, where it is highest and biggest.
type Pose struct{ Up, Crest float64 }

// Moves is from when to when a letter of the word moves, or glows.
func (w Word) Moves(l Letter) (from, to time.Duration) {
	from, _, to = w.wave(l)
	if w.Held() {
		to = max(to, w.Start+w.glows())
	}
	return from, to
}

// wave is when the wave of a letter starts, is at its top and ends. The top
// is the moment the letter is lit, so it rises as the light reaches it.
func (w Word) wave(l Letter) (from, top, to time.Duration) {
	top = w.at(l.To + Feather)
	up := max(top-w.at(l.From), rise)
	return top - up, top, top + time.Duration(fall*float64(up))
}

// Pose is how a letter of the word shows at a moment of the song.
func (w Word) Pose(l Letter, at time.Duration) Pose {
	switch from, top, to := w.wave(l); {
	case at <= from:
		return Pose{}
	case at >= to:
		return Pose{Up: 1}
	case at < top:
		up := ease(float64(at-from) / float64(top-from))
		return Pose{Up: up, Crest: up}
	default:
		return Pose{Up: 1, Crest: 1 - settle(float64(at-top)/float64(to-top))}
	}
}

// Glow is how strong the glow of a held note is, from 0 to 1: it comes as
// the word starts and fades over the note. A word not held has none.
func (w Word) Glow(at time.Duration) float64 {
	since := at - w.Start
	if since <= 0 || !w.Held() {
		return 0
	}
	long := w.glows()
	if since >= long {
		return 0
	}
	in := min(float64(since)/float64(glowIn), 1)
	return in * (1 - ease(float64(since)/float64(long)))
}

// glows is how long the glow of a held note lasts.
func (w Word) glows() time.Duration { return time.Duration(glowOut * float64(w.End-w.Start)) }

// Glows is how long the glow of a held note lasts, from the word's start.
func (w Word) Glows() time.Duration { return w.glows() }

// ease goes from 0 to 1, slow at both ends.
func ease(t float64) float64 { return 0.5 - 0.5*math.Cos(math.Pi*t) }

// settle goes from 0 to 1, slow at its end.
func settle(t float64) float64 { return 1 - (1-t)*(1-t) }
