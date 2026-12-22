package usbaudio

// Unit is a unit of the AudioControl interface that audio passes through
// and that has no volume read here: a mixer, a selector, an effect,
// processing, extension or sample rate converter unit. Only what it takes
// audio from is read, to follow a stream to its outputs.
type Unit struct {
	ID int
	// Sources are the units and terminals it takes audio from, in the
	// order of its pins.
	Sources []int
}

// The subtypes of the descriptors of those units (appendix A.5 of Audio
// 1.0 and A.9 of Audio 2.0). From 0x07 on, the two versions differ.
const (
	acMixerUnit          = 0x04
	acSelectorUnit       = 0x05
	acV1ProcessingUnit   = 0x07
	acV1ExtensionUnit    = 0x08
	acV2EffectUnit       = 0x07
	acV2ProcessingUnit   = 0x08
	acV2ExtensionUnit    = 0x09
	acV2SampleRateChange = 0x0D
)

// readUnit reads the unit of the descriptor d, of version v: false for
// one that isn't a unit listed above, or that ends before its sources do.
func readUnit(v Version, d []byte) (Unit, bool) {
	if len(d) < 5 {
		return Unit{}, false
	}
	// pins is where the number of its sources is, which follow it; one
	// is where its only source is.
	pins, one := 0, 0
	switch t := d[2]; {
	case t == acMixerUnit, t == acSelectorUnit:
		pins = 4
	case v == V1 && (t == acV1ProcessingUnit || t == acV1ExtensionUnit),
		v == V2 && (t == acV2ProcessingUnit || t == acV2ExtensionUnit):
		pins = 6
	case v == V2 && t == acV2EffectUnit:
		one = 6
	case v == V2 && t == acV2SampleRateChange:
		one = 4
	default:
		return Unit{}, false
	}
	u := Unit{ID: int(d[3])}
	if one > 0 {
		if len(d) <= one {
			return Unit{}, false
		}
		u.Sources = []int{int(d[one])}
		return u, true
	}
	if len(d) <= pins || len(d) < pins+1+int(d[pins]) {
		return Unit{}, false
	}
	u.Sources = make([]int, d[pins])
	for i := range u.Sources {
		u.Sources[i] = int(d[pins+1+i])
	}
	return u, true
}
