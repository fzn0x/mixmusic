package audio

// A deck plays faster or slower at its track's own pitch by waveform-
// similarity overlap-add (WSOLA), the method of W. Verhelst and M.
// Roelands, "An overlap-add technique based on waveform similarity (WSOLA)
// for high quality time-scale modification of speech", ICASSP 1993. It
// cuts the input into windows a hop apart in the output, each taken from
// about where the speed puts it in the input, within a search range: from
// where it best continues the window before, so that their overlap adds up
// in phase. At 1× a deck plays its ring as it is.
//
// The input is of the ring's channels, stereo or 5.1 surround's six, which
// it cuts alike: each window takes the same frames of every channel, found
// on the channels mixed, so that they stay together as they were.

import "math"

// MinSpeed and MaxSpeed bound the speeds a deck plays at.
const (
	MinSpeed = 0.2
	MaxSpeed = 3
)

// minStretch and maxStretch bound the speeds a stretcher plays at: wider
// than a deck's, as the stretch of a track played at another pitch plays
// slower by the pitch as its tape plays faster by it (mood.go), from 0.2×
// two octaves up to 3× two octaves down.
const (
	minStretch = 0.1
	maxStretch = 12
)

const (
	// stretchWindow is the length of the windows, 20 ms, and stretchHop
	// how far apart they are in the output, half of it: Hann windows half
	// their length apart add up to 1.
	stretchWindow = 960
	stretchHop    = stretchWindow / 2
	// stretchSearch is how far from where the speed puts a window it may
	// start, 15 ms either way.
	stretchSearch = 720
	// stretchStride is the step of the coarse search, in the windows'
	// starts and in the samples it compares; a search one frame at a
	// time around the best of it follows.
	stretchStride = 4
	// stretchHeld is the input a stretcher holds at most: from where the
	// window before goes on, or the search range around the next window's
	// start, to a window past both. It is most at maxStretch, where the
	// window before may go on from far before the range.
	stretchHeld = 2*stretchSearch + stretchHop*(maxStretch-1) + stretchWindow
	// stretchFrames is room for it.
	stretchFrames = 8192
)

// The input held fits in its room: the length would be negative else.
var _ [stretchFrames - stretchHeld]struct{}

// stretchGrid is the stretch's windows for a ring at a rate (#657): as
// long as at Rate, of z times the frames, z the power of two at or above
// the rate over Rate, from 1 to 16, for 768 kHz. hann is its periodic Hann
// window: hann[i] + hann[i+hop] is 1.
type stretchGrid struct {
	z                                         int
	window, hop, search, stride, held, frames int
	hann                                      []float32
}

// stretchGrids are the grids of each z, 1, 2, 4, 8 and 16.
var stretchGrids = func() (gs [5]*stretchGrid) {
	for i := range gs {
		z := 1 << i
		g := &stretchGrid{z: z, window: z * stretchWindow, hop: z * stretchHop, search: z * stretchSearch,
			stride: z * stretchStride, held: z * stretchHeld, frames: z * stretchFrames}
		g.hann = make([]float32, g.window)
		for j := range g.hann {
			g.hann[j] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(j)/float64(g.window)))
		}
		gs[i] = g
	}
	return gs
}()

// stretchHann is the periodic Hann window at Rate.
var stretchHann = stretchGrids[0].hann

// gridOf returns the stretch's grid for a ring at rate.
func gridOf(rate int) *stretchGrid {
	i := 0
	for z := 1; z*Rate < rate && i < len(stretchGrids)-1; z *= 2 {
		i++
	}
	return stretchGrids[i]
}

// clampSpeed returns v within MinSpeed and MaxSpeed, and 1 for a speed
// that isn't a number.
func clampSpeed(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1
	}
	return min(max(v, MinSpeed), MaxSpeed)
}

// stretchMode is what a stretcher plays.
type stretchMode int8

const (
	// bypassed plays the ring as it is, at 1×.
	bypassed stretchMode = iota
	// stretching plays the windows.
	stretching
	// unwinding plays the input held as it is, on the way back to 1×, or
	// while the ring holds too little to stretch: it continues the last
	// window as the next one would at 1×.
	unwinding
)

