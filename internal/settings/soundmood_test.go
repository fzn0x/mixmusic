package settings

import (
	"encoding/json"
	"math"
	"testing"
)

// TestSoundMood starts Off, turning 8D every 8 seconds from left to right;
// keeps the moods there are, and Off for another; and brings 8D's period
// to its steps and its range.
func TestSoundMood(t *testing.T) {
	if got := Default().SoundMood; got != (SoundMood{Mood: MoodOff, Period: 8, Direction: LeftToRight}) {
		t.Errorf("a new install's sound mood is %+v", got)
	}
	for file, want := range map[string]SoundMood{
		`{}`:                              {MoodOff, 8, LeftToRight},
		`{"soundMood":{"mood":"slowed"}}`: {MoodSlowed, 8, LeftToRight},
		`{"soundMood":{"mood":"lofi","period":2}}`:                              {MoodOff, 3, LeftToRight},
		`{"soundMood":{"mood":"8d","period":12.3,"direction":"right-to-left"}}`: {Mood8D, 12.5, RightToLeft},
		`{"soundMood":{"mood":"nightcore","period":99,"direction":"up"}}`:       {MoodNightcore, 30, LeftToRight},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(file), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().SoundMood; got != want {
			t.Errorf("%s: %+v, want %+v", file, got, want)
		}
	}
	for _, c := range []struct{ in, want float64 }{{8, 8}, {3.2, 3}, {3.3, 3.5}, {0, 8}, {math.NaN(), 8}, {-1, 8}} {
		if got := CleanEightDPeriod(c.in); got != c.want {
			t.Errorf("a period of %v reads as %v, want %v", c.in, got, c.want)
		}
	}
	if MoodOff.On() || Mood("").On() || !MoodSlowed.On() {
		t.Error("On tells the moods wrong")
	}
}
