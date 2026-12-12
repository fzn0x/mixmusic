package loudness

import "math"

// interpolator is the FIR filter of order 48 and four phases that ITU-R
// BS.1770-4's Annex 2 gives for true peaks: each phase works out a point
// between two samples from the twelve samples about it, so that the four
// make the audio at four times its rate. Floating point needs none of the
// 12.04 dB of headroom the Annex takes for integers.
var interpolator = [4][12]float64{
	{0.0017089843750, 0.0109863281250, -0.0196533203125, 0.0332031250000, -0.0594482421875, 0.1373291015625,
		0.9721679687500, -0.1022949218750, 0.0476074218750, -0.0266113281250, 0.0148925781250, -0.0083007812500},
	{-0.0291748046875, 0.0292968750000, -0.0517578125000, 0.0891113281250, -0.1665039062500, 0.4650878906250,
		0.7797851562500, -0.2003173828125, 0.1015625000000, -0.0582275390625, 0.0330810546875, -0.0189208984375},
	{-0.0189208984375, 0.0330810546875, -0.0582275390625, 0.1015625000000, -0.2003173828125, 0.7797851562500,
		0.4650878906250, -0.1665039062500, 0.0891113281250, -0.0517578125000, 0.0292968750000, -0.0291748046875},
	{-0.0083007812500, 0.0148925781250, -0.0266113281250, 0.0476074218750, -0.1022949218750, 0.9721679687500,
		0.1373291015625, -0.0594482421875, 0.0332031250000, -0.0196533203125, 0.0109863281250, 0.0017089843750},
}

// truePeak follows the true peak of a channel: the highest of its samples,
// whatever their place, and of the points the interpolator works out
// between them. Taking the samples' too, a peak never reads below the
// samples', as the interpolator, which passes no sample as it is, would
// for some.
type truePeak struct {
	// last holds the channel's last 12 samples twice over, the newest at
	// at and at at+12, so that the 12 from at+1 are in order.
	last [24]float64
	at   int
	max  float64
}

func (p *truePeak) add(x float64) {
	p.at = (p.at + 1) % 12
	p.last[p.at], p.last[p.at+12] = x, x
	h := p.last[p.at+1 : p.at+13] // oldest to newest
	m := math.Abs(x)
	for i := range interpolator {
		c := &interpolator[i]
		var y float64
		for j := range c {
			y += c[j] * h[j]
		}
		m = max(m, math.Abs(y))
	}
	p.max = max(p.max, m)
}
