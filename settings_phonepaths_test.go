package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fzn0x/mixmusic/internal/app"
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
		if !slices.Contains(texts, locales.CacheMergeDownloads()) {
			t.Errorf("on a phone %v, Playback lacks Merge with downloads: %q", phone, texts)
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

// TestPhoneCacheMoveShows keeps the move of the cache in view on a phone,
// whose Folder row is otherwise left out.
func TestPhoneCacheMoveShows(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	onPhone = true
	s := newTestShell(t)
	s.cache.moving, s.cache.moveDone, s.cache.moveTotal = true, 3, 10
	tt := testerOf(t, s, 390, 14000)
	show(s, tt, settingsPath("playback", ""))
	if !tt.HasText(s.lk.sentence(locales.CacheSettingsMovingNow())) {
		t.Errorf("a phone moving the cache shows no move: %q", tt.Texts())
	}
}

// TestPhoneFolderProblemIsASentence shows the problem of a folder that
// can't be reached without the full stop that follows a path on a
// computer.
func TestPhoneFolderProblemIsASentence(t *testing.T) {
	defer func(was bool) { onPhone = was }(onPhone)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, phone := range []bool{false, true} {
		onPhone = phone
		s := newTestShellOf(t, func(o *app.Options) { o.DownloadsDir = filepath.Join(file, "downloads") })
		hold := downloadHold(s.kept.Status())
		if hold == "" {
			t.Fatal("the downloads folder can be reached")
		}
		texts := paneTexts(t, s, settingsPath("playback", ""))
		if !anyContains(texts, hold) {
			t.Errorf("on a phone %v, Playback lacks the problem: %q", phone, texts)
		}
		if got := anyContains(texts, locales.DownloadSettingsProblem(hold)); got == phone {
			t.Errorf("on a phone %v, Playback shows the problem after a path %v: %q", phone, got, texts)
		}
		if got := slices.ContainsFunc(texts, func(x string) bool { return strings.HasPrefix(x, ".") }); got && phone {
			t.Errorf("on a phone, a text starts with a full stop: %q", texts)
		}
	}
}
