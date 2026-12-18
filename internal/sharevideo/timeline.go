// Package sharevideo makes a video of lines of synced lyrics (#1378): the
// stretches of the song they are sung in, back to back, with the card of
// each line lit in its turn, which ffmpeg encodes.
package sharevideo

import (
	"errors"
	"slices"
	"time"

	"github.com/fzn0x/mixmusic/lyrics"
)

const (
	// MaxLength is the longest video: the lines past it are left out, and
	// the one it falls in is cut.
	MaxLength = 180 * time.Second
	// MinLine is the shortest line lit on its own: one sung for less is a
	// glitch of the lyrics' times rather than a line, and its time goes to
	// the line before it.
	MinLine = 300 * time.Millisecond
	// breakGap is the shortest gap between the end of a line's words and
	// the next line that is a break in the singing, and breakHold how long
	// the line stays lit past its words, as the lyrics view has them.
	breakGap  = 4 * time.Second
	breakHold = time.Second
	// lastHold is how long the last line of the lyrics lasts, when neither
	// its words' times nor the track's length tell it.
	lastHold = 6 * time.Second
)

var (
	// ErrNotSynced is returned for lyrics without times.
	ErrNotSynced = errors.New("sharevideo: the lyrics have no times")
	// ErrNoLines is returned when no line chosen is sung long enough.
	ErrNoLines = errors.New("sharevideo: no line chosen is sung")
)

// Stretch is a stretch of the track, from From to To in its own time.
type Stretch struct {
	From, To time.Duration
}

// Lit is a line lit in the video: Line, its index in the lyrics, from From
// to To in the video's time.
type Lit struct {
	Line     int
	From, To time.Duration
}

// Timeline is what a video of lines of lyrics is made of: the stretches of
// the track to cut, back to back, and the lines lit in turn over them.
// Lines that follow one another, with no break in the singing between
// them, make one stretch.
type Timeline struct {
	Stretches []Stretch
	Lit       []Lit
}

// Length is how long the video lasts.
func (t Timeline) Length() time.Duration {
	var d time.Duration
	for _, s := range t.Stretches {
		d += s.To - s.From
	}
	return d
}

// LitAt returns the index in Lit of the line lit at d in the video's time:
// the first before it starts, the last after it ends.
func (t Timeline) LitAt(d time.Duration) int {
	if len(t.Lit) == 0 {
		return -1
	}
	i, _ := slices.BinarySearchFunc(t.Lit, d, func(l Lit, d time.Duration) int {
		switch {
		case l.To <= d:
			return -1
		case l.From > d:
			return 1
		}
		return 0
	})
	return min(i, len(t.Lit)-1)
}

// VideoAt returns the time in the video of pos, a time of the track, and
// whether a stretch holds it.
func (t Timeline) VideoAt(pos time.Duration) (time.Duration, bool) {
	var at time.Duration
	for _, s := range t.Stretches {
		if pos >= s.From && pos < s.To {
			return at + pos - s.From, true
		}
		at += s.To - s.From
	}
	return 0, false
}

// Of returns the timeline of the lines picked, by their index in
// ly.Lines, of the synced lyrics ly of a track length long (0 when
// unknown). A line's time in the track is its time in the lyrics less
// shift, as the lyrics view plays a line from. A line lasts until the next
// starts, or, when its words have times and a break in the singing comes
// after them, breakHold past its words.
func Of(ly lyrics.Lyrics, picked []int, shift, length time.Duration) (Timeline, error) {
	if !ly.Synced || len(ly.Lines) == 0 {
		return Timeline{}, ErrNotSynced
	}
	picked = slices.Clone(picked)
	slices.Sort(picked)
	picked = slices.Compact(picked)

	var t Timeline
	var out time.Duration // the video's length so far
	for _, i := range picked {
		if i < 0 || i >= len(ly.Lines) || out >= MaxLength {
			continue
		}
		from, to := span(ly.Lines, i, length)
		from, to = clamp(from-shift, length), clamp(to-shift, length)
		if to-from <= 0 {
			continue
		}
		joins := len(t.Stretches) > 0 && t.Stretches[len(t.Stretches)-1].To == from
		if to-from < MinLine {
			// A glitch: its time goes to the line before when it follows
			// it, else it is left out.
			if !joins || len(t.Lit) == 0 {
				continue
			}
			to = min(to, from+MaxLength-out)
			t.Stretches[len(t.Stretches)-1].To = to
			t.Lit[len(t.Lit)-1].To += to - from
			out += to - from
			continue
		}
		to = min(to, from+MaxLength-out)
		if to-from < MinLine {
			break // what's left of the longest video is too short for it
		}
		if joins {
			t.Stretches[len(t.Stretches)-1].To = to
		} else {
			t.Stretches = append(t.Stretches, Stretch{from, to})
		}
		t.Lit = append(t.Lit, Lit{Line: i, From: out, To: out + to - from})
		out += to - from
	}
	if len(t.Lit) == 0 {
		return Timeline{}, ErrNoLines
	}
	return t, nil
}

// span returns when line i of lines starts and ends, in the lyrics' time.
func span(lines []lyrics.Line, i int, length time.Duration) (from, to time.Duration) {
	from = ms(lines[i].TimeMs)
	words, timed := wordsEnd(lines[i])
	switch {
	case i+1 < len(lines):
		to = ms(lines[i+1].TimeMs)
		if timed && to-words > breakGap {
			to = words + breakHold
		}
	case timed:
		to = words + breakHold
	case length > 0:
		to = length
	default:
		to = from + lastHold
	}
	return from, max(to, from)
}

// wordsEnd is when the words of line end, the last of their ends, and
// whether they have times.
func wordsEnd(line lyrics.Line) (time.Duration, bool) {
	if len(line.Words) == 0 {
		return 0, false
	}
	end := 0
	for _, w := range line.Words {
		end = max(end, w.EndMs)
	}
	return ms(end), true
}

// clamp keeps d within the track: not before its start, nor past its end
// when its length is known.
func clamp(d, length time.Duration) time.Duration {
	d = max(d, 0)
	if length > 0 {
		d = min(d, length)
	}
	return d
}

func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }
