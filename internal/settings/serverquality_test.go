package settings

import "testing"

// TestServerQuality keeps the qualities of the music server it offers, and
// streams the files as the server keeps them in place of another (#641).
func TestServerQuality(t *testing.T) {
	for in, want := range map[int]int{0: 0, 320: 320, 192: 192, 128: 128, 256: 0, -1: 0} {
		s := Default()
		s.ServerQuality = in
		if got := s.Clean().ServerQuality; got != want {
			t.Errorf("Clean of %d = %d, want %d", in, got, want)
		}
	}
	if Default().ServerQuality != 0 {
		t.Error("a new install streams a transcode")
	}
}

// TestQualitiesOnMetered has music videos and the music server take a quality
// of their own over a metered connection, once one is chosen, and the other
// connections' until then, and in place of one MixMusic doesn't offer (#1620).
func TestQualitiesOnMetered(t *testing.T) {
	for _, c := range []struct {
		file                  string
		video, videoMetered   int
		chosen                bool
		server, serverMetered int
	}{
		{`{}`, 0, 0, false, 0, 0},
		{`{"musicVideoQuality":1080,"serverQuality":320}`, 1080, 1080, false, 320, 320},
		{`{"musicVideoQuality":1080,"musicVideoQualityOnMetered":480,"serverQualityOnMetered":128}`, 1080, 480, true, 0, 128},
		{`{"musicVideoQualityOnMetered":144,"serverQuality":128,"serverQualityOnMetered":320}`, 0, 144, true, 128, 320},
		{`{"musicVideoQuality":720,"musicVideoQualityOnMetered":500,"serverQuality":192,"serverQualityOnMetered":256}`, 720, 720, false, 192, 192},
	} {
		s, err := Decode([]byte(c.file))
		if err != nil {
			t.Fatal(err)
		}
		video, chosen := s.MusicVideoQualityIn(false)
		if server := s.ServerQualityIn(false); video != c.video || chosen || server != c.server {
			t.Errorf("%s: video at %d (chosen %v), server at %d", c.file, video, chosen, server)
		}
		video, chosen = s.MusicVideoQualityIn(true)
		if server := s.ServerQualityIn(true); video != c.videoMetered || chosen != c.chosen || server != c.serverMetered {
			t.Errorf("%s over a metered connection: video at %d (chosen %v), server at %d", c.file, video, chosen, server)
		}
	}
}
