package settings

import "testing"

func TestCleanAudioLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "es": "es", "zh-Hant": "zh-Hant", "pt-BR": "", "ES": "", "spa": "", "es ": "", "original": "",
	} {
		p := Playback{AudioLanguage: in}.clean(defaultPlayback())
		if p.AudioLanguage != want {
			t.Errorf("%q cleans to %q, want %q", in, p.AudioLanguage, want)
		}
	}
}
