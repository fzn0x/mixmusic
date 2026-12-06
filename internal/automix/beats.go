package automix

import (
	"math"
	"slices"
	"time"
)

const (
	// MinTempo and MaxTempo are the tempos measured, in beats a minute.
	MinTempo = 40
	MaxTempo = 220
	// minBeats is the fewest beats a grid has.
	minBeats = 8
	// tightness is how much the beat tracker holds to the tempo, against
	// the onsets that would draw it off: the onsets count in their
	// standard deviations.
	tightness = 100
	// onsetLag is how late the onsets' frames tell a beat: the energies
	// rise over their smoothing, which the frames' times take away.
	onsetLag = 6 * time.Millisecond
	// near is how many frames either side of a beat its onset is looked
	// for in.
	near = 2
	// minGridSpan is the shortest stretch beats are looked for in.
	minGridSpan = 4 * time.Second
)

// Grid is the beats of a stretch of a song: Beats of them, from First, a
// Period apart, the downbeats every fourth from the Downbeat-th. The beats
// of a song that holds its tempo, as most do, fall within some
// milliseconds of them.
type Grid struct {
	First  time.Duration `json:"first"`
	Period time.Duration `json:"period"`
	Beats  int           `json:"beats"`
	// Confidence is how clear the beats are, from 0, none, to 1, as a
	// click track's.
	Confidence float64 `json:"confidence"`
	// Downbeat is which of the first four beats starts a bar, and
	// DownbeatConfidence how clear that is, from 0 to 1.
	Downbeat           int     `json:"downbeat"`
	DownbeatConfidence float64 `json:"downbeatConfidence"`
}

// Tempo returns the tempo of the grid in beats a minute: 0 for none.
func (g Grid) Tempo() float64 {
	if g.Period <= 0 {
		return 0
	}
	return float64(time.Minute) / float64(g.Period)
}

// Beat returns the time of the beat k of the grid, from its first: before
// it, or past its last, as its period has them.
func (g Grid) Beat(k int) time.Duration { return g.First + time.Duration(k)*g.Period }

// Last returns the time of the grid's last beat.
func (g Grid) Last() time.Duration { return g.Beat(g.Beats - 1) }

// Ok reports whether the grid has beats.
func (g Grid) Ok() bool { return g.Beats >= minBeats && g.Period > 0 }

// IsDownbeat reports whether beat k of the grid starts a bar.
func (g Grid) IsDownbeat(k int) bool { return ((k-g.Downbeat)%4+4)%4 == 0 }

// frameAt returns the frame of the onsets at time t.
func (m *Meter) frameAt(t time.Duration) int {
	f := int((t - m.from + onsetLag) / hop)
	return min(max(f-1, 0), len(m.onsets))
}

// frameTime returns the time of the onsets' frame f, which may be between
// two.
func (m *Meter) frameTime(f float64) time.Duration {
	return m.from + time.Duration((f+1)*float64(hop)) - onsetLag
}

// grid finds the beats of the onsets from frame lo to frame hi.
func (m *Meter) grid(lo, hi int) Grid {
	if hi-lo < int(minGridSpan/hop) {
		return Grid{}
	}
	o := make([]float64, hi-lo)
	low := make([]float64, hi-lo)
	for i := range o {
		o[i], low[i] = float64(m.onsets[lo+i]), float64(m.lows[lo+i])
	}
	period, ac := tempo(o)
	if period == 0 {
		return Grid{}
	}
	beats := trackBeats(o, period)
	first, step, rms, ok := fitGrid(o, beats, period)
	if !ok {
		return Grid{}
	}
	g := Grid{
		First:  m.frameTime(float64(lo) + first),
		Period: time.Duration(step * float64(hop)),
	}
	// The grid runs from its first beat to its last within the stretch.
	n := int((float64(len(o)-1) - first) / step)
	g.Beats = n + 1
	if g.Beats < minBeats {
		return Grid{}
	}
	at := make([]float64, g.Beats)    // the onset at each beat
	atLow := make([]float64, g.Beats) // and the low band's
	var sumAt float64
	for k := range at {
		f := int(math.Round(first + float64(k)*step))
		for j := max(0, f-near); j <= min(len(o)-1, f+near); j++ {
			at[k] = max(at[k], o[j])
			atLow[k] = max(atLow[k], low[j])
		}
		sumAt += at[k]
	}
	var sumAll float64
	for _, v := range o {
		sumAll += v
	}
	// Clear beats stand out of the onsets between them: twice the mean
	// counts half, three times all of it. They keep time, too.
	salience := 0.0
	if sumAll > 0 {
		salience = clamp((sumAt/float64(g.Beats)/(sumAll/float64(len(o)))-1)/2, 0, 1)
	}
	jitter := rms * hop.Seconds() / 0.020
	g.Confidence = salience * math.Exp(-jitter*jitter) * clamp(ac*4, 0, 1)
	g.Downbeat, g.DownbeatConfidence = downbeats(at, atLow)
	return g
}

