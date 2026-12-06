package automix

import (
	"slices"
	"time"
)

const (
	// silentLevel is the level under which audio is silence, and
	// silentFor how long a silence lasts for a song to have fallen silent
	// in it.
	silentLevel = -50
	silentFor   = time.Second
	// fadedBy is how far under the song's loud level a song that fades
	// out has faded out.
	fadedBy = 30
	// MaxCut is how much audible music a crossfade passes over at most,
	// at the end of the song ending and at the start of the next.
	MaxCut = 12 * time.Second
	// StartSpan and EndSpan are the stretches of a song measured: the
	// first of its start, for the song coming in, the last of its end, for
	// the song ending.
	StartSpan = 45 * time.Second
	EndSpan   = 70 * time.Second
)

// Part is an end of a song, as measured: its start, or its end.
type Part int8

const (
	Start Part = iota
	End
)

// Edge is what is measured of a stretch at one end of a song: where its
// sound starts or ends, and its beats and key there.
type Edge struct {
	// From and To are the stretch measured, in the song's time.
	From time.Duration `json:"from"`
	To   time.Duration `json:"to"`
	// Sound is, at the start of a song, where its sound starts, past the
	// silence before it; at its end, where it falls silent or has faded
	// out, before which at most MaxCut of audible music is passed over.
	Sound time.Duration `json:"sound"`
	// Grid is the song's beats in the stretch, of its sound: its zero
	// value when fewer than minBeats were found.
	Grid Grid `json:"grid"`
	// Key is the song's key there, and KeyConfidence how clear it is, from
	// 0 to 1.
	Key           Key     `json:"key,omitempty"`
	KeyConfidence float64 `json:"keyConfidence,omitempty"`
}

// Start is the edge of the start of the song, of a length of length, the
// meter took in from its start: where its sound starts, past its silence,
// and its beats and key from there.
func (m *Meter) Start() Edge {
	e := Edge{From: m.from, To: m.from + m.Length()}
	first := slices.IndexFunc(m.levels, func(l float32) bool { return l > silentLevel })
	if first < 0 {
		// Silent throughout, or no audio: the sound starts later, if at all.
		e.Sound = m.from
		return e
	}
	e.Sound = m.from + time.Duration(first)*levelHop
	e.Grid = m.grid(m.frameAt(e.Sound), len(m.onsets))
	e.Key, e.KeyConfidence = keyOf(m.chroma)
	return e
}

// End is the edge of the end of a song the meter took in to its end:
// where it falls silent for good, or for silentFor or longer, or has faded
// out, and its beats and key before that.
func (m *Meter) End() Edge {
	e := Edge{From: m.from, To: m.from + m.Length()}
	e.Sound = m.from + time.Duration(m.soundEnd())*levelHop
	if e.Sound > e.To {
		e.Sound = e.To
	}
	e.Grid = m.grid(0, m.frameAt(e.Sound))
	e.Key, e.KeyConfidence = keyOf(m.chroma)
	return e
}

// soundEnd returns the level where the song ends: where it falls silent
// for silentFor, or to its end, or where it faded out fadedBy under its
// loud level for good, whichever comes first, but never with more than
// MaxCut of audible music after it.
func (m *Meter) soundEnd() int {
	l := m.levels
	n := len(l)
	if n == 0 {
		return 0
	}
	// audible[i] is how many audible levels there are from i on.
	audible := make([]int32, n+1)
	for i := n - 1; i >= 0; i-- {
		audible[i] = audible[i+1]
		if l[i] > silentLevel {
			audible[i]++
		}
	}
	maxCut := int32(MaxCut / levelHop)
	// capped is the first level from which at most MaxCut is audible.
	capped := 0
	for capped < n && audible[capped] > maxCut {
		capped++
	}
	end := n
	// The silences: one of silentFor or longer, or one that runs to the
	// end.
	run := int(silentFor / levelHop)
	for i := 0; i < n; {
		if l[i] > silentLevel {
			i++
			continue
		}
		j := i
		for j < n && l[j] <= silentLevel {
			j++
		}
		if j-i >= run || j == n {
			end = max(i, capped)
			break
		}
		i = j
	}
	// The fade: from where the level, over smoothFor, stays fadedBy under
	// the song's loud level.
	if loud, ok := loudLevel(l); ok {
		smooth := smoothed(l, 30)
		faded := n
		for i := n - 1; i >= 0 && smooth[i] < loud-fadedBy; i-- {
			faded = i
		}
		if faded < n {
			end = min(end, max(faded, capped))
		}
	}
	return end
}

// loudLevel returns the loud level of levels: the one a tenth of their
// audible ones are above.
func loudLevel(levels []float32) (float32, bool) {
	var audible []float32
	for _, l := range levels {
		if l > silentLevel {
			audible = append(audible, l)
		}
	}
	if len(audible) < 100 {
		return 0, false // a second of sound at least
	}
	slices.Sort(audible)
	return audible[len(audible)*9/10], true
}

// smoothed returns the levels, in dB, of the mean power of each run of
// width levels centred on each.
func smoothed(levels []float32, width int) []float32 {
	n := len(levels)
	power := make([]float64, n+1) // power[i] is the sum before i
	for i, l := range levels {
		power[i+1] = power[i] + dbPower(float64(l))
	}
	out := make([]float32, n)
	for i := range out {
		a, b := max(0, i-width/2), min(n, i+width/2+1)
		out[i] = float32(decibels((power[b] - power[a]) / float64(b-a)))
	}
	return out
}

func dbPower(db float64) float64 { return pow10(db / 10) }