// stretcher time-stretches what a deck reads from its ring. It belongs to
// the audio thread, and allocates nothing there once sized for the rate of
// the ring it reads (sized): its room is for maxChannels.
type stretcher struct {
	// g is its windows, for the rate of the rings it reads.
	g *stretchGrid
	// src is the ring it reads, and ch the channels of its frames, which a
	// ring keeps: another ring, as after a seek, or the one a deck makes
	// once it read its track's channels, starts it over.
	src  *ring
	ch   int
	mode stretchMode
	// in holds have frames of the input, of ch channels interleaved, from
	// frame lo of the ring; mono holds them with their channels mixed,
	// which the search compares.
	in   []float32
	mono []float32
	lo   int64
	have int
	// end is the frame of the ring the track ends at, once the ring ended,
	// else -1: past it, the input is silence.
	end int64
	// prev is where the window before starts, nominal where the speed puts
	// the next, and floor the earliest it may start: where the stretch
	// started, as what came before played and is gone.
	prev    int64
	nominal float64
	floor   int64
	// fresh is set until the first window: the one before is the input as
	// it played, whose falling half tail takes then.
	fresh bool
	// out is the hop the last window made, of which outAt frames played,
	// and tail the falling half of that window, which the next window's
	// rising half adds to.
	out, tail []float32
	outAt     int
	// from and to are the frames of the input out plays from and to.
	from, to int64
	// done is set once it played the end of the track.
	done bool
	// narrow, when set, is how far from where the speed puts a window it
	// may start, in place of stretchSearch: less, so that the beats of a
	// track matched to another's keep time with them (mix.go).
	narrow int64
}

// search is how far from where the speed puts a window it may start: the
// narrow search's frames are of Rate.
func (s *stretcher) search() int64 {
	if s.narrow > 0 {
		return s.narrow * int64(s.g.z)
	}
	return int64(s.g.search)
}

// sized makes the stretcher's room for rings at rate, unless it has it:
// off the audio thread, as the engine's rate changes and a deck starts.
func (s *stretcher) sized(rate int) {
	g := gridOf(rate)
	if s.g == g {
		return
	}
	s.g, s.src = g, nil
	s.in = make([]float32, maxChannels*g.frames)
	s.mono = make([]float32, g.frames)
	s.out = make([]float32, maxChannels*g.hop)
	s.tail = make([]float32, maxChannels*g.hop)
}

// reset starts the stretcher over on r, at 1×, sized for its rate.
func (s *stretcher) reset(r *ring) {
	s.sized(r.rate)
	s.src, s.ch, s.mode, s.have, s.end, s.done = r, r.channels, bypassed, 0, -1, false
	s.outAt = s.g.hop
}

// start stretches from the frame the stretcher plays next, which the ring
// or the input held has.
func (s *stretcher) start(r *ring, speed float64) {
	if s.mode == bypassed {
		s.lo, s.have = r.read.Load(), 0
	}
	q, hop := s.lo, s.g.hop
	s.mode = stretching
	s.prev = q - int64(hop)
	s.nominal = float64(s.prev) + float64(hop)*speed
	s.floor, s.fresh = q, true
	s.outAt, s.from, s.to = hop, q, q
}

// ready reports whether the stretch at speed has the input its first
// windows need, from the frame it plays next: what it holds of the track
// and what the ring holds. Less of a track's end than that plays as it is.
func (s *stretcher) ready(r *ring, speed float64) bool {
	held := int64(0)
	if s.mode == unwinding {
		held = int64(s.have)
		if s.end >= 0 {
			held = min(held, max(s.end-s.lo, 0))
		}
	}
	return held+r.readable() >= int64(s.g.z)*stretchNeed(speed)
}

// stretchNeed is the input a stretch at speed waits for before it starts,
// at Rate: what it holds at most at MaxSpeed, and past it, as the stretch
// of a track played lower is, what it holds at its speed, up to
// stretchHeld. At another rate, its grid's z times as many frames.
func stretchNeed(speed float64) int64 {
	return int64(2*stretchSearch + stretchHop*(min(max(speed, MaxSpeed), maxStretch)-1) + stretchWindow)
}