// tempo returns the period of the beats of onsets o, in frames, by the
// autocorrelation of the onsets: the lag whose multiples repeat them most,
// from MaxTempo to MinTempo, held to tempos near 120 beats a minute when
// two are as likely, and halved while the half repeats them as much, so
// that neither half nor double the tempo is taken for it. It returns too
// how much they repeat at that lag, from 0 to 1, and a period of 0 when
// they don't.
func tempo(o []float64) (float64, float64) {
	n := len(o)
	var mean float64
	for _, v := range o {
		mean += v
	}
	mean /= float64(n)
	x := make([]float64, n)
	for i, v := range o {
		x[i] = v - mean
	}
	fps := 1 / hop.Seconds()
	lo := int(math.Floor(60 * fps / MaxTempo))
	hi := int(math.Ceil(60 * fps / MinTempo))
	span := min(4*hi, n-1)
	if span < 2*lo {
		return 0, 0
	}
	ac := make([]float64, span+1)
	for l := range ac {
		var s float64
		for i := 0; i+l < n; i++ {
			s += x[i] * x[i+l]
		}
		ac[l] = s / float64(n-l)
	}
	if ac[0] <= 0 {
		return 0, 0
	}
	for l := range ac {
		ac[l] /= ac[0]
	}
	best, bestScore := 0, math.Inf(-1)
	for l := lo; l <= min(hi, span); l++ {
		var s float64
		for k := 1; k <= 4 && k*l <= span; k++ {
			s += ac[k*l] / float64(k)
		}
		bpm := 60 * fps / float64(l)
		octaves := math.Log2(bpm / 120)
		s *= math.Exp(-0.5 * octaves * octaves)
		if s > bestScore {
			best, bestScore = l, s
		}
	}
	if best == 0 || ac[best] <= 0 {
		return 0, 0
	}
	// Half the period, when it repeats the onsets as much, is the beat:
	// the lag found was two of them.
	for best/2 >= lo {
		half := best / 2
		h := max(ac[half], ac[min(half+1, span)])
		if h < 0.9*ac[best] {
			break
		}
		if ac[half+1] > ac[half] {
			half++
		}
		best = half
	}
	// Between the frames, by the parabola through the peak.
	p := float64(best)
	if best > 1 && best < span {
		a, b, c := ac[best-1], ac[best], ac[best+1]
		if d := a - 2*b + c; d < 0 {
			p += clamp(0.5*(a-c)/d, -0.5, 0.5)
		}
	}
	return p, ac[best]
}

