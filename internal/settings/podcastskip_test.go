package settings

import (
	"encoding/json"
	"testing"
)

// TestPodcastSkip skips 15 seconds back and 30 ahead in a new install and
// in settings from before the skips, keeps the choices offered, and puts
// those of a new install in place of others (#647).
func TestPodcastSkip(t *testing.T) {
	if d := Default(); d.PodcastSkip != (PodcastSkip{Back: 15, Forward: 30}) {
		t.Errorf("a new install skips %+v", d.PodcastSkip)
	}
	for _, c := range []struct {
		file          string
		back, forward int
	}{
		{`{}`, 15, 30},
		{`{"podcastSkip":{"back":5,"forward":60}}`, 5, 60},
		{`{"podcastSkip":{"back":10}}`, 10, 30},
		{`{"podcastSkip":{"back":7,"forward":-30}}`, 15, 30},
		{`{"podcastSkip":{"back":0,"forward":120}}`, 15, 30},
	} {
		s := Default()
		if err := json.Unmarshal([]byte(c.file), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().PodcastSkip; got.Back != c.back || got.Forward != c.forward {
			t.Errorf("%s: skips %+v, want back %d and forward %d", c.file, got, c.back, c.forward)
		}
	}
	if d := Default(); !d.NewEpisodeNotices || d.HidePlayedEpisodes {
		t.Errorf("a new install tells of new episodes: %v, and hides those played: %v", d.NewEpisodeNotices, d.HidePlayedEpisodes)
	}
}
