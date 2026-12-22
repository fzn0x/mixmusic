package usbaudio

import "slices"

// AltFor returns the lowest alt setting of s that plays samples of
// format f, of channels, at rate: one whose endpoint is an isochronous
// OUT endpoint for data, of a bInterval from 1 to 16; that has rate,
// among its own rates on V1 and among clock's on V2, as ParseRanges reads
// its RANGE; and whose packets hold the frames of rate at speed. It finds
// none at a speed other than FullSpeed and HighSpeed: SuperSpeed's packets
// are told by a companion descriptor not read here.
//
// An asynchronous one without a feedback endpoint is the last choice,
// taken where no other plays: nothing tells the host the DAC's own rate,
// so it plays at the nominal rate, as on Linux, and may click now and then
// as the two drift apart. One of implicit feedback is never taken: its
// rate is told, by packets not read here yet.
//
// It is the rule of one format at one rate: internal/audio/output's
// choose tries them in its own order, rate first, as it does for a
// computer's device.
func (s Stream) AltFor(f Sample, channels, rate int, clock []Range, speed Speed) (Alt, bool) {
	if speed != FullSpeed && speed != HighSpeed {
		return Alt{}, false
	}
	var last Alt
	found := false
	for _, a := range s.Alts {
		if a.Sample() != f || a.Channels != channels || !a.plays() || !a.holds(rate, speed) {
			continue
		}
		rates := a.Rates
		if s.Version == V2 {
			rates = clock
		}
		if !slices.ContainsFunc(rates, func(r Range) bool { return r.Takes(rate) }) {
			continue
		}
		if !a.unfed() {
			return a, true
		}
		if !found {
			last, found = a, true
		}
	}
	return last, found
}

// plays reports whether a's endpoint plays to the device: an isochronous
// OUT endpoint for data, not of implicit feedback, of a bInterval from 1
// to 16. Linux replaces one outside them with its own
// default, so the host would send at a period other than the one Packets
// paces for.
func (a Alt) plays() bool {
	e := a.Endpoint
	return e.Isochronous() && !e.In() && e.Usage() == Data && !a.Implicit && e.Interval >= 1 && e.Interval <= 16
}

// holds reports whether a packet of a holds the frames of rate at speed:
// as many as each packet period has, rounded up.
func (a Alt) holds(rate int, speed Speed) bool {
	if rate <= 0 {
		return false
	}
	per := int64(speed.Frames())
	need := (int64(rate)*int64(a.Endpoint.Period()) + per - 1) / per
	return need <= int64(a.Frames(speed))
}