// trackBeats returns the frames of the beats of onsets o, a period apart
// or near it, by dynamic programming: the beats whose onsets, less how far
// their spacing strays from the period, add up to the most.
func trackBeats(o []float64, period float64) []int {
	n := len(o)
	var mean, sq float64
	for _, v := range o {
		mean += v
		sq += v * v
	}
	mean /= float64(n)
	std := math.Sqrt(max(sq/float64(n)-mean*mean, 1e-12))
	lo, hi := max(1, int(math.Round(period/2))), int(math.Round(2*period))
	penalty := make([]float64, hi+1)
	for d := lo; d <= hi; d++ {
		l := math.Log(float64(d) / period)
		penalty[d] = tightness * l * l
	}
	score := make([]float64, n)
	back := make([]int, n)
	for t := range n {
		best, from := math.Inf(-1), -1
		for d := lo; d <= hi && d <= t; d++ {
			if v := score[t-d] - penalty[d]; v > best {
				best, from = v, t-d
			}
		}
		score[t] = o[t] / std
		back[t] = -1
		if from >= 0 && best > 0 {
			score[t] += best
			back[t] = from
		}
	}
	// The last beat: the last peak of the score that stands as high as
	// half the peaks' median.
	var peaks []float64
	for t := 1; t < n-1; t++ {
		if score[t] > score[t-1] && score[t] >= score[t+1] {
			peaks = append(peaks, score[t])
		}
	}
	if len(peaks) == 0 {
		return nil
	}
	slices.Sort(peaks)
	floor := peaks[len(peaks)/2] / 2
	last := -1
	for t := n - 2; t >= 1; t-- {
		if score[t] > score[t-1] && score[t] >= score[t+1] && score[t] >= floor {
			last = t
			break
		}
	}
	var beats []int
	for t := last; t >= 0; t = back[t] {
		beats = append(beats, t)
	}
	slices.Reverse(beats)
	return beats
}

// fitGrid fits a grid to the beats of onsets o, each moved to its onset's
// peak between the frames: the frame of its first beat and the frames
// between two, by least squares, past the beats too far off it, and how
// far off it the beats are, in frames.
func fitGrid(o []float64, beats []int, period float64) (first, step, rms float64, ok bool) {
	if len(beats) < minBeats {
		return 0, 0, 0, false
	}
	at := make([]float64, len(beats))
	for i, b := range beats {
		at[i] = peakNear(o, b)
	}
	keep := make([]bool, len(at))
	for i := range keep {
		keep[i] = true
	}
	first, step = at[0], period
	for range 3 {
		var sk, st, skk, skt, count float64
		for i, t := range at {
			if !keep[i] {
				continue
			}
			k := math.Round((t - first) / step)
			sk += k
			st += t
			skk += k * k
			skt += k * t
			count++
		}
		den := count*skk - sk*sk
		if count < minBeats || den == 0 {
			return 0, 0, 0, false
		}
		step = (count*skt - sk*st) / den
		first = (st - step*sk) / count
		var sum float64
		count = 0
		for i, t := range at {
			r := t - (first + math.Round((t-first)/step)*step)
			keep[i] = math.Abs(r) <= step/4
			if keep[i] {
				sum += r * r
				count++
			}
		}
		if count < minBeats {
			return 0, 0, 0, false
		}
		rms = math.Sqrt(sum / count)
	}
	// The first beat of the grid is the earliest within the onsets.
	for first-step >= -0.5 {
		first -= step
	}
	for first < -0.5 {
		first += step
	}
	return first, step, rms, step > 0
}

// peakNear returns where the onset near frame f peaks, between the frames.
func peakNear(o []float64, f int) float64 {
	best := f
	for j := max(0, f-near); j <= min(len(o)-1, f+near); j++ {
		if o[j] > o[best] {
			best = j
		}
	}
	if best <= 0 || best >= len(o)-1 {
		return float64(best)
	}
	a, b, c := o[best-1], o[best], o[best+1]
	d := a - 2*b + c
	if d >= 0 {
		return float64(best)
	}
	return float64(best) + clamp(0.5*(a-c)/d, -0.5, 0.5)
}

// downbeats returns which of the first four beats is a downbeat, as the
// one of the four whose beats' onsets, the low band's above all, as kicks
// make them, are the strongest, and how clearly it is.
func downbeats(at, atLow []float64) (int, float64) {
	var sum [4]float64
	var count [4]int
	for k := range at {
		sum[k%4] += atLow[k] + 0.5*at[k]
		count[k%4]++
	}
	var mean [4]float64
	best := 0
	for j := range mean {
		if count[j] > 0 {
			mean[j] = sum[j] / float64(count[j])
		}
		if mean[j] > mean[best] {
			best = j
		}
	}
	second := 0.0
	for j, v := range mean {
		if j != best {
			second = max(second, v)
		}
	}
	if mean[best] <= 0 {
		return 0, 0
	}
	return best, clamp(2*(mean[best]-second)/mean[best], 0, 1)
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

func pow10(x float64) float64 { return math.Pow(10, x) }
