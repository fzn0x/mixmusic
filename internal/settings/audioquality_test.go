package settings

import (
	"encoding/json"
	"testing"
)

// TestStreamsIn takes Streaming's quality on any connection, and, over a
// metered one, the one chosen for it, when there is one (#1604).
func TestStreamsIn(t *testing.T) {
	for _, c := range []struct {
		streaming, onMetered Quality
		free, metered        Quality
	}{
		{QualityBest, "", QualityBest, QualityBest},
		{QualitySaver, "", QualitySaver, QualitySaver},
		{QualityBest, QualitySaver, QualityBest, QualitySaver},
		{QualityBest, QualityNormal, QualityBest, QualityNormal},
		{QualitySaver, QualityBest, QualitySaver, QualityBest},
		{QualityNormal, "", QualityNormal, QualityNormal},
		// Ones it doesn't know, as of a later MixMusic.
		{"lossless", "lossless", QualityBest, QualityBest},
	} {
		s := Default()
		s.Quality = c.streaming
		s.SetOnMetered(c.onMetered)
		s = s.Clean()
		if free, metered := s.StreamsIn(false), s.StreamsIn(true); free != c.free || metered != c.metered {
			t.Errorf("%q, on metered %q: streams in %q and %q, want %q and %q", c.streaming, c.onMetered, free, metered, c.free, c.metered)
		}
	}
}

// TestStreamFormat keeps the format chosen, Automatic at first and for one it
// doesn't know (#1622).
func TestStreamFormat(t *testing.T) {
	for file, want := range map[string]Format{
		`{}`:                       FormatAuto,
		`{"streamFormat": ""}`:     FormatAuto,
		`{"streamFormat": "aac"}`:  FormatAAC,
		`{"streamFormat": "flac"}`: FormatAuto,
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Clean().StreamFormat; got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
}

// TestQualityOfOlderFiles reads the settings of a MixMusic of before the
// quality over a metered connection, and writes them so that one reads
// data saver there still.
func TestQualityOfOlderFiles(t *testing.T) {
	for file, want := range map[string]Quality{
		`{}`: "",
		`{"quality": "best", "saverOnMetered": true}`:  QualitySaver,
		`{"quality": "best", "saverOnMetered": false}`: "",
		// Changed by hand, in one key only.
		`{"saverOnMetered": true, "qualityOnMetered": "normal"}`: QualityNormal,
		`{"saverOnMetered": false, "qualityOnMetered": "saver"}`: QualitySaver,
		`{"saverOnMetered": true, "qualityOnMetered": "other"}`:  QualitySaver,
		`{"qualityOnMetered": "normal"}`:                         QualityNormal,
		`{"qualityOnMetered": "best"}`:                           QualityBest,
	} {
		s, err := Decode([]byte(file))
		if err != nil {
			t.Fatal(err)
		}
		if s = s.Clean(); s.OnMetered() != want || s.QualityOnMetered != want || s.SaverOnMetered != (want == QualitySaver) {
			t.Errorf("%s: %q over a metered connection, saverOnMetered %v; want %q", file, s.QualityOnMetered, s.SaverOnMetered, want)
		}
	}
	s := Default()
	s.SetOnMetered(QualitySaver)
	out, err := json.Marshal(s.Clean())
	if err != nil {
		t.Fatal(err)
	}
	var older struct {
		SaverOnMetered bool `json:"saverOnMetered"`
	}
	if err := json.Unmarshal(out, &older); err != nil || !older.SaverOnMetered {
		t.Errorf("an older MixMusic reads data saver on mobile data %v, %v", older.SaverOnMetered, err)
	}
}
