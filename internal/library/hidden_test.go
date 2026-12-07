package library

import (
	"testing"
	"time"
)

// TestPositionHidden takes an episode out of Keep listening, keeping
// where it was left as it plays on, and brings it back (#647); an episode
// not left partway can't be taken out.
func TestPositionHidden(t *testing.T) {
	p, path := openPositions(t)
	ep, other := episode("yt:e1"), episode("yt:e2")
	p.Keep(ep, 20*time.Minute, time.Hour)
	p.Keep(other, 10*time.Minute, time.Hour)
	if got := p.InProgress(0); len(got) != 2 {
		t.Fatalf("in progress: %d", len(got))
	}
	p.SetHidden(ep.ID, true)
	if got := p.InProgress(0); len(got) != 1 || got[0].Track.ID != other.ID {
		t.Errorf("taken out, Keep listening holds %+v", got)
	}
	if got := p.ResumeAt(ep); got != 20*time.Minute-5*time.Second {
		t.Errorf("taken out, it resumes at %v", got)
	}
	// It plays on, out of the list.
	p.Keep(ep, 25*time.Minute, time.Hour)
	if pos, _ := p.Get(ep.ID); !pos.Hidden || pos.PositionMs != 25*60000 {
		t.Errorf("played on: %+v", pos)
	}
	if err := p.Flush(); err != nil {
		t.Fatal(err)
	}
	again, err := OpenPositions(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.InProgress(0); len(got) != 1 {
		t.Errorf("read again, Keep listening holds %d", len(got))
	}
	p.SetHidden(ep.ID, false)
	if got := p.InProgress(0); len(got) != 2 {
		t.Errorf("brought back, Keep listening holds %d", len(got))
	}
	p.SetHidden("yt:none", true)
	if _, ok := p.Get("yt:none"); ok {
		t.Error("an episode never played was kept")
	}
}
