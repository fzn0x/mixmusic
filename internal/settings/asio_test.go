package settings

import "testing"

// TestASIOOutputs keeps an ASIO driver's pair of outputs, from an even
// first one, and none for other devices or a pair past any driver's
// (#928).
func TestASIOOutputs(t *testing.T) {
	const driver = "asio:{232685C6-6548-49D8-846D-4141A3EF7560}"
	for _, c := range []struct {
		in   OutputDevice
		want int
	}{
		{OutputDevice{ID: driver, Name: "ASIO4ALL v2"}, 0},
		{OutputDevice{ID: driver, FirstOutput: 2}, 2},
		{OutputDevice{ID: driver, FirstOutput: maxFirstOutput}, maxFirstOutput},
		{OutputDevice{ID: driver, FirstOutput: 3}, 0},
		{OutputDevice{ID: driver, FirstOutput: -2}, 0},
		{OutputDevice{ID: driver, FirstOutput: maxFirstOutput + 2}, 0},
		{OutputDevice{ID: "{0.0.0.00000000}.{dac}", FirstOutput: 2}, 0},
		{OutputDevice{ID: " ", FirstOutput: 2}, 0},
	} {
		if got := c.in.clean().FirstOutput; got != c.want {
			t.Errorf("%+v: first output %d, want %d", c.in, got, c.want)
		}
	}
}

// TestPlaysExclusiveASIO plays an ASIO driver chosen to its device alone,
// with Exclusive mode's switch off, in a build that plays through ASIO
// drivers; other devices only with the switch on.
func TestPlaysExclusiveASIO(t *testing.T) {
	s := Default()
	s.OutputDevice = OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2"}
	if !s.OutputDevice.IsASIO() {
		t.Fatal("an ASIO driver's ID isn't an ASIO driver's")
	}
	if got, want := s.PlaysExclusive(), ExclusiveModes && ASIODrivers; got != want {
		t.Errorf("on an ASIO driver, plays exclusively %v, want %v", got, want)
	}
	s.OutputDevice = OutputDevice{ID: "{0.0.0.00000000}.{dac}", Name: "USB DAC"}
	if s.OutputDevice.IsASIO() || s.PlaysExclusive() {
		t.Error("a device plays exclusively with the switch off")
	}
}
