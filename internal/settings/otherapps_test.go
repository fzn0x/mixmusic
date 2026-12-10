package settings

import (
	"encoding/json"
	"testing"
)

// TestOtherAppsAtFirst reacts to nothing, and pauses when it is turned on.
func TestOtherAppsAtFirst(t *testing.T) {
	s := Default()
	if s.OtherApps.Pause || s.OtherApps.Resume || s.OtherApps.Action != OtherAppsPause || s.ReactsToOtherApps() {
		t.Errorf("a new install: %+v", s.OtherApps)
	}
	s.OtherApps.Pause = true
	if s.ReactsToOtherApps() != OtherAppsSupported {
		t.Errorf("reacts %v, where the system can tell %v", s.ReactsToOtherApps(), OtherAppsSupported)
	}
}

// TestOtherAppsClean keeps one of the two actions, and plays again only
// while pausing is on.
func TestOtherAppsClean(t *testing.T) {
	for _, c := range []struct{ in, want OtherApps }{
		{OtherApps{Pause: true, Resume: true, Action: OtherAppsLower}, OtherApps{Pause: true, Resume: true, Action: OtherAppsLower}},
		{OtherApps{Pause: true, Action: "duck"}, OtherApps{Pause: true, Action: OtherAppsPause}},
		{OtherApps{Resume: true, Action: OtherAppsLower}, OtherApps{Action: OtherAppsLower}},
		{OtherApps{}, OtherApps{Action: OtherAppsPause}},
	} {
		if got := c.in.clean(); got != c.want {
			t.Errorf("%+v cleans to %+v, want %+v", c.in, got, c.want)
		}
	}
	var s Settings
	if err := json.Unmarshal([]byte(`{"otherApps":{"resume":true,"action":"mute"}}`), &s); err != nil {
		t.Fatal(err)
	}
	if got := s.Clean().OtherApps; got.Resume || got.Action != OtherAppsPause {
		t.Errorf("settings.json cleans to %+v", got)
	}
}
