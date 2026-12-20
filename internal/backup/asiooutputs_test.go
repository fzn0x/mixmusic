package backup

import (
	"testing"

	"github.com/fzn0x/mixmusic/internal/settings"
)

// TestKeepLocalASIOOutputs restores settings whose ASIO driver, and its
// pair of outputs, differ from this computer's (#928): this computer's
// stay, as its output device does, since a driver and its outputs belong
// to the computer it's installed on.
func TestKeepLocalASIOOutputs(t *testing.T) {
	there, here := settings.Default(), settings.Default()
	there.OutputDevice = settings.OutputDevice{ID: "asio:{232685C6-6548-49D8-846D-4141A3EF7560}", Name: "ASIO4ALL v2", FirstOutput: 2}
	here.OutputDevice = settings.OutputDevice{ID: "asio:{0B0E0C3A-7F2B-4D4A-9C9E-3D5A1B2C4E6F}", Name: "Interface", FirstOutput: 4}
	if got := KeepLocal(there, here).OutputDevice; got != here.OutputDevice {
		t.Errorf("restored %+v, want this computer's %+v", got, here.OutputDevice)
	}
}
