package automix

import "math"

// Key is a key of a song, one of 24: 1 to 12 are C major to B major, a
// semitone apart, and 13 to 24 C minor to B minor. 0 is none, as of a
// song whose key wasn't measured.
type Key int8

// MinKeyConfidence is the confidence from which a key counts.
const MinKeyConfidence = 0.25

// Tonic returns the key's tonic, from 0 for C to 11 for B.
func (k Key) Tonic() int { return (int(k) - 1) % 12 }

// Minor reports whether the key is minor.
func (k Key) Minor() bool { return k > 12 }

// camelot returns the key's place on the circle of fifths, from 0 to 11,
// as relative keys share it: C major and A minor are both 7.
func (k Key) camelot() int {
	t := k.Tonic()
	if k.Minor() {
		t = (t + 3) % 12 // its relative major
	}
	return (7*t + 7) % 12
}

// Clashes reports whether k and o clash, blended: neither is the other,
// its relative, or a fifth from it in the same mode. Keys not known clash
// with none.
func (k Key) Clashes(o Key) bool {
	if k == 0 || o == 0 || k == o {
		return false
	}
	a, b := k.camelot(), o.camelot()
	if a == b {
		return false // its relative key
	}
	if k.Minor() != o.Minor() {
		return true
	}
	d := (a - b + 12) % 12
	return d != 1 && d != 11
}

// The key profiles of Krumhansl and Kessler: how well each pitch class,
// from the tonic up, fits a major and a minor key.
var (
	majorProfile = [12]float64{6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88}
	minorProfile = [12]float64{6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17}
)

// keyOf returns the key of pitch classes chroma, from C, as the profile
// they correlate with most, and how clearly: the correlation, less the
// next best's, of a margin of keyMargin or more counting whole.
func keyOf(chroma [12]float64) (Key, float64) {
	var total float64
	for _, v := range chroma {
		total += v
	}
	if total <= 0 {
		return 0, 0
	}
	best, second := math.Inf(-1), math.Inf(-1)
	var key Key
	for tonic := range 12 {
		for minor, profile := range [2][12]float64{majorProfile, minorProfile} {
			var rotated [12]float64
			for i := range rotated {
				rotated[(tonic+i)%12] = profile[i]
			}
			r := correlation(chroma, rotated)
			switch {
			case r > best:
				second, best = best, r
				key = Key(1 + tonic + 12*minor)
			case r > second:
				second = r
			}
		}
	}
	if best <= 0 {
		return 0, 0
	}
	return key, clamp(best, 0, 1) * clamp((best-second)/keyMargin, 0, 1)
}

// keyMargin is how far ahead of the next key the best key's correlation
// is for it to be clear.
const keyMargin = 0.1

// correlation returns Pearson's correlation of a and b.
func correlation(a, b [12]float64) float64 {
	var ma, mb float64
	for i := range a {
		ma += a[i]
		mb += b[i]
	}
	ma /= 12
	mb /= 12
	var ab, aa, bb float64
	for i := range a {
		x, y := a[i]-ma, b[i]-mb
		ab += x * y
		aa += x * x
		bb += y * y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return ab / math.Sqrt(aa*bb)
}

// Shifted returns the key k moves to as its pitch moves by semitones, up
// when above 0, in the same mode: none for none.
func (k Key) Shifted(semitones int) Key {
	if k == 0 {
		return 0
	}
	tonic := ((k.Tonic()+semitones)%12 + 12) % 12
	if k.Minor() {
		return Key(13 + tonic)
	}
	return Key(1 + tonic)
}

// keyShift returns how many semitones the key out of the song ending
// moves by, 1 or 2 either way, for it not to clash with next, the next
// song's: the fewest, to the next one's key or its relative before a
// fifth from it, toward the next one's tonic when both ways are as near.
// 0 when no shift of 2 semitones or fewer does.
func keyShift(out, next Key) int {
	if !out.Clashes(next) {
		return 0
	}
	// up is whether the next one's tonic is nearer up from out's than down.
	up := (next.Tonic()-out.Tonic()+12)%12 <= 6
	best, bestScore := 0, math.Inf(1)
	for _, s := range []int{1, -1, 2, -2} {
		k := out.Shifted(s)
		if k.Clashes(next) {
			continue
		}
		score := float64(10 * max(s, -s))
		if k.camelot() != next.camelot() {
			score += 2 // a fifth from it
		}
		if (s > 0) != up {
			score++
		}
		if score < bestScore {
			best, bestScore = s, score
		}
	}
	return best
}
