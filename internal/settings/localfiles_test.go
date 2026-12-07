package settings

import (
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// TestLocalFilesClean keeps each folder of music once, cleaned, and drops
// those that aren't absolute.
func TestLocalFilesClean(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	got := LocalFiles{MusicFolders: []string{a, " " + b + string(filepath.Separator) + " ", `"` + a + `"`, "Music", ""}}.clean()
	if want := []string{filepath.Clean(a), filepath.Clean(b)}; !reflect.DeepEqual(got.MusicFolders, want) {
		t.Errorf("folders %q, want %q", got.MusicFolders, want)
	}
	if got := (LocalFiles{}).clean(); got.MusicFolders == nil {
		t.Error("no folders are nil, which settings.json writes as null")
	}
	if SamePath(a, b) || !SamePath(a, a+string(filepath.Separator)+".") {
		t.Error("SamePath")
	}
	if upper := filepath.Join(filepath.Dir(a), "MUSIC"); SamePath(upper, filepath.Join(filepath.Dir(a), "music")) != (runtime.GOOS != "linux") {
		t.Error("SamePath of names of other cases")
	}
}

// TestLeaveOutClean keeps each folder left out once, but those in another
// left out, and relative ones; each file hidden once; and a length skipped
// of the choices, the one below it of another.
func TestLeaveOutClean(t *testing.T) {
	music := t.TempDir()
	samples, kicks := filepath.Join(music, "Samples"), filepath.Join(music, "Samples", "Kicks")
	memo := filepath.Join(music, "memo.m4a")
	got := LocalFiles{
		MusicFolders:   []string{music},
		LeftOutFolders: []string{kicks, samples + string(filepath.Separator), samples, "Samples", ""},
		HiddenFiles:    []string{memo, " " + memo + " ", "memo.m4a"},
		SkipShorter:    50,
	}.clean()
	if want := []string{samples}; !reflect.DeepEqual(got.LeftOutFolders, want) {
		t.Errorf("folders left out %q, want %q", got.LeftOutFolders, want)
	}
	if want := []string{memo}; !reflect.DeepEqual(got.HiddenFiles, want) {
		t.Errorf("files hidden %q, want %q", got.HiddenFiles, want)
	}
	if got.SkipShorter != 45 {
		t.Errorf("skip shorter than %d s, want 45", got.SkipShorter)
	}
	for in, want := range map[int]int{-5: 0, 0: 0, 15: 15, 180: 180, 600: 180} {
		if got := (LocalFiles{SkipShorter: in}).clean().SkipShorter; got != want {
			t.Errorf("skip shorter than %d s cleans to %d, want %d", in, got, want)
		}
	}
	if got := (LocalFiles{}).clean(); got.LeftOutFolders == nil || got.HiddenFiles == nil {
		t.Error("none left out is nil, which settings.json writes as null")
	}
	if !Inside(kicks, samples) || Inside(samples, samples) || Inside(music, samples) || Inside(filepath.Join(music, "Samples2"), samples) {
		t.Error("Inside")
	}
}
