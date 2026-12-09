package settings

import "testing"

// TestLighterOnBattery has the effects ease off on battery in new installs
// and in the settings of earlier versions, which don't have the key, until
// the user turns it off (#675).
func TestLighterOnBattery(t *testing.T) {
	for file, want := range map[string]bool{`{}`: true, `{"wavyProgress":true}`: true, `{"lighterOnBattery":false}`: false, `{"lighterOnBattery":true}`: true} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if s.Clean().LighterOnBattery != want {
			t.Errorf("%s eases effects off on battery %v, not %v", file, s.Clean().LighterOnBattery, want)
		}
	}
	if !Default().LighterOnBattery {
		t.Error("a new install keeps its effects on battery")
	}
}
