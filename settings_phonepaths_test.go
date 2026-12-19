package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/locales"
)

// anyContains reports whether one of texts holds part.
func anyContains(texts []string, part string) bool {
	for _, x := range texts {
		if strings.Contains(x, part) {
			return true
		}
	}
	return false
}

// TestAboutPathsOnPhones shows MixMusic's data folder in About on a
// computer, and on a phone a description without it (#1401).
func TestAboutPathsOnPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		dir := s.svc.System.Info().DataDir
		texts := paneTexts(t, s, settingsPath("about", ""))
		if got := anyContains(texts, dir); got == phone {
			t.Errorf("on a phone %v, About shows the data folder %v", phone, got)
		}
		if got := slices.Contains(texts, locales.AboutDescriptionDevice()); got != phone {
			t.Errorf("on a phone %v, About shows the description without a folder %v", phone, got)
		}
	}
}

// TestFolderPathsOnPhones shows the paths of the offline cache and the
// downloads in Settings › Playback on a computer, and none on a phone.
func TestFolderPathsOnPhones(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		texts := paneTexts(t, s, settingsPath("playback", ""))
		for name, dir := range map[string]string{"cache": s.svc.System.CacheFolder(), "downloads": s.kept.Status().Folder} {
			if dir == "" {
				t.Fatalf("the %s folder is empty", name)
			}
			if got := anyContains(texts, dir); got == phone {
				t.Errorf("on a phone %v, Playback shows the %s folder %v", phone, name, got)
			}
		}
	}
}

// TestLicenseNamesSayNoComputer names the MP3 and Vorbis decoders without
// this computer, which a phone shows too.
func TestLicenseNamesSayNoComputer(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShell(t)
		texts := paneTexts(t, s, settingsPath("about", ""))
		for _, want := range []string{locales.AboutNoticeMp3(), locales.AboutNoticeVorbis()} {
			if !anyContains(texts, want) {
				t.Errorf("on a phone %v, Licenses lack %q", phone, want)
			}
			if strings.Contains(want, "this computer") {
				t.Errorf("a license name says this computer: %q", want)
			}
		}
	}
}
