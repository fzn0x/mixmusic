package main

import (
	"slices"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// TestAboutSavesTheLogOnPhones gives About a button that saves the log on
// a phone, a tablet or a TV, which have no logs folder to open, and the
// button that opens the folder on a computer (#1418).
func TestAboutSavesTheLogOnPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		texts := paneTexts(t, s, settingsPath("about", ""))
		if got := slices.Contains(texts, locales.AboutSaveLog()); got != phone {
			t.Errorf("on a phone %v, About shows save the log %v: %q", phone, got, texts)
		}
		if got := slices.Contains(texts, locales.AboutOpenLogs()); got == phone {
			t.Errorf("on a phone %v, About shows open logs folder %v", phone, got)
		}
	}
}

// TestPhoneSavesMemoryLogNotRecording offers a phone, a tablet or a TV
// the memory.log a recording left while memory use isn't recorded, as a
// report of a problem asks for it then, and offers nothing new on a
// computer, whose logs folder holds it (#1418).
func TestPhoneSavesMemoryLogNotRecording(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		texts := paneTexts(t, s, settingsPath("about", ""))
		if got := slices.Contains(texts, locales.MemorySaveLog()); got != phone {
			t.Errorf("on a phone %v, not recording, About shows save the memory log %v", phone, got)
		}
		if got := slices.Contains(texts, locales.MemorySaveLogTitle()); got != phone {
			t.Errorf("on a phone %v, not recording, About shows the memory log row %v", phone, got)
		}
	}
}