// read moves up to len(out)/r.channels frames of r, played at speed, into
// out, and returns how many: fewer when the ring has nothing to play, as
// while it waits for the decoder, and at the end of the track.
//
// The stretch starts once it is ready. Until then, as when a track starts
// or after a seek, and whenever the ring runs short, as when the network
// is slow, what there is plays as it is rather than nothing: the stretch
// stops and starts from anywhere without a seam.
func (s *stretcher) read(r *ring, out []float32, speed float64) int {
	if r != s.src {
		s.reset(r)
	}
	ch := s.ch
	want, got := len(out)/ch, 0
	for got < want {
		switch s.mode {
		case bypassed:
			if speed != 1 && s.ready(r, speed) {
				s.start(r, speed)
				continue
			}
			return got + r.readTo(out[ch*got:ch*want])
		case unwinding:
			if speed != 1 && s.ready(r, speed) {
				s.start(r, speed)
				continue
			}
			n := s.have
			if s.end >= 0 {
				n = int(min(int64(n), max(s.end-s.lo, 0)))
			}
			if n == 0 {
				// What follows is in the ring, or the silence past the end.
				s.mode, s.have = bypassed, 0
				continue
			}
			k := min(n, want-got)
			copy(out[ch*got:ch*(got+k)], s.in[:ch*k])
			s.drop(s.lo + int64(k))
			got += k
		case stretching:
			hop := s.g.hop
			if s.outAt < hop {
				k := min(hop-s.outAt, want-got)
				copy(out[ch*got:ch*(got+k)], s.out[ch*s.outAt:ch*hop])
				s.outAt += k
				got += k
				continue
			}
			if s.end >= 0 && s.prev+int64(hop) >= s.end {
				s.done = true
				return got
			}
			// The first hop after start always has its input: ready.
			if speed == 1 || !s.step(r, speed) {
				// At 1× the next window would start where the last one
				// goes on, whose falling half and the next's rising half
				// add up to the input as it is: it plays from there.
				s.drop(s.prev + int64(hop))
				s.mode = unwinding
				continue
			}
		}
	}
	return got
}

// step makes the next hop of the output, at speed, once the ring has the
// input it needs.
func (s *stretcher) step(r *ring, speed float64) bool {
	g := s.g
	hop, window, hann := g.hop, g.window, g.hann
	center := int64(math.Round(s.nominal))
	search := s.search()
	lo := max(center-search, s.floor, s.lo)
	hi := max(center+search, lo)
	// The window before goes on from tpl: the next one is the stretch of
	// the input most like it.
	tpl := s.prev + int64(hop)
	if !s.fill(r, max(tpl, hi)+int64(window)) {
		return false
	}
	if s.end >= 0 {
		// At the end of the track, the windows stay in it, rather than run
		// into the silence past it: once a hop of them no longer fits, what
		// is left plays as it is, to the last sample, so that a track that
		// follows on the next one has no gap (follow.go).
		hi = min(hi, s.end-int64(window))
		if hi < lo+int64(hop) || tpl+int64(hop) > s.end {
			return false
		}
	}
	ch := s.ch
	if s.fresh {
		s.fresh = false
		in := s.in[ch*int(tpl-s.lo):][:ch*hop]
		tail := s.tail[:ch*hop]
		for f := range hop {
			w := hann[hop+f]
			for c := range ch {
				tail[ch*f+c] = w * in[ch*f+c]
			}
		}
	}
	x := s.best(tpl, lo, hi, center)
	// The rising half of the window adds to the falling half of the one
	// before, on every channel; its falling half waits for the next.
	j := ch * int(x-s.lo)
	in := s.in[j : j+ch*window]
	rise, fall := in[:ch*hop], in[ch*hop:]
	out, tail := s.out[:ch*hop], s.tail[:ch*hop]
	for f := range hop {
		w, v := hann[f], hann[hop+f]
		for c := range ch {
			i := ch*f + c
			out[i] = tail[i] + w*rise[i]
			tail[i] = v * fall[i]
		}
	}
	s.from, s.to = tpl, x+int64(hop)
	s.prev = x
	s.nominal += float64(hop) * speed
	s.outAt = 0
	// What the next window may start from, and what it continues.
	s.drop(min(x+int64(hop), int64(math.Round(s.nominal))-search))
	return true
}

