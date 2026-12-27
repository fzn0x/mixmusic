package locales

import (
	"strings"
	"testing"
)

// TestEvenLoudnessGoesOn has each language's words for Even loudness with
// Spotify go on from those without: the settings say between the two what
// turning it off does (#1811).
func TestEvenLoudnessGoesOn(t *testing.T) {
	tags := append(translations(t), "en")
	for _, path := range addedCatalogs(t) {
		tags = append(tags, strings.TrimSuffix(path, ".json"))
	}
	for _, tag := range tags {
		m := readCatalog(t, tag).messages
		even, spotify := m["loudnessEvenDesc"], m["loudnessEvenDescSpotify"]
		if strings.HasPrefix(tag, "testdata/") && even == "" {
			continue
		}
		if plays, ok := strings.CutPrefix(spotify, even); even == "" || !ok || plays == "" {
			t.Errorf("%s: %q doesn't go on from %q", tag, spotify, even)
		}
	}
}
