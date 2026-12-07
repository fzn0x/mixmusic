package settings

import "testing"

// TestIdentifyDefaults: a new install keeps a history and plays nothing
// it names, hearing this computer; a source it doesn't know is this
// computer's, and the microphone stays the microphone.
func TestIdentifyDefaults(t *testing.T) {
	d := Default()
	if got := d.Identify; got.Play || !got.History || got.Source != IdentifyComputer {
		t.Errorf("defaults %+v", got)
	}
	s := d
	s.Identify.Source = "radio"
	if got := s.Clean().Identify.Source; got != IdentifyComputer {
		t.Errorf("an unknown source cleaned to %q", got)
	}
	s.Identify.Source = IdentifyFile
	if got := s.Clean().Identify.Source; got != IdentifyFile {
		t.Errorf("the file source cleaned to %q", got)
	}
	s.Identify.Source = IdentifyMicrophone
	if got := s.Clean().Identify.Source; got != IdentifyMicrophone {
		t.Errorf("the microphone cleaned to %q", got)
	}
}