// best returns the start, from lo to hi, of the window of the input most
// like the one at tpl: coarsely, by stretchStride, then frame by frame
// around the best. The likeness is their correlation over the energy's
// root of the start's window, on the channels mixed. Silence has no
// likeness: its window starts at center, where the speed puts it.
func (s *stretcher) best(tpl, lo, hi, center int64) int64 {
	window, stride := s.g.window, s.g.stride
	m := s.mono[:s.have]
	t := m[tpl-s.lo:][:window]
	var te float32
	for i := 0; i < window; i += stride {
		te += t[i] * t[i]
	}
	best := min(max(center, lo), hi)
	if te < 1e-9 {
		return best
	}
	score := float32(math.Inf(-1))
	// The energy of each start's samples, which the next start's shares
	// but for one at each end.
	j := int(lo - s.lo)
	var e float64
	for i := 0; i < window; i += stride {
		e += float64(m[j+i]) * float64(m[j+i])
	}
	for x := lo; x <= hi; x += int64(stride) {
		j := int(x - s.lo)
		c := m[j:][:window]
		var dot float32
		for i := 0; i < window; i += stride {
			dot += t[i] * c[i]
		}
		if e > 1e-12 {
			if v := dot / float32(math.Sqrt(e)); v > score {
				best, score = x, v
			}
		}
		if x+int64(stride) <= hi {
			e += float64(m[j+window])*float64(m[j+window]) - float64(m[j])*float64(m[j])
			e = max(e, 0)
		}
	}
	coarse := best
	score = float32(math.Inf(-1))
	for x := max(coarse-int64(stride)+1, lo); x <= min(coarse+int64(stride)-1, hi); x++ {
		c := m[x-s.lo:][:window]
		var dot, e float32
		for i := range window {
			dot += t[i] * c[i]
			e += c[i] * c[i]
		}
		if e > 1e-12 {
			if v := dot / float32(math.Sqrt(float64(e))); v > score {
				best, score = x, v
			}
		}
	}
	return best
}

// fill reads the ring until the input reaches frame need, and reports
// whether it did: past the end of the track, the input is silence. What
// the search compares is the mean of the channels.
func (s *stretcher) fill(r *ring, need int64) bool {
	ch := s.ch
	mix := 1 / float32(ch)
	for s.lo+int64(s.have) < need {
		at := s.have
		k := int(min(need-s.lo-int64(at), int64(s.g.frames-at)))
		if k <= 0 {
			return false
		}
		if s.end >= 0 {
			clear(s.in[ch*at : ch*(at+k)])
			clear(s.mono[at : at+k])
			s.have += k
			continue
		}
		// The ring ended if it had, with all it holds, before it was read.
		ended := r.done.Load()
		n := r.readTo(s.in[ch*at : ch*(at+k)])
		for f := at; f < at+n; f++ {
			var sum float32
			for _, v := range s.in[ch*f : ch*f+ch] {
				sum += v
			}
			s.mono[f] = mix * sum
		}
		s.have += n
		if n < k {
			if !ended {
				return false
			}
			s.end = s.lo + int64(s.have)
		}
	}
	return true
}

// drop lets go of the input before frame keep.
func (s *stretcher) drop(keep int64) {
	k := int(min(max(keep-s.lo, 0), int64(s.have)))
	if k == 0 {
		return
	}
	copy(s.in, s.in[s.ch*k:s.ch*s.have])
	copy(s.mono, s.mono[k:s.have])
	s.have -= k
	s.lo += int64(k)
}

// position returns the frame of r, from its start, that plays next.
func (s *stretcher) position(r *ring) int64 {
	if r != s.src || s.mode == bypassed {
		return r.read.Load()
	}
	p := s.lo
	if s.mode == stretching {
		// Each hop fades from the input at from to that at to.
		p = s.from + (s.to-s.from)*int64(s.outAt)/int64(s.g.hop)
	}
	// Never past the frames the ring was given.
	return min(p, r.write.Load())
}

// pending reports whether the stretcher has more of r to play than the
// ring holds.
func (s *stretcher) pending(r *ring) bool {
	if r != s.src {
		return false
	}
	switch s.mode {
	case stretching:
		return !s.done
	case unwinding:
		return s.have > 0 && (s.end < 0 || s.lo < s.end)
	}
	return false
}
